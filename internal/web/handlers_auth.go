package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

func (s *Server) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" || o == "null" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

// setupMu makes first-time setup run one request at a time.
var setupMu sync.Mutex

func (s *Server) setupPage(w http.ResponseWriter, r *http.Request) {
	if s.Store.UserCount() > 0 {
		redirect(w, r, "/login")
		return
	}
	p := s.page(r, "Welcome to GoTracker", "", map[string]any{"Services": dataServices, "License": strings.TrimSpace(LicenseText)})
	p.Bare = true
	s.render(w, "setup", p)
}

func (s *Server) setupPost(w http.ResponseWriter, r *http.Request) {
	// one at a time: two first-setup forms sent at once mustn't both make an admin
	setupMu.Lock()
	defer setupMu.Unlock()
	if s.Store.UserCount() > 0 || !s.sameOrigin(r) {
		redirect(w, r, "/login")
		return
	}
	if r.FormValue("accept_license") != "on" {
		redirectMsg(w, r, "/setup", "", "Accept GoTracker's licence to set it up.")
		return
	}
	if r.FormValue("password") != r.FormValue("password2") {
		redirectMsg(w, r, "/setup", "", "Passwords do not match")
		return
	}
	encrypt := r.FormValue("encrypt_db") == "on"
	pass := r.FormValue("passphrase")
	if encrypt {
		switch {
		case len(pass) < 8:
			redirectMsg(w, r, "/setup", "", "The database passphrase needs at least 8 characters.")
			return
		case pass != r.FormValue("passphrase2"):
			redirectMsg(w, r, "/setup", "", "The two database passphrases don't match.")
			return
		case s.Restart == nil:
			redirectMsg(w, r, "/setup", "", "This build can't restart itself, so the database can't be encrypted here; do it later in Admin → Encryption.")
			return
		}
	}
	u, err := s.Store.CreateUser(r.FormValue("username"), r.FormValue("password"), true)
	if err != nil {
		redirectMsg(w, r, "/setup", "", err.Error())
		return
	}
	s.licenceAccepted()
	// a new GoTracker sends nothing to metadata sites until the admin turns
	// them on (and agrees to their terms): Set up → step 2
	for _, k := range s.siteKeys() {
		if s.termsFor(k) != nil && s.Store.GetSetting(termsAgreedKey(0, k)) == "" {
			_ = s.Store.SetSetting("provider_disabled_"+k, "1")
		}
	}
	if r.FormValue("vault") == "on" {
		_ = s.Store.EnableVault(u.ID, r.FormValue("password"))
	}
	_ = s.setSession(w, r, u)
	if encrypt { // whole-database encryption, as Admin → Encryption does it
		s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "system", Detail: "turned on whole-database encryption"})
		if err := s.Store.EncryptDatabase(pass, true); err != nil {
			redirectMsg(w, r, "/welcome", "Account created.", "The database couldn't be encrypted ("+err.Error()+"); try again in Admin → Encryption.")
			return
		}
		pendingPassMu.Lock()
		pendingPass = pass
		pendingPassMu.Unlock()
		s.restartPage(w, r, "Account created and the database is encrypted. GoTracker restarts and unlocks it this once; from now on it asks for the passphrase every time it starts.")
		return
	}
	redirectMsg(w, r, "/welcome", "Account created. A few quick choices first (each one can be skipped).", "")
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if s.Store.UserCount() == 0 {
		redirect(w, r, "/setup")
		return
	}
	remember := "30d"
	if c, err := r.Cookie("gt_remember"); err == nil {
		if _, ok := rememberTTL(c.Value); ok || c.Value == "browser" {
			remember = c.Value
		}
	}
	p := s.page(r, "Sign in", "", map[string]any{"Next": r.URL.Query().Get("next"), "Remember": remember})
	p.Bare = true
	s.render(w, "login", p)
}

