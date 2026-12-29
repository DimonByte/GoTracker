package core

// LibraryTotals is what somebody has got through in one library: episodes (or
// chapters, pages…), time, and how often they went back for more. It counts
// the way the Statistics page does.
type LibraryTotals struct {
	Units    int // episodes, chapters… watched or read, repeats included
	Minutes  int // time spent, repeats included
	Repeats  int // how many extra times, over all titles
	Repeated int // how many titles that was
}

// LibraryTotals adds up a library (t "" = all of them).
func (s *Store) LibraryTotals(userID int64, t MediaType, kind string) LibraryTotals {
	var out LibraryTotals
	q, args := `SELECT m.type, m.runtime, m.total_units, e.status, e.progress, e.repeats, e.playtime_minutes FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=?`, []any{userID}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	rows, err := s.DB.Query(q+andKind(kind), args...) // #nosec G202 -- andKind returns constant text
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		m := &Media{}
		e := Entry{Media: m}
		if rows.Scan(&m.Type, &m.Runtime, &m.TotalUnits, &e.Status, &e.Progress, &e.Repeats, &e.PlaytimeMin) != nil {
			continue
		}
		if m.Type.Info().Unit != "" {
			out.Units += e.Progress + e.Repeats*m.TotalUnits
		}
		out.Minutes += e.WatchedMinutes()
		out.Repeats += e.Repeats
		if e.Repeats > 0 {
			out.Repeated++
		}
	}
	return out
}

// RepeatedWord is "rewatched", "reread"… for a library ("repeated" for a mix).
// i18n: text
func (t MediaType) RepeatedWord() string {
	switch t.Info().ConsumeWord {
	case "watch":
		return "rewatched"
	case "read":
		return "reread"
	case "listen":
		return "listened to again"
	case "play":
		return "replayed"
	}
	return "repeated"
}
