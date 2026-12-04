package web

import (
	"fmt"
	"gotracker/internal/core"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (s *Server) adminBackup2(w http.ResponseWriter, r *http.Request) {
	dir := strings.Trim(strings.TrimSpace(r.FormValue("backup2_dir")), `"`)
	if dir != "" {
		abs, err := core.CleanAbs(dir)
		if err != nil || strings.Contains(abs, "..") {
			redirectMsg(w, r, "/admin#database", "", "Enter a full folder path for the secondary backup")
			return
		}
		dir = abs
	}
	on := "0"
	if r.FormValue("backup2_enabled") == "on" {
		on = "1"
		if dir == "" {
			redirectMsg(w, r, "/admin#database", "", "Choose a folder for the secondary backup")
			return
		}
		if strings.Contains(dir, "..") {
			redirectMsg(w, r, "/admin#database", "", "Enter a full folder path for the secondary backup")
			return
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			redirectMsg(w, r, "/admin#database", "", "Cannot use that folder: "+err.Error())
			return
		}
		if abs, _ := filepath.Abs(dir); strings.HasPrefix(strings.ToLower(abs), strings.ToLower(s.Store.DataDir)) {
			redirectMsg(w, r, "/admin#database", "", "The secondary backup must be outside the data folder (another drive or a cloud-synced folder)")
			return
		}
	}
	_ = s.Store.SetSetting("backup2_enabled", on)
	_ = s.Store.SetSetting("backup2_dir", dir)
	_ = s.Store.SetSetting("backup2_keep", strconv.Itoa(max(1, formInt(r, "backup2_keep"))))
	img := "0"
	if r.FormValue("backup2_images") == "on" {
		img = "1"
	}
	_ = s.Store.SetSetting("backup2_images", img)
	if r.FormValue("now") == "1" && on == "1" {
		if _, err := s.Store.Backup("manual"); err != nil {
			redirectMsg(w, r, "/admin#database", "", err.Error())
			return
		}
		if e := s.Store.GetSetting("backup2_last_error"); e != "" {
			redirectMsg(w, r, "/admin#database", "", "Primary backup written, secondary failed: "+e)
			return
		}
		redirectMsg(w, r, "/admin#database", "Backed up to both locations", "")
		return
	}
	redirectMsg(w, r, "/admin#database", "Secondary backup settings saved", "")
}

func (s *Server) dbMigrate(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Migrate(); err != nil {
		redirectMsg(w, r, "/admin#database", "", "Update failed (your backup is in the list below): "+err.Error())
		return
	}
	redirectMsg(w, r, "/admin#database", fmt.Sprintf("Database is on schema v%d (latest)", s.Store.SchemaVersion()), "")
}

var (
	pendingPassMu sync.Mutex
	pendingPass   string
)

// PendingPassphrase is the passphrase of a database that was just encrypted, so the
// automatic restart can unlock it without asking (it never touches the disk).
func PendingPassphrase() string {
	pendingPassMu.Lock()
	defer pendingPassMu.Unlock()
	p := pendingPass
	pendingPass = ""
	return p
}

func (s *Server) dbEncrypt(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	p1, p2 := r.FormValue("passphrase"), r.FormValue("passphrase2")
	switch {
	case s.Store.Encrypted():
		redirectMsg(w, r, "/admin#encryption", "", "The database is already encrypted.")
		return
	case p1 != p2:
		redirectMsg(w, r, "/admin#encryption", "", "The two passphrases don't match.")
		return
	case r.FormValue("understand") != "on":
		redirectMsg(w, r, "/admin#encryption", "", "Tick the box to confirm you understand that a lost passphrase cannot be recovered.")
		return
	case s.Restart == nil:
		redirectMsg(w, r, "/admin#encryption", "", "This build can't restart itself; encryption needs a restart.")
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "system", Detail: "turned on whole-database encryption"})
	if err := s.Store.EncryptDatabase(p1, r.FormValue("delete_old") == "on"); err != nil {
		redirectMsg(w, r, "/admin#encryption", "", "Encryption failed: "+err.Error())
		return
	}
	pendingPassMu.Lock()
	pendingPass = p1
	pendingPassMu.Unlock()
	s.restartPage(w, r, "The database is now encrypted. GoTracker restarts and unlocks it this once; from now on it asks for the passphrase every time it starts.")
}

func (s *Server) dbDecrypt(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if s.Restart == nil {
		redirectMsg(w, r, "/admin#encryption", "", "This build can't restart itself.")
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "system", Detail: "turned off whole-database encryption"})
	if err := s.Store.DecryptDatabase(r.FormValue("passphrase")); err != nil {
		redirectMsg(w, r, "/admin#encryption", "", err.Error())
		return
	}
	s.restartPage(w, r, "The database is no longer encrypted. GoTracker restarts now.")
}

func (s *Server) dbPassphrase(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("new") != r.FormValue("new2") {
		redirectMsg(w, r, "/admin#encryption", "", "The two new passphrases don't match.")
		return
	}
	if err := s.Store.ChangeDatabasePassphrase(r.FormValue("old"), r.FormValue("new")); err != nil {
		redirectMsg(w, r, "/admin#encryption", "", err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: s.currentUser(r).ID, Action: "settings", Source: "system", Detail: "changed the database passphrase"})
	redirectMsg(w, r, "/admin#encryption", "Database passphrase changed. Encrypted backups were re-encrypted with it.", "")
}

func encSaved(st *core.Store) string {
	t, _ := st.EncryptionStatus()
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func encErr(st *core.Store) string {
	if _, err := st.EncryptionStatus(); err != nil {
		return err.Error()
	}
	return ""
}
