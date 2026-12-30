package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// userProvider is one row of Data Providers → My metadata.
type userProvider struct {
	Key, Name, Notice string
	KeyURL            string // where to get a key
	Local             bool   // reads a folder or file on this computer (set up by an admin)
	Types             []core.MediaType
	On, AdminOff      bool
	Keys              []userProviderKey
	Terms             *dataService // its terms, agreed to before turning it on
	Agreed            bool         // ...which this account already did
}

type userProviderKey struct {
	Name, Value string
	ServerHasIt bool
}

// adminOff: the server has the provider switched off, by an admin or because
// it starts off (unofficial sources) and no admin has turned it on.
func (s *Server) adminOff(key string) bool { return !s.Reg.SiteOn(key) }

// userProviders lists every metadata provider with this user's own choices.
func (s *Server) userProviders(u *core.User) []userProvider {
	var out []userProvider
	for _, p := range s.Reg.All() {
		up := userProvider{Key: p.Key(), Name: p.Name(), Notice: meta.Notice(p), Types: p.Types(), On: !u.Settings.ProviderOff[p.Key()],
			AdminOff: s.adminOff(p.Key())}
		up.KeyURL = providerKeyURL[p.Key()]
		if up.Terms = s.termsFor(p.Key()); up.Terms != nil {
			up.Agreed = s.Store.GetSetting(termsAgreedKey(u.ID, p.Key())) != ""
		}
		var keys []string
		if x, ok := p.(interface{ PathSetting() string }); ok && x.PathSetting() != "" {
			up.Local = true // its "key" is a path an admin sets under This computer
		} else {
			if k := p.KeySetting(); k != "" {
				keys = append(keys, k)
			}
			if x, ok := p.(interface{ ExtraKeys() []string }); ok {
				keys = append(keys, x.ExtraKeys()...)
			}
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
	for k, v := range st.ProviderOff { // Other lookups has switches of its own
		if s.Reg.Get(k) == nil {
			off[k] = v
		}
	}
	var refused []string
	for _, p := range s.userProviders(u) {
		if p.AdminOff {
			if !p.On { // its box can't be used: keep the choice for when it's back
				off[p.Key] = true
			}
		} else if r.FormValue("on_"+p.Key) != "on" {
			off[p.Key] = true
		} else if !p.On {
			// turning one on: its terms first
			if !s.mayTurnOn(u.ID, p.Key, r.FormValue("agree_"+p.Key) == "1") {
				off[p.Key] = true
				refused = append(refused, p.Name)
			}
		}
		if p.Local { // no personal path box any more: keep one set before
			if pr := s.Reg.Get(p.Key); pr != nil {
				if k := pr.KeySetting(); k != "" && st.ProviderKeys[k] != "" {
					keys[k] = st.ProviderKeys[k]
				}
			}
		}
		for _, k := range p.Keys {
			if v := strings.TrimSpace(r.FormValue("key_" + k.Name)); v != "" {
				keys[k.Name] = v
			}
		}
	}
	st.ProviderOff, st.ProviderKeys = off, keys
	_ = s.Store.SaveUserSettings(u.ID, st)
	s.loadSitesOff()
	if len(refused) > 0 {
		redirectMsg(w, r, "/data#mymeta", "Metadata providers saved", "Left off until you agree to their terms: "+strings.Join(refused, ", "))
		return
	}
	redirectMsg(w, r, "/data#mymeta", "Metadata providers saved", "")
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	newTok := takeOnce("token|" + sessionKey(r))
	vOn, vUnlocked := s.Store.VaultState(u.ID)
	data := map[string]any{"TwoFA": s.settings2FAData(u, r), "VaultOn": vOn, "VaultUnlocked": vUnlocked, "Hidden": s.hiddenFor(r), "S": u.Settings, "RatingSystems": core.RatingSystems, "Tokens": s.Store.ListAPITokens(u.ID), "NewToken": newTok,
		"Sections": core.HomeSectionNames, "Providers": s.userProviders(u), "TabOrder": tabOrderRows(u.Settings), "BarOrder": statusBarRows(u.Settings),
		"TrailerRows": trailerRows(u.Settings), "YouTubeKey": s.Store.GetSetting("youtube_api_key") != "", "Services": dataServices,
		"Devices": s.Store.ListSessions(u.ID), "Reading": s.readingData(u, r), "ThisDevice": core.SessionID(s.sessionToken(r)), "SignIns": s.Store.SignIns(u.ID, 15)}
	s.render(w, "settings", s.page(r, "Settings", "settings", data))
}

func (s *Server) settingsPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	_ = r.ParseForm()
	// each Settings form says which part it is (Preferences, Scoring, Privacy,
	// Inventory), so saving one never resets the settings of another
	parts := map[string]bool{}
	for _, v := range r.Form["part"] {
		parts[v] = true
	}
	all := len(parts) == 0
	back := "/settings"
	if parts["prefs"] || all {
		st.TitleLanguage = r.FormValue("title_language")
		st.NameLanguage = r.FormValue("name_language")
		if v := r.FormValue("ui_language"); v == "" || hasLanguage(v) {
			st.Language = v
		}
		st.EpisodeRatings = r.FormValue("episode_ratings") == "on"
		st.AlwaysShowTracker = r.FormValue("always_tracker") == "on"
		if c := strings.ToUpper(strings.TrimSpace(r.FormValue("currency"))); len(c) == 3 {
			st.Currency = c
		}
		st.DefaultView = r.FormValue("default_view")
		switch st.DefaultView {
		case "grid", "large", "wall", "detail", "list", "mal", "theatre":
		default:
			st.DefaultView = "grid"
		}
		st.WeekStart = formInt(r, "week_start")
		if st.WeekStart < 0 || st.WeekStart > 6 {
			st.WeekStart = 1
		}
		if r.Form.Has("date_format") {
			st.SearchLibrary = r.FormValue("search_library") == "on"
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
			if d := formInt(r, "upcoming_days"); d >= 1 && d <= 730 {
				st.UpcomingDays = d
				s.resetUpcoming()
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
			if r.Form.Has("search_engine") {
				st.SearchEngine = r.FormValue("search_engine")
				if engineOf(st).Key != st.SearchEngine || st.SearchEngine == "google" {
					st.SearchEngine = ""
				}
			}
		}
	}
	if parts["reading"] || all {
		st.NoReadProgress = r.FormValue("read_progress") != "on"
	}
	if parts["scoring"] || all {
		st.RatingSystem = r.FormValue("rating_system")
		st.NoRatingCompare = r.FormValue("rating_compare") != "on"
		st.NoMeanGrade = r.FormValue("mean_grade") != "on"
		st.NoBadges = r.FormValue("badges") != "on"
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
		back = "/settings#scoring"
	}
	if parts["content"] || all {
		st.ShowAdult = r.FormValue("show_adult") == "on"
		st.BlurAdult = r.FormValue("blur_adult") == "on"
		st.PrivateSearch = r.FormValue("private_search") == "on"
		back = "/settings#privacy"
	}
	turnedOnDigital := false
	if parts["inventory"] || all {
		on := r.FormValue("auto_digital_copy") == "on"
		turnedOnDigital = on && !st.AutoDigitalCopy
		st.AutoDigitalCopy = on
		back = "/settings#invtemplates"
	}
	if r.Form.Has("auto_sync_hours") {
		st.AutoSyncHours = formInt(r, "auto_sync_hours")
	}
	if all {
		setVisibleTypes(&st, r.Form["types"])
		back = "/settings"
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	if turnedOnDigital { // look through the library once now
		u.Settings = st
		s.Jobs.Start(u.ID, "Add Digital copies for complete local files", func(ctx context.Context, j *core.Job) error {
			j.Logf("Added a Digital copy to %d entries", s.digitalCopyPass(u))
			return nil
		})
	}
	if parts["prefs"] {
		back = "/settings"
	}
	redirectMsg(w, r, back, "Saved", "")
}

// setVisibleTypes stores which libraries show in the sidebar (all ticked or
// none ticked = all shown).
func setVisibleTypes(st *core.UserSettings, types []string) {
	st.HiddenTypes = nil
	visible := map[string]bool{}
	for _, v := range types {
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
}

// settingsPlayerFullscreen: POST /settings/player-fullscreen — the switch in
// the video player's settings ("on" = "1").
func (s *Server) settingsPlayerFullscreen(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.PlayerFullscreen = r.FormValue("on") == "1"
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "on": st.PlayerFullscreen})
}

// settingsPreviouslyOn: POST /settings/previously-on — "Don't show this
// again" on the player's "Previously on" card ("on" = "1" shows it).
func (s *Server) settingsPreviouslyOn(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.NoPreviouslyOn = r.FormValue("on") != "1"
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "on": !st.NoPreviouslyOn})
}

