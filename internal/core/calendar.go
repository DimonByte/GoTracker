package core

import "time"

// CalendarEvent is one thing on the calendar: an episode airing or a release.
type CalendarEvent struct {
	Day     string // YYYY-MM-DD
	Time    string // RFC 3339 when the exact time is known
	EntryID int64
	Title   string
	Type    MediaType
	Cover   string
	Status  Status
	Label   string // "S2E5 · The Title", "Release", "Next episode"
	Watched bool   // an episode you've already seen
	Episode int    // absolute episode number (0 for releases)
}

// CalendarEvents lists episode air dates and release dates between from and
// to (YYYY-MM-DD, to exclusive) for everything the user tracks except paused
// and dropped entries.
func (s *Store) CalendarEvents(userID int64, from, to string) []CalendarEvent {
	var out []CalendarEvent
	cover := `CASE WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END`
	// episodes
	rows, err := s.DB.Query(`SELECT substr(x.aired,1,10), e.id, m.title, m.type, `+cover+`, e.status, e.progress, x.abs, x.season, x.number, x.title
		FROM media_episodes x JOIN entries e ON e.media_id=x.media_id JOIN media m ON m.id=e.media_id AND`+AgeOK+`
		WHERE e.user_id=? AND e.status NOT IN ('paused','dropped') AND x.aired>=? AND x.aired<? ORDER BY x.aired, m.title`, userID, from, to)
	if err == nil {
		for rows.Next() {
			var ev CalendarEvent
			var progress, abs, season, num int
			var epTitle string
			if rows.Scan(&ev.Day, &ev.EntryID, &ev.Title, &ev.Type, &ev.Cover, &ev.Status, &progress, &abs, &season, &num, &epTitle) != nil {
				continue
			}
			ev.Episode, ev.Watched = abs, abs <= progress
			ev.Label = "Episode " + itoa(num)
			if season > 0 {
				ev.Label = "S" + itoa(season) + "E" + itoa(num)
			}
			if epTitle != "" {
				ev.Label += " · " + epTitle
			}
			out = append(out, ev)
		}
		_ = rows.Close()
	}
	// releases (films, books, games…) and the next episode of shows without an episode list
	rows, err = s.DB.Query(`SELECT e.id, m.title, m.type, `+cover+`, e.status, m.release_date, m.next_air_at, m.next_episode,
		(SELECT count(*) FROM media_episodes x WHERE x.media_id=m.id)
		FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+`
		WHERE e.user_id=? AND e.status NOT IN ('paused','dropped') AND ((m.release_date>=? AND m.release_date<?) OR (m.next_air_at>=? AND m.next_air_at<?))`,
		userID, from, to, from, to)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var ev CalendarEvent
			var rel, next string
			var nextEp, nEps int
			if rows.Scan(&ev.EntryID, &ev.Title, &ev.Type, &ev.Cover, &ev.Status, &rel, &next, &nextEp, &nEps) != nil {
				continue
			}
			if d := NormDate(rel); d >= from && d < to && len(d) == 10 {
				r := ev
				r.Day, r.Label = d, "Release"
				if ev.Type == TV || ev.Type == Anime {
					r.Label = "Premiere"
				}
				out = append(out, r)
			}
			if nEps == 0 && next != "" {
				if t, err := time.Parse(time.RFC3339, next); err == nil {
					n := ev
					n.Day, n.Time = t.Local().Format("2006-01-02"), next
					n.Label = "Next episode"
					if nextEp > 0 {
						n.Label = "Episode " + itoa(nextEp)
					}
					if n.Day >= from && n.Day < to {
						out = append(out, n)
					}
				}
			}
		}
	}
	return out
}

// TagCount is how many of your entries have a genre or tag.
type TagCount struct {
	Name  string
	Kind  string // genre, tag (from the metadata), mine (your own tags)
	Count int
}

// TagCounts counts the genres, tags and your own tags across your library
// (optionally one media type), most used first.
func (s *Store) TagCounts(userID int64, t MediaType) []TagCount {
	typ := ""
	args := []any{userID}
	if t != "" {
		typ = " AND m.type=?"
		args = append(args, t)
	}
	q := `SELECT name, kind, count(*) FROM (
		SELECT DISTINCT e.id, trim(j.value) AS name, 'genre' AS kind FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK + `, json_each(m.genres) j WHERE e.user_id=? AND json_valid(m.genres)` + typ + `
		UNION ALL SELECT DISTINCT e.id, trim(j.value), 'tag' FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK + `, json_each(m.tags) j WHERE e.user_id=? AND json_valid(m.tags)` + typ + `
		UNION ALL SELECT DISTINCT e.id, trim(j.value), 'mine' FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK + `, json_each(e.tags) j WHERE e.user_id=? AND json_valid(e.tags)` + typ + `
	) WHERE name<>'' GROUP BY name, kind ORDER BY count(*) DESC, name COLLATE NOCASE` // #nosec G202 -- only constant fragments are joined
	all := append(append(append([]any{}, args...), args...), args...)
	rows, err := s.DB.Query(q, all...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []TagCount
	for rows.Next() {
		var c TagCount
		if rows.Scan(&c.Name, &c.Kind, &c.Count) == nil {
			out = append(out, c)
		}
	}
	return out
}
