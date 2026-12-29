package core

import (
	"encoding/json"
	"sort"
	"strings"
)

// Tag manager (Tags & genres page): rename, merge and remove your own tags,
// and remove genres / tags that metadata sites added.

// editTags rewrites a JSON list of tags with fn, returning the new list and
// whether it changed (duplicates are dropped, case-insensitively).
func editTags(raw string, fn func(string) (string, bool)) (string, bool) {
	var list []string
	if json.Unmarshal([]byte(raw), &list) != nil {
		return raw, false
	}
	seen := map[string]bool{}
	var out []string
	changed := false
	for _, t := range list {
		nt, keep := fn(t)
		if !keep || strings.TrimSpace(nt) == "" {
			changed = true
			continue
		}
		if nt != t {
			changed = true
		}
		k := strings.ToLower(strings.TrimSpace(nt))
		if seen[k] {
			changed = true
			continue
		}
		seen[k] = true
		out = append(out, strings.TrimSpace(nt))
	}
	if out == nil {
		out = []string{}
	}
	b, _ := json.Marshal(out)
	return string(b), changed
}

// RenameUserTag renames one of your tags on every entry (to an existing tag
// merges them). An empty "to" removes the tag. It returns the entries changed.
func (s *Store) RenameUserTag(userID int64, from, to string) (int, error) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" {
		return 0, nil
	}
	rows, err := s.DB.Query(`SELECT e.id, e.tags FROM entries e, json_each(e.tags) j WHERE e.user_id=? AND json_valid(e.tags) AND lower(trim(j.value))=lower(?) GROUP BY e.id`, userID, from)
	if err != nil {
		return 0, err
	}
	type upd struct {
		id   int64
		tags string
	}
	var ups []upd
	for rows.Next() {
		var id int64
		var raw string
		if rows.Scan(&id, &raw) != nil {
			continue
		}
		if nt, ch := editTags(raw, func(t string) (string, bool) {
			if strings.EqualFold(strings.TrimSpace(t), from) {
				return to, to != ""
			}
			return t, true
		}); ch {
			ups = append(ups, upd{id, nt})
		}
	}
	_ = rows.Close()
	for _, u := range ups {
		if _, err := s.DB.Exec(`UPDATE entries SET tags=?, updated_at=? WHERE id=? AND user_id=?`, u.tags, Now(), u.id, userID); err != nil {
			return 0, err
		}
	}
	return len(ups), nil
}

