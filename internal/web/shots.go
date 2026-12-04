package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Markers and screenshots.
//
//   - In GoTracker's video player, "Marker" saves the moment you're at with a
//     title and description, so you can jump straight back to it; "Screenshot"
//     saves the picture (optionally as a marker too).
//   - An entry's page has Markers and Screenshots tabs; a screenshot that is
//     also a marker shows on both.
//   - The Screenshots page lists them all, with views and filters, and takes
//     pictures of your own, with or without an entry.

// shotView is a shot with what the templates need to link to it.
type shotView struct {
	*core.Shot
	Play string // /play/… at the marker's moment ("" when the file is gone)
	When string // 1:02:03
}

func fmtClock(sec float64) string {
	if sec < 0 {
		return ""
	}
	t := int(sec + 0.5)
	h, m, s := t/3600, t/60%60, t%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// shotViews links each shot to its file in the entry's folder.
func (s *Server) shotViews(u *core.User, shots []*core.Shot) []shotView {
	files := map[int64]map[string]int{}
	out := make([]shotView, 0, len(shots))
	for _, sh := range shots {
		v := shotView{Shot: sh, When: fmtClock(sh.At)}
		if sh.EntryID > 0 && sh.File != "" && sh.At >= 0 {
			idx, ok := files[sh.EntryID]
			if !ok {
				idx = map[string]int{}
				if e, err := s.Store.GetEntry(u.ID, sh.EntryID); err == nil && e.LocalPath != "" && s.pathAllowed(u, e.LocalPath) {
					if fs, err := listMediaFiles(e.LocalPath); err == nil {
						for _, f := range fs {
							idx[filepath.ToSlash(f.Rel)] = f.Index
						}
					}
				}
				files[sh.EntryID] = idx
			}
			if i, ok := idx[sh.File]; ok {
				v.Play = fmt.Sprintf("/play/%d?f=%d&t=%d", sh.EntryID, i, int(sh.At))
			}
		}
		out = append(out, v)
	}
	return out
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json") || r.Header.Get("X-Requested-With") != ""
}

// shotsPost: POST /shots — add a marker / screenshot (from the player, an
// entry page or the Screenshots page). A picture comes as the "file" upload.
func (s *Server) shotsPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseMultipartForm(30 << 20)
	sh := &core.Shot{UserID: u.ID, At: -1, Title: strings.TrimSpace(r.FormValue("title")), Description: strings.TrimSpace(r.FormValue("description")),
		Marker: r.FormValue("marker") == "on" || r.FormValue("marker") == "1"}
	if len(sh.Title) > 200 || len(sh.Description) > 5000 {
		http.Error(w, "too long", http.StatusBadRequest)
		return
	}
	if id, err := strconv.ParseInt(r.FormValue("entry"), 10, 64); err == nil && id > 0 {
		e, err := s.Store.GetEntry(u.ID, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		sh.EntryID = e.ID
		sh.File = filepath.ToSlash(strings.TrimSpace(r.FormValue("file")))
		if strings.Contains(sh.File, "..") {
			sh.File = ""
		}
	}
	if v, err := strconv.ParseFloat(r.FormValue("at"), 64); err == nil && v >= 0 && v < 1e6 {
		sh.At = v
	}
	if sh.Marker && sh.At < 0 {
		sh.Marker = false
	}
	var pics []string
	if r.MultipartForm != nil {
		for i, hdr := range r.MultipartForm.File["file"] {
			if i >= 100 {
				break
			}
			f, err := hdr.Open()
			if err != nil {
				continue
			}
			// in the user's own folder: data/users/<name>/screenshots/<year-month>/
			rel, err := saveImageIn(s.Store.DataDir, core.UserFolder(u)+"/screenshots/"+time.Now().Format("2006-01"), f, hdr.Filename)
			_ = f.Close()
			if err != nil {
				shotReply(w, r, nil, err)
				return
			}
			pics = append(pics, rel)
		}
	}
	if len(pics) > 1 { // several pictures at once: one screenshot each
		for _, p := range pics[1:] {
			x := *sh
			x.Image, x.Marker, x.At, x.File = p, false, -1, ""
			if err := s.Store.SaveShot(&x); err != nil {
				shotReply(w, r, nil, err)
				return
			}
		}
	}
	if len(pics) > 0 {
		sh.Image = pics[0]
	}
	if !sh.Marker && sh.Image == "" {
		shotReply(w, r, nil, fmt.Errorf("nothing to save: choose a picture, or a moment in a video"))
		return
	}
	if err := s.Store.SaveShot(sh); err != nil {
		shotReply(w, r, nil, err)
		return
	}
	shotReply(w, r, sh, nil)
}

func shotReply(w http.ResponseWriter, r *http.Request, sh *core.Shot, err error) {
	if wantsJSON(r) {
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"id": sh.ID, "at": sh.At, "when": fmtClock(sh.At), "title": sh.Title, "description": sh.Description,
			"image": shotImg(sh), "marker": sh.Marker})
		return
	}
	back := r.FormValue("back")
	if !isLocalRedirect(back) {
		back = "/screenshots"
	}
	if err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	redirectMsg(w, r, back, "Saved", "")
}

