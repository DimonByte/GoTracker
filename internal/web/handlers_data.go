package web

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	apis "gotracker/internal/APIs"
	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// ---------- import / export ----------

var syncProviders = []struct {
	Key, Name, UserLabel, TokenLabel, Help string
	Push                                   bool
}{
	{"anilist", "AniList", "Username", "Access token (optional, enables two-way sync)", "Pull works with just a username. For push: create a client at anilist.co/settings/developer with redirect URL https://anilist.co/api/v2/oauth/pin, open https://anilist.co/api/v2/oauth/authorize?client_id=YOUR_ID&response_type=token and paste the token.", true},
	{"malonline", "MyAnimeList", "Username", "", "Your list must be public.", false},
	{"vndb", "VNDB", "Username or user id (u12345)", "API token (optional, for private lists)", "", false},
	{"steam", "Steam", "SteamID64 / vanity name / profile URL", "Web API key (optional, overrides the global one)", "", false},
	{"psn", "PlayStation", "", "NPSSO token", "Get it from ca.account.sony.com/api/v1/ssocookie while signed in. Tokens expire after ~2 months. ⚠ Unofficial Sony API (the same one Playnite uses) — use at your own risk.", false},
	{"xbox", "Xbox", "", "OpenXBL API key", "", false},
	{"kitsu", "Kitsu", "Username", "", "Public library.", false},
	{"shikimori", "Shikimori", "Username", "", "Public list.", false},
	{"openlibrary", "Open Library", "Username", "", "Public reading log.", false},
	{"calibre", "Calibre library", "Library folder on this computer (contains metadata.db)", "", "Books become owned entries linked to their files, so you can read them in GoTracker or open them in Calibre. Re-sync any time.", false},
	{"traktonline", "Trakt", "Username", "", "Needs a Trakt client ID set by the admin.", false},
}

func (s *Server) importPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	accounts := map[string]core.SyncAccount{}
	for _, a := range s.Store.SyncAccounts(u.ID) {
		accounts[a.Provider] = a
	}
	s.render(w, "import", s.page(r, "Import & Sync", "import", map[string]any{
		"Formats": imports.Formats, "Jobs": s.Jobs.List(u.ID), "SyncProviders": syncProviders, "Accounts": accounts,
	}))
}

func (s *Server) importFile(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		redirectMsg(w, r, "/import", "", "Upload failed: "+err.Error())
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
		redirectMsg(w, r, "/import", "", "Choose a file to import")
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
			for name, desc := range imports.ParseGoTrackerLists(files) {
				found := false
				for _, l := range s.Store.Lists(u.ID) {
					if strings.EqualFold(l.Name, name) {
						found = true
					}
				}
				if !found && name != "" {
					_ = s.Store.SaveList(&core.List{UserID: u.ID, Name: name, Description: desc})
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
	return s.Jobs.Start(userID, "Sync: "+imports.FormatName(provider), func(ctx context.Context, j *core.Job) error {
		j.SetVerbose(verbose)
		meta.ResetDown() // a retry must really retry, not reuse the last failure
		if core.IsEncrypted(token) {
			return core.ErrVaultLocked
		}
		j.Logf("Fetching from %s…", imports.FormatName(provider))
		var items []imports.Item
		var err error
		if provider == "calibre" {
			u, uerr := s.Store.GetUser(userID)
			lib, perr := core.CleanAbs(username)
			if uerr != nil || perr != nil || strings.Contains(lib, "..") || !s.pathAllowed(u, lib) {
				return fmt.Errorf("that folder is outside the media folders an admin allowed (Admin → Media)")
			}
			items, err = imports.ParseCalibre(lib)
			j.Logf("Calibre: %d books", len(items))
		} else {
			items, err = apis.Online(ctx, provider, username, token, s.Store.GetSetting, j)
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
	if old, err := s.Store.GetSyncAccount(u.ID, a.Provider); err == nil && a.Token == "" && r.FormValue("clear_token") != "on" {
		a.Token = old.Token
	}
	_ = s.Store.SaveSyncAccount(a)
	redirectMsg(w, r, "/import#sync", "Linked "+imports.FormatName(a.Provider), "")
}

func (s *Server) syncRun(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	a, err := s.Store.GetSyncAccount(u.ID, r.PathValue("provider"))
	if err != nil {
		redirectMsg(w, r, "/import#sync", "", "Not linked")
		return
	}
	job := s.startOnlineJob(u.ID, a.Provider, a.Username, a.Token, imports.Options{UserID: u.ID, Mode: "merge", FetchMeta: r.FormValue("fetch") != "off", ImagesDir: s.Store.ImagesDir()}, r.FormValue("verbose") == "on")
	redirect(w, r, "/jobs/"+job.ID)
}

func (s *Server) syncDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.Store.DeleteSyncAccount(u.ID, r.PathValue("provider"))
	redirectMsg(w, r, "/import#sync", "Unlinked", "")
}

func (s *Server) exportData(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	stamp := time.Now().Format("2006-01-02")
	switch r.PathValue("kind") {
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gotracker-%s-%s.csv"`, u.Username, stamp))
		_ = imports.ExportEntriesCSV(s.Store, u, w)
	case "activity":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gotracker-activity-%s-%s.csv"`, u.Username, stamp))
		_ = imports.ExportActivityCSV(s.Store, u.ID, w)
	case "zip":
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gotracker-backup-%s-%s.zip"`, u.Username, stamp))
		_ = imports.ExportZip(s.Store, u, w)
	default:
		http.NotFound(w, r)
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
		redirectMsg(w, r, "/import", "", "Job not found")
		return
	}
	s.render(w, "job", s.page(r, j.Name, "import", map[string]any{"Job": j.Snapshot()}))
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
	p, err := s.Store.Backup("manual")
	if err != nil {
		redirectMsg(w, r, "/admin#database", "", err.Error())
		return
	}
	redirectMsg(w, r, "/admin#database", "Backup created: "+filepath.Base(p), "")
}

func (s *Server) dbDownload(w http.ResponseWriter, r *http.Request) {
	tmp := filepath.Join(os.TempDir(), "gotracker-download-"+core.RandomToken(6)+".db")
	if err := s.Store.BackupTo(tmp); err != nil {
		http.Error(w, err.Error(), 500)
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
	tmp := filepath.Join(os.TempDir(), "gotracker-restore-"+core.RandomToken(6)+".db")
	out, err := os.Create(tmp) // #nosec G304 -- random temp name
	if err != nil {
		redirectMsg(w, r, "/admin#database", "", err.Error())
		return
	}
	_, _ = io.Copy(out, f)
	_ = out.Close()
	defer os.Remove(tmp)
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
