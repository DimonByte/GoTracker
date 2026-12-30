package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

func js(v any) string {
	b, _ := json.Marshal(v)
	s := string(b)
	if s == "null" {
		switch v.(type) {
		case map[string]SourceRef, map[string]string, map[string]Rating:
			return "{}"
		case []Season:
			return "[]"
		}
		return "[]"
	}
	return s
}

func unjs(s string, v any) {
	if s != "" {
		_ = json.Unmarshal([]byte(s), v)
	}
}

const mediaCols = `m.id,m.type,m.title,m.original_title,m.alt_titles,m.year,m.release_date,m.end_date,m.description,m.cover_url,m.cover_local,
m.backdrop_url,m.backdrop_local,m.avg_rating,m.rating_count,m.ratings,m.runtime,m.total_units,m.total_seasons,m.volumes,m.format,m.air_status,
m.genres,m.tags,m.studios,m.creators,m.cast_json,m.staff,m.platforms,m.country,m.language,m.is_adult,m.next_air_at,m.next_episode,
m.sources,m.extra,m.manual,m.meta_updated_at,m.created_at,m.updated_at,m.age_rating,m.age_min,m.seasons`

func scanMediaInto(dest []any, m *Media) []any {
	return append(dest, &m.ID, &m.Type, &m.Title, &m.OriginalTitle, new(string), &m.Year, &m.ReleaseDate, &m.EndDate, &m.Description, &m.CoverURL, &m.CoverLocal,
		&m.BackdropURL, &m.BackdropLocal, &m.AvgRating, &m.RatingCount, new(string), &m.Runtime, &m.TotalUnits, &m.TotalSeasons, &m.Volumes, &m.Format, &m.AirStatus,
		new(string), new(string), new(string), new(string), new(string), new(string), new(string), &m.Country, &m.Language, &m.IsAdult, &m.NextAirAt, &m.NextEpisode,
		new(string), new(string), &m.Manual, &m.MetaUpdatedAt, &m.CreatedAt, &m.UpdatedAt, &m.AgeRating, &m.AgeMin, new(string))
}

// finishMediaScan decodes the JSON columns captured by scanMediaInto (offset = index of first media column).
func finishMediaScan(dest []any, off int, m *Media) {
	str := func(i int) string { return *(dest[off+i].(*string)) }
	unjs(str(4), &m.AltTitles)
	unjs(str(15), &m.Ratings)
	unjs(str(22), &m.Genres)
	unjs(str(23), &m.Tags)
	unjs(str(24), &m.Studios)
	unjs(str(25), &m.Creators)
	unjs(str(26), &m.Cast)
	unjs(str(27), &m.Staff)
	unjs(str(28), &m.Platforms)
	unjs(str(34), &m.Sources)
	unjs(str(35), &m.Extra)
	unjs(str(42), &m.Seasons)
}

func (s *Store) loadIDs(m *Media) {
	rows, err := s.DB.Query(`SELECT provider,external_id,url FROM media_ids WHERE media_id=? ORDER BY provider`, m.ID)
	if err != nil {
		return
	}
	defer rows.Close()
	m.IDs = nil
	for rows.Next() {
		var e ExternalID
		if err := rows.Scan(&e.Provider, &e.ID, &e.URL); err != nil {
			continue
		}
		m.IDs = append(m.IDs, e)
	}
}

// GetMedia loads media by id including external ids.
func (s *Store) GetMedia(id int64) (*Media, error) {
	m := &Media{}
	dest := scanMediaInto(nil, m)
	if err := s.DB.QueryRow(`SELECT `+mediaCols+` FROM media m WHERE m.id=?`, id).Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	finishMediaScan(dest, 0, m)
	s.loadIDs(m)
	return m, nil
}

