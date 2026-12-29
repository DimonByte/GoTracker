package web

import (
	"fmt"
	"net/http"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// First-time setup (/welcome): right after the first account is made — and
// any time later from Settings — one page with the choices most people make
// first: language, rating system, which libraries to show and the look;
// for admins the metadata keys and media folders; then importing what you
// already have. Everything here can be changed again in Settings.

// welcomeKeyRows are the metadata sites worth a key early on (the others work
// without one or are rarely needed).
var welcomeKeys = []string{"tmdb", "igdb", "tvdb", "comicvine", "giantbomb"}

func (s *Server) welcomePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var keys, free, online []adminProv
	if u.IsAdmin {
		want := map[string]bool{}
		for _, k := range welcomeKeys {
			want[k] = true
		}
		for _, p := range s.adminProviderRows() {
			switch {
			case want[p.Key] && p.KeySetting != "":
				keys = append(keys, p)
			case p.KeySetting == "" && p.Local == "" && !p.Disabled:
				free = append(free, p)
			}
			// the sites that work without a key: turned on here, terms agreed
			if p.Terms != nil && p.Local == "" && !p.Required {
				online = append(online, p)
			}
		}
	}
	for _, x := range meta.ExtraSources() {
		if u.IsAdmin {
			online = append(online, adminProv{Key: x.Key, Name: x.Name, Types: x.Types, Terms: s.termsFor(x.Key), Disabled: s.adminOff(x.Key)})
		}
	}
	s.render(w, "welcome", s.page(r, "Set up GoTracker", "", map[string]any{
		"S": u.Settings, "RatingSystems": core.RatingSystems, "Keys": keys, "Free": free, "Online": online,
		"MediaRoots": s.Store.GetSetting("media_roots"), "YouTubeKey": s.Store.GetSetting("youtube_api_key") != "",
		"Done": s.Store.GetSetting("welcome_done:"+itoa(u.ID)) == "1",
	}))
}

// welcomePost: POST /welcome — step = prefs | look | providers | keys | done.
func (s *Server) welcomePost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	switch r.FormValue("step") {
	case "prefs", "look":
		st := u.Settings
		if r.Form.Has("rating_system") {
			st.RatingSystem = r.FormValue("rating_system")
			if v := r.FormValue("ui_language"); v == "" || T(v, "_name") != "_name" {
				st.Language = v
			}
			st.TitleLanguage = r.FormValue("title_language")
			st.MetaLanguage = strings.ToLower(strings.TrimSpace(r.FormValue("meta_language")))
			st.Region = strings.ToUpper(strings.TrimSpace(r.FormValue("region")))
			if len(st.Region) != 2 {
				st.Region = ""
			}
			st.DateFormat = r.FormValue("date_format")
		}
		if t := r.FormValue("theme"); t != "" {
			st.Theme = t
		}
		next := "/welcome#step-look"
		if r.FormValue("step") == "look" || r.Form.Has("types") {
			st.ShowAdult = r.FormValue("show_adult") == "on"
			visible := map[string]bool{}
			for _, v := range r.Form["types"] {
				visible[v] = true
			}
			st.HiddenTypes = nil
			for _, t := range core.AllTypes() {
				if !visible[string(t.Key)] {
					st.HiddenTypes = append(st.HiddenTypes, string(t.Key))
				}
			}
			if len(st.HiddenTypes) == len(core.AllTypes()) {
				st.HiddenTypes = nil
			}
			next = "/welcome#step-import"
			if u.IsAdmin {
				next = "/welcome#step-meta"
			}
		}
		_ = s.Store.SaveUserSettings(u.ID, st)
		redirectMsg(w, r, next, "Saved", "")
	case "providers":
		if !u.IsAdmin {
			redirect(w, r, "/welcome#step-import")
			return
		}
		pick := map[string]bool{}
		for _, k := range r.Form["provider"] {
			if k != "" {
				pick[k] = true
			}
		}
		agreed := r.FormValue("agree") == "1"
		if len(pick) > 0 && !agreed {
			redirectMsg(w, r, "/welcome#step-meta", "", "Tick “I agree” to turn those sites on: each one's terms apply to how its data is used.")
			return
		}
		n := 0
		for _, k := range s.siteKeys() {
			if !pick[k] || s.termsFor(k) == nil {
				continue
			}
			if s.mayTurnOn(0, k, agreed) {
				_ = s.Store.SetSetting("provider_disabled_"+k, "0")
				n++
			}
		}
		msg := fmt.Sprintf("%d %s turned on", n, plural(n, "site", "sites"))
		if n == 0 {
			msg = "No metadata site is on: entries can still be typed in yourself, and sites can be turned on any time under Data Providers"
		}
		redirectMsg(w, r, "/welcome#step-keys", msg, "")
	case "keys":
		if !u.IsAdmin {
			redirect(w, r, "/welcome#step-import")
			return
		}
		// only the boxes on this page change; every other setting stays.
		// A site given a key is turned on when its terms are agreed to.
		agreed := r.FormValue("agree_keys") == "1"
		var waiting []string
		for _, p := range s.Reg.All() {
			if k := p.KeySetting(); k != "" && r.Form.Has(k) {
				if v := strings.TrimSpace(r.FormValue(k)); v != "" {
					_ = s.Store.SetSetting(k, v)
					if s.adminOff(p.Key()) {
						if s.mayTurnOn(0, p.Key(), agreed) {
							_ = s.Store.SetSetting("provider_disabled_"+p.Key(), "0")
						} else {
							waiting = append(waiting, p.Name())
						}
					}
				}
			}
			if x, ok := p.(interface{ ExtraKeys() []string }); ok {
				for _, k := range x.ExtraKeys() {
					if v := strings.TrimSpace(r.FormValue(k)); r.Form.Has(k) && v != "" {
						_ = s.Store.SetSetting(k, v)
					}
				}
			}
		}
		if v := strings.TrimSpace(r.FormValue("youtube_api_key")); v != "" {
			_ = s.Store.SetSetting("youtube_api_key", v)
		}
		if r.Form.Has("media_roots") {
			var roots []string
			for _, l := range strings.Split(r.FormValue("media_roots"), "\n") {
				if l = strings.TrimSpace(l); l != "" {
					if abs, err := core.CleanAbs(l); err == nil {
						roots = append(roots, abs)
					}
				}
			}
			_ = s.Store.SetSetting("media_roots", strings.Join(roots, "\n"))
		}
		if len(waiting) > 0 {
			redirectMsg(w, r, "/welcome#step-keys", "Keys saved", "Still off until you agree to their terms: "+strings.Join(waiting, ", ")+". Tick “I agree” and save again.")
			return
		}
		redirectMsg(w, r, "/welcome#step-import", "Saved", "")
	default:
		_ = s.Store.SetSetting("welcome_done:"+itoa(u.ID), "1")
		redirectMsg(w, r, "/", "All set. Search for something to add, or open a library from the sidebar.", "")
	}
}