// tooManyFails: 10 failures for one key (an address + a name) in 15 minutes,
// or 30 from one address whatever names it tries (guessing many accounts).
func (s *Server) tooManyFails(key string) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	return s.failsIn(key) >= 10 || s.failsIn(ipOf(key)) >= 30
}

// failsIn counts a key's recent failures, forgetting old ones (and the key
// itself when none are left, so the list can't grow without end).
func (s *Server) failsIn(key string) int {
	cut := time.Now().Add(-15 * time.Minute)
	var keep []time.Time
	for _, t := range s.loginFails[key] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(s.loginFails, key)
		return 0
	}
	s.loginFails[key] = keep
	return len(keep)
}

// ipOf is the address part of a fail key ("2fa|addr|id", "register|addr", "addr|name").
func ipOf(key string) string {
	parts := strings.Split(key, "|")
	if len(parts) > 1 && (parts[0] == "2fa" || parts[0] == "register") {
		return "ip|" + parts[1]
	}
	return "ip|" + parts[0]
}

func (s *Server) recordFail(key string) {
	s.loginMu.Lock()
	now := time.Now()
	s.loginFails[key] = append(s.loginFails[key], now)
	s.loginFails[ipOf(key)] = append(s.loginFails[ipOf(key)], now)
	// now and then, drop every key with nothing recent
	if len(s.loginFails) > 10000 {
		for k := range s.loginFails {
			s.failsIn(k)
		}
	}
	s.loginMu.Unlock()
}

func clientIP(r *http.Request) string {
	h := r.RemoteAddr
	if i := strings.LastIndex(h, ":"); i > 0 {
		h = h[:i]
	}
	return h
}

func (s *Server) loginPost(w http.ResponseWriter, r *http.Request) {
	next := localPath(r.FormValue("next"))
	if !s.sameOrigin(r) {
		http.Error(w, "bad origin", 403)
		return
	}
	key := clientIP(r) + "|" + strings.ToLower(r.FormValue("username"))
	if s.tooManyFails(key) {
		redirectMsg(w, r, "/login?next="+url.QueryEscape(next), "", "Too many failed attempts — wait 15 minutes.")
		return
	}
	u, err := s.Store.Authenticate(r.FormValue("username"), r.FormValue("password"))
	if err != nil {
		s.recordFail(key)
		if who, e := s.Store.GetUserByName(r.FormValue("username")); e == nil {
			s.Store.RecordSignIn(who.ID, false, clientIP(r), r.UserAgent())
		}
		redirectMsg(w, r, "/login?next="+url.QueryEscape(next), "", err.Error())
		return
	}
	if s.Store.TOTPEnabled(u.ID) {
		s.begin2FA(w, r, u, r.FormValue("password"), next)
		return
	}
	if err := s.setSession(w, r, u); err != nil {
		core.RecordError(err.Error())
		http.Error(w, genericErr, 500)
		return
	}
	_ = s.Store.UnlockVault(u.ID, r.FormValue("password"))
	redirect(w, r, next)
}

// registerPage: GET/POST /register — accounts aren't made on the sign-in
// page any more (anyone who could open GoTracker could make one); an admin
// adds them in Admin → Users.
func (s *Server) registerPage(w http.ResponseWriter, r *http.Request) {
	redirectMsg(w, r, "/login", "", "Accounts are made by an admin (Admin → Users) — ask yours for one.")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if tok := s.sessionToken(r); tok != "" {
		if !s.checkCSRF(r) {
			http.Error(w, "bad csrf", 403)
			return
		}
		s.sessions.forget(tok)
		if u, err := s.Store.SessionUser(tok); err == nil {
			s.Store.LockVault(u.ID)
		}
		s.Store.DeleteSession(tok)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode}) // #nosec G124 -- Secure is set whenever the site is served over HTTPS; a local http:// install would never get a Secure cookie back
	// the browser forgets the pictures and pages it kept from this account
	w.Header().Set("Clear-Site-Data", `"cache"`)
	redirect(w, r, "/login")
}

// ---------- admin: users ----------

