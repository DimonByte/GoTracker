package web

import (
	"fmt"
	"gotracker/internal/core"
	"net/http"
	"strings"
	"time"
)

// profilePage: GET /profile — who you are on the left (details, badges,
// genres), what you track on the right.
func (s *Server) profilePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := s.Store.ComputeStats(u.ID, "")
	list := func(f core.EntryFilter) []*core.Entry {
		f.UserID, f.NoAdult, f.NoHidden, f.Desc = u.ID, !u.Settings.ShowAdult, true, true
		es, _, _ := s.Store.ListEntries(f)
		return es
	}
	favs := list(core.EntryFilter{Favorite: true, Limit: 24, Sort: "score"})
	now := list(core.EntryFilter{Status: core.Current, Limit: 12, Sort: "updated"})
	done := list(core.EntryFilter{Status: core.Completed, Limit: 12, Sort: "finished"})
	// the wide picture: a favourite's, else what you're on or finished last
	banner := ""
	for _, es := range [][]*core.Entry{favs, now, done} {
		for _, e := range es {
			if banner == "" && e.Media != nil && !e.Media.IsAdult && e.Visibility != "blur" {
				banner = e.Media.Backdrop()
			}
		}
	}
	// the latest activity, without titles that are hidden from your lists
	shown := map[int64]bool{}
	for _, e := range list(core.EntryFilter{Limit: 100000}) {
		shown[e.ID] = e.Visibility != "blur"
	}
	var acts []core.Activity
	for _, a := range s.Store.ListActivity(u.ID, 0, 200) {
		if len(acts) < 10 && shown[a.EntryID] && a.Kind != "import" {
			acts = append(acts, a)
		}
	}
	p := s.page(r, u.DisplayName(), "profile", map[string]any{"P": u.Profile, "S": st, "Favs": favs, "Now": now, "Done": done, "Acts": acts, "Banner": banner,
		"X": s.moreStats(u, "", st.LongestStreak), "Weeks": s.Store.HeatmapYear(u.ID, "", time.Now().Year(), u.Settings.WeekStart)})
	p.OG = true
	p.Desc = fmt.Sprintf("%s on GoTracker: %d titles, %d completed.", u.DisplayName(), st.TotalEntries, st.TotalCompleted)
	s.render(w, "profile", p)
}

// profileEditPage: GET /profile/edit
func (s *Server) profileEditPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "profileedit", s.page(r, "Edit profile", "profile", map[string]any{"P": s.currentUser(r).Profile}))
}

func (s *Server) profileSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	p := u.Profile
	p.DisplayName = strings.TrimSpace(r.FormValue("display_name"))
	p.Bio = strings.TrimSpace(r.FormValue("bio"))
	p.Location = strings.TrimSpace(r.FormValue("location"))
	if v := strings.TrimSpace(r.FormValue("website")); v == "" || strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		p.Website = v
	} else {
		redirectMsg(w, r, "/profile/edit", "", "Start the website with https:// or http://")
		return
	}
	if f, hdr, err := r.FormFile("avatar"); err == nil {
		defer f.Close()
		if rel, err := saveUpload(s.Store.ImagesDir(), u.ID, f, hdr.Filename); err == nil {
			p.Avatar = rel
		} else {
			redirectMsg(w, r, "/profile/edit", "", err.Error())
			return
		}
	}
	if r.FormValue("remove_avatar") == "on" {
		p.Avatar = ""
	}
	if err := s.Store.SaveProfile(u.ID, p); err != nil {
		redirectMsg(w, r, "/profile/edit", "", err.Error())
		return
	}
	redirectMsg(w, r, "/profile", "Profile saved", "")
}
