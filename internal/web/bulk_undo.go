package web

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Undo for Select → bulk edits: what the entries were before, kept for ten
// minutes in memory under a random token the page gets back with the result.

type bulkSnap struct {
	ID           int64
	Type         core.MediaType
	Status       core.Status
	CustomStatus string
	Priority     int
	Owned        bool
	Favorite     bool
	Score        *float64
	Tags         []string
	InList       bool // already in the list the edit added to
}

type bulkUndoSet struct {
	user  int64
	list  int64 // the list the edit added to (0 none)
	snaps []bulkSnap
	until time.Time
	what  string
	// Owned & inventory (inventoryBulk): copies as they were, the ones it
	// made, and the entries that stopped being marked owned, with their format
	inv   []*core.InventoryItem
	made  []int64
	owned map[int64]string
}

var (
	bulkUndoMu sync.Mutex
	bulkUndos  = map[string]*bulkUndoSet{}
)

const bulkUndoFor = 10 * time.Minute

// snapBulk notes how the entries are now, before a bulk change.
func (s *Server) snapBulk(u *core.User, ids []int64, list int64, what string) string {
	set := &bulkUndoSet{user: u.ID, list: list, what: what}
	for _, id := range ids {
		e, err := s.Store.GetEntry(u.ID, id)
		if err != nil || e.Media == nil {
			continue
		}
		sn := bulkSnap{ID: e.ID, Type: e.Media.Type, Status: e.Status, CustomStatus: e.CustomStatus, Priority: e.Priority,
			Owned: e.Owned, Favorite: e.Favorite, Tags: append([]string(nil), e.Tags...)}
		if e.Score != nil {
			v := *e.Score
			sn.Score = &v
		}
		if list > 0 {
			sn.InList = s.Store.EntryListIDs(e.ID)[list]
		}
		set.snaps = append(set.snaps, sn)
	}
	if len(set.snaps) == 0 {
		return ""
	}
	return keepUndo(set)
}

// keepUndo remembers a change for a while and returns the token that undoes it.
func keepUndo(set *bulkUndoSet) string {
	set.until = time.Now().Add(bulkUndoFor)
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	tok := hex.EncodeToString(b)
	bulkUndoMu.Lock()
	defer bulkUndoMu.Unlock()
	now := time.Now()
	for k, v := range bulkUndos {
		if now.After(v.until) {
			delete(bulkUndos, k)
		}
	}
	bulkUndos[tok] = set
	return tok
}

// entriesBulkUndo: POST /entries/bulk/undo — token: puts the entries back.
func (s *Server) entriesBulkUndo(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	tok := r.FormValue("token")
	bulkUndoMu.Lock()
	set := bulkUndos[tok]
	if set != nil && set.user == u.ID {
		delete(bulkUndos, tok)
	}
	bulkUndoMu.Unlock()
	if set == nil || set.user != u.ID || time.Now().After(set.until) {
		writeJSON(w, 400, map[string]string{"error": "That change can't be undone any more"})
		return
	}
	if set.what == "inventory" && len(set.snaps) == 0 {
		n := s.undoInventory(u, set)
		writeJSON(w, 200, map[string]any{"ok": fmt.Sprintf("Undone: %d %s", n, plural(n, "copy", "copies"))})
		return
	}
	n := 0
	for _, sn := range set.snaps {
		e, err := s.Store.GetEntry(u.ID, sn.ID)
		if err != nil || e.Media == nil {
			continue
		}
		if e.Media.Type != sn.Type {
			if err := s.Store.MoveEntryType(u.ID, e, sn.Type); err != nil {
				continue
			}
			if e, err = s.Store.GetEntry(u.ID, sn.ID); err != nil {
				continue
			}
		}
		e.Status, e.CustomStatus, e.Priority, e.Owned, e.Favorite, e.Score = sn.Status, sn.CustomStatus, sn.Priority, sn.Owned, sn.Favorite, sn.Score
		if !core.IsEncrypted(e.Notes) {
			e.Tags = sn.Tags
		}
		e.Source = "undo"
		if s.Store.UpdateEntry(e) != nil {
			continue
		}
		if set.list > 0 && !sn.InList {
			_ = s.Store.SetListMembership(u.ID, set.list, e.ID, false)
		}
		n++
	}
	writeJSON(w, 200, map[string]any{"ok": fmt.Sprintf("Undone: %d entr%s put back", n, map[bool]string{true: "y", false: "ies"}[n == 1])})
}
