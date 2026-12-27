package core

import "database/sql"

// PurgeEntry removes an entry as if it had never been added: unlike
// DeleteEntry nothing is written to the history, and its activity, history
// lines, episode ratings, owned copies, photos, list places and favourite
// people go with it. The title's metadata (and its episodes and external ids)
// is removed too when nobody else on this server tracks it.
//
// It returns every text value the removed rows held, so the caller can delete
// image files and cached pictures that are no longer used.
func (s *Store) PurgeEntry(userID, id int64) ([]string, error) {
	var mid int64
	if err := s.DB.QueryRow(`SELECT media_id FROM entries WHERE id=? AND user_id=?`, id, userID).Scan(&mid); err != nil {
		return nil, ErrNotFound
	}
	var others int
	_ = s.DB.QueryRow(`SELECT count(*) FROM entries WHERE media_id=? AND id<>?`, mid, id).Scan(&others)

	var texts []string
	collect := func(q string, args ...any) {
		rows, err := s.DB.Query(q, args...)
		if err != nil {
			return
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return
		}
		for rows.Next() {
			vals := make([]sql.NullString, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if rows.Scan(ptrs...) != nil {
				continue
			}
			for _, v := range vals {
				if v.Valid && v.String != "" {
					texts = append(texts, v.String)
				}
			}
		}
	}
	collect(`SELECT * FROM entries WHERE id=?`, id)
	collect(`SELECT * FROM attachments WHERE entry_id=?`, id)
	collect(`SELECT * FROM inventory WHERE entry_id=?`, id)
	if others == 0 {
		collect(`SELECT * FROM media WHERE id=?`, mid)
		collect(`SELECT * FROM media_episodes WHERE media_id=?`, mid)
		collect(`SELECT * FROM media_lookups WHERE media_id=?`, mid)
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	stmts := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM activity WHERE user_id=? AND (entry_id=? OR media_id=?)`, []any{userID, id, mid}},
		{`DELETE FROM history WHERE user_id=? AND (entry_id=? OR media_id=?)`, []any{userID, id, mid}},
		{`DELETE FROM favorite_people WHERE user_id=? AND media_id=?`, []any{userID, mid}},
		{`DELETE FROM dup_ignore WHERE user_id=? AND (a=? OR b=? OR a=? OR b=?)`, []any{userID, id, id, mid, mid}},
		{`DELETE FROM entries WHERE id=? AND user_id=?`, []any{id, userID}}, // owned copies, photos, episode ratings and list places follow
	}
	if others == 0 {
		stmts = append(stmts, struct {
			q    string
			args []any
		}{`DELETE FROM media WHERE id=?`, []any{mid}}) // episodes and external ids follow
	}
	for _, st := range stmts {
		if _, err := tx.Exec(st.q, st.args...); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	Logf("Purged entry %d (and %s)", id, map[bool]string{true: "its metadata", false: "kept the metadata other users track"}[others == 0])
	return texts, nil
}
