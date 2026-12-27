package core

import (
	"strings"
)

// DiskSize is how much room a linked title takes on disk.
type DiskSize struct {
	Path  string
	Bytes int64
	Gone  bool // the folder wasn't there when it was last looked at
	At    string
}

// DiskSizes returns what is known about the user's linked titles, by entry.
// A size measured for another folder than the one linked now is left out.
func (s *Store) DiskSizes(userID int64) map[int64]DiskSize {
	out := map[int64]DiskSize{}
	rows, err := s.DB.Query(`SELECT d.entry_id,d.path,d.bytes,d.gone,d.checked_at FROM disk_sizes d JOIN entries e ON e.id=d.entry_id WHERE e.user_id=? AND e.local_path=d.path`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var d DiskSize
		if rows.Scan(&id, &d.Path, &d.Bytes, &d.Gone, &d.At) == nil {
			out[id] = d
		}
	}
	return out
}

// SetDiskGone records whether an entry's folder is there, keeping its size.
func (s *Store) SetDiskGone(entryID int64, path string, gone bool) {
	_, _ = s.DB.Exec(`INSERT INTO disk_sizes(entry_id,path,gone) VALUES(?,?,?)
		ON CONFLICT(entry_id) DO UPDATE SET bytes=CASE WHEN path=excluded.path THEN bytes ELSE 0 END,
		checked_at=CASE WHEN path=excluded.path THEN checked_at ELSE '' END, path=excluded.path, gone=excluded.gone`, entryID, path, gone)
}

// SetDiskSize records what an entry's folder takes.
func (s *Store) SetDiskSize(entryID int64, path string, bytes int64) {
	_, _ = s.DB.Exec(`INSERT INTO disk_sizes(entry_id,path,bytes,gone,checked_at) VALUES(?,?,?,0,?)
		ON CONFLICT(entry_id) DO UPDATE SET path=excluded.path, bytes=excluded.bytes, gone=0, checked_at=excluded.checked_at`, entryID, path, bytes, Now())
}

// installedWhere: linked to a folder that was there at the last look.
const installedWhere = `(e.local_path<>'' AND NOT EXISTS(SELECT 1 FROM disk_sizes ds WHERE ds.entry_id=e.id AND ds.path=e.local_path AND ds.gone=1))`

// ManyStores is the store filter's key for games owned from two or more stores.
const ManyStores = "multi"

func manyStoresWhere() (string, []any) {
	var parts []string
	var args []any
	for _, g := range GameStores {
		w, a := storeWhere(g.Key)
		parts = append(parts, "(CASE WHEN "+w+" THEN 1 ELSE 0 END)")
		args = append(args, a...)
	}
	return "(" + strings.Join(parts, "+") + ")>1", args
}

// storesIn are the stores named in a text, by key; shop says the text is where
// a copy was bought.
func storesIn(text string, shop bool, into map[string]bool) {
	low := strings.ToLower(text)
	for _, g := range GameStores {
		for _, w := range g.Words {
			if shop {
				w = shopWord(w)
			}
			if strings.Contains(low, w) {
				into[g.Key] = true
				break
			}
		}
	}
}

// StoresOwned are the names of the stores an entry's copies are from: the
// entry's own format and the copies under Owned.
func StoresOwned(e *Entry, copies []*InventoryItem) []string {
	has := map[string]bool{}
	storesIn(e.OwnedFormat, false, has)
	for _, c := range copies {
		storesIn(c.Format, false, has)
		if !IsEncrypted(c.Store) {
			storesIn(c.Store, true, has)
		}
	}
	var out []string
	for _, g := range GameStores {
		if has[g.Key] {
			out = append(out, g.Name)
		}
	}
	return out
}

// AddStoreCopy records that a game you already own from one store is also
// yours in another, as a copy under Owned. The first copy gets a line of its
// own too, so both are listed. It reports whether anything was added.
func (s *Store) AddStoreCopy(e *Entry, store string) bool {
	want := map[string]bool{}
	storesIn(store, false, want)
	if len(want) == 0 || e.OwnedFormat == "" {
		return false
	}
	copies := s.Inventory(e.UserID, e.ID)
	has := map[string]bool{}
	storesIn(e.OwnedFormat, false, has)
	for _, c := range copies {
		storesIn(c.Format, false, has)
		storesIn(c.Store, true, has)
	}
	if len(has) == 0 { // a disc, or a copy from nowhere in particular: not a second store
		return false
	}
	for k := range want {
		if has[k] {
			return false
		}
	}
	if len(copies) == 0 {
		if s.SaveInventory(&InventoryItem{UserID: e.UserID, EntryID: e.ID, Format: e.OwnedFormat}) != nil {
			return false
		}
	}
	return s.SaveInventory(&InventoryItem{UserID: e.UserID, EntryID: e.ID, Format: store}) == nil
}

// BeatTimes is how long a game takes, in minutes (0 = not known).
type BeatTimes struct {
	Fast, Main, Full int
	Source           string
}

// Any reports whether a time is known.
func (b BeatTimes) Any() bool { return b.Fast+b.Main+b.Full > 0 }

// UserBeatTimes are the times a user typed for a game.
func (s *Store) UserBeatTimes(userID, mediaID int64) BeatTimes {
	b := BeatTimes{Source: "you"}
	_ = s.DB.QueryRow(`SELECT fast,main,full FROM beat_times WHERE user_id=? AND media_id=?`, userID, mediaID).Scan(&b.Fast, &b.Main, &b.Full)
	return b
}

// SaveUserBeatTimes stores them; all zero removes them.
func (s *Store) SaveUserBeatTimes(userID, mediaID int64, b BeatTimes) error {
	if !b.Any() {
		_, err := s.DB.Exec(`DELETE FROM beat_times WHERE user_id=? AND media_id=?`, userID, mediaID)
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO beat_times(user_id,media_id,fast,main,full) VALUES(?,?,?,?,?)
		ON CONFLICT(user_id,media_id) DO UPDATE SET fast=excluded.fast, main=excluded.main, full=excluded.full`, userID, mediaID, b.Fast, b.Main, b.Full)
	return err
}

// SetMediaExtra changes single keys of a title's extra details.
func (s *Store) SetMediaExtra(mediaID int64, kv map[string]string) error {
	for k, v := range kv {
		if _, err := s.DB.Exec(`UPDATE media SET extra=json_set(CASE WHEN json_valid(extra) THEN extra ELSE '{}' END, '$.'||?, ?) WHERE id=?`, k, v, mediaID); err != nil {
			return err
		}
	}
	return nil
}