type adminProvExtra struct{ Key, Value string }

type adminProv struct {
	Key, Name, KeySetting, Value, Notice string
	Pick, Local                          string // local providers: "folder"/"file" setting, and what they read
	Example                              string // local providers: an example path for this OS
	Required, Disabled                   bool
	Types                                []core.MediaType
	Extra                                []adminProvExtra
	KeyURL                               string
	WarnOn                               bool // unofficial and off by default: ask before turning it on
	Terms                                *dataService
	Agreed                               bool // the server's terms agreement for it is on record
}

// adminProviderRows lists every metadata provider with the server's keys.
func (s *Server) adminProviderRows() []adminProv {
	var provs []adminProv
	for _, p := range s.Reg.All() {
		pv := adminProv{Key: p.Key(), Name: p.Name(), KeySetting: p.KeySetting(), Required: p.KeyRequired(), Types: p.Types()}
		pv.KeyURL = providerKeyURL[p.Key()]
		if pv.Terms = s.termsFor(p.Key()); pv.Terms != nil {
			pv.Agreed = s.Store.GetSetting(termsAgreedKey(0, p.Key())) != ""
		}
		if x, ok := p.(interface{ PathExample() string }); ok {
			pv.Example = x.PathExample()
		}
		if x, ok := p.(interface{ PathSetting() string }); ok {
			pv.Pick = x.PathSetting()
		}
		if x, ok := p.(interface{ Local() string }); ok {
			pv.Local = x.Local()
		}
		if pv.KeySetting != "" {
			pv.Value = s.Store.GetSetting(pv.KeySetting)
		}
		pv.Disabled = s.adminOff(p.Key()) || (!s.Reg.Enabled(context.Background(), p) && !(p.KeyRequired() && pv.Value == ""))
		pv.Notice = meta.Notice(p)
		if d, ok := p.(interface{ DefaultOff() bool }); ok && d.DefaultOff() && pv.Notice != "" {
			pv.WarnOn = true
		}
		if x, ok := p.(interface{ ExtraKeys() []string }); ok {
			for _, k := range x.ExtraKeys() {
				pv.Extra = append(pv.Extra, adminProvExtra{k, s.Store.GetSetting(k)})
			}
		}
		provs = append(provs, pv)
	}
	sort.SliceStable(provs, func(i, j int) bool { return provs[i].Name < provs[j].Name })
	return provs
}

