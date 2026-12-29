package web

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	apis "gotracker/internal/apis"
	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// ---------- import / export ----------

// syncProvider is one account a user can link under My sync & accounts.
type syncProvider struct {
	Key, Name, UserLabel, TokenLabel, Help string
	Push                                   bool
}

// syncCard is a sync provider as the page shows it, with the libraries it fills.
type syncCard struct {
	syncProvider
	Types string
}

// i18n: text
var syncProviders = []syncProvider{
	{"anilist", "AniList", "Username", "Access token (optional, enables two-way sync)", "Pull works with just a username. For push: create a client at anilist.co/settings/developer with redirect URL https://anilist.co/api/v2/oauth/pin, open https://anilist.co/api/v2/oauth/authorize?client_id=YOUR_ID&response_type=token and paste the token.", true},
	{"malonline", "MyAnimeList", "Username", "", "Your list must be public.", false},
	{"vndb", "VNDB", "Username or user id (u12345)", "API token (optional, for private lists)", "", false},
	{"steam", "Steam", "SteamID64 / vanity name / profile URL", "Web API key (optional, overrides the global one)", "", false},
	{"psn", "PlayStation", "", "NPSSO token", "Get it from ca.account.sony.com/api/v1/ssocookie while signed in. Tokens expire after ~2 months. Unofficial Sony API (the same one Playnite uses) — use at your own risk.", false},
	{"xbox", "Xbox", "", "OpenXBL API key", "", false},
	{"kitsu", "Kitsu", "Username", "", "Public library.", false},
	{"shikimori", "Shikimori", "Username", "", "Public list.", false},
	{"openlibrary", "Open Library", "Username", "", "Public reading log.", false},
	{"playnite", "Playnite", "Path to playnite-export.json on this computer", "", "Re-imports the file tools/playnite-export.ps1 writes (run it in Playnite first). Remember it here and turn on automatic sync to keep games, playtime and status up to date.", false},
	{"calibre", "Calibre library", "Library folder on this computer (contains metadata.db)", "", "Books become owned entries linked to their files, so you can read them in GoTracker or open them in Calibre. Re-sync any time.", false},
	{"traktonline", "Trakt", "Username", "", "Pulling needs a Trakt client ID set by the admin. For two-way sync (your plays, scores and watchlist go to Trakt as you change them), press Connect and tick Push.", true},
	{"simkl", "Simkl", "", "", "Press Connect to sign in (the admin adds a Simkl client ID first). Pull brings your whole Simkl library in; tick Push to send your plays, scores and plan-to-watch to Simkl as you change them.", true},
	{"mdblist", "MDBList", "", "API key", "Find it at mdblist.com/preferences (API Access). Pull brings your MDBList watchlist in as Planned; Push sends what you watch, your scores and your Planned titles (watchlist) to MDBList.", true},
	{"plexwatchlist", "Plex watchlist", "", "Plex token", "Your plex.tv watchlist becomes Planned titles. If the admin set up Radarr or Sonarr, new watchlist titles are also added there (monitored, searched straight away). Turn on automatic sync to keep it running.", false},
	{"webhook", "Webhook (Bingebase…)", "Webhook address (https://…)", "", "Every change you make (status, progress, score) is POSTed as JSON to this address: paste a personal webhook URL such as Bingebase's, or one from Home Assistant, n8n or Zapier. Push only.", true},
	{"plex", "Plex", "Server address (http://192.168.1.10:32400)", "Plex token", "Sign in with Plex on the Data Providers page, or copy X-Plex-Token from any item's “Get info → View XML”.", false},
	{"jellyfin", "Jellyfin", "Server address, then optionally a user name (http://host:8096 Alice)", "API key", "Create one under Dashboard → API Keys.", false},
	{"jellyfin2", "Jellyfin (second server)", "Server address, then optionally a user name (http://host:8096 Alice)", "API key", "Link a second Jellyfin server; both fill the same library.", false},
	{"plex2", "Plex (second server)", "Server address (http://192.168.1.11:32400)", "Plex token", "Link a second Plex server; both fill the same library.", false},
	{"emby", "Emby", "Server address, then optionally a user name (http://host:8096 Alice)", "API key", "Create one under Settings → Advanced → API Keys.", false},
	{"kodi", "Kodi", "Web interface address (http://host:8080)", "user:password (if Kodi asks for one)", "Turn on Settings → Services → Control → Allow remote control via HTTP.", false},
	{"audiobookshelf", "Audiobookshelf", "Server address (http://host:13378)", "API token", "Audiobookshelf → Settings → Users → your user → API token.", false},
	{"komga", "Komga", "Server address (http://host:25600)", "API key", "Komga → My account → API keys (version 1.15 or newer; on an older one, type your email:password). Each series comes in with how many of its books you've read. A library is taken as manga or books when its name says so, else as comics.", false},
	{"kavita", "Kavita", "Server address (http://host:5000)", "API key", "Kavita → your name → Settings → API key. Each series comes in with how much of it you've read, and your ratings.", false},
	{"lastfm", "Last.fm", "Username", "API key (optional if the admin set one)", "Imports the albums you scrobbled.", false},
	{"listenbrainz", "ListenBrainz", "Username", "User token (optional)", "Public listening history.", false},
}