// shotImg is the address of a shot's picture: only its owner can open it.
func shotImg(sh *core.Shot) string {
	if sh.Image == "" {
		return ""
	}
	return fmt.Sprintf("/shots/%d/image", sh.ID)
}

// shotImage: GET /shots/{id}/image — the picture, for the user it belongs to
// (anyone else gets "not found").
func (s *Server) shotImage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	sh, err := s.Store.GetShot(u.ID, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p, err := s.Store.ShotFile(sh)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(p); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, p)
}

// shotEdit: POST /shots/{id} — change the title, description, marker or
// entry; with delete=1 remove it.
func (s *Server) shotEdit(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	sh, err := s.Store.GetShot(u.ID, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if r.FormValue("delete") == "1" {
		err = s.Store.DeleteShot(u.ID, id)
		if wantsJSON(r) {
			if err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		back := r.FormValue("back")
		if !isLocalRedirect(back) {
			back = "/screenshots"
		}
		redirectMsg(w, r, back, "Deleted", "")
		return
	}
	if r.Form.Has("title") || r.PostForm.Has("title") {
		sh.Title = strings.TrimSpace(r.FormValue("title"))
	}
	if r.PostForm.Has("description") {
		sh.Description = strings.TrimSpace(r.FormValue("description"))
	}
	if r.PostForm.Has("marker_sent") {
		sh.Marker = r.FormValue("marker") == "on" && sh.At >= 0
	}
	if v := r.FormValue("entry"); v != "" {
		if eid, err := strconv.ParseInt(v, 10, 64); err == nil {
			if eid == 0 {
				sh.EntryID, sh.File = 0, ""
			} else if e, err := s.Store.GetEntry(u.ID, eid); err == nil {
				if e.ID != sh.EntryID {
					sh.File = ""
				}
				sh.EntryID = e.ID
			}
		}
	}
	if len(sh.Title) > 200 || len(sh.Description) > 5000 {
		http.Error(w, "too long", http.StatusBadRequest)
		return
	}
	err = s.Store.SaveShot(sh)
	shotReply(w, r, sh, err)
}

// screenshotsPage: GET /screenshots — every screenshot and marker, with views
// (grid, large, list, film strip) and filters.
func (s *Server) screenshotsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	f := core.ShotFilter{UserID: u.ID, Query: q.Get("q"), Sort: q.Get("sort"), Limit: 2000}
	switch q.Get("only") {
	case "markers":
		f.Markers = true
	case "shots":
		f.Screenshots = true
	case "loose":
		f.EntryID = -1
	}
	if t := core.MediaType(q.Get("type")); t.Valid() {
		f.Type = t
	}
	if id, err := strconv.ParseInt(q.Get("entry"), 10, 64); err == nil && id > 0 {
		f.EntryID = id
	}
	view := q.Get("view")
	switch view {
	case "large", "list", "film":
	default:
		view = "grid"
	}
	shots, err := s.Store.ListShots(f)
	if err != nil {
		redirectMsg(w, r, "/", "", err.Error())
		return
	}
	// entries that have any, for the filter
	all, _ := s.Store.ListShots(core.ShotFilter{UserID: u.ID, Limit: 100000})
	type opt struct {
		ID    int64
		Title string
		N     int
	}
	seen := map[int64]*opt{}
	var entries []*opt
	for _, sh := range all {
		if sh.EntryID == 0 {
			continue
		}
		if o := seen[sh.EntryID]; o != nil {
			o.N++
			continue
		}
		o := &opt{sh.EntryID, sh.EntryTitle, 1}
		seen[sh.EntryID] = o
		entries = append(entries, o)
	}
	data := map[string]any{"Shots": s.shotViews(u, shots), "Total": len(all), "Entries": entries, "View": view,
		"Q": q.Get("q"), "Only": q.Get("only"), "Sort": q.Get("sort"), "TypeF": q.Get("type"), "EntryF": q.Get("entry")}
	s.render(w, "screenshots", s.page(r, "Screenshots", "screenshots", data))
}