func (s *Server) adminPage(w http.ResponseWriter, r *http.Request) {
	users, _ := s.Store.ListUsers()
	provs := s.adminProviderRows()
	cacheBytes, cacheFiles := s.CacheSize()
	data := map[string]any{
		"Users": users, "LimitsOpen": int64(formInt(r, "limits")), "DiscUsers": s.discAllowed(), "Leaving": s.Store.LeavingCounts(),
		"Info": s.Store.Info(), "Backups": s.Store.ListBackups(), "Providers": provs, "Encrypted": s.Store.Encrypted(), "ImgCompress": s.Store.GetSetting("image_compress") == "1", "ImgSched": s.compressDays() > 0, "ImgSchedDays": s.compressDaysShown(), "ImgLast": s.Store.GetSetting("last_image_compress_result"), "ImgCache": s.Store.GetSetting("image_cache") != "0", "CacheKeep": s.keepLibraryCache(), "CacheLives": s.cacheLifeView(), "LifeDays": lifeDays, "ImgQuality": imageQuality(s.Store.GetSetting("image_quality")), "EncSaved": encSaved(s.Store), "EncErr": encErr(s.Store),
		"SteamKey": s.Store.GetSetting("steam_api_key"), "LastFMKey": s.Store.GetSetting("lastfm_api_key"), "MediaServersUsers": s.Store.GetSetting("media_servers_users") == "1",
		"AutoBackup":      s.Store.GetSetting("auto_backup_hours"),
		"Dups":            s.lastDuplicates(),
		"DataCheckWeekly": s.Store.GetSetting("data_check_weekly") != "0",
		"DataCheckLast":   s.Store.GetSetting("last_data_check"),
		"DataCheckResult": s.Store.GetSetting("last_data_check_result"),
		"Check":           nil,
		"CacheBytes":      cacheBytes, "CacheFiles": cacheFiles,
		"MediaRoots": s.Store.GetSetting("media_roots"), "DataDir": s.Store.DataDir, "Stream": s.streaming(), "HWMethods": hwMethods, "Encoders": encoders, "Discord": s.discord(), "DiscordAppSet": s.Store.GetSetting("discord_app"), "DiscordOn": s.Store.GetSetting("discord_rpc") == "1", "DiscordStatus": discordStatus(), "DiscordBuiltIn": discordBuiltIn(), "Playing": s.playingRows(), "ImagesAt": s.Store.GetSetting("images_dir"), "CacheAt": s.Store.GetSetting("cache_dir"), "ImagesDir": s.Store.ImagesDir(), "CacheDir": s.Store.CacheDir(), "FromFlag": DataDirFromFlag, "Pointer": PointerFile,
		"Update": updCache, "Version": Version, "Repo": UpdateRepo, "UpdateAuto": s.Store.GetSetting("update_check") != "0",
		"AutoCleanup": s.Store.GetSetting("auto_cleanup") != "0", "Libraries": s.libraryRows(), "Icons": iconNames(), "ProviderChoices": s.providerChoices(), "Builtins": core.AllTypes(), "LastCleanup": s.Store.GetSetting("last_cleanup_result"),
		"Net": s.networkInfo(), "Verbose": core.Verbose(), "Debug": core.Debug(), "AllowPurge": s.Store.GetSetting("allow_purge") != "0", "YouTubeKey": s.Store.GetSetting("youtube_api_key") != "",
		"AniList": map[string]string{"id": s.Store.GetSetting("anilist_client_id"), "secret": s.Store.GetSetting("anilist_client_secret"),
			"name": s.Store.GetSetting("anilist_client_name"), "redirect": s.Store.GetSetting("anilist_redirect_url"), "default": s.anilistRedirect(r)},
		"MALClient": s.Store.GetSetting("mal_client_id"),
		"Backup2": map[string]string{"enabled": s.Store.GetSetting("backup2_enabled"), "dir": s.Store.GetSetting("backup2_dir"), "keep": s.Store.GetSetting("backup2_keep"),
			"images": s.Store.GetSetting("backup2_images"), "last": s.Store.GetSetting("backup2_last"), "error": s.Store.GetSetting("backup2_last_error")},
	}
	if c := r.URL.Query().Get("check"); c != "" {
		data["CheckText"] = strings.Split(c, "\n")
	}
	s.render(w, "admin", s.page(r, "Administration", "admin", data))
}

func (s *Server) adminUserCreate(w http.ResponseWriter, r *http.Request) {
	admin := r.FormValue("admin") == "on"
	u, err := s.Store.CreateUser(r.FormValue("username"), r.FormValue("password"), admin)
	if err != nil {
		redirectMsg(w, r, "/admin#users", "", err.Error())
		return
	}
	if !admin && r.FormValue("limit") == "on" {
		redirectMsg(w, r, "/admin?limits="+itoa(u.ID)+"#users", u.Username+" was added. Now choose the limits", "")
		return
	}
	redirectMsg(w, r, "/admin#users", u.Username+" was added", "")
}

