package core

import (
	"fmt"
	"strings"
	"time"
)

// CleanupOrphans removes data nothing points to any more: media that no
// entry uses (a title deleted from every library) with its ids, episodes and
// ratings, and rows left behind by deleted entries in older databases (the
// foreign keys clean these up today). It returns how many rows went.
func (s *Store) CleanupOrphans() (media, rows int64) {
	Logf("Cleaning up unused rows in the database…")
	// media written in the last hour may belong to an import that hasn't
	// created its entry yet: leave it for the next pass
	cutoff := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if r, err := s.DB.Exec(`DELETE FROM media WHERE updated_at < ? AND NOT EXISTS (SELECT 1 FROM entries e WHERE e.media_id=media.id)`, cutoff); err == nil {
		media, _ = r.RowsAffected()
	}
	for _, q := range []string{
		`DELETE FROM media_ids WHERE NOT EXISTS (SELECT 1 FROM media m WHERE m.id=media_ids.media_id)`,
		`DELETE FROM media_episodes WHERE NOT EXISTS (SELECT 1 FROM media m WHERE m.id=media_episodes.media_id)`,
		`DELETE FROM activity WHERE entry_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM entries e WHERE e.id=activity.entry_id)`,
		`DELETE FROM list_items WHERE NOT EXISTS (SELECT 1 FROM entries e WHERE e.id=list_items.entry_id)`,
		`DELETE FROM episode_ratings WHERE NOT EXISTS (SELECT 1 FROM entries e WHERE e.id=episode_ratings.entry_id)`,
		`DELETE FROM inventory WHERE NOT EXISTS (SELECT 1 FROM entries e WHERE e.id=inventory.entry_id)`,
		`DELETE FROM attachments WHERE (entry_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM entries e WHERE e.id=attachments.entry_id))
			OR (inventory_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM inventory i WHERE i.id=attachments.inventory_id))`,
	} {
		if r, err := s.DB.Exec(q); err == nil {
			n, _ := r.RowsAffected()
			rows += n
		}
	}
	return media, rows
}

// EachText calls fn with every text value stored in the database (every
// column of every table). The file cleanup uses it to learn which images and
// cached pictures are still referenced anywhere.
func (s *Store) EachText(fn func(string)) error {
	tables, err := s.DB.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return err
	}
	var names []string
	for tables.Next() {
		var n string
		if tables.Scan(&n) == nil {
			names = append(names, n)
		}
	}
	_ = tables.Close()
	for _, t := range names {
		if strings.ContainsAny(t, "\"`[]") {
			continue
		}
		rows, err := s.DB.Query(fmt.Sprintf(`SELECT * FROM "%s"`, t)) // #nosec G201 -- a table name read from sqlite_master
		if err != nil {
			return err
		}
		cols, _ := rows.Columns()
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		for rows.Next() {
			if rows.Scan(ptrs...) != nil {
				continue
			}
			for _, v := range vals {
				switch x := v.(type) {
				case string:
					fn(x)
				case []byte:
					fn(string(x))
				}
			}
		}
		_ = rows.Close()
	}
	return nil
}
