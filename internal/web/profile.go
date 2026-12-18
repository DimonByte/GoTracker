package web

import (
	"fmt"
	"gotracker/internal/core"
	"net/http"
	"strings"
	"time"
)

func (s *Server) profilePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := s.Store.ComputeStats(u.ID, "")
	favs, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Favorite: true, Limit: 12, Sort: "score", Desc: true, NoAdult: !u.Settings.ShowAdult, NoHidden: true})
	p := s.page(r, u.DisplayName(), "profile", map[string]any{"P": u.Profile, "S": st, "Favs": favs, "X": s.moreStats(u, "", st.LongestStreak),
		"Weeks": s.Store.HeatmapYear(u.ID, "", time.Now().Year(), u.Settings.WeekStart)})
	p.OG = true
	p.Desc = fmt.Sprintf("%s on GoTracker: %d titles, %d completed.", u.DisplayName(), st.TotalEntries, st.TotalCompleted)
	s.render(w, "profile", p)
}

func (s *Server) profileSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	p := u.Profile
	p.DisplayName = strings.TrimSpace(r.FormValue("display_name"))
	p.Bio = strings.TrimSpace(r.FormValue("bio"))
	p.Location = strings.TrimSpace(r.FormValue("location"))
	if v := strings.TrimSpace(r.FormValue("website")); v == "" || strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		p.Website = v
	}
	if f, hdr, err := r.FormFile("avatar"); err == nil {
		defer f.Close()
		if rel, err := saveUpload(s.Store.ImagesDir(), u.ID, f, hdr.Filename); err == nil {
			p.Avatar = rel
		} else {
			redirectMsg(w, r, "/profile", "", err.Error())
			return
		}
	}
	if r.FormValue("remove_avatar") == "on" {
		p.Avatar = ""
	}
	_ = s.Store.SaveProfile(u.ID, p)
	redirectMsg(w, r, "/profile", "Profile saved", "")
}
