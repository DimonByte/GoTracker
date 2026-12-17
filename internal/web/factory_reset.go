package web

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"gotracker/internal/core"
)

// factoryReset: POST /admin/factory-reset — back to a fresh install. An
// admin's password and the word RESET are asked for. The database is backed
// up first and the images folder is moved aside (not deleted), so nothing is
// lost for good; media files are never touched.
func (s *Server) factoryReset(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	back := "/admin#reset"
	if r.FormValue("confirm") != "RESET" {
		redirectMsg(w, r, back, "", "Type RESET (in capitals) to confirm. Nothing was changed.")
		return
	}
	if s.tooManyFails("reset:" + clientIP(r)) {
		redirectMsg(w, r, back, "", "Too many wrong passwords: wait 15 minutes. Nothing was changed.")
		return
	}
	if _, err := s.Store.Authenticate(u.Username, r.FormValue("password")); err != nil {
		s.recordFail("reset:" + clientIP(r))
		redirectMsg(w, r, back, "", "That password is wrong. Nothing was changed.")
		return
	}
	if _, err := s.Store.Backup("before-factory-reset"); err != nil {
		redirectMsg(w, r, back, "", "Couldn't back up the database first, so nothing was changed: "+err.Error())
		return
	}
	// an empty database, made the way a new install makes it
	tmp, err := os.MkdirTemp("", "gotracker-fresh-")
	if err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	defer os.RemoveAll(tmp)
	fresh, err := core.Open(tmp)
	if err != nil {
		redirectMsg(w, r, back, "", "Couldn't make an empty database: "+err.Error())
		return
	}
	_ = fresh.Close()
	if err := s.Store.RestoreFrom(filepath.Join(tmp, "gotracker.db")); err != nil {
		redirectMsg(w, r, back, "", "Reset failed, the database is as it was: "+err.Error())
		return
	}
	// pictures moved aside, the image cache emptied (it fills again by itself)
	stamp := time.Now().Format("20060102-150405")
	img := filepath.Join(s.Store.DataDir, "images")
	if st, err := os.Stat(img); err == nil && st.IsDir() {
		aside := filepath.Join(s.Store.DataDir, "before-reset-"+stamp)
		if os.MkdirAll(aside, 0o750) == nil && os.Rename(img, filepath.Join(aside, "images")) == nil {
			_ = os.MkdirAll(img, 0o750)
		}
	}
	_ = s.emptyCache(r.Context(), false)
	log.Printf("factory reset by %s", core.LogSafe(u.Username))
	core.Logf("Factory reset: a backup of the database is in backups/, the pictures in before-reset-%s", stamp)
	if s.Restart != nil {
		s.restartPage(w, r, "GoTracker was reset. It restarts now and opens first-time setup.")
		return
	}
	redirectMsg(w, r, "/", "GoTracker was reset. Restart it to finish.", "")
}
