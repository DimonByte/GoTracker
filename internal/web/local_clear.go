package web

import (
	"fmt"
	"net/http"
	"os"
	"strconv"

	"gotracker/internal/core"
)

// localClear: POST /local/clear — unlinks entries from their files or folders
// (the files themselves are never touched). mode = selected (ids), unreachable
// (folders GoTracker can't open any more) or all (optionally one library).
func (s *Server) localClear(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	back := "/local"
	t := core.MediaType(r.FormValue("type"))
	if t.Valid() {
		back += "?type=" + string(t)
	}
	f := core.EntryFilter{UserID: u.ID, HasLocal: true, NoAdult: false}
	if t.Valid() {
		f.Type = t
	}
	entries, _, _ := s.Store.ListEntries(f)
	want := map[int64]bool{}
	for _, v := range r.Form["ids"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			want[id] = true
		}
	}
	mode := r.FormValue("mode")
	n := 0
	for _, e := range entries {
		drop := false
		switch mode {
		case "all":
			drop = true
		case "selected":
			drop = want[e.ID]
		case "unreachable":
			// only titles whose file or folder is really gone (or can't be
			// opened) — a folder with nothing playable in it, like an
			// installed game's, stays
			if s.pathAllowed(u, e.LocalPath) {
				_, err := os.Stat(e.LocalPath)
				drop = err != nil
			}
		default:
			redirectMsg(w, r, back, "", "Choose what to clear")
			return
		}
		if !drop {
			continue
		}
		if _, err := s.Store.DB.Exec(`UPDATE entries SET local_path='' WHERE id=? AND user_id=?`, e.ID, u.ID); err == nil {
			_ = s.Store.ClearEntryLinks(u.ID, e.ID)
			n++
		}
	}
	core.Logf("Local files: unlinked %d entries (%s)", n, mode)
	redirectMsg(w, r, back, fmt.Sprintf("Removed %d from the local files list (your files weren't touched)", n), "")
}