// RemoveMediaTag removes a genre (kind "genre") or a metadata tag (kind
// "tag") from the titles you track. Titles other users also track are kept
// unless allShared is set (admins). It returns the titles changed.
func (s *Store) RemoveMediaTag(userID int64, kind, name string, allShared bool) (int, error) {
	col := "tags"
	if kind == "genre" {
		col = "genres"
	} else if kind != "tag" {
		return 0, nil
	}
	name = strings.TrimSpace(name)
	q := `SELECT DISTINCT m.id, m.` + col + ` FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK + `, json_each(m.` + col + `) j WHERE e.user_id=? AND json_valid(m.` + col + `) AND lower(trim(j.value))=lower(?)` // #nosec G202 -- col is one of two constants
	rows, err := s.DB.Query(q, userID, name)
	if err != nil {
		return 0, err
	}
	type upd struct {
		id   int64
		tags string
	}
	var ups []upd
	for rows.Next() {
		var id int64
		var raw string
		if rows.Scan(&id, &raw) != nil {
			continue
		}
		if nt, ch := editTags(raw, func(t string) (string, bool) { return t, !strings.EqualFold(strings.TrimSpace(t), name) }); ch {
			ups = append(ups, upd{id, nt})
		}
	}
	_ = rows.Close()
	n := 0
	for _, u := range ups {
		if !allShared {
			var others int
			if s.DB.QueryRow(`SELECT count(*) FROM entries WHERE media_id=? AND user_id<>?`, u.id, userID).Scan(&others) != nil || others > 0 {
				continue
			}
		}
		if _, err := s.DB.Exec(`UPDATE media SET `+col+`=?, updated_at=? WHERE id=?`, u.tags, Now(), u.id); err != nil { // #nosec G202 -- col is one of two constants
			return n, err
		}
		n++
	}
	return n, nil
}

// UserTagCounts counts how many of your entries carry each of your tags.
func (s *Store) UserTagCounts(userID int64) map[string]int {
	out := map[string]int{}
	rows, err := s.DB.Query(`SELECT lower(trim(j.value)), count(DISTINCT e.id) FROM entries e, json_each(e.tags) j WHERE e.user_id=? AND json_valid(e.tags) GROUP BY lower(trim(j.value))`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		if rows.Scan(&k, &n) == nil {
			out[k] = n
		}
	}
	return out
}

// StudioCount is a studio (network, publisher, developer) and how many of
// your titles it made, with a few of their covers.
type StudioCount struct {
	Name     string
	Count    int
	Types    map[MediaType]int
	Statuses map[Status]int
	Covers   []string
	ScoreSum float64 // of the titles you scored (0-100)
	Scored   int
	Latest   string // when you last added or changed one of its titles
	// covers by library, for a page filtered to one library
	TypeCovers map[MediaType][]string
}

// MeanScore is your mean score (0-100) of its titles, 0 when none is scored.
func (c StudioCount) MeanScore() float64 {
	if c.Scored == 0 {
		return 0
	}
	return c.ScoreSum / float64(c.Scored)
}

// tagLike is the LIKE pattern of the library's Tag / genre filter: an item of
// a JSON list that starts with t.
func tagLike(t string) string { return `%"` + strings.ReplaceAll(strings.TrimSpace(t), `"`, ``) + `%` }

// tagWhere matches an entry whose own tags, or whose title's tags or genres, match.
const tagWhere = ` AND (e.tags LIKE ? OR m.tags LIKE ? OR m.genres LIKE ?)`

// EntryIDsWithTag lists your entries that the library's Tag / genre filter
// would show for tag (your own tags, the title's tags or its genres).
func (s *Store) EntryIDsWithTag(userID int64, tag string) map[int64]bool {
	out := map[int64]bool{}
	l := tagLike(tag)
	rows, err := s.DB.Query(`SELECT e.id FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=?`+tagWhere, userID, l, l, l)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}

// StudioCounts lists the studios of the titles you track, most titles first.
// With tag set, only titles that tag or genre filter shows are counted; role
// "dev" or "pub" keeps the developers or publishers of games.
func (s *Store) StudioCounts(userID int64, showAdult bool, tag, role string) []StudioCount {
	q := `SELECT m.studios, m.creators, m.type, CASE WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END, e.status, COALESCE(e.score, -1), e.updated_at FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK + ` WHERE e.user_id=? AND (m.studios NOT IN ('[]','') OR m.type IN ('game','vn','mod')) AND e.visibility<>'hidden'`
	if !showAdult {
		q += ` AND m.is_adult=0`
	}
	args := []any{userID}
	if strings.TrimSpace(tag) != "" {
		q += tagWhere
		l := tagLike(tag)
		args = append(args, l, l, l)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	by := map[string]*StudioCount{}
	for rows.Next() {
		var raw, made, cover, updated string
		var t MediaType
		var st Status
		var score float64
		if rows.Scan(&raw, &made, &t, &cover, &st, &score, &updated) != nil {
			continue
		}
		var names []string
		var creators []Person
		_ = json.Unmarshal([]byte(raw), &names)
		if GameType(t) {
			_ = json.Unmarshal([]byte(made), &creators)
		}
		for _, n := range makersOf(t, names, creators, role) {
			k := strings.ToLower(n)
			c := by[k]
			if c == nil {
				c = &StudioCount{Name: n, Types: map[MediaType]int{}, Statuses: map[Status]int{}, TypeCovers: map[MediaType][]string{}}
				by[k] = c
			}
			c.Count++
			c.Types[t]++
			c.Statuses[st]++
			if score >= 0 {
				c.ScoreSum += score
				c.Scored++
			}
			if updated > c.Latest {
				c.Latest = updated
			}
			if cover != "" && len(c.Covers) < 4 {
				c.Covers = append(c.Covers, cover)
			}
			if cover != "" && len(c.TypeCovers[t]) < 4 {
				c.TypeCovers[t] = append(c.TypeCovers[t], cover)
			}
		}
	}
	out := make([]StudioCount, 0, len(by))
	for _, c := range by {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}