func (s *Server) adminUserUpdate(w http.ResponseWriter, r *http.Request) {
	me := s.currentUser(r)
	id := pathID(r, "id")
	switch r.FormValue("action") {
	case "delete":
		if id == me.ID {
			redirectMsg(w, r, "/admin#users", "", "You cannot delete yourself")
			return
		}
		u, err := s.Store.GetUser(id)
		if err != nil {
			redirectMsg(w, r, "/admin#users", "", "That account is already gone")
			return
		}
		// the dialog asks both; without an answer nothing of theirs is left behind
		keepTalk, keepFiles := r.FormValue("comments") == "keep", r.FormValue("files") == "keep"
		n, err := s.Store.DeleteUser(id, keepTalk, keepFiles)
		if err != nil {
			redirectMsg(w, r, "/admin#users", "", err.Error())
			return
		}
		s.sessions.clear()              // their pictures stop loading at once too
		_ = s.setDiscAllowed(id, false) // a later account may get the same number
		s.Store.LogHistory(core.HistoryEvent{UserID: me.ID, Action: "settings", Source: "admin", Detail: fmt.Sprintf("deleted the account %s (comments kept: %v, picture files kept: %v)", u.Username, keepTalk, keepFiles)})
		msg := u.Username + " was deleted"
		if keepTalk {
			msg += ". Their comments stay, by “Deleted user”"
		}
		if n > 0 {
			msg += fmt.Sprintf(". %d picture files were deleted", n)
		}
		redirectMsg(w, r, "/admin#users", msg, "")
	case "password":
		msg := "Password changed"
		if en, _ := s.Store.VaultState(id); en && id != me.ID {
			n := s.Store.WipeVault(id)
			msg = fmt.Sprintf("Password changed. This user's encrypted vault could not be recovered without their old password — it was switched off and %d encrypted entries were cleared.", n)
		}
		if err := s.Store.SetPassword(id, r.FormValue("password")); err != nil {
			redirectMsg(w, r, "/admin#users", "", err.Error())
			return
		}
		redirectMsg(w, r, "/admin#users", msg, "")
	case "reset2fa":
		_ = s.Store.DisableTOTP(id)
		s.Store.LogHistory(core.HistoryEvent{UserID: me.ID, Action: "settings", Source: "admin", Detail: "reset two-factor login for user " + itoa(id)})
		redirectMsg(w, r, "/admin#users", "Two-factor login turned off for that user. They can set it up again in Settings.", "")
	case "limits":
		u, err := s.Store.GetUser(id)
		msg := ""
		if err == nil {
			msg, err = s.setLimits(me, u, r)
		}
		if err != nil {
			redirectMsg(w, r, "/admin?limits="+itoa(id)+"#users", "", sentence(err))
			return
		}
		redirectMsg(w, r, "/admin#users", msg, "")
	case "disc":
		u, err := s.Store.GetUser(id)
		if err != nil {
			redirectMsg(w, r, "/admin#users", "", err.Error())
			return
		}
		on := !s.discAllowed()[id]
		_ = s.setDiscAllowed(id, on)
		s.Store.LogHistory(core.HistoryEvent{UserID: me.ID, Action: "settings", Source: "admin", Detail: fmt.Sprintf("disc drive for %s: %v", u.Username, on)})
		if on {
			redirectMsg(w, r, "/admin#users", u.Username+" can use the disc drive", "")
			return
		}
		redirectMsg(w, r, "/admin#users", u.Username+" can't use the disc drive any more", "")
	case "admin":
		if id == me.ID {
			redirectMsg(w, r, "/admin#users", "", "You cannot change your own admin rights")
			return
		}
		u, err := s.Store.GetUser(id)
		if err == nil {
			_ = s.Store.SetAdmin(id, !u.IsAdmin)
		}
		redirectMsg(w, r, "/admin#users", "Updated", "")
	default:
		redirect(w, r, "/admin")
	}
}

// adminSettings saves the backup schedule (Database).
func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request) {
	back := "/admin"
	if r.Form.Has("auto_backup_hours") {
		h := strings.TrimSpace(r.FormValue("auto_backup_hours"))
		if n, err := strconv.Atoi(h); err != nil || n < 0 {
			h = "0"
		}
		_ = s.Store.SetSetting("auto_backup_hours", h)
		back = "/admin#database"
	}
	redirectMsg(w, r, back, "Settings saved", "")
}

