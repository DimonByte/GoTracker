package web

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/imports"
)

// Added by scans (Local files → Added by scans): the entries that scans made,
// each a click away, with Hide and Remove. What is hidden or removed here is
// left alone by later scans until it is allowed again. No file is touched.

// scanIgnores is what an account's scans leave alone.
type scanIgnores struct {
	keys  map[string]bool
	paths []string
}

func (s *Server) scanIgnores(u *core.User) scanIgnores {
	x := scanIgnores{keys: map[string]bool{}}
	roots := s.mediaRoots()
	for _, it := range s.Store.ScanItems(u.ID, true) {
		x.keys[it.Key] = true
		if it.Path != "" && !isRoot(it.Path, roots) {
			x.paths = append(x.paths, it.Path)
		}
	}
	return x
}

// isRoot: p is a media folder itself, or holds one. Ignoring that would switch
// off the scan of everything in it.
func isRoot(p string, roots []string) bool {
	for _, r := range roots {
		if pathUnder(r, p) {
			return true
		}
	}
	return false
}

// path reports whether a folder or file is left alone: itself, or what it is in.
func (x scanIgnores) path(p string) bool {
	for _, q := range x.paths {
		if pathUnder(p, q) {
			return true
		}
	}
	return false
}

func (x scanIgnores) game(g imports.InstalledGame) bool {
	return x.keys[core.ScanGameKey(g.Store, g.ID)] || g.InstallTo != "" && x.path(g.InstallTo)
}

// scanKeysOf are the installed games an entry can stand for.
func scanKeysOf(e *core.Entry) []string {
	if e.Media == nil || !core.GameType(e.Media.Type) {
		return nil
	}
	var out []string
	for store, p := range storeIDs {
		if id := e.Media.ExtID(p); id != "" && p != "xbox" {
			out = append(out, core.ScanGameKey(store, id))
		}
	}
	return out
}

// fromScan says from the entry alone whether a scan can find it: it has files,
// or is a game from a store. Cards use it for their right-click menu.
func fromScan(e *core.Entry) bool {
	return e != nil && (e.LocalPath != "" || e.Media != nil && core.GameType(e.Media.Type) && core.StoreOf(e) != "")
}

// scannable: a scan made this entry, or could make it again.
func (s *Server) scannable(e *core.Entry) bool {
	return fromScan(e) || len(s.Store.EntryLinks(e.UserID, e.ID)) > 0 || len(s.Store.ScanItemsOf(e.UserID, e.ID)) > 0
}

// noteScanned remembers that a scan made an entry.
func (s *Server) noteScanned(u *core.User, key, path string, e *core.Entry) {
	title, t := "", core.MediaType("")
	if e.Media != nil {
		title, t = e.Media.Title, e.Media.Type
	}
	if err := s.Store.SaveScanItem(u.ID, core.ScanItem{Key: key, Path: path, Title: title, Type: t, EntryID: e.ID}); err != nil {
		core.RecordError("scan list: " + err.Error())
	}
}

// scannedNext sends a finished job on to the list when it added something.
func (s *Server) scannedNext(u *core.User, j *core.Job, before map[int64]bool) {
	for _, it := range s.Store.ScanItems(u.ID, false) {
		if !before[it.EntryID] {
			j.Finish(nil, "/local/added?job="+j.ID)
			return
		}
	}
}

// scannedNow is what scans had added before a job began.
func (s *Server) scannedNow(u *core.User) map[int64]bool {
	m := map[int64]bool{}
	for _, it := range s.Store.ScanItems(u.ID, false) {
		m[it.EntryID] = true
	}
	return m
}

// scanAddedMax keeps the page quick after a first scan of a big collection.
const scanAddedMax = 300

// scanAddedPage: GET /local/added (?show=ignored for what scans leave alone).
func (s *Server) scanAddedPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	type row struct {
		core.ScanItem
		E *core.Entry
	}
	show := r.URL.Query().Get("show")
	if show != "ignored" {
		show = ""
	}
	added, ignored := s.Store.ScanItems(u.ID, false), s.Store.ScanItems(u.ID, true)
	items := added
	if show == "ignored" {
		items = ignored
	}
	data := map[string]any{"Show": show, "Ignored": len(ignored)}
	var rows []row
	seen := map[int64]bool{}
	for _, it := range items {
		if show == "" && seen[it.EntryID] {
			continue // a game from two stores: one entry, one row
		}
		seen[it.EntryID] = true
		if len(rows) >= scanAddedMax {
			continue
		}
		x := row{ScanItem: it}
		if it.EntryID > 0 {
			x.E, _ = s.Store.GetEntry(u.ID, it.EntryID)
		}
		if show == "" && x.E == nil {
			continue
		}
		rows = append(rows, x)
	}
	delete(seen, 0)
	n := map[int64]bool{}
	for _, it := range added {
		n[it.EntryID] = true
	}
	data["Added"], data["Rows"], data["More"] = len(n), rows, 0
	if show == "" {
		data["More"] = max(len(n)-len(rows), 0)
	} else {
		data["More"] = max(len(ignored)-len(rows), 0)
	}
	if id := r.URL.Query().Get("job"); id != "" && s.Jobs.Get(u.ID, id) != nil {
		data["Job"] = id
	}
	s.render(w, "scanadded", s.page(r, "Added by scans", "local", data))
}