func (s *Server) importFile(w http.ResponseWriter, r *http.Request) {
	core.Logf("Importing a file (%s)…", r.FormValue("format"))
	u := s.currentUser(r)
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		redirectMsg(w, r, "/data#import", "", "Upload failed: "+err.Error())
		return
	}
	var files []imports.File
	for _, fh := range r.MultipartForm.File["file"] {
		f, err := fh.Open()
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(f, 512<<20))
		_ = f.Close()
		files = append(files, imports.Expand(fh.Filename, data)...)
	}
	if len(files) == 0 {
		redirectMsg(w, r, "/data#import", "", "Choose a file to import")
		return
	}
	format := r.FormValue("format")
	if format == "" || format == "auto" {
		format = imports.Detect(files)
	}
	defType := core.MediaType(r.FormValue("default_type"))
	yamUser := strings.TrimSpace(r.FormValue("yamtrack_user"))
	opt := imports.Options{UserID: u.ID, Mode: r.FormValue("mode"), FetchMeta: r.FormValue("fetch") == "on", ImagesDir: s.Store.ImagesDir()}
	name := "Import: " + imports.FormatName(format)
	verbose := r.FormValue("verbose") == "on"
	job := s.Jobs.Start(u.ID, name, func(ctx context.Context, j *core.Job) error {
		j.SetVerbose(verbose)
		meta.ResetDown()
		if format == "" {
			return fmt.Errorf("could not recognise the file — choose the format explicitly")
		}
		j.Logf("Reading %d file(s) as %s…", len(files), imports.FormatName(format))
		var items []imports.Item
		var err error
		if format == "yamtrackdb" {
			items, err = s.parseYamtrackUpload(files, yamUser, j)
		} else {
			items, err = imports.Parse(format, files, defType)
		}
		if err != nil {
			return err
		}
		if format == "gotracker" {
			public := imports.ParseGoTrackerPublicLists(files)
			for name, desc := range imports.ParseGoTrackerLists(files) {
				found := false
				for _, l := range s.Store.Lists(u.ID) {
					if strings.EqualFold(l.Name, name) {
						found = true
					}
				}
				if !found && name != "" {
					l := &core.List{UserID: u.ID, Name: name, Description: desc}
					if s.Store.SaveList(l) == nil && public[name] {
						s.Store.SetListPublic(u.ID, l.ID, true)
					}
				}
			}
		}
		j.Logf("Found %d items", len(items))
		sum := imports.Apply(ctx, s.Store, s.Reg, items, opt, j)
		s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "import", Source: "import", Detail: imports.FormatName(format) + ": " + sum.String()})
		return nil
	})
	redirect(w, r, "/jobs/"+job.ID)
}