func (s *Server) adminProviders(w http.ResponseWriter, r *http.Request) {
	// the sources on this computer are saved from their own form (This
	// computer); the metadata sites from Global metadata
	scope := r.FormValue("scope")
	if scope == "accounts" {
		// account sync (admins): the AniList API client, keys some imports
		// need, and who may reach media servers on the local network
		for _, k := range []string{"anilist_client_id", "anilist_client_secret", "anilist_client_name", "anilist_redirect_url", "steam_api_key", "lastfm_api_key", "trakt_client_secret", "simkl_client_id", "radarr_url", "radarr_api_key", "sonarr_url", "sonarr_api_key"} {
			_ = s.Store.SetSetting(k, strings.TrimSpace(r.FormValue(k)))
		}
		_ = s.Store.SetSetting("media_servers_users", boolSetting(r.FormValue("media_servers_users") == "on"))
		redirectMsg(w, r, "/data#sync", "Saved", "")
		return
	}
	isLocal := func(p meta.Provider) bool {
		x, ok := p.(interface{ PathSetting() string })
		return ok && x.PathSetting() != ""
	}
	var refused []string
	for _, p := range s.Reg.All() {
		if (scope == "local" && !isLocal(p)) || (scope == "global" && isLocal(p)) {
			continue
		}
		if k := p.KeySetting(); k != "" {
			_ = s.Store.SetSetting(k, strings.TrimSpace(r.FormValue(k)))
		}
		v := "1"
		if r.FormValue("enabled_"+p.Key()) == "on" {
			v = "0"
			// turning one on that was off: its terms first
			if s.adminOff(p.Key()) && !s.mayTurnOn(0, p.Key(), r.FormValue("agree_"+p.Key()) == "1") {
				v = "1"
				refused = append(refused, p.Name())
			}
		}
		_ = s.Store.SetSetting("provider_disabled_"+p.Key(), v)
	}
	if scope == "local" {
		redirectMsg(w, r, "/data#computer", "Saved", "")
		return
	}
	for _, p := range s.Reg.All() {
		if x, ok := p.(interface{ ExtraKeys() []string }); ok {
			for _, k := range x.ExtraKeys() {
				_ = s.Store.SetSetting(k, strings.TrimSpace(r.FormValue(k)))
			}
		}
	}
	// YouTube (trailer look-ups): a blank box keeps the saved key
	if k := strings.TrimSpace(r.FormValue("youtube_api_key")); k != "" {
		_ = s.Store.SetSetting("youtube_api_key", k)
	}
	if r.FormValue("youtube_api_key_clear") == "on" {
		_ = s.Store.SetSetting("youtube_api_key", "")
	}
	if len(refused) > 0 {
		redirectMsg(w, r, "/data#globalmeta", "Providers saved", "Left off until their terms are agreed to: "+strings.Join(refused, ", "))
		return
	}
	redirectMsg(w, r, "/data#globalmeta", "Providers saved", "")
}