// scanAddedDo: POST /local/added — hide, remove or keep the ticked entries.
// Hiding and removing also stop scans from adding them again.
func (s *Server) scanAddedDo(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	back := localBack(r.FormValue("back"), "/local/added")
	do := r.FormValue("do")
	if do != "hide" && do != "remove" && do != "keep" {
		redirectMsg(w, r, back, "", "Choose what to do with them")
		return
	}
	n := 0
	for _, v := range r.Form["ids"] {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			continue
		}
		e, err := s.Store.GetEntry(u.ID, id) // only the person's own
		if err != nil {
			continue
		}
		if do == "keep" {
			err = s.Store.KeepScanned(u.ID, e.ID)
		} else if err = s.Store.IgnoreEntryScan(e, scanKeysOf(e)...); err == nil {
			if do == "hide" {
				err = s.Store.SetEntryVisibility(u.ID, e.ID, "hidden")
			} else {
				err = s.Store.DeleteEntryBy(u.ID, e.ID, "web")
			}
		}
		if err != nil {
			if wantsJSON(r) {
				core.RecordError("added by scans: " + err.Error())
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "That didn't work. Try again."})
				return
			}
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		n++
	}
	if wantsJSON(r) { // the right-click menu on a card
		if n == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "This title isn't in your library any more"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"msg": TText(s.langOf(r), scanDone(do, n))})
		return
	}
	if n == 0 {
		redirectMsg(w, r, back, "", "Tick at least one title")
		return
	}
	redirectMsg(w, r, back, scanDone(do, n), "")
}

// scanDone says what happened to n titles or items.
// i18n: text
func scanDone(do string, n int) string {
	one, many := "", ""
	switch do {
	case "hide":
		one, many = "Hid %d title. Scans leave it alone now, and its files stay where they are.", "Hid %d titles. Scans leave them alone now, and their files stay where they are."
	case "remove":
		one, many = "Removed %d title. Scans leave it alone now, and its files stay where they are.", "Removed %d titles. Scans leave them alone now, and their files stay where they are."
	case "keep":
		one, many = "Kept %d title and took it off this list", "Kept %d titles and took them off this list"
	case "ignore":
		one, many = "Scans leave %d item alone from now on", "Scans leave %d items alone from now on"
	case "allow":
		one, many = "Scans can find %d item again", "Scans can find %d items again"
	}
	return fmt.Sprintf(plural(n, one, many), n)
}

// scanIgnore: POST /local/ignore — from a scan's results: never add the ticked
// folders ("add") or games ("pick").
func (s *Server) scanIgnore(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	back := localBack(r.FormValue("back"), "/local/added?show=ignored")
	roots, n := s.mediaRoots(), 0
	for _, p := range r.Form["add"] {
		p = filepath.Clean(p)
		if !filepath.IsAbs(p) || !s.pathAllowed(u, p) || isRoot(p, roots) {
			continue
		}
		t := core.MediaType(r.FormValue("type:" + p))
		if !t.Valid() {
			t = ""
		}
		title, _ := guessTitle(filepath.Base(p), mediaKinds[strings.ToLower(filepath.Ext(p))] != "")
		if s.Store.SaveScanItem(u.ID, core.ScanItem{Key: core.ScanPathKey(p), Path: p, Title: title, Type: t, Ignored: true}) == nil {
			n++
		}
	}
	if picks := r.Form["pick"]; len(picks) > 0 { // names and folders from the scan, not from the form
		want := map[string]bool{}
		for _, k := range picks {
			want[k] = true
		}
		found, _ := s.findInstalledGames(u)
		for _, g := range found {
			if want[g.Key] && g.EntryID == 0 && s.Store.SaveScanItem(u.ID, core.ScanItem{Key: core.ScanGameKey(g.Store, g.ID), Path: g.InstallTo, Title: g.Name, Type: core.Game, Ignored: true}) == nil {
				n++
			}
		}
	}
	if n == 0 {
		redirectMsg(w, r, back, "", "Tick at least one item")
		return
	}
	redirectMsg(w, r, back, scanDone("ignore", n), "")
}

// scanAllow: POST /local/allow — scans may find it again.
func (s *Server) scanAllow(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	n := 0
	for _, v := range r.Form["items"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && s.Store.AllowScanItem(u.ID, id) == nil {
			n++
		}
	}
	if n == 0 {
		redirectMsg(w, r, "/local/added?show=ignored", "", "Tick at least one item")
		return
	}
	redirectMsg(w, r, "/local/added?show=ignored", scanDone("allow", n), "")
}