// settingsPlayerAutoSkip: POST /settings/player-auto-skip — the players'
// "Skip intros on their own" switch ("on" = "1"); with part=credits, the
// "Skip end credits on their own" one.
func (s *Server) settingsPlayerAutoSkip(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	on := r.FormValue("on") == "1"
	switch r.FormValue("part") {
	case "credits":
		st.CreditsAutoSkip = on
	case "ask": // the "Continue from…?" box
		st.NoResumeAsk = !on
	default:
		st.IntroAutoSkip = on
	}
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "on": on})
}

// settingsPlayerAutoNext: POST /settings/player-auto-next — the video
// player's "Play the next episode on its own" switch ("on" = "1").
func (s *Server) settingsPlayerAutoNext(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.PlayerNoAutoNext = r.FormValue("on") != "1"
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "on": !st.PlayerNoAutoNext})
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
			hs := core.HomeSection{Key: k, Enabled: enabled[k], Type: core.MediaType(r.FormValue("type_" + k)),
				Limit: formInt(r, "limit_"+k), Title: strings.TrimSpace(r.FormValue("title_" + k))}
			if w := r.FormValue("width_" + k); core.HomeWidths[w] > 0 {
				hs.Width = w
			}
			if k == "featured" {
				for _, m := range core.FeaturedModes {
					if m.Key == r.FormValue("mode_"+k) {
						hs.Mode = m.Key
					}
				}
				hs.No18 = r.FormValue("no18_"+k) == "1"
			}
			home = append(home, hs)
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
	st.QuickbarTint = r.FormValue("quickbar_tint") == "on"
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
	if order := r.Form["sbar_order"]; len(order) > 0 && len(order) <= 64 {
		st.StatusBarOrder = order
	}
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
	if v := r.FormValue("lang"); v == "" || v == "en" || hasLanguage(v) {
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
	if s.adminOff(key) {
		writeJSON(w, 200, meta.TestResult{Message: "off on this server: an admin can turn it on"})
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
	back := "/" // the form is on each library's own page
	if t.Valid() {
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

// providerKeyURL is where each site hands out the key GoTracker asks for.
var providerKeyURL = map[string]string{
	"mal":         "https://myanimelist.net/apiconfig",
	"tmdb":        "https://www.themoviedb.org/settings/api",
	"googlebooks": "https://console.cloud.google.com/apis/library/books.googleapis.com",
	"comicvine":   "https://comicvine.gamespot.com/api/",
	"bgg":         "https://boardgamegeek.com/applications",
	"igdb":        "https://dev.twitch.tv/console/apps",
	"tvdb":        "https://thetvdb.com/api-information",
	"hardcover":   "https://hardcover.app/account/api",
	"giantbomb":   "https://www.giantbomb.com/api/",
	"rawg":        "https://rawg.io/apidocs",
	"omdb":        "https://www.omdbapi.com/apikey.aspx",
	"listennotes": "https://www.listennotes.com/api/",
	"metron":      "https://metron.cloud/accounts/signup/",
	"spotify":     "https://developer.spotify.com/dashboard",
	"anidb":       "https://anidb.net/software/add",
	"trakt":       "https://trakt.tv/oauth/applications",
}

// keyLabel turns a setting name (tmdb_api_key, igdb_client_secret…) into a
// label people can read.
// i18n: text
func keyLabel(name string) string {
	for _, x := range []struct{ suffix, label string }{
		{"_client_secret", "Client secret"}, {"_client_id", "Client ID"}, {"_clientver", "Client version"}, {"_client", "Client name"},
		{"_api_key", "API key"}, {"_key", "API key"}, {"_token", "Token"}, {"_pin", "Subscriber PIN"},
		{"_username", "Username"}, {"_password", "Password"}, {"_region", "Region (e.g. co.uk)"},
	} {
		if strings.HasSuffix(name, x.suffix) {
			return x.label
		}
	}
	n := strings.ReplaceAll(name, "_", " ")
	if n != "" {
		n = strings.ToUpper(n[:1]) + n[1:]
	}
	return n
}

func (s *Server) settingsAppearance(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.Theme = r.FormValue("theme")
	st.FontSize = r.FormValue("font_size")
	if r.Form.Has("font_family") {
		st.FontFamily = ""
		if v := r.FormValue("font_family"); v == "custom" || fontGroupCSS(v) != "" {
			st.FontFamily = v
		}
		st.FontCustom = cleanFontList(r.FormValue("font_custom"))
	}
	st.Corners = r.FormValue("corners")
	st.CardSize = r.FormValue("card_size")
	if r.Form.Has("progress_style") {
		switch v := r.FormValue("progress_style"); v {
		case "", "stepped", "circle":
			st.ProgressStyle = v
		}
	}
	if a := strings.TrimSpace(r.FormValue("accent")); strings.HasPrefix(a, "#") && len(a) == 7 {
		st.Accent = a
	}
	st.Compact = r.FormValue("compact") == "on"
	st.HideAgeBadge = r.FormValue("show_age") != "on"
	st.HideScoreBadge = r.FormValue("show_score") != "on"
	st.HideStatusChip = r.FormValue("show_status") != "on"
	pick := func(field string, dst *string, ok ...string) { // a page design: one of ok, or the usual one
		if r.Form.Has(field) {
			*dst = ""
			if v := r.FormValue(field); slices.Contains(ok, v) {
				*dst = v
			}
		}
	}
	pick("entry_design", &st.EntryDesign, "a", "b")
	pick("library_design", &st.LibraryDesign, "b")
	pick("people_design", &st.PeopleDesign, "b", "c")
	pick("tag_design", &st.TagDesign, "a", "classic")
	if r.Form.Has("types_sent") { // Media types shown in the sidebar
		setVisibleTypes(&st, r.Form["types"])
		st.HideHiddenNav = r.FormValue("hide_hidden_nav") == "on"
		st.ShowEmptyTypes = r.FormValue("show_empty_types") == "on"
		st.AnimeSplit = r.FormValue("anime_split") == "on"
		st.SeasonsLibOff = r.FormValue("seasons_lib") != "on"
	}
	st.ReduceMotion = r.FormValue("reduce_motion") == "on"
	if r.Form.Has("start_view") {
		st.TVShowAll = r.FormValue("tv_show_all") == "on"
		switch v := r.FormValue("start_view"); v {
		case "pc", "tv":
			st.StartView = v
		default:
			st.StartView = ""
		}
	}
	st.ForceMotion = r.FormValue("force_motion") == "on"
	st.NoBlur = r.FormValue("no_blur") == "on"
	st.NoPageArt = r.FormValue("no_page_art") == "on"
	st.NoAnimHover = r.FormValue("no_anim_hover") == "on"
	st.NoAnimProgress = r.FormValue("no_anim_progress") == "on"
	st.NoAnimPage = r.FormValue("no_anim_page") == "on"
	st.NoAnimBack = r.FormValue("anim_back") != "on"
	st.BarStatic = r.FormValue("bar_follow") != "on"
	st.AnimTilt = r.FormValue("anim_tilt") == "on"
	st.NoAnimHoverProg = r.FormValue("anim_hover_prog") != "on"
	st.NoAnimShine = r.FormValue("anim_shine") != "on"
	st.NoAnimNavSlide = r.FormValue("anim_nav_slide") != "on"
	st.NavArt = r.FormValue("nav_art") == "on"
	switch v := r.FormValue("sidebar_pos"); v {
	case "left", "right", "top", "pill":
		st.SidebarPos = v
	}
	st.HighContrast = r.FormValue("high_contrast") == "on"
	st.LargeText = r.FormValue("large_text") == "on"
	st.BigTargets = r.FormValue("big_targets") == "on"
	st.AlwaysFocus = r.FormValue("always_focus") == "on"
	st.ReadableHover = r.FormValue("readable_hover") == "on"
	st.HoverPreviewOff = r.FormValue("hover_preview") != "on"
	st.EntryTabsFlat = r.FormValue("entry_tabs_pill") != "on"
	st.LibQuickOff = r.FormValue("lib_quick") != "on"
	if v := formInt(r, "cast_shown"); v > 0 {
		st.CastShown = min(v, core.MaxPeople)
	}
	if v := formInt(r, "staff_shown"); v > 0 {
		st.StaffShown = min(v, core.MaxPeople)
	}
	st.NowPlayingOff = r.FormValue("now_playing") != "on"
	st.SpoilerGuard = r.FormValue("spoiler_guard") == "on"
	st.OneClickWatched = r.FormValue("one_click_watched") == "on"
	switch v := r.FormValue("icon_set"); v {
	case "mono", "colour", "retro", "corporate", "thin", "bold", "duotone":
		st.IconSet = v
	}
	st.Banner = r.FormValue("banner") == "on"
	st.BannerFeatured = r.FormValue("banner_featured") == "on"
	if v, err := strconv.Atoi(r.FormValue("banner_opacity")); err == nil {
		st.BannerOpacity = clamp(v, 1, 100)
	}
	if v, err := strconv.Atoi(r.FormValue("banner_blur")); err == nil {
		st.BannerBlur = clamp(v, 0, 40)
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("banner_rotate")), 64); err == nil {
		if r.FormValue("banner_rotate_unit") == "min" {
			v *= 60
		}
		st.BannerRotate = clamp(int(v+0.5), 0, 24*3600)
		if st.BannerRotate > 0 && st.BannerRotate < 3 {
			st.BannerRotate = 3
		}
	} else if r.Form.Has("banner_rotate") {
		st.BannerRotate = 0
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	if r.FormValue("back") == "accessibility" {
		redirectMsg(w, r, "/settings#accessibility", "Accessibility saved", "")
		return
	}
	redirectMsg(w, r, "/settings#appearance", "Appearance saved", "")
}

func (s *Server) settingsApps(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.PlayerApp = strings.Trim(strings.TrimSpace(r.FormValue("player_app")), `"`)
	st.ReaderApp = strings.Trim(strings.TrimSpace(r.FormValue("reader_app")), `"`)
	st.MusicApp = strings.Trim(strings.TrimSpace(r.FormValue("music_app")), `"`)
	st.ComicApp = strings.Trim(strings.TrimSpace(r.FormValue("comic_app")), `"`)
	st.FileManagerApp = strings.Trim(strings.TrimSpace(r.FormValue("file_manager_app")), `"`)
	st.PlayerArgs = strings.TrimSpace(r.FormValue("player_args"))
	st.ReaderArgs = strings.TrimSpace(r.FormValue("reader_args"))
	if r.Form.Has("discs_set") {
		st.DiscsOff = r.FormValue("discs") != "on"
	}
	// say which paths don't exist, but save anyway (a drive may be unplugged)
	var missing []string
	for _, a := range []string{st.PlayerApp, st.MusicApp, st.ReaderApp, st.ComicApp, st.FileManagerApp} {
		if a == "" {
			continue
		}
		if abs, ok := localFile(a); !ok {
			missing = append(missing, a)
		} else if fi, err := os.Stat(abs); err != nil || fi.IsDir() {
			missing = append(missing, a)
		}
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	if len(missing) > 0 {
		redirectMsg(w, r, "/settings#apps", "", "Saved, but these programs weren't found: "+strings.Join(missing, ", "))
		return
	}
	redirectMsg(w, r, "/settings#apps", "Saved", "")
}

// settingsPlayback saves Settings → Previews & sounds: videos in hover
// previews and sound effects.
func (s *Server) settingsPlayback(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	// part=player (Video player) and part=previews (Previews & sounds) each
	// save only their own fields; no part saves both
	part := r.FormValue("part")
	back := "/settings#playback"
	if part == "player" {
		back = "/settings#player"
	}
	if part != "player" {
		st.HoverTrailer = r.FormValue("hover_trailer") == "on"
		switch v := r.FormValue("hover_start"); v {
		case "", "random", "resume":
			st.HoverStart = v
		}
		if v, err := strconv.Atoi(r.FormValue("trailer_volume")); err == nil {
			st.TrailerVolume = clamp(v, 0, 100)
		}
		st.Sounds = r.FormValue("sounds") == "on"
		st.SoundsTVOnly = r.FormValue("sounds_tv_only") == "on"
		if v, err := strconv.Atoi(r.FormValue("sound_volume")); err == nil {
			st.SoundVolume = clamp(v, 1, 100)
		}
		switch v := r.FormValue("trailer_search"); v {
		case "", "youtube", "niconico", "sites":
			st.TrailerSearch = v
		}
		suf := map[string]string{}
		for _, t := range core.AllTypes() {
			if v := strings.TrimSpace(r.FormValue("suffix_" + string(t.Key))); v != "" && len(v) <= 60 {
				suf[string(t.Key)] = v
			}
		}
		st.TrailerSuffix = suf
		switch v := r.FormValue("entry_video"); v {
		case "", "side":
			st.EntryVideo = v
		}
		switch v := r.FormValue("entry_video_local"); v {
		case "", "side", "off":
			st.EntryVideoLocal = v
		}
		switch v := r.FormValue("entry_video_starts"); v {
		case "local", "click":
			st.EntryVideoStarts = v
		default:
			st.EntryVideoStarts = "auto"
		}
		st.EntryVideoClick = false
		if v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("entry_video_start")), 64); err == nil {
			switch secs := int(v*60 + 0.5); {
			case secs <= 0:
				st.EntryVideoStart = -1 // the beginning
			default:
				st.EntryVideoStart = min(secs, 6*3600)
			}
		}
	}
	if part != "previews" {
		// the video player
		st.PlayerFullscreen = r.FormValue("player_fullscreen") == "on"
		st.NoPreviouslyOn = r.FormValue("previously_on") != "on"
		st.PlayerAmbient = r.FormValue("player_ambient") == "on"
		st.PlayerBest = r.FormValue("player_best") == "on"
		st.PlayerResume = r.FormValue("player_resume") == "on"
		st.NoResumeAsk = r.FormValue("resume_ask") != "on"
		st.MarkSkips = r.FormValue("mark_skips") == "on"
		switch v := r.FormValue("player_subs"); v {
		case "", "on", "off":
			st.PlayerSubs = v
		}
		if v := strings.TrimSpace(r.FormValue("player_sub_lang")); len(v) <= 40 {
			st.PlayerSubLang = v
		}
		switch v := r.FormValue("player_fit"); v {
		case "", "contain", "cover", "fill":
			st.PlayerFit = v
		}
		if v, err := strconv.Atoi(r.FormValue("player_skip")); err == nil {
			st.PlayerSkip = clamp(v, 0, 600)
			st.IntroDetectOff = r.FormValue("intro_detect") != "on"
			st.IntroAutoSkip = r.FormValue("intro_auto") == "on"
			st.CreditsAutoSkip = r.FormValue("credits_auto") == "on"
			if v := strings.TrimSpace(r.FormValue("skip_lead")); v != "" {
				if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 30 {
					st.SkipLead, st.SkipLeadSet = n, true
				}
			}
			st.PlayerNoAutoNext = r.FormValue("player_auto_next") != "on"
		}
	}
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	redirectMsg(w, r, back, "Saved", "")
}

// settingsDateMode remembers the answer to "it already has a start / finish
// date" (POST /settings/date-mode, from the "Always do this" box).
func (s *Server) settingsDateMode(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	switch v := r.FormValue("mode"); v {
	case "", "keep", "today":
		st.DateOnStatus = v
	default:
		writeJSON(w, 400, map[string]string{"error": "unknown choice"})
		return
	}
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": "saved"})
}

// settingsTrailers: POST /settings/trailers — agree to YouTube / Niconico
// players loading (agree=1, which also turns the entry-page trailer on),
// withdraw it (withdraw=1), or hide the box that asks (hide=1).
func (s *Server) settingsTrailers(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	msg := "Saved"
	switch {
	case r.FormValue("agree") == "1":
		st.TrailersAgreed = time.Now().UTC().Format(time.RFC3339)
		st.TrailerAskHidden = false
		if r.FormValue("on") == "1" && st.EntryVideo == "" {
			st.EntryVideo = "side"
		}
		msg = "Trailers are on"
	case r.FormValue("withdraw") == "1":
		st.TrailersAgreed = ""
		msg = "Trailers are off: nothing loads from YouTube or Niconico"
	case r.FormValue("hide") == "1":
		st.TrailerAskHidden = true
		msg = "Hidden — turn trailers on any time in Settings → Previews & sounds"
	default:
		writeJSON(w, 400, map[string]string{"error": "unknown choice"})
		return
	}
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": msg})
}

// settingsPlayerPrefs: POST /settings/player-prefs — the players' own choices
// (subtitle style…), sent as "prefs": a JSON object of key → value, null to
// forget one. Only the keys in core.PlayerPrefKeys are kept.
func (s *Server) settingsPlayerPrefs(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var in map[string]*string
	if err := json.Unmarshal([]byte(r.FormValue("prefs")), &in); err != nil {
		writeJSON(w, 400, map[string]any{"error": "prefs must be a JSON object"})
		return
	}
	st := u.Settings
	next := map[string]string{}
	for k, v := range st.PlayerPrefs {
		next[k] = v
	}
	for _, k := range core.PlayerPrefKeys {
		v, ok := in[k]
		switch {
		case !ok:
		case v == nil:
			delete(next, k)
		case len(*v) <= 4000:
			next[k] = *v
		}
	}
	st.PlayerPrefs = next
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
