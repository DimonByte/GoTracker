package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const entryCols = `e.id,e.user_id,e.media_id,e.status,e.score,e.progress,e.repeats,e.owned,e.owned_format,e.favorite,e.private,
e.start_date,e.end_date,e.playtime_minutes,e.notes,e.tags,e.created_at,e.updated_at,e.local_path,e.priority,e.custom_status,e.custom_cover,e.custom_backdrop,e.review,e.subscores,e.visibility`

func entryDest(e *Entry, score *sql.NullFloat64, tags *string) []any {
	return []any{&e.ID, &e.UserID, &e.MediaID, &e.Status, score, &e.Progress, &e.Repeats, &e.Owned, &e.OwnedFormat, &e.Favorite, &e.Private,
		&e.StartDate, &e.EndDate, &e.PlaytimeMin, &e.Notes, tags, &e.CreatedAt, &e.UpdatedAt, &e.LocalPath, &e.Priority, &e.CustomStatus, &e.CustomCover, &e.CustomBackdrop, &e.Review, &e.subRaw, &e.Visibility}
}

func scanEntryWithMedia(row interface{ Scan(...any) error }) (*Entry, error) {
	e := &Entry{Media: &Media{}}
	var score sql.NullFloat64
	var tags string
	dest := entryDest(e, &score, &tags)
	off := len(dest)
	dest = scanMediaInto(dest, e.Media)
	if err := row.Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	finishMediaScan(dest, off, e.Media)
	if score.Valid {
		v := score.Float64
		e.Score = &v
	}
	e.Notes = decField(e.UserID, e.Notes)
	e.Review = decField(e.UserID, e.Review)
	if e.subRaw != "" {
		unjs(e.subRaw, &e.SubScores)
	}
	unjs(decField(e.UserID, tags), &e.Tags)
	return e, nil
}

