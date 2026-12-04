package web

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// userProvider is one row of Settings → Metadata providers.
type userProvider struct {
	Key, Name, Notice string
	Types             []core.MediaType
	On, AdminOff      bool
	Keys              []userProviderKey
}

type userProviderKey struct {
	Name, Value string
	ServerHasIt bool
}

// userProviders lists every metadata provider with this user's own choices.
func (s *Server) userProviders(u *core.User) []userProvider {
	var out []userProvider
	for _, p := range s.Reg.All() {
		up := userProvider{Key: p.Key(), Name: p.Name(), Notice: meta.Notice(p), Types: p.Types(), On: !u.Settings.ProviderOff[p.Key()],
			AdminOff: s.Store.GetSetting("provider_disabled_"+p.Key()) == "1"}
		var keys []string
		if k := p.KeySetting(); k != "" {
			keys = append(keys, k)
		}
		if x, ok := p.(interface{ ExtraKeys() []string }); ok {
			keys = append(keys, x.ExtraKeys()...)
		}
		for _, k := range keys {
			up.Keys = append(up.Keys, userProviderKey{Name: k, Value: u.Settings.ProviderKeys[k], ServerHasIt: s.Store.GetSetting(k) != ""})
		}
		out = append(out, up)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// settingsProviders saves which metadata providers this user uses, and their own keys.
func (s *Server) settingsProviders(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	off, keys := map[string]bool{}, map[string]string{}
	for _, p := range s.userProviders(u) {
		if r.FormValue("on_"+p.Key) != "on" {
			off[p.Key] = true
		}
		for _, k := range p.Keys {
			if v := strings.TrimSpace(r.FormValue("key_" + k.Name)); v != "" {
				keys[k.Name] = v
			}
		}
	}
	for _, x := range meta.ExtraSources("") {
		if r.FormValue("on_"+x.Key) != "on" {
			off[x.Key] = true
		}
	}
	st.ProviderOff, st.ProviderKeys = off, keys
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/data#mymeta", "Metadata providers saved", "")
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	newTok := takeOnce("token|" + sessionKey(r))
	vOn, vUnlocked := s.Store.VaultState(u.ID)
	data := map[string]any{"TwoFA": s.settings2FAData(u, r), "VaultOn": vOn, "VaultUnlocked": vUnlocked, "S": u.Settings, "RatingSystems": core.RatingSystems, "Tokens": s.Store.ListAPITokens(u.ID), "NewToken": newTok,
		"Sections": core.HomeSectionNames, "Providers": s.userProviders(u), "Extra": meta.ExtraSources(""), "TabOrder": tabOrderRows(u.Settings),
		"TrailerRows": trailerRows(u.Settings), "YouTubeKey": s.Store.GetSetting("youtube_api_key") != ""}
	s.render(w, "settings", s.page(r, "Settings", "settings", data))
}

func (s *Server) settingsPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.RatingSystem = r.FormValue("rating_system")
	st.ShowAdult = r.FormValue("show_adult") == "on"
	st.NoRatingCompare = r.FormValue("rating_compare") != "on"
	st.NoMeanGrade = r.FormValue("mean_grade") != "on"
	st.NoBadges = r.FormValue("badges") != "on"
	st.BlurAdult = r.FormValue("blur_adult") == "on"
	st.TitleLanguage = r.FormValue("title_language")
	st.NameLanguage = r.FormValue("name_language")
	if v := r.FormValue("ui_language"); v == "" || T(v, "_name") != "_name" {
		st.Language = v
	}
	st.EpisodeRatings = r.FormValue("episode_ratings") == "on"
	st.AlwaysShowTracker = r.FormValue("always_tracker") == "on"
	st.AdvancedScoring = r.FormValue("advanced_scoring") == "on"
	st.AutoOverall = r.FormValue("auto_overall") == "on"
	if _, ok := r.Form["score_categories"]; ok {
		var cats []string
		for _, l := range strings.Split(r.FormValue("score_categories"), "\n") {
			if l = strings.TrimSpace(l); l != "" && len(cats) < 10 {
				cats = append(cats, l)
			}
		}
		st.ScoreCategories = cats
	}
	if c := strings.ToUpper(strings.TrimSpace(r.FormValue("currency"))); len(c) == 3 {
		st.Currency = c
	}
	st.DefaultView = r.FormValue("default_view")
	switch st.DefaultView {
	case "grid", "large", "wall", "detail", "list", "mal":
	default:
		st.DefaultView = "grid"
	}
	st.CardSize = r.FormValue("card_size")
	if a := strings.TrimSpace(r.FormValue("accent")); strings.HasPrefix(a, "#") && len(a) == 7 {
		st.Accent = a
	}
	st.WeekStart = formInt(r, "week_start")
	if st.WeekStart < 0 || st.WeekStart > 6 {
		st.WeekStart = 1
	}
	turnedOnDigital := false
	if r.Form.Has("date_format") {
		on := r.FormValue("auto_digital_copy") == "on"
		turnedOnDigital = on && !st.AutoDigitalCopy
		st.AutoDigitalCopy = on
		st.SearchLibrary = r.FormValue("search_library") == "on"
		st.PrivateSearch = r.FormValue("private_search") == "on"
		st.NotifyOff = r.FormValue("notify") != "on"
		st.NotifyMute = map[string]bool{}
		for _, k := range notifyKinds {
			if r.FormValue("notify_"+k.Key) != "on" {
				st.NotifyMute[k.Key] = true
			}
		}
		if d := formInt(r, "notify_days"); d >= 1 && d <= 60 {
			st.NotifyDays = d
		}
		switch v := r.FormValue("date_on_status"); v {
		case "", "keep", "today":
			st.DateOnStatus = v
		}
		st.DateFormat = r.FormValue("date_format")
		st.Clock24 = r.FormValue("clock24") == "on"
		st.MetaLanguage = strings.ToLower(strings.TrimSpace(r.FormValue("meta_language")))
		st.Region = strings.ToUpper(strings.TrimSpace(r.FormValue("region")))
		if len(st.Region) != 2 {
			st.Region = ""
		}
	}
	if r.Form.Has("auto_sync_hours") {
		st.AutoSyncHours = formInt(r, "auto_sync_hours")
	}
	_ = r.ParseForm()
	st.HiddenTypes = nil
	visible := map[string]bool{}
	for _, v := range r.Form["types"] {
		visible[v] = true
	}
	for _, t := range core.AllTypes() {
		if !visible[string(t.Key)] {
			st.HiddenTypes = append(st.HiddenTypes, string(t.Key))
		}
	}
	if len(st.HiddenTypes) == len(core.AllTypes()) {
		st.HiddenTypes = nil
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	if turnedOnDigital { // look through the library once now
		u.Settings = st
		s.Jobs.Start(u.ID, "Add Digital copies for complete local files", func(ctx context.Context, j *core.Job) error {
			j.Logf("Added a Digital copy to %d entries", s.digitalCopyPass(u))
			return nil
		})
	}
	redirectMsg(w, r, "/settings", "Preferences saved", "")
}

func (s *Server) settingsHome(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	_ = r.ParseForm()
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
			home = append(home, core.HomeSection{Key: k, Enabled: enabled[k], Type: core.MediaType(r.FormValue("type_" + k)),
				Limit: formInt(r, "limit_"+k), Title: strings.TrimSpace(r.FormValue("title_" + k))})
		}
	}
	if r.FormValue("reset") == "1" {
		home = core.DefaultHomeSections()
	}
	st.Home = home
	_ = s.Store.SaveUserSettings(u.ID, st)
	if back := r.FormValue("back"); back == "home" {
		redirectMsg(w, r, "/", "Home layout saved", "")
		return
	}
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
	_ = s.setSession(w, r, u)
	redirectMsg(w, r, "/settings#account", "Password changed — other sessions were signed out.", "")
}

