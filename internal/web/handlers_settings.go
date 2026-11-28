package web

import (
	"net/http"
	"strings"

	"gotracker/internal/core"
)

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	newTok := ""
	if c, err := r.Cookie("gt_newtoken"); err == nil {
		newTok = c.Value
		http.SetCookie(w, &http.Cookie{Name: "gt_newtoken", Value: "", Path: "/settings", MaxAge: -1, HttpOnly: true})
	}
	vOn, vUnlocked := s.Store.VaultState(u.ID)
	data := map[string]any{"VaultOn": vOn, "VaultUnlocked": vUnlocked, "S": u.Settings, "RatingSystems": core.RatingSystems, "Tokens": s.Store.ListAPITokens(u.ID), "NewToken": newTok,
		"Sections": core.HomeSectionNames}
	s.render(w, "settings", s.page(r, "Settings", "settings", data))
}

func (s *Server) settingsPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.RatingSystem = r.FormValue("rating_system")
	st.ShowAdult = r.FormValue("show_adult") == "on"
	st.BlurAdult = r.FormValue("blur_adult") == "on"
	st.TitleLanguage = r.FormValue("title_language")
	st.DefaultView = r.FormValue("default_view")
	st.CardSize = r.FormValue("card_size")
	if a := strings.TrimSpace(r.FormValue("accent")); strings.HasPrefix(a, "#") && len(a) == 7 {
		st.Accent = a
	}
	st.WeekStart = formInt(r, "week_start")
	st.AutoSyncHours = formInt(r, "auto_sync_hours")
	r.ParseForm()
	st.HiddenTypes = nil
	visible := map[string]bool{}
	for _, v := range r.Form["types"] {
		visible[v] = true
	}
	for _, t := range core.Types {
		if !visible[string(t.Key)] {
			st.HiddenTypes = append(st.HiddenTypes, string(t.Key))
		}
	}
	if len(st.HiddenTypes) == len(core.Types) {
		st.HiddenTypes = nil
	}
	s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings", "Preferences saved", "")
}

func (s *Server) settingsHome(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	r.ParseForm()
	order := r.Form["order"]
	enabled := map[string]bool{}
	for _, k := range r.Form["enabled"] {
		enabled[k] = true
	}
	var home []core.HomeSection
	seen := map[string]bool{}
	for _, k := range order {
		if _, ok := core.HomeSectionNames[k]; ok && !seen[k] {
			seen[k] = true
			home = append(home, core.HomeSection{Key: k, Enabled: enabled[k]})
		}
	}
	if r.FormValue("reset") == "1" {
		home = core.DefaultHomeSections()
	}
	st.Home = home
	s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings#home", "Home layout saved", "")
}

func (s *Server) settingsPassword(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if _, err := s.Store.Authenticate(u.Username, r.FormValue("current")); err != nil {
		redirectMsg(w, r, "/settings#account", "", "Current password is wrong")
		return
	}
	if r.FormValue("password") != r.FormValue("password2") {
		redirectMsg(w, r, "/settings#account", "", "New passwords do not match")
		return
	}
	if err := s.Store.ChangeVaultPassword(u.ID, r.FormValue("password")); err != nil {
		redirectMsg(w, r, "/settings#account", "", err.Error())
		return
	}
	if err := s.Store.SetPassword(u.ID, r.FormValue("password")); err != nil {
		redirectMsg(w, r, "/settings#account", "", err.Error())
		return
	}
	s.setSession(w, r, u)
	redirectMsg(w, r, "/settings#account", "Password changed — other sessions were signed out.", "")
}

func (s *Server) tokenCreate(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	tok, err := s.Store.CreateAPIToken(u.ID, r.FormValue("name"))
	if err != nil {
		redirectMsg(w, r, "/settings#api", "", err.Error())
		return
	}
	// Shown once via a short-lived HttpOnly cookie (kept out of URLs/history).
	http.SetCookie(w, &http.Cookie{Name: "gt_newtoken", Value: tok, Path: "/settings", MaxAge: 120, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	redirect(w, r, "/settings#api")
}

func (s *Server) tokenDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.Store.DeleteAPIToken(u.ID, pathID(r, "id"))
	redirectMsg(w, r, "/settings#api", "Token revoked", "")
}

func (s *Server) apiDocsPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "apidocs", s.page(r, "API", "settings", map[string]any{"Host": r.Host}))
}

// settingsVault enables, disables, unlocks or locks the user's private vault.
func (s *Server) settingsVault(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	pw := r.FormValue("password")
	var err error
	msg := ""
	switch r.FormValue("action") {
	case "enable":
		if r.FormValue("understand") != "on" {
			redirectMsg(w, r, "/settings#privacy", "", "Tick the box to confirm you understand the data cannot be recovered without your password.")
			return
		}
		err, msg = s.Store.EnableVault(u.ID, pw), "Vault enabled — your notes, tags and linked-account tokens are now encrypted."
	case "disable":
		err, msg = s.Store.DisableVault(u.ID, pw), "Vault disabled — your data was decrypted."
	case "unlock":
		err, msg = s.Store.UnlockVault(u.ID, pw), "Vault unlocked."
	case "lock":
		s.Store.LockVault(u.ID)
		msg = "Vault locked."
	}
	if err != nil {
		redirectMsg(w, r, "/settings#privacy", "", err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Detail: "vault: " + r.FormValue("action")})
	redirectMsg(w, r, "/settings#privacy", msg, "")
}