func (s *Server) importOnline(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	provider := r.FormValue("provider")
	username := strings.TrimSpace(r.FormValue("username"))
	token := strings.TrimSpace(r.FormValue("token"))
	opt := imports.Options{UserID: u.ID, Mode: r.FormValue("mode"), FetchMeta: r.FormValue("fetch") == "on", ImagesDir: s.Store.ImagesDir()}
	if r.FormValue("save") == "on" {
		_ = s.Store.SaveSyncAccount(&core.SyncAccount{UserID: u.ID, Provider: provider, Username: username, Token: token, Push: r.FormValue("push") == "on"})
	}
	job := s.startOnlineJob(u.ID, provider, username, token, opt, r.FormValue("verbose") == "on")
	redirect(w, r, "/jobs/"+job.ID)
}

// parseYamtrackUpload writes the uploaded database to a temp file, backs up
// GoTracker's own database, then reads the chosen Yamtrack user's items.
func (s *Server) parseYamtrackUpload(files []imports.File, user string, j *core.Job) ([]imports.Item, error) {
	var data []byte
	for _, f := range files {
		if strings.HasPrefix(string(f.Data[:min(len(f.Data), 16)]), "SQLite format 3") {
			data = f.Data
		}
	}
	if data == nil {
		return nil, fmt.Errorf("no SQLite database in the upload")
	}
	tmp, err := os.CreateTemp("", "yamtrack-*.sqlite3")
	if err != nil {
		return nil, err
	}
	_, _ = tmp.Write(data)
	_ = tmp.Close()
	defer os.Remove(tmp.Name())
	if !imports.IsYamtrackDB(tmp.Name()) {
		return nil, fmt.Errorf("this SQLite file is not a Yamtrack database")
	}
	if users, err := imports.YamtrackUsers(tmp.Name()); err == nil {
		j.Logf("Yamtrack users in this database: %s", strings.Join(users, ", "))
	}
	p, err := s.Store.Backup("pre-yamtrack-import")
	if err != nil {
		return nil, fmt.Errorf("could not back up GoTracker first: %w", err)
	}
	j.Logf("GoTracker database backed up to %s", filepath.Base(p))
	return imports.ParseYamtrackDB(tmp.Name(), user)
}

func (s *Server) startOnlineJob(userID int64, provider, username, token string, opt imports.Options, verbose bool) *core.Job {
	core.Logf("Syncing from %s…", provider)
	if s.localMetaOnly(userID) || (provider == "calibre" || provider == "playnite") && s.localOnlyPath(username) {
		opt.FetchMeta = false // "Use only this computer's metadata"
	}
	return s.Jobs.Start(userID, "Sync: "+imports.FormatName(provider), func(ctx context.Context, j *core.Job) error {
		j.SetVerbose(verbose)
		meta.ResetDown() // a retry must really retry, not reuse the last failure
		if core.IsEncrypted(token) {
			return core.ErrVaultLocked
		}
		j.Logf("Fetching from %s…", imports.FormatName(provider))
		var items []imports.Item
		var err error
		if provider == "playnite" {
			u, uerr := s.Store.GetUser(userID)
			file, perr := core.CleanAbs(username)
			if uerr != nil || perr != nil || strings.Contains(file, "..") || !s.pathAllowed(u, file) {
				return fmt.Errorf("that file is outside the media folders an admin allowed (Data Providers → Media folders)")
			}
			data, rerr := os.ReadFile(file) // #nosec G304 G703 -- checked by pathAllowed above
			if rerr != nil {
				return rerr
			}
			items, err = imports.Parse("playnite", []imports.File{{Name: filepath.Base(file), Data: data}}, "")
			j.Logf("Playnite: %d games", len(items))
		} else if provider == "calibre" {
			u, uerr := s.Store.GetUser(userID)
			lib, perr := core.CleanAbs(username)
			if uerr != nil || perr != nil || strings.Contains(lib, "..") || !s.pathAllowed(u, lib) {
				return fmt.Errorf("that folder is outside the media folders an admin allowed (Data Providers → Media folders)")
			}
			items, err = imports.ParseCalibre(lib)
			j.Logf("Calibre: %d books", len(items))
		} else {
			if apis.LocalServer(provider) {
				u, uerr := s.Store.GetUser(userID)
				if uerr != nil || !(u.IsAdmin || s.Store.GetSetting("media_servers_users") == "1") {
					return fmt.Errorf("only admins can connect media servers on the local network (an admin can allow everyone under Data Providers → My sync & accounts)")
				}
				ctx = meta.AllowLocal(ctx)
			}
			pull := func(tok string) error {
				var e error
				items, e = apis.Online(ctx, provider, username, tok, s.Store.GetSetting, j)
				return e
			}
			if provider == "traktonline" {
				err = s.withTrakt(ctx, core.SyncAccount{UserID: userID, Provider: provider, Token: token}, pull)
			} else {
				err = pull(token)
			}
		}
		if err != nil {
			s.Store.MarkSynced(userID, provider, "failed: "+err.Error())
			return err
		}
		sum := imports.Apply(ctx, s.Store, s.Reg, items, opt, j)
		s.Store.MarkSynced(userID, provider, sum.String())
		s.Store.LogHistory(core.HistoryEvent{UserID: userID, Action: "sync", Source: "sync:" + provider, Detail: imports.FormatName(provider) + ": " + sum.String()})
		return nil
	})
}