// FindMediaByExternal finds media by an external id.
func (s *Store) FindMediaByExternal(provider, id string) (*Media, error) {
	if provider == "" || id == "" {
		return nil, ErrNotFound
	}
	var mid int64
	if err := s.DB.QueryRow(`SELECT media_id FROM media_ids WHERE provider=? AND external_id=?`, provider, id).Scan(&mid); err != nil {
		return nil, ErrNotFound
	}
	return s.GetMedia(mid)
}

// FindMediaAny tries each of the media's external ids.
func (s *Store) FindMediaAny(m *Media) (*Media, error) {
	for _, e := range m.IDs {
		tries := []string{e.ID}
		if e.Provider == "tmdb" { // saved without "movie:" / "tv:" by older versions
			if _, n, ok := strings.Cut(e.ID, ":"); ok {
				tries = append(tries, n)
			}
		}
		for i, id := range tries {
			if found, err := s.FindMediaByExternal(e.Provider, id); err == nil {
				if found.Type == m.Type || i == 0 && !m.Type.Valid() {
					return found, nil
				}
			}
		}
	}
	return nil, ErrNotFound
}

// FindMediaByTitle finds media of a type with an equal normalised title (and year if given).
func (s *Store) FindMediaByTitle(t MediaType, title string, year int) (*Media, error) {
	rows, err := s.DB.Query(`SELECT id,title,original_title,year FROM media WHERE type=? AND (title=? COLLATE NOCASE OR original_title=? COLLATE NOCASE)`, t, title, title)
	if err != nil {
		return nil, err
	}
	var id int64
	for rows.Next() {
		var mid int64
		var ti, ot string
		var y int
		if err := rows.Scan(&mid, &ti, &ot, &y); err != nil {
			continue
		}
		if year == 0 || y == 0 || y == year {
			id = mid
			break
		}
	}
	_ = rows.Close()
	if id == 0 {
		return nil, ErrNotFound
	}
	return s.GetMedia(id)
}