// GetEntry loads one of the user's entries with media and ids.
// A title above the account's age limit isn't found.
func (s *Store) GetEntry(userID, id int64) (*Entry, error) {
	return s.loadEntry(scanEntryWithMedia(s.DB.QueryRow(`SELECT `+entryCols+`,`+mediaCols+` FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+`WHERE e.id=? AND e.user_id=?`, id, userID)))
}

// GetEntryAny is GetEntry whatever the account's age limit: for saving, imports
// and syncing, where a hidden title must still be recognised. Never show it.
func (s *Store) GetEntryAny(userID, id int64) (*Entry, error) {
	return s.loadEntry(scanEntryWithMedia(s.DB.QueryRow(`SELECT `+entryCols+`,`+mediaCols+` FROM entries e JOIN media m ON m.id=e.media_id WHERE e.id=? AND e.user_id=?`, id, userID)))
}

func (s *Store) loadEntry(e *Entry, err error) (*Entry, error) {
	if err != nil {
		return nil, err
	}
	s.loadIDs(e.Media)
	return e, nil
}

// GetEntryByMedia loads the user's entry for media, also one above their age
// limit: before showing it, ask User.Limits.Hides.
func (s *Store) GetEntryByMedia(userID, mediaID int64) (*Entry, error) {
	var id int64
	if err := s.DB.QueryRow(`SELECT id FROM entries WHERE user_id=? AND media_id=?`, userID, mediaID).Scan(&id); err != nil {
		return nil, ErrNotFound
	}
	return s.GetEntryAny(userID, id)
}

// EntryFilter selects entries for library pages.
type EntryFilter struct {
	UserID   int64
	Type     MediaType
	Types    []MediaType
	Status   Status
	Owned    bool
	Favorite bool
	ListID   int64
	Query    string
	Genre    string
	Year     int
	Sort     string // title, score, updated, added, year, progress, rating, release
	Desc     bool
	Limit    int
	Offset   int
	NoAdult  bool
	// NoHidden leaves out entries you've hidden; OnlyHidden lists them (and
	// adult titles) for the Hidden page
	NoHidden   bool
	OnlyHidden bool
	Unrated    bool
	// StrayEndDate: a finish date on something that isn't finished (planned,
	// watching, paused, dropped); repeating keeps the first finish date
	StrayEndDate bool
	// advanced filters (zero values = not set; *Set flags mark ranges in use)
	Tag          string
	Person       string // in the cast, staff or creators, or a character's name
	Studio       string // made or published by this studio / network / publisher
	Store        string // a copy from this game store (GameStores key)
	Platform     string // a game out on this platform
	Season       string // the anime season it came out in ("Spring 2019")
	Country      string // made in this country (a name or a two-letter code)
	Kind         string // part of the Anime library: "shows" or "movies" (KindSQL)
	Format       string // TV, Movie, OVA, Hardcover… (exact, any case)
	AgeExact     int    // only this minimum age (0 = all ages); used when AgeExactSet
	AgeExactSet  bool
	CustomStatus string
	Notes        string
	AgeMax       int // only titles rated for this age or younger (-1 = off)
	AgeMin       int // only titles with at least this minimum age (-1 = off)
	ScoreMin     float64
	ScoreMax     float64 // 0-100 scale, 0 = off
	AvgMin       float64
	AvgMax       float64
	ProgMin      int
	ProgMax      int
	LenMin       int // total episodes / chapters at least (titles with an unknown length are left out)
	LenMax       int // total episodes / chapters at most
	YearFrom     int
	YearTo       int
	Priority     int // -1 = any
	HasLocal     bool
	Installed    string // "1" = linked to a folder that is there, "0" = the rest
	LocalFirst   bool   // titles with files on this computer before the rest (then the chosen sort)
	NoAutoOnly   bool   // Owned: leave out titles whose only copies were added from local files
	Provider     string // linked to this external source
	NoProvider   string // NOT linked to this external source
	Missing      string // missing metadata field
}

// The two halves of the Anime library. A show has more than one episode, or
// it isn't known yet how many; a one-episode special that isn't a film is in
// neither, only under Anime itself.
const (
	AnimeShows  = "shows"
	AnimeMovies = "movies"
)

// KindSQL is the condition for one of them ("" for anything else): constant
// text, so it can go into a query.
func KindSQL(kind string) string {
	switch kind {
	case AnimeShows:
		return "(m.type='anime' AND m.format<>'movie' COLLATE NOCASE AND m.total_units<>1)"
	case AnimeMovies:
		return "(m.type='anime' AND m.format='movie' COLLATE NOCASE)"
	}
	return ""
}

func andKind(kind string) string {
	if c := KindSQL(kind); c != "" {
		return " AND " + c
	}
	return ""
}

// AnimeKindCounts is how many of a user's anime are shows and films.
func (s *Store) AnimeKindCounts(userID int64) (shows, movies int) {
	_ = s.DB.QueryRow(`SELECT coalesce(sum(`+KindSQL(AnimeShows)+`),0), coalesce(sum(`+KindSQL(AnimeMovies)+`),0) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? AND m.type='anime'`, userID).Scan(&shows, &movies) // #nosec G202 -- constant conditions
	return shows, movies
}

// ListEntries returns matching entries with media (no external ids).
func (s *Store) ListEntries(f EntryFilter) ([]*Entry, int, error) {
	where := []string{"e.user_id=?"}
	args := []any{f.UserID}
	if f.Type != "" {
		where = append(where, "m.type=?")
		args = append(args, f.Type)
	}
	if c := KindSQL(f.Kind); c != "" {
		where = append(where, c)
	}
	if len(f.Types) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(f.Types)), ",")
		where = append(where, "m.type IN ("+ph+")")
		for _, t := range f.Types {
			args = append(args, t)
		}
	}
	if f.Status != "" {
		where = append(where, "e.status=?")
		args = append(args, f.Status)
	}
	if f.Owned { // marked owned, or with at least one copy in the inventory
		where = append(where, "(e.owned=1 OR EXISTS (SELECT 1 FROM inventory i WHERE i.entry_id=e.id))")
	}
	if f.NoAutoOnly {
		where = append(where, "(NOT EXISTS (SELECT 1 FROM inventory i WHERE i.entry_id=e.id AND "+autoCopySQL+") OR EXISTS (SELECT 1 FROM inventory i WHERE i.entry_id=e.id AND NOT ("+autoCopySQL+")))")
	}
	if f.Favorite {
		where = append(where, "e.favorite=1")
	}
	if f.Unrated {
		where = append(where, "e.score IS NULL")
	}
	if f.StrayEndDate {
		where = append(where, StrayEndDateSQL)
	}
	if f.NoAdult {
		where = append(where, "m.is_adult=0")
	}
	if f.NoHidden {
		where = append(where, "e.visibility<>'hidden'")
	}
	if f.OnlyHidden { // the Hidden page: hidden entries, and adult titles (hidden when "Show adult titles" is off)
		where = append(where, "(e.visibility='hidden' OR m.is_adult=1)")
	}
	if f.ListID > 0 {
		where = append(where, "e.id IN (SELECT entry_id FROM list_items WHERE list_id=?)")
		args = append(args, f.ListID)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, "(m.title LIKE ? OR m.original_title LIKE ? OR m.alt_titles LIKE ? OR e.notes LIKE ? OR m.creators LIKE ?)")
		l := "%" + q + "%"
		args = append(args, l, l, l, l, l)
	}
	if f.Genre != "" {
		where = append(where, "(m.genres LIKE ? OR m.tags LIKE ?)")
		g := `%"` + strings.ReplaceAll(f.Genre, `"`, ``) + `"%`
		args = append(args, g, g)
	}
	if f.Year > 0 {
		where = append(where, "m.year=?")
		args = append(args, f.Year)
	}
	if t := strings.TrimSpace(f.Tag); t != "" {
		where = append(where, "(e.tags LIKE ? OR m.tags LIKE ? OR m.genres LIKE ?)")
		l := tagLike(t)
		args = append(args, l, l, l)
	}
	if p := strings.TrimSpace(f.Person); p != "" {
		where = append(where, "(m.cast_json LIKE ? OR m.staff LIKE ? OR m.creators LIKE ? OR EXISTS (SELECT 1 FROM media_voices v WHERE v.media_id=m.id AND v.voices LIKE ?))")
		l := `%"` + strings.ReplaceAll(p, `"`, ``) + `"%`
		args = append(args, l, l, l, l)
	}
	if st := strings.TrimSpace(f.Studio); st != "" {
		// studios are stored as JSON, where "&", "<" and ">" are written &…
		st = strings.ReplaceAll(st, `"`, ``)
		enc, _ := json.Marshal(st)
		// games: developers and publishers listed as creators count too
		where = append(where, `(m.studios LIKE ? OR m.studios LIKE ? OR (m.type IN ('game','vn','mod') AND EXISTS(
			SELECT 1 FROM json_each(CASE WHEN json_valid(m.creators) THEN m.creators ELSE '[]' END) cr
			WHERE trim(json_extract(cr.value,'$.name'))=? COLLATE NOCASE AND lower(coalesce(json_extract(cr.value,'$.role'),'')) IN ('','developer','publisher'))))`)
		args = append(args, `%"`+st+`"%`, "%"+string(enc)+"%", st)
	}
	if f.Store != "" {
		w, a := storeWhere(f.Store)
		where, args = append(where, w), append(args, a...)
	}
	if strings.TrimSpace(f.Platform) != "" {
		w, a := platformWhere(f.Platform)
		where, args = append(where, w), append(args, a...)
	}
	if v := strings.TrimSpace(f.Season); v != "" {
		// the site's season, else the release date's
		const site = `(CASE WHEN json_valid(m.extra) THEN coalesce(json_extract(m.extra,'$.season'),'') ELSE '' END)`
		if name, from, to, ok := ParseSeason(v); ok {
			where = append(where, "("+site+"=? COLLATE NOCASE OR ("+site+"='' AND substr(m.release_date,1,7) BETWEEN ? AND ?))")
			args = append(args, name, from, to)
		} else {
			where = append(where, site+"=? COLLATE NOCASE")
			args = append(args, v)
		}
	}
	if v := strings.TrimSpace(f.Country); v != "" {
		var or []string
		for _, n := range countrySpellings(v) { // stored as "JP, US" or "Japan"
			or = append(or, "instr(','||replace(lower(m.country),', ',',')||',', ?)>0")
			args = append(args, ","+n+",")
		}
		where = append(where, "("+strings.Join(or, " OR ")+")")
	}
	if f.CustomStatus != "" {
		where = append(where, "e.custom_status=?")
		args = append(args, f.CustomStatus)
	}
	if n := strings.TrimSpace(f.Notes); n != "" {
		where = append(where, "e.notes LIKE ?")
		args = append(args, "%"+n+"%")
	}
	if f.AgeMax > 0 {
		where = append(where, "m.age_min BETWEEN 0 AND ?")
		args = append(args, f.AgeMax)
	}
	if f.AgeMin > 0 {
		where = append(where, "m.age_min>=?")
		args = append(args, f.AgeMin)
	}
	if f.AgeExactSet {
		where = append(where, "m.age_min=?")
		args = append(args, f.AgeExact)
	}
	if v := strings.TrimSpace(f.Format); v != "" {
		where = append(where, "m.format=? COLLATE NOCASE")
		args = append(args, v)
	}
	if f.ScoreMin > 0 {
		where = append(where, "e.score>=?")
		args = append(args, f.ScoreMin)
	}
	if f.ScoreMax > 0 {
		where = append(where, "e.score<=?")
		args = append(args, f.ScoreMax)
	}
	if f.AvgMin > 0 {
		where = append(where, "m.avg_rating>=?")
		args = append(args, f.AvgMin)
	}
	if f.AvgMax > 0 {
		where = append(where, "m.avg_rating<=? AND m.avg_rating>0")
		args = append(args, f.AvgMax)
	}
	if f.ProgMin > 0 {
		where = append(where, "e.progress>=?")
		args = append(args, f.ProgMin)
	}
	if f.ProgMax > 0 {
		where = append(where, "e.progress<=?")
		args = append(args, f.ProgMax)
	}
	if f.LenMin > 0 {
		where = append(where, "m.total_units>=?")
		args = append(args, f.LenMin)
	}
	if f.LenMax > 0 {
		where = append(where, "m.total_units>0 AND m.total_units<=?")
		args = append(args, f.LenMax)
	}
	if f.YearFrom > 0 {
		where = append(where, "m.year>=?")
		args = append(args, f.YearFrom)
	}
	if f.YearTo > 0 {
		where = append(where, "m.year<=? AND m.year>0")
		args = append(args, f.YearTo)
	}
	if f.Priority > 0 {
		where = append(where, "e.priority=?")
		args = append(args, f.Priority)
	}
	if f.HasLocal {
		where = append(where, "e.local_path<>''")
	}
	switch f.Installed {
	case "1":
		where = append(where, installedWhere)
	case "0":
		where = append(where, "NOT "+installedWhere)
	}
	if f.Provider != "" {
		where = append(where, "EXISTS (SELECT 1 FROM media_ids i WHERE i.media_id=m.id AND i.provider=?)")
		args = append(args, f.Provider)
	}
	if f.NoProvider != "" {
		where = append(where, "NOT EXISTS (SELECT 1 FROM media_ids i WHERE i.media_id=m.id AND i.provider=?)")
		args = append(args, f.NoProvider)
	}
	switch f.Missing {
	case "cover":
		where = append(where, "m.cover_url='' AND m.cover_local='' AND e.custom_cover=''")
	case "backdrop":
		where = append(where, "m.backdrop_url='' AND m.backdrop_local='' AND e.custom_backdrop=''")
	case "description":
		where = append(where, "trim(m.description)=''")
	case "rating":
		where = append(where, "m.avg_rating=0")
	case "age":
		where = append(where, "m.age_rating=''")
	case "total":
		where = append(where, "m.total_units=0")
	}
	w := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRow(`SELECT count(*) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE `+w, args...).Scan(&total); err != nil { // #nosec G202 -- w joins only fixed conditions; values are ? arguments
		return nil, 0, err
	}
	order := map[string]string{
		"title":    "m.title COLLATE NOCASE",
		"score":    "e.score IS NULL, e.score",
		"updated":  "e.updated_at",
		"added":    "e.created_at",
		"year":     "m.year",
		"progress": "e.progress",
		"rating":   "m.avg_rating",
		"release":  "m.release_date",
		"started":  "e.start_date",
		"finished": "e.end_date",
		"runtime":  "(m.runtime * max(m.total_units,1))",
		"playtime": "e.playtime_minutes",
		"disk":     "coalesce((SELECT ds.bytes FROM disk_sizes ds WHERE ds.entry_id=e.id AND ds.path=e.local_path AND ds.gone=0),0)",
		"age":      "(m.age_min < 0) ASC, m.age_min",
		"priority": "e.priority",
		"type":     "m.type",
		"format":   "m.format='', m.format COLLATE NOCASE",
		// how many people rated / track it: the largest count any site reports
		// (AniList members, MyAnimeList scorers, TMDB and IMDb votes…)
		"popular": "coalesce((SELECT max(json_extract(r.value,'$.count')) FROM json_each(CASE WHEN json_valid(m.ratings) THEN m.ratings ELSE '{}' END) r), m.rating_count, 0)",
		// finished, in progress, paused, dropped, planned
		"status": "CASE e.status WHEN 'completed' THEN 0 WHEN 'repeating' THEN 1 WHEN 'current' THEN 1 WHEN 'paused' THEN 2 WHEN 'dropped' THEN 3 WHEN 'planned' THEN 4 ELSE 5 END",
	}[f.Sort]
	if order == "" {
		order = "e.updated_at"
		f.Desc = true
	}
	dir := " ASC"
	if f.Desc {
		dir = " DESC"
		if f.Sort == "score" {
			order = "e.score IS NULL, e.score"
		}
	}
	if f.LocalFirst {
		order = "(e.local_path<>'') DESC, " + order
	}
	q := `SELECT ` + entryCols + `,` + mediaCols + ` FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK + ` WHERE ` + w + ` ORDER BY ` + order + dir + `, m.title COLLATE NOCASE` // #nosec G202 -- WHERE parts use ? placeholders; ORDER BY comes from a fixed whitelist
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d OFFSET %d", f.Limit, f.Offset)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []*Entry
	for rows.Next() {
		e, err := scanEntryWithMedia(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

// StatusCounts returns counts per status (and "all", "owned") for a type.
func (s *Store) StatusCounts(userID int64, t MediaType, kind string) map[string]int {
	out := map[string]int{}
	q := `SELECT e.status, count(*), sum(e.owned) FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK + ` WHERE e.user_id=?`
	args := []any{userID}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	rows, err := s.DB.Query(q+andKind(kind)+` GROUP BY e.status`, args...) // #nosec G202 -- andKind returns constant text
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n, o int
		if err := rows.Scan(&st, &n, &o); err != nil {
			continue
		}
		out[st] = n
		out["all"] += n
		out["owned"] += o
	}
	return out
}

// TypeCounts returns the number of entries per type for a user.
// CustomStatusCounts counts the entries in each custom status, per library
// (keyed "base:key", like the library tabs).
func (s *Store) CustomStatusCounts(userID int64) map[MediaType]map[string]int {
	out := map[MediaType]map[string]int{}
	rows, err := s.DB.Query(`SELECT m.type, e.status, e.custom_status, COUNT(*) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? AND e.custom_status<>'' GROUP BY m.type, e.status, e.custom_status`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var t, st, c string
		var n int
		if rows.Scan(&t, &st, &c, &n) == nil {
			if out[MediaType(t)] == nil {
				out[MediaType(t)] = map[string]int{}
			}
			out[MediaType(t)][st+":"+c] += n
		}
	}
	return out
}

// RepeatTotals is how many rewatches / rereads / replays each library has.
func (s *Store) RepeatTotals(userID int64) map[MediaType]int {
	out := map[MediaType]int{}
	rows, err := s.DB.Query(`SELECT m.type, COALESCE(SUM(e.repeats),0) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? GROUP BY m.type`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		var n int
		if rows.Scan(&t, &n) == nil {
			out[MediaType(t)] = n
		}
	}
	return out
}

func (s *Store) TypeCounts(userID int64) map[MediaType]int {
	out := map[MediaType]int{}
	rows, err := s.DB.Query(`SELECT m.type, count(*) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? GROUP BY m.type`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var t MediaType
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			continue
		}
		out[t] = n
	}
	return out
}