func (s *Server) syncSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	a := &core.SyncAccount{UserID: u.ID, Provider: r.FormValue("provider"), Username: strings.TrimSpace(r.FormValue("username")),
		Token: strings.TrimSpace(r.FormValue("token")), Push: r.FormValue("push") == "on"}
	if !knownSync(a.Provider) {
		http.NotFound(w, r)
		return
	}
	if old, err := s.Store.GetSyncAccount(u.ID, a.Provider); err == nil && a.Token == "" && r.FormValue("clear_token") != "on" {
		a.Token = old.Token
	}
	if err := s.Store.SaveSyncAccount(a); err != nil {
		redirectMsg(w, r, "/data#sync", "", "Could not save "+imports.FormatName(a.Provider)+": "+err.Error())
		return
	}
	if r.FormValue("run") == "1" {
		job := s.startOnlineJob(u.ID, a.Provider, a.Username, a.Token, syncOptions(r, u.ID, s.Store.ImagesDir()), r.FormValue("verbose") == "on")
		redirect(w, r, "/jobs/"+job.ID)
		return
	}
	redirectMsg(w, r, "/data#sync", "Linked "+imports.FormatName(a.Provider), "")
}

// knownSync reports whether a provider has a card under My sync & accounts.
func knownSync(key string) bool {
	for _, p := range syncProviders {
		if p.Key == key {
			return true
		}
	}
	return false
}

func (s *Server) syncRun(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	a, err := s.Store.GetSyncAccount(u.ID, r.PathValue("provider"))
	if err != nil {
		redirectMsg(w, r, "/data#sync", "", "Not linked")
		return
	}
	job := s.startOnlineJob(u.ID, a.Provider, a.Username, a.Token, syncOptions(r, u.ID, s.Store.ImagesDir()), r.FormValue("verbose") == "on")
	redirect(w, r, "/jobs/"+job.ID)
}

// syncOptions reads a sync card's options: what to do with entries that are
// already there, and whether to download full metadata for new titles.
func syncOptions(r *http.Request, userID int64, images string) imports.Options {
	mode := r.FormValue("mode")
	if mode != "overwrite" && mode != "skip" {
		mode = "merge"
	}
	return imports.Options{UserID: userID, Mode: mode, FetchMeta: r.FormValue("fetch") != "off", ImagesDir: images}
}

func (s *Server) syncDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.Store.DeleteSyncAccount(u.ID, r.PathValue("provider"))
	redirectMsg(w, r, "/data#sync", "Unlinked", "")
}