// SaveMedia inserts or updates media and its external ids.
func (s *Store) SaveMedia(m *Media) error {
	Logf("Updating the database: metadata of %q", m.Title)
	if strings.TrimSpace(m.Title) == "" {
		return errors.New("title is required")
	}
	if m.Year == 0 {
		m.Year = YearOf(m.ReleaseDate)
	}
	if m.AgeRating == "" && m.IsAdult {
		m.AgeRating, m.AgeMin = "18+", 18
	}
	if m.AgeRating == "" && m.AgeMin == 0 {
		m.AgeMin = -1
	}
	now := Now()
	m.UpdatedAt = now
	args := []any{m.Type, m.Title, m.OriginalTitle, js(m.AltTitles), m.Year, m.ReleaseDate, m.EndDate, m.Description, m.CoverURL, m.CoverLocal,
		m.BackdropURL, m.BackdropLocal, m.AvgRating, m.RatingCount, js(m.Ratings), m.Runtime, m.TotalUnits, m.TotalSeasons, m.Volumes, m.Format, m.AirStatus,
		js(m.Genres), js(m.Tags), js(m.Studios), js(m.Creators), js(m.Cast), js(m.Staff), js(m.Platforms), m.Country, m.Language, m.IsAdult, m.NextAirAt, m.NextEpisode,
		js(m.Sources), js(m.Extra), m.Manual, m.MetaUpdatedAt, m.AgeRating, m.AgeMin, js(m.Seasons), now}
	cols := `type,title,original_title,alt_titles,year,release_date,end_date,description,cover_url,cover_local,backdrop_url,backdrop_local,avg_rating,rating_count,ratings,
runtime,total_units,total_seasons,volumes,format,air_status,genres,tags,studios,creators,cast_json,staff,platforms,country,language,is_adult,next_air_at,next_episode,
sources,extra,manual,meta_updated_at,age_rating,age_min,seasons,updated_at`
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if m.ID == 0 {
		m.CreatedAt = now
		ph := strings.TrimSuffix(strings.Repeat("?,", len(args)+1), ",")
		res, err := tx.Exec(`INSERT INTO media(`+cols+`,created_at) VALUES(`+ph+`)`, append(args, now)...) // #nosec G202 -- column list is a constant
		if err != nil {
			return err
		}
		m.ID, _ = res.LastInsertId()
	} else {
		set := ""
		for i, c := range strings.Split(cols, ",") {
			if i > 0 {
				set += ","
			}
			set += strings.TrimSpace(c) + "=?"
		}
		if _, err := tx.Exec(`UPDATE media SET `+set+` WHERE id=?`, append(args, m.ID)...); err != nil {
			return err
		}
	}
	for _, e := range m.IDs {
		if e.ID == "" {
			continue
		}
		// An id may already point at another media row (e.g. a duplicate); leave that link alone.
		if _, err := tx.Exec(`INSERT INTO media_ids(media_id,provider,external_id,url) VALUES(?,?,?,?)
			ON CONFLICT(provider,external_id) DO UPDATE SET url=CASE WHEN excluded.url<>'' THEN excluded.url ELSE url END WHERE media_id=excluded.media_id`,
			m.ID, e.Provider, e.ID, e.URL); err != nil {
			return err
		}
	}
	if m.Voices != nil {
		if _, err := tx.Exec(setVoicesSQL, m.ID, js(m.Voices)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil || m.AllCast == nil && m.AllStaff == nil {
		return err
	}
	return s.SetMediaPeople(m.ID, m.AllCast, m.AllStaff)
}

// DeleteMediaIfUnused removes media with no entries.
func (s *Store) DeleteMediaIfUnused(id int64) {
	_, _ = s.DB.Exec(`DELETE FROM media WHERE id=? AND NOT EXISTS (SELECT 1 FROM entries WHERE media_id=?)`, id, id)
}

// MediaNeedingRefresh lists media currently airing that users are tracking (for upcoming refresh).
func (s *Store) MediaAiringIDs() []int64 {
	rows, err := s.DB.Query(`SELECT DISTINCT m.id FROM media m JOIN entries e ON e.media_id=m.id
		WHERE m.type IN ('anime','tv') AND e.status IN ('current','planned','paused','repeating')
		AND (m.air_status IN ('Releasing','Running','RELEASING','Currently Airing','Not yet aired','NOT_YET_RELEASED','In Development','To Be Determined','Returning Series','In Production','Planned','Continuing','Upcoming','current','upcoming') OR m.next_air_at<>'')
		AND (m.meta_updated_at='' OR m.meta_updated_at < datetime('now','-20 hours'))`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			continue
		}
		out = append(out, id)
	}
	return out
}

// MediaOldFrom lists titles in a library whose details came from a site and
// weren't fetched again for so many days, the oldest first.
func (s *Store) MediaOldFrom(site string, days, limit int) []int64 {
	rows, err := s.DB.Query(`SELECT m.id FROM media m WHERE EXISTS (SELECT 1 FROM entries e WHERE e.media_id=m.id)
		AND EXISTS (SELECT 1 FROM json_each(CASE WHEN json_valid(m.sources) THEN m.sources ELSE '{}' END) j WHERE json_extract(j.value,'$.provider')=?)
		AND m.meta_updated_at < datetime('now', ?) ORDER BY m.meta_updated_at LIMIT ?`, site, "-"+strconv.Itoa(days)+" days", limit)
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

// LibraryIDs lists the ids other sites know an account's titles by, per title.
func (s *Store) LibraryIDs(userID int64) map[int64][]ExternalID {
	out := map[int64][]ExternalID{}
	rows, err := s.DB.Query(`SELECT i.media_id, i.provider, i.external_id FROM media_ids i JOIN entries e ON e.media_id=i.media_id WHERE e.user_id=? AND i.external_id<>''`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var x ExternalID
		if rows.Scan(&id, &x.Provider, &x.ID) == nil {
			out[id] = append(out[id], x)
		}
	}
	return out
}