func (s *Server) tokenCreate(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	tok, err := s.Store.CreateAPIToken(u.ID, r.FormValue("name"))
	if err != nil {
		redirectMsg(w, r, "/settings#api", "", err.Error())
		return
	}
	// shown once on the next page load, kept in memory for this session only
	// (never in a URL, the history or a cookie)
	putOnce("token|"+sessionKey(r), tok, 2*time.Minute)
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

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// settingsStatuses saves renamed/re-coloured statuses and custom statuses.
// settingsGuide saves what each score means (shown next to the score when rating).
func (s *Server) settingsGuide(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	g := map[string]string{}
	for _, k := range core.GetRatingSystem(u.Settings.RatingSystem).GuideKeys() {
		if v := strings.TrimSpace(r.FormValue("g_" + k)); v != "" {
			if len(v) > 2000 {
				v = v[:2000]
			}
			g[k] = v
		}
	}
	// keep descriptions written for another rating system
	for k, v := range st.ScoreGuide {
		if _, seen := g[k]; !seen && r.Form["g_"+k] == nil {
			g[k] = v
		}
	}
	st.ScoreGuide = g
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings#guide", "Rating guide saved", "")
}

func (s *Server) settingsStatuses(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	_ = r.ParseForm()
	st.StatusLabels, st.StatusColors = map[string]string{}, map[string]string{}
	for _, x := range core.Statuses {
		if v := strings.TrimSpace(r.FormValue("label_" + string(x))); v != "" {
			st.StatusLabels[string(x)] = v
		}
		if v := r.FormValue("color_" + string(x)); strings.HasPrefix(v, "#") && len(v) == 7 && !strings.EqualFold(v, core.DefaultStatusColors[string(x)]) {
			st.StatusColors[string(x)] = v
		}
	}
	var custom []core.CustomStatus
	labels, bases, colors, keys := r.Form["cs_label"], r.Form["cs_base"], r.Form["cs_color"], r.Form["cs_key"]
	for i := range labels {
		l := strings.TrimSpace(labels[i])
		if l == "" || i >= len(bases) {
			continue
		}
		key := ""
		if i < len(keys) {
			key = keys[i]
		}
		if key == "" {
			key = slug(l)
		}
		c := core.CustomStatus{Key: key, Label: l, Base: core.Status(bases[i])}
		if i < len(colors) {
			c.Color = colors[i]
		}
		if validStatus(c.Base) && c.Key != "" {
			custom = append(custom, c)
		}
	}
	st.CustomStatuses = custom
	if order := r.Form["tab_order"]; len(order) > 0 {
		st.TabOrder = order
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings#statuses", "Statuses saved", "")
}

func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// settingsLanguage switches the interface language from the user menu.
func (s *Server) settingsLanguage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	if v := r.FormValue("lang"); v == "" || v == "en" || T(v, "_name") != "_name" {
		if v == "en" {
			v = ""
		}
		st.Language = v
		_ = s.Store.SaveUserSettings(u.ID, st)
	}
	redirect(w, r, r.FormValue("back"))
}

// providerTest checks one metadata provider with this user's own keys.
func (s *Server) providerTest(w http.ResponseWriter, r *http.Request) {
	key := r.FormValue("key")
	if s.Store.GetSetting("provider_disabled_"+key) == "1" {
		writeJSON(w, 200, meta.TestResult{Message: "turned off by an admin"})
		return
	}
	writeJSON(w, 200, s.Reg.TestProvider(meta.WithOnly(r.Context(), nil), key))
}

// adminProviderTest checks a provider with the server-wide keys.
func (s *Server) adminProviderTest(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Reg.TestProviderPath(meta.WithUser(r.Context(), nil, nil), r.FormValue("key"), r.FormValue("path")))
}