// SaveEntry inserts or updates an entry (no activity logging; see UpdateEntry).
func (s *Store) SaveEntry(e *Entry) error {
	if e.Status == "" {
		e.Status = Planned
	}
	if e.Progress < 0 {
		e.Progress = 0
	}
	now := Now()
	e.UpdatedAt = now
	var score any
	if e.Score != nil {
		score = *e.Score
	}
	notes := encField(e.UserID, e.Notes)
	review := encField(e.UserID, e.Review)
	tagsJ := js(e.Tags)
	if tagsJ != "[]" {
		tagsJ = encField(e.UserID, tagsJ)
	}
	if e.ID == 0 {
		e.CreatedAt = now
		res, err := s.DB.Exec(`INSERT INTO entries(user_id,media_id,status,score,progress,repeats,owned,owned_format,favorite,private,start_date,end_date,playtime_minutes,notes,tags,created_at,updated_at,local_path,priority,custom_status,custom_cover,custom_backdrop,review,subscores)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			e.UserID, e.MediaID, e.Status, score, e.Progress, e.Repeats, e.Owned, e.OwnedFormat, e.Favorite, e.Private, e.StartDate, e.EndDate, e.PlaytimeMin, notes, tagsJ, now, now, e.LocalPath, e.Priority, e.CustomStatus, e.CustomCover, e.CustomBackdrop, review, subJSON(e.SubScores))
		if err != nil {
			return err
		}
		e.ID, _ = res.LastInsertId()
		if s.OnNew != nil {
			s.OnNew(e)
		}
		return nil
	}
	_, err := s.DB.Exec(`UPDATE entries SET status=?,score=?,progress=?,repeats=?,owned=?,owned_format=?,favorite=?,private=?,start_date=?,end_date=?,playtime_minutes=?,notes=?,tags=?,updated_at=?,local_path=?,priority=?,custom_status=?,custom_cover=?,custom_backdrop=?,review=?,subscores=?
		WHERE id=? AND user_id=?`,
		e.Status, score, e.Progress, e.Repeats, e.Owned, e.OwnedFormat, e.Favorite, e.Private, e.StartDate, e.EndDate, e.PlaytimeMin, notes, tagsJ, now, e.LocalPath, e.Priority, e.CustomStatus, e.CustomCover, e.CustomBackdrop, review, subJSON(e.SubScores), e.ID, e.UserID)
	return err
}

// SetCreatedAt overrides the created timestamp (used by importers).
func (s *Store) SetCreatedAt(entryID int64, ts string) {
	if ts != "" {
		_, _ = s.DB.Exec(`UPDATE entries SET created_at=? WHERE id=?`, ts, entryID)
	}
}

// DeleteEntry removes an entry and media that is no longer used.
func (s *Store) DeleteEntry(userID, id int64) error {
	return s.DeleteEntryBy(userID, id, "web")
}

// DeleteEntryBy removes an entry and records who did it in the history log.
func (s *Store) DeleteEntryBy(userID, id int64, source string) error {
	var mid int64
	var title, typ, status string
	if err := s.DB.QueryRow(`SELECT e.media_id, m.title, m.type, e.status FROM entries e JOIN media m ON m.id=e.media_id WHERE e.id=? AND e.user_id=?`, id, userID).Scan(&mid, &title, &typ, &status); err != nil {
		return ErrNotFound
	}
	s.LogHistory(HistoryEvent{UserID: userID, Action: "delete", Source: source, MediaID: mid, Title: title, MediaType: MediaType(typ), Old: status})
	if _, err := s.DB.Exec(`DELETE FROM entries WHERE id=? AND user_id=?`, id, userID); err != nil {
		return err
	}
	s.DeleteMediaIfUnused(mid)
	return nil
}

// ApplyRules applies automatic status/progress/date rules after a change from old to e.
// It returns the activity rows that should be logged.
func ApplyRules(old, e *Entry) []Activity {
	m := e.Media
	today := Today()
	var acts []Activity
	total := 0
	runtime := 0
	if m != nil {
		total = m.TotalUnits
		runtime = m.Runtime
	}
	if total > 0 && e.Progress > total && m.AirStatus != "Releasing" {
		e.Progress = total
	}
	oldProg, oldStatus := 0, Status("")
	if old != nil {
		oldProg, oldStatus = old.Progress, old.Status
	}
	// Progress drives status.
	if e.Progress > oldProg && (e.Status == Planned || e.Status == Paused) && e.Status == oldStatus {
		e.Status = Current
	}
	if total > 0 && e.Progress >= total && (e.Status == Current || e.Status == Repeating) && e.Progress > oldProg {
		if e.Status == Repeating {
			e.Repeats++
		}
		e.Status = Completed
	}
	// Status drives progress and dates.
	if e.Status == Completed && oldStatus != Completed {
		if total > 0 && e.Progress < total {
			e.Progress = total
		}
		if e.EndDate == "" {
			e.EndDate = today
		}
		if e.StartDate == "" {
			e.StartDate = e.EndDate // finished without ever being "in progress"
		}
	}
	if (e.Status == Current || e.Status == Repeating) && e.StartDate == "" {
		e.StartDate = today
	}
	if e.Status == Repeating && oldStatus == Completed && e.Progress == oldProg && total > 0 {
		e.Progress = 0
	}
	// Activity
	delta := e.Progress - oldProg
	if e.Status == Repeating && oldStatus == Repeating && delta < 0 {
		delta = 0
	}
	if delta > 0 {
		mins := delta * runtime
		acts = append(acts, Activity{Kind: "progress", Amount: delta, Minutes: mins, Detail: fmt.Sprintf("%d → %d", oldProg, e.Progress)})
	}
	if e.Status != oldStatus {
		a := Activity{Kind: "status", Detail: string(e.Status)}
		// Completing a title without a progress counter (or whose counter didn't move)
		// counts as one consumption; titles with progress already logged minutes above.
		if e.Status == Completed && m != nil && delta == 0 && (m.TotalUnits <= 1 || m.Type.Info().Unit == "") {
			a.Amount = 1
			if m.Type.Info().Unit == "" && e.PlaytimeMin == 0 {
				a.Minutes = runtime
			}
		}
		if old == nil {
			a.Kind = "add"
		}
		acts = append(acts, a)
	}
	if old != nil && e.PlaytimeMin > old.PlaytimeMin {
		acts = append(acts, Activity{Kind: "playtime", Amount: 1, Minutes: e.PlaytimeMin - old.PlaytimeMin})
	}
	if old != nil && e.Score != nil && (old.Score == nil || *old.Score != *e.Score) {
		acts = append(acts, Activity{Kind: "score", Detail: fmt.Sprintf("%.1f", *e.Score)})
	}
	return acts
}

// UpdateEntry saves e after applying rules relative to its stored version and logs activity.
func (s *Store) UpdateEntry(e *Entry) error {
	var old *Entry
	if e.ID != 0 {
		o, err := s.GetEntryAny(e.UserID, e.ID)
		if err != nil {
			return err
		}
		old = o
		if e.Media == nil {
			e.Media = o.Media
		}
	} else if e.Media == nil {
		m, err := s.GetMedia(e.MediaID)
		if err != nil {
			return err
		}
		e.Media = m
	}
	acts := ApplyRules(old, e)
	if err := s.SaveEntry(e); err != nil {
		return err
	}
	s.logEntryDiff(old, e)
	s.logPlays(old, e, "")
	s.trackRewatch(old, e)
	for _, a := range acts {
		a.UserID, a.EntryID, a.MediaID = e.UserID, e.ID, e.MediaID
		s.AddActivity(a)
	}
	if s.OnUpdate != nil {
		s.OnUpdate(old, e)
	}
	return nil
}

// Activity is a dated event used for history and the heatmap.
type Activity struct {
	ID        int64
	UserID    int64
	EntryID   int64
	MediaID   int64
	Day       string
	Kind      string
	Amount    int
	Minutes   int
	Detail    string
	CreatedAt string
	// joined
	Title string
	Type  MediaType
	Cover string
}

// AddActivity inserts an activity row (Day defaults to today).
func (s *Store) AddActivity(a Activity) {
	if a.Day == "" {
		a.Day = Today()
	}
	if a.CreatedAt == "" {
		a.CreatedAt = Now()
	}
	var eid any
	if a.EntryID > 0 {
		eid = a.EntryID
	}
	_, _ = s.DB.Exec(`INSERT INTO activity(user_id,entry_id,media_id,day,kind,amount,minutes,detail,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		a.UserID, eid, a.MediaID, a.Day, a.Kind, a.Amount, a.Minutes, a.Detail, a.CreatedAt)
}

// ListActivity returns recent activity (optionally for one entry).
func (s *Store) ListActivity(userID, entryID int64, limit int) []Activity {
	q := `SELECT a.id,a.entry_id,a.media_id,a.day,a.kind,a.amount,a.minutes,a.detail,a.created_at,coalesce(m.title,''),coalesce(m.type,''),coalesce(m.cover_local,''),coalesce(m.cover_url,'')
		FROM activity a LEFT JOIN media m ON m.id=a.media_id WHERE` + ageOKActivity + `AND a.user_id=?`
	args := []any{userID}
	if entryID > 0 {
		q += ` AND a.entry_id=?`
		args = append(args, entryID)
	} else {
		q += ` AND a.kind<>'score'`
	}
	q += fmt.Sprintf(` ORDER BY a.day DESC, a.id DESC LIMIT %d`, limit) // #nosec G202 -- limit is an int
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Activity
	for rows.Next() {
		var a Activity
		var eid sql.NullInt64
		var cl, cu string
		if err := rows.Scan(&a.ID, &eid, &a.MediaID, &a.Day, &a.Kind, &a.Amount, &a.Minutes, &a.Detail, &a.CreatedAt, &a.Title, &a.Type, &cl, &cu); err != nil {
			continue
		}
		a.EntryID = eid.Int64
		a.Cover = cu
		if cl != "" {
			a.Cover = "/img/" + cl
		}
		out = append(out, a)
	}
	return out
}

// ActivityOn returns all activity of a user on one day.
func (s *Store) ActivityOn(userID int64, day string) []Activity {
	all := s.ListActivity(userID, 0, 2000)
	var out []Activity
	for _, a := range all {
		if a.Day == day {
			out = append(out, a)
		}
	}
	return out
}

// EditActivity changes the day and amount of one activity row of the user.
func (s *Store) EditActivity(userID, id int64, day string, amount int) error {
	_, err := s.DB.Exec(`UPDATE activity SET day=?, amount=? WHERE id=? AND user_id=?`, day, amount, id, userID)
	return err
}

// DeleteActivity removes one activity row of the user.
func (s *Store) DeleteActivity(userID, id int64) {
	_, _ = s.DB.Exec(`DELETE FROM activity WHERE id=? AND user_id=?`, id, userID)
}

// ---------- lists ----------

// List is a user-defined collection.
type List struct {
	ID          int64
	UserID      int64
	Name        string
	Description string
	CreatedAt   string
	Count       int
	Covers      []string
	Public      bool   // other users on this GoTracker can see it
	Owner       string // (shared lists) whose it is
}

// Lists returns the user's lists with counts.
func (s *Store) Lists(userID int64) []List {
	rows, err := s.DB.Query(`SELECT l.id,l.name,l.description,l.created_at,(SELECT count(*) FROM list_items i WHERE i.list_id=l.id),l.public FROM lists l WHERE l.user_id=? ORDER BY l.name COLLATE NOCASE`, userID)
	if err != nil {
		return nil
	}
	var out []List
	for rows.Next() {
		l := List{UserID: userID}
		if err := rows.Scan(&l.ID, &l.Name, &l.Description, &l.CreatedAt, &l.Count, &l.Public); err != nil {
			continue
		}
		out = append(out, l)
	}
	_ = rows.Close()
	for i := range out {
		r, err := s.DB.Query(`SELECT CASE WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END FROM list_items i JOIN entries e ON e.id=i.entry_id JOIN media m ON m.id=e.media_id WHERE i.list_id=? ORDER BY i.added_at DESC LIMIT 4`, out[i].ID)
		if err == nil {
			for r.Next() {
				var c string
				_ = r.Scan(&c)
				out[i].Covers = append(out[i].Covers, c)
			}
			_ = r.Close()
		}
	}
	return out
}

// GetList loads a list.
func (s *Store) GetList(userID, id int64) (*List, error) {
	l := &List{UserID: userID}
	err := s.DB.QueryRow(`SELECT id,name,description,created_at,public FROM lists WHERE id=? AND user_id=?`, id, userID).Scan(&l.ID, &l.Name, &l.Description, &l.CreatedAt, &l.Public)
	if err != nil {
		return nil, ErrNotFound
	}
	return l, nil
}

// SaveList creates/updates a list.
func (s *Store) SaveList(l *List) error {
	if strings.TrimSpace(l.Name) == "" {
		return errors.New("name is required")
	}
	if l.ID == 0 {
		res, err := s.DB.Exec(`INSERT INTO lists(user_id,name,description,created_at) VALUES(?,?,?,?)`, l.UserID, l.Name, l.Description, Now())
		if err != nil {
			return err
		}
		l.ID, _ = res.LastInsertId()
		return nil
	}
	_, err := s.DB.Exec(`UPDATE lists SET name=?,description=? WHERE id=? AND user_id=?`, l.Name, l.Description, l.ID, l.UserID)
	return err
}

// DeleteList deletes a list.
func (s *Store) DeleteList(userID, id int64) {
	_, _ = s.DB.Exec(`DELETE FROM lists WHERE id=? AND user_id=?`, id, userID)
}

// ListEntryIDs returns the ids of the entries in one of the user's lists.
func (s *Store) ListEntryIDs(userID, listID int64) []int64 {
	rows, err := s.DB.Query(`SELECT i.entry_id FROM list_items i JOIN lists l ON l.id=i.list_id WHERE l.id=? AND l.user_id=?`, listID, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

// CopyListItems adds every entry of list from to list into (both the user's).
// It returns how many were new to into.
func (s *Store) CopyListItems(userID, from, into int64) (int, error) {
	if _, err := s.GetList(userID, from); err != nil {
		return 0, err
	}
	if _, err := s.GetList(userID, into); err != nil {
		return 0, err
	}
	res, err := s.DB.Exec(`INSERT OR IGNORE INTO list_items(list_id,entry_id,added_at) SELECT ?,entry_id,added_at FROM list_items WHERE list_id=?`, into, from)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// ClearList takes every entry out of a list; the entries stay in the library.
func (s *Store) ClearList(userID, listID int64) error {
	if _, err := s.GetList(userID, listID); err != nil {
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM list_items WHERE list_id=?`, listID)
	return err
}

// SetListMembership adds/removes an entry from a list.
func (s *Store) SetListMembership(userID, listID, entryID int64, in bool) error {
	if _, err := s.GetList(userID, listID); err != nil {
		return err
	}
	if in {
		_, err := s.DB.Exec(`INSERT OR IGNORE INTO list_items(list_id,entry_id,added_at) SELECT ?,id,? FROM entries WHERE id=? AND user_id=?`, listID, Now(), entryID, userID)
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM list_items WHERE list_id=? AND entry_id=?`, listID, entryID)
	return err
}

// EntryListIDs returns the lists an entry belongs to.
func (s *Store) EntryListIDs(entryID int64) map[int64]bool {
	out := map[int64]bool{}
	rows, err := s.DB.Query(`SELECT list_id FROM list_items WHERE entry_id=?`, entryID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			continue
		}
		out[id] = true
	}
	return out
}

// ---------- sync accounts ----------

// SyncAccount stores credentials for a linked service.
type SyncAccount struct {
	ID         int64
	UserID     int64
	Provider   string
	Username   string
	Token      string
	Refresh    string // renews Token when it runs out ("" = the service has none)
	Push       bool
	LastSync   string
	LastResult string
}

// SyncAccounts lists a user's linked services (userID 0 = all users).
func (s *Store) SyncAccounts(userID int64) []SyncAccount {
	q := `SELECT id,user_id,provider,username,token,refresh,push,last_sync,last_result FROM sync_accounts`
	var args []any
	if userID > 0 {
		q += ` WHERE user_id=?`
		args = append(args, userID)
	}
	rows, err := s.DB.Query(q+` ORDER BY provider`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []SyncAccount
	for rows.Next() {
		var a SyncAccount
		if err := rows.Scan(&a.ID, &a.UserID, &a.Provider, &a.Username, &a.Token, &a.Refresh, &a.Push, &a.LastSync, &a.LastResult); err != nil {
			continue
		}
		a.Token, a.Refresh = decField(a.UserID, a.Token), decField(a.UserID, a.Refresh)
		out = append(out, a)
	}
	return out
}

// GetSyncAccount returns the user's account for provider.
func (s *Store) GetSyncAccount(userID int64, provider string) (*SyncAccount, error) {
	for _, a := range s.SyncAccounts(userID) {
		if a.Provider == provider {
			return &a, nil
		}
	}
	return nil, ErrNotFound
}

// SaveSyncAccount upserts a linked service. An empty Refresh keeps the saved one.
func (s *Store) SaveSyncAccount(a *SyncAccount) error {
	_, err := s.DB.Exec(`INSERT INTO sync_accounts(user_id,provider,username,token,refresh,push) VALUES(?,?,?,?,?,?)
		ON CONFLICT(user_id,provider) DO UPDATE SET username=excluded.username, token=excluded.token, push=excluded.push,
		refresh=CASE WHEN excluded.refresh<>'' THEN excluded.refresh ELSE refresh END`,
		a.UserID, a.Provider, a.Username, encField(a.UserID, a.Token), encField(a.UserID, a.Refresh), a.Push)
	return err
}

// MarkSynced records a sync result.
func (s *Store) MarkSynced(userID int64, provider, result string) {
	_, _ = s.DB.Exec(`UPDATE sync_accounts SET last_sync=?, last_result=? WHERE user_id=? AND provider=?`, Now(), result, userID, provider)
}

// DeleteSyncAccount unlinks a service.
func (s *Store) DeleteSyncAccount(userID int64, provider string) {
	_, _ = s.DB.Exec(`DELETE FROM sync_accounts WHERE user_id=? AND provider=?`, userID, provider)
}

// UpcomingEntries returns tracked titles with a known next airing time in the future.
func (s *Store) UpcomingEntries(userID int64, limit int) []*Entry {
	rows, err := s.DB.Query(`SELECT `+entryCols+`,`+mediaCols+` FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+`
		WHERE e.user_id=? AND m.next_air_at<>'' AND m.next_air_at > ? AND e.status IN ('current','planned','paused','repeating')
		ORDER BY m.next_air_at LIMIT ?`, userID, time.Now().UTC().Add(-6*time.Hour).Format(time.RFC3339), limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []*Entry
	for rows.Next() {
		if e, err := scanEntryWithMedia(rows); err == nil {
			out = append(out, e)
		}
	}
	return out
}

// MeanScore returns the average score (0-100) of the user's scored entries of a type
// ("" = every type) and how many are scored.
func (s *Store) MeanScore(userID int64, t MediaType, kind string) (float64, int) {
	q, args := `SELECT coalesce(avg(e.score),0), count(e.score) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? AND e.score > 0`, []any{userID}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	var avg float64
	var n int
	_ = s.DB.QueryRow(q+andKind(kind), args...).Scan(&avg, &n) // #nosec G202 -- andKind returns constant text
	return avg, n
}

// Genres returns the genres used in a user's library for a type (for filters).
func (s *Store) Genres(userID int64, t MediaType) []string {
	q, args := `SELECT m.genres FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=?`, []any{userID}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	count := map[string]int{}
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			continue
		}
		var list []string
		unjs(g, &list)
		for _, x := range list {
			count[x]++
		}
	}
	var out []string
	for _, kv := range topN(count, 40) {
		out = append(out, kv.Key)
	}
	return out
}

// SideCounts are the numbers next to Owned, Local files, Favorites and Lists
// in the sidebar (Upcoming's is counted by the web server) ("owned" counts copies, or owned titles without any).
func (s *Store) SideCounts(userID int64) map[string]int {
	out := map[string]int{}
	var owned, local, fav int
	_ = s.DB.QueryRow(`SELECT coalesce(sum(owned),0), coalesce(sum(local_path<>''),0), coalesce(sum(favorite),0) FROM entries WHERE user_id=?`, userID).Scan(&owned, &local, &fav)
	var copies int
	_ = s.DB.QueryRow(`SELECT coalesce(sum(quantity),0) FROM inventory WHERE user_id=?`, userID).Scan(&copies)
	if copies > owned {
		owned = copies
	}
	var lists int
	_ = s.DB.QueryRow(`SELECT count(*) FROM lists WHERE user_id=?`, userID).Scan(&lists)
	out["owned"], out["local"], out["favorites"], out["lists"] = owned, local, fav, lists
	return out
}

func subJSON(m map[string]float64) string {
	if len(m) == 0 {
		return ""
	}
	return js(m)
}

// StrayEndDateSQL selects entries with a finish date that aren't completed
// (or being repeated, which keeps the date of the first time).
const StrayEndDateSQL = "(e.end_date<>'' AND e.status NOT IN ('completed','repeating'))"

// HasStrayEndDate reports whether e has a finish date but isn't completed.
func (e *Entry) HasStrayEndDate() bool {
	return e.EndDate != "" && e.Status != Completed && e.Status != Repeating
}

// ClearStrayEndDates removes finish dates from a user's entries that aren't
// completed (one library, or every one when t is ""). It returns how many.
func (s *Store) ClearStrayEndDates(userID int64, t MediaType) int {
	f := EntryFilter{UserID: userID, Type: t, StrayEndDate: true, Limit: 1000000}
	entries, _, err := s.ListEntries(f)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		full, err := s.GetEntry(userID, e.ID)
		if err != nil || !full.HasStrayEndDate() {
			continue
		}
		full.EndDate = ""
		if s.UpdateEntry(full) == nil {
			n++
		}
	}
	return n
}

// SetEntryVisibility hides an entry from the library pages ("hidden"), blurs
// its pictures ("blur") or shows it normally ("").
func (s *Store) SetEntryVisibility(userID, id int64, v string) error {
	if v != "" && v != "hidden" && v != "blur" {
		return errors.New("unknown visibility")
	}
	res, err := s.DB.Exec(`UPDATE entries SET visibility=? WHERE id=? AND user_id=?`, v, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetListPublic shows or hides a list to the other users on this GoTracker.
func (s *Store) SetListPublic(userID, id int64, public bool) {
	_, _ = s.DB.Exec(`UPDATE lists SET public=? WHERE id=? AND user_id=?`, public, id, userID)
}

// PublicLists: the lists other users share (not the viewer's own).
func (s *Store) PublicLists(viewer int64) []List {
	rows, err := s.DB.Query(`SELECT l.id,l.user_id,coalesce(u.username,''),l.name,l.description,l.created_at,(SELECT count(*) FROM list_items i WHERE i.list_id=l.id)
		FROM lists l LEFT JOIN users u ON u.id=l.user_id WHERE l.public=1 AND l.user_id<>? ORDER BY l.name COLLATE NOCASE`, viewer)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []List
	for rows.Next() {
		l := List{Public: true}
		if rows.Scan(&l.ID, &l.UserID, &l.Owner, &l.Name, &l.Description, &l.CreatedAt, &l.Count) == nil {
			out = append(out, l)
		}
	}
	return out
}

// SharedListItem is a title on someone else's shared list.
type SharedListItem struct {
	Title, Cover string
	Type         MediaType
	Year         int
	MediaID      int64
	MyEntry      int64  // the viewer's own entry for the same title (0: none)
	Status       Status // the owner's status
}

// SharedList loads a shared list for another user to look at.
func (s *Store) SharedList(viewer, id int64) (*List, []SharedListItem, error) {
	l := &List{Public: true}
	if err := s.DB.QueryRow(`SELECT l.id,l.user_id,coalesce(u.username,''),l.name,l.description,l.created_at FROM lists l LEFT JOIN users u ON u.id=l.user_id WHERE l.id=? AND (l.public=1 OR l.user_id=?)`, id, viewer).
		Scan(&l.ID, &l.UserID, &l.Owner, &l.Name, &l.Description, &l.CreatedAt); err != nil {
		return nil, nil, ErrNotFound
	}
	rows, err := s.DB.Query(`SELECT m.title, CASE WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END, m.type, m.year, m.id, e.status,
		coalesce((SELECT x.id FROM entries x WHERE x.user_id=? AND x.media_id=m.id LIMIT 1),0)
		FROM list_items i JOIN entries e ON e.id=i.entry_id JOIN media m ON m.id=e.media_id WHERE i.list_id=? AND m.is_adult=0 AND`+ageOKViewer+`ORDER BY i.added_at DESC`, viewer, id, viewer)
	if err != nil {
		return l, nil, err
	}
	defer rows.Close()
	var out []SharedListItem
	for rows.Next() {
		var it SharedListItem
		if rows.Scan(&it.Title, &it.Cover, &it.Type, &it.Year, &it.MediaID, &it.Status, &it.MyEntry) == nil {
			out = append(out, it)
		}
	}
	return l, out, nil
}
