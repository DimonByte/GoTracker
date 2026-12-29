package core

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
)

// What scans added for an account, and what they should leave alone. A scan
// item is a folder or file ("path:…") or an installed game ("game:Steam:620").
// Removing or hiding an entry a scan made marks its items as ignored, so the
// next scan doesn't bring it back. The files themselves are never touched.

// ScanItem is one thing a scan found.
type ScanItem struct {
	ID        int64
	Key, Path string
	Title     string
	Type      MediaType
	EntryID   int64 // 0 once the entry is gone
	Ignored   bool
	At        string
}

// ScanPathKey is the key of a folder or file.
func ScanPathKey(p string) string { return "path:" + filepath.Clean(p) }

// ScanGameKey is the key of an installed game.
func ScanGameKey(store, id string) string { return "game:" + store + ":" + id }

// SaveScanItem keeps an item, or brings up to date the one with its key.
func (s *Store) SaveScanItem(userID int64, it ScanItem) error {
	if it.Key == "" {
		return errors.New("nothing to keep")
	}
	var entry any
	if it.EntryID > 0 {
		entry = it.EntryID
	}
	_, err := s.DB.Exec(`INSERT INTO scan_items(user_id,key,path,title,type,entry_id,ignored,at) VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id,key) DO UPDATE SET path=excluded.path,title=excluded.title,type=excluded.type,entry_id=excluded.entry_id,ignored=excluded.ignored,at=excluded.at`,
		userID, it.Key, it.Path, it.Title, string(it.Type), entry, it.Ignored, Now())
	return err
}

const scanItemCols = `SELECT id,key,path,title,type,COALESCE(entry_id,0),ignored,at FROM scan_items WHERE user_id=?`

// ScanItems lists what scans added and is still in the library, newest first,
// or (ignored) what they leave alone.
func (s *Store) ScanItems(userID int64, ignored bool) []ScanItem {
	if ignored {
		return s.scanItems(scanItemCols+` AND ignored=1 ORDER BY at DESC, id DESC`, userID)
	}
	return s.scanItems(scanItemCols+` AND ignored=0 AND entry_id IS NOT NULL ORDER BY at DESC, id DESC`, userID)
}

// ScanItemsOf lists the items that led to an entry.
func (s *Store) ScanItemsOf(userID, entryID int64) []ScanItem {
	return s.scanItems(scanItemCols+` AND entry_id=?`, userID, entryID)
}

func (s *Store) scanItems(q string, args ...any) []ScanItem {
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ScanItem
	for rows.Next() {
		var it ScanItem
		if rows.Scan(&it.ID, &it.Key, &it.Path, &it.Title, &it.Type, &it.EntryID, &it.Ignored, &it.At) == nil {
			out = append(out, it)
		}
	}
	return out
}

// AllowScanItem lets scans find an item again. An entry that is still there
// (a hidden one) stays as it is.
func (s *Store) AllowScanItem(userID, id int64) error {
	res, err := s.DB.Exec(`DELETE FROM scan_items WHERE id=? AND user_id=? AND ignored=1`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// KeepScanned takes an entry off the "added by scans" list; it stays in the library.
func (s *Store) KeepScanned(userID, entryID int64) error {
	_, err := s.DB.Exec(`DELETE FROM scan_items WHERE user_id=? AND entry_id=? AND ignored=0`, userID, entryID)
	return err
}

// IgnoreEntryScan makes scans leave alone what an entry came from: the items
// that led to it, else its files, and the games given by their keys.
func (s *Store) IgnoreEntryScan(e *Entry, games ...string) error {
	if e == nil || e.Media == nil {
		return ErrNotFound
	}
	known := s.ScanItemsOf(e.UserID, e.ID)
	items := map[string]ScanItem{}
	for _, it := range known {
		items[it.Key] = it
	}
	for _, k := range games {
		if _, ok := items[k]; !ok {
			items[k] = ScanItem{Key: k, Path: e.LocalPath}
		}
	}
	// folders and games linked to it go with it
	for _, l := range s.EntryLinks(e.UserID, e.ID) {
		if _, ok := items[l.Key]; !ok {
			items[l.Key] = ScanItem{Key: l.Key, Path: l.Path}
		}
	}
	// the files it has now, when no item covers them yet
	if e.LocalPath != "" {
		covered := false
		for _, it := range items {
			covered = covered || it.Path != "" && strings.EqualFold(filepath.Clean(it.Path), filepath.Clean(e.LocalPath))
		}
		if !covered {
			items[ScanPathKey(e.LocalPath)] = ScanItem{Key: ScanPathKey(e.LocalPath), Path: e.LocalPath}
		}
	}
	for _, it := range items {
		it.Title, it.Type, it.EntryID, it.Ignored = e.Media.Title, e.Media.Type, e.ID, true
		if err := s.SaveScanItem(e.UserID, it); err != nil {
			return err
		}
	}
	return nil
}

// HasScanItem reports whether an account has any item, so pages can link to the list.
func (s *Store) HasScanItem(userID int64) bool {
	var one int
	err := s.DB.QueryRow(`SELECT 1 FROM scan_items WHERE user_id=? AND (ignored=1 OR entry_id IS NOT NULL) LIMIT 1`, userID).Scan(&one)
	return !errors.Is(err, sql.ErrNoRows) && err == nil
}