// settingsDeleteLibrary removes every entry of one media type from the user's
// library (e.g. all TV shows). A database backup is written first, and the
// user must type the library's name to confirm.
func (s *Server) settingsDeleteLibrary(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.FormValue("type"))
	info := t.Info()
	back := "/settings#deletelib"
	if r.FormValue("back") == "library" && t.Valid() {
		back = "/library/" + string(t)
	}
	if info.Key == "" || info.Key != t {
		redirectMsg(w, r, back, "", "Choose a library")
		return
	}
	if !strings.EqualFold(strings.TrimSpace(r.FormValue("confirm")), info.Name) {
		redirectMsg(w, r, back, "", "Type “"+info.Name+"” to confirm — nothing was deleted")
		return
	}
	entries, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t})
	if err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	if len(entries) == 0 {
		redirectMsg(w, r, back, "Your "+info.Name+" library is already empty", "")
		return
	}
	if _, err := s.Store.Backup("before-delete-" + string(t)); err != nil {
		redirectMsg(w, r, back, "", "Could not make a backup first, so nothing was deleted: "+err.Error())
		return
	}
	n := 0
	for _, e := range entries {
		if s.Store.DeleteEntryBy(u.ID, e.ID, "settings") == nil {
			n++
		}
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "delete", Source: "settings", MediaType: t, Detail: fmt.Sprintf("Deleted the %s library (%d entries)", info.Name, n)})
	redirectMsg(w, r, back, fmt.Sprintf("Deleted %d %s. A backup was saved first (Admin → Database).", n, strings.ToLower(info.Name)), "")
}