// adminMediaRoots: POST /admin/media-roots — the media folders (Data
// Providers → This computer).
func (s *Server) adminMediaRoots(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	var roots []string
	types := map[string]string{}
	var localOnly []string
	var apps []mediaFolderRow
	seen := map[string]bool{}
	add := func(l, t string, local bool) {
		if l = strings.Trim(strings.TrimSpace(l), `"`); l == "" {
			return
		}
		abs, err := core.CleanAbs(l)
		if app, ok := strings.CutPrefix(t, "app:"); ok {
			if err == nil && !seen[app+"|"+strings.ToLower(abs)] {
				seen[app+"|"+strings.ToLower(abs)] = true
				apps = append(apps, mediaFolderRow{Path: abs, App: app})
			}
			return
		}
		if err != nil || seen[strings.ToLower(abs)] {
			return
		}
		seen[strings.ToLower(abs)] = true
		roots = append(roots, abs)
		if core.MediaType(t).Valid() {
			types[abs] = t
		}
		if local {
			localOnly = append(localOnly, abs)
		}
	}
	if r.Form.Has("root_path") {
		// one row per folder: its path and the library it is scanned for
		paths, kinds, locals := r.Form["root_path"], r.Form["root_type"], r.Form["root_local"]
		for i, l := range paths {
			t := ""
			if i < len(kinds) {
				t = kinds[i]
			}
			add(l, t, i < len(locals) && locals[i] == "1")
		}
	} else {
		// paths alone: what each folder was set to stays
		was := map[string]mediaFolderRow{}
		for _, f := range s.mediaFolderRows() {
			was[f.Path] = f
		}
		for _, l := range strings.Split(r.FormValue("media_roots"), "\n") {
			abs, _ := core.CleanAbs(strings.TrimSpace(l))
			add(l, was[abs].Type, was[abs].Local)
		}
	}
	_ = s.Store.SetSetting("media_roots", strings.Join(roots, "\n"))
	s.saveRootOptions(types, localOnly)
	var skipped []string
	if r.Form.Has("apps_set") { // the whole list was sent, the apps' libraries too
		skipped = s.saveAppFolders(apps)
		for _, p := range s.Reg.All() {
			if _, ok := p.(interface{ Local() string }); ok {
				_ = s.Store.SetSetting("provider_disabled_"+p.Key(), boolSetting(r.FormValue("enabled_"+p.Key()) != "on"))
			}
		}
	}
	if r.Form.Has("media_excludes") {
		var ex []string
		for _, l := range strings.Split(r.FormValue("media_excludes"), "\n") {
			if l = strings.TrimSpace(l); l != "" && len(ex) < 500 {
				ex = append(ex, l)
			}
		}
		_ = s.Store.SetSetting("media_excludes", strings.Join(ex, "\n"))
	}
	if r.Form.Has("watch_folders_set") {
		_ = s.Store.SetSetting("watch_folders", boolSetting(r.FormValue("watch_folders") == "on"))
		_ = s.Store.SetSetting("art_to_folders", boolSetting(r.FormValue("art_to_folders") == "on"))
		s.startFolderWatch()
	}
	msg := "Media folders saved"
	if n := s.relocateMoved(0); n > 0 {
		msg += fmt.Sprintf(". Found %d titles in the new media folders and relinked them", n)
	}
	warn := ""
	if len(skipped) > 0 {
		warn = "Not kept (Playnite, Steam, Epic and GOG take one folder each, and a path can't have a ; in it): " + strings.Join(skipped, ", ")
	}
	redirectMsg(w, r, "/data#computer", msg, warn)
}

func (s *Server) adminMedia(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if !r.Form.Has("media_roots") { // the folders moved to Data Providers → This computer
		part := r.FormValue("part")
		if part == "updates" { // the switch itself is on Scheduled jobs now
			_ = s.Store.SetSetting("update_check", boolSetting(r.FormValue("update_check") == "on"))
		}
		back := "/data#computer"
		if part == "updates" {
			back = "/admin#updates"
		}
		redirectMsg(w, r, back, "Saved", "")
		return
	}
	var roots []string
	for _, l := range strings.Split(r.FormValue("media_roots"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if abs, err := core.CleanAbs(l); err == nil {
				roots = append(roots, abs)
			}
		}
	}
	_ = s.Store.SetSetting("media_roots", strings.Join(roots, "\n"))
	if r.Form.Has("update_check") { // (unticked, this old form no longer turns it off: Scheduled jobs does)
		_ = s.Store.SetSetting("update_check", "1")
	}
	msg := "Saved"
	if n := s.relocateMoved(0); n > 0 {
		msg += fmt.Sprintf(". Found %d titles in the new media folders and relinked them", n)
	}
	redirectMsg(w, r, "/data#computer", msg, "")
}

func imageQuality(v string) int {
	q, err := strconv.Atoi(v)
	if err != nil || q < 40 || q > 95 {
		return 82
	}
	return q
}

func boolSetting(on bool) string {
	if on {
		return "1"
	}
	return "0"
}
