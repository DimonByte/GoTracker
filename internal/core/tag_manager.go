package core

import (
	"encoding/json"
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
	q := `SELECT DISTINCT m.id, m.` + col + ` FROM entries e JOIN media m ON m.id=e.media_id, json_each(m.` + col + `) j WHERE e.user_id=? AND json_valid(m.` + col + `) AND lower(trim(j.value))=lower(?)` // #nosec G202 -- col is one of two constants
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
