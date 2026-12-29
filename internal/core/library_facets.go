package core

// FacetRow is what the counts beside a library list need from one entry.
type FacetRow struct {
	Genres                 []string
	Status                 Status
	Score                  *float64
	Year                   int
	Favorite, Owned, Local bool
}

// FacetRows reads those for every entry of a library ("" = all of them), left
// out as the list leaves them out: hidden ones, and adult titles unless shown.
func (s *Store) FacetRows(userID int64, t MediaType, kind string, showAdult bool) []FacetRow {
	q := `SELECT m.genres, e.status, e.score, m.year, e.favorite, e.owned, e.local_path<>'' FROM entries e JOIN media m ON m.id=e.media_id AND` + AgeOK +
		` WHERE e.user_id=? AND e.visibility<>'hidden'`
	args := []any{userID}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	if c := KindSQL(kind); c != "" {
		q += ` AND ` + c // #nosec G202 -- c is one of KindSQL's fixed conditions, never input
	}
	if !showAdult {
		q += ` AND m.is_adult=0`
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []FacetRow
	for rows.Next() {
		var f FacetRow
		var g string
		if rows.Scan(&g, &f.Status, &f.Score, &f.Year, &f.Favorite, &f.Owned, &f.Local) != nil {
			continue
		}
		unjs(g, &f.Genres)
		out = append(out, f)
	}
	return out
}