func (s *Server) exportData(w http.ResponseWriter, r *http.Request) {
	core.Logf("Exporting %s%s…", r.PathValue("kind"), map[bool]string{true: " (" + r.URL.Query().Get("type") + ")", false: ""}[r.URL.Query().Get("type") != ""])
	u := s.currentUser(r)
	stamp := time.Now().Format("2006-01-02")
	switch r.PathValue("kind") {
	case "csv":
		t := core.MediaType(r.URL.Query().Get("type"))
		if !t.Valid() {
			t = ""
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gotracker-%s%s-%s.csv"`, u.Username, map[bool]string{true: "-" + string(t), false: ""}[t != ""], stamp))
		_ = imports.ExportEntriesCSVType(s.Store, u, t, w)
	case "yamtrack":
		t := core.MediaType(r.URL.Query().Get("type"))
		if !t.Valid() {
			t = ""
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-yamtrack%s-%s.csv"`, u.Username, map[bool]string{true: "-" + string(t), false: ""}[t != ""], stamp))
		if _, err := imports.ExportYamtrackCSV(s.Store, u, t, w); err != nil {
			log.Printf("Yamtrack export failed: %v", err)
		}
	case "activity":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gotracker-activity-%s-%s.csv"`, u.Username, stamp))
		_ = imports.ExportActivityCSV(s.Store, u.ID, w)
	case "mal-anime", "mal-manga":
		kind := strings.TrimPrefix(r.PathValue("kind"), "mal-")
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-myanimelist-%s-%s.xml"`, u.Username, kind, stamp))
		if _, skipped, err := imports.ExportMALXML(s.Store, u, kind, w); err != nil {
			log.Printf("MyAnimeList export failed: %v", err)
		} else if skipped > 0 {
			log.Printf("MyAnimeList export: %d %s entries have no MyAnimeList id and were left out", skipped, kind)
		}
	case "letterboxd", "letterboxd-watchlist":
		wl := r.PathValue("kind") == "letterboxd-watchlist"
		name := "letterboxd-watched"
		if wl {
			name = "letterboxd-watchlist"
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s-%s.csv"`, u.Username, name, stamp))
		if _, err := imports.ExportLetterboxdCSV(s.Store, u, wl, w); err != nil {
			log.Printf("Letterboxd export failed: %v", err)
		}
	case "letterboxd-diary":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-letterboxd-diary-%s.csv"`, u.Username, stamp))
		if _, err := imports.ExportLetterboxdDiaryCSV(s.Store, u, w); err != nil {
			log.Printf("Letterboxd diary export failed: %v", err)
		}
	case "goodreads":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-goodreads-%s.csv"`, u.Username, stamp))
		if _, err := imports.ExportGoodreadsCSV(s.Store, u, w); err != nil {
			log.Printf("Goodreads export failed: %v", err)
		}
	case "zip":
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gotracker-backup-%s-%s.zip"`, u.Username, stamp))
		_ = imports.ExportZip(s.Store, u, w)
	default:
		if !s.exportMore(w, r, u, r.PathValue("kind"), stamp) {
			http.NotFound(w, r)
		}
	}
}

// ---------- jobs ----------

func (s *Server) jobPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id := r.PathValue("id")
	if strings.HasSuffix(id, ".json") {
		s.jobJSON(w, r)
		return
	}
	j := s.Jobs.Get(u.ID, id)
	if j == nil {
		redirectMsg(w, r, "/data#import", "", "Job not found")
		return
	}
	s.render(w, "job", s.page(r, j.Name, "import", map[string]any{"Job": jobIn(s.langOf(r), j.Snapshot())}))
}

func (s *Server) jobJSON(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	j := s.Jobs.Get(u.ID, strings.TrimSuffix(r.PathValue("id"), ".json"))
	if j == nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, 200, j.Snapshot())
}

func (s *Server) jobCancel(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.Jobs.Cancel(u.ID, r.PathValue("id"))
	redirect(w, r, "/jobs/"+r.PathValue("id"))
}

// ---------- database maintenance (admin) ----------

func (s *Server) dbBackup(w http.ResponseWriter, r *http.Request) {
	s.runQuick(w, r, "Back up the database", "/admin#database", s.backupNow)
}

func (s *Server) dbDownload(w http.ResponseWriter, r *http.Request) {
	tmp := filepath.Join(os.TempDir(), "gotracker-download-"+core.RandomToken(6)+".db")
	if err := s.Store.BackupTo(tmp); err != nil {
		core.RecordError(err.Error())
		http.Error(w, genericErr, 500)
		return
	}
	defer os.Remove(tmp)
	name := fmt.Sprintf("gotracker-%s.db", time.Now().Format("2006-01-02-1504"))
	if s.Store.Encrypted() {
		name += ".enc" // an encrypted copy (open it with tools/decrypt_db.py)
		w.Header().Set("Content-Type", "application/octet-stream")
	} else {
		w.Header().Set("Content-Type", "application/vnd.sqlite3")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	http.ServeFile(w, r, tmp)
}

func (s *Server) dbBackupDownload(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.BackupPath(filepath.Base(r.PathValue("name")))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(p)+`"`)
	http.ServeFile(w, r, p)
}

func (s *Server) dbBackupDelete(w http.ResponseWriter, r *http.Request) {
	if p, err := s.Store.BackupPath(filepath.Base(r.PathValue("name"))); err == nil {
		_ = os.Remove(p)
	}
	redirectMsg(w, r, "/admin#database", "Backup deleted", "")
}

func (s *Server) dbBackupRestore(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.BackupPath(filepath.Base(r.PathValue("name")))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	tmp := filepath.Join(os.TempDir(), "gotracker-restore-"+core.RandomToken(6)+".db")
	if err := copyFile(p, tmp); err != nil {
		redirectMsg(w, r, "/admin#database", "", err.Error())
		return
	}
	defer os.Remove(tmp)
	if err := s.Store.RestoreFrom(tmp); err != nil {
		redirectMsg(w, r, "/admin#database", "", "Restore failed: "+err.Error())
		return
	}
	redirectMsg(w, r, "/login", "Database restored — please sign in again.", "")
}

func (s *Server) dbRestoreUpload(w http.ResponseWriter, r *http.Request) {
	f, _, err := r.FormFile("file")
	if err != nil {
		redirectMsg(w, r, "/admin#database", "", "Choose a .db file")
		return
	}
	defer f.Close()
	// only this user may read it: it holds every account's password hash
	// (os.CreateTemp makes it 0600 with a random name)
	out, err := os.CreateTemp("", "gotracker-restore-*.db")
	if err != nil {
		redirectMsg(w, r, "/admin#database", "", err.Error())
		return
	}
	tmp := out.Name()
	defer os.Remove(tmp)
	_, cerr := io.Copy(out, f)
	if err := out.Close(); cerr == nil {
		cerr = err
	}
	if cerr != nil {
		redirectMsg(w, r, "/admin#database", "", "The upload didn't arrive whole ("+cerr.Error()+"); nothing was changed.")
		return
	}
	if err := s.Store.RestoreFrom(tmp); err != nil {
		redirectMsg(w, r, "/admin#database", "", "Restore failed: "+err.Error())
		return
	}
	redirectMsg(w, r, "/login", "Database restored — please sign in again.", "")
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) // #nosec G304 -- copying a backup chosen by an admin
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst) // #nosec G304 -- destination chosen by GoTracker
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func (s *Server) dbCheck(w http.ResponseWriter, r *http.Request) {
	res := s.Store.Check()
	msg := "Check passed"
	if !res.OK {
		msg = ""
	}
	redirectMsg(w, r, "/admin?check="+urlq(strings.Join(res.Messages, "\n"))+"#database", msg, errIf(!res.OK, "Problems found — run Repair to fix them."))
}

func (s *Server) dbRepair(w http.ResponseWriter, r *http.Request) {
	res := s.Store.Repair()
	redirectMsg(w, r, "/admin?check="+urlq(strings.Join(res.Messages, "\n"))+"#database", map[bool]string{true: "Repair complete", false: ""}[res.OK], errIf(!res.OK, "Repair finished with problems"))
}

func (s *Server) dbCleanImages(w http.ResponseWriter, r *http.Request) {
	n := s.Store.CleanImages()
	redirectMsg(w, r, "/admin#database", fmt.Sprintf("Removed %d unused image(s)", n), "")
}

func errIf(b bool, msg string) string {
	if b {
		return msg
	}
	return ""
}

func urlq(s string) string {
	r := strings.NewReplacer("%", "%25", "&", "%26", "#", "%23", "+", "%2B", " ", "%20", "\n", "%0A", "?", "%3F", "=", "%3D")
	return r.Replace(s)
}

// localMetaOnly reports whether the user wants new entries from linked
// accounts filled only from what is on this computer (no online lookups).
func (s *Server) localMetaOnly(userID int64) bool {
	u, err := s.Store.GetUser(userID)
	return err == nil && u.Settings.SyncLocalMeta
}
