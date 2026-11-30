package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// ---------- data folder ----------

// PointerFile is where GoTracker remembers a custom data folder
// (<user config dir>/GoTracker/location.txt). Set by main.
var PointerFile string

// DataDirFromFlag is true when -data / GOTRACKER_DATA overrides the pointer file.
var DataDirFromFlag bool

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		return copyFile(p, target)
	})
}

// moveDataDir copies the database (consistently), images, backups and cache to newDir,
// records it as the data folder and restarts GoTracker.
func (s *Server) moveDataDir(w http.ResponseWriter, r *http.Request) {
	newDir := strings.Trim(strings.TrimSpace(r.FormValue("path")), `"`)
	fail := func(msg string) { redirectMsg(w, r, "/admin#database", "", msg) }
	if newDir == "" {
		fail("Enter a folder")
		return
	}
	abs, err := core.CleanAbs(newDir)
	if err != nil || !filepath.IsAbs(strings.Trim(newDir, `"`)) || strings.Contains(abs, "..") {
		fail("Enter a full folder path, e.g. D:\\GoTracker or /srv/gotracker")
		return
	}
	oldAbs, _ := filepath.Abs(s.Store.DataDir)
	if strings.EqualFold(abs, oldAbs) {
		fail("That is already the data folder")
		return
	}
	if rel, err := filepath.Rel(oldAbs, abs); err == nil && !strings.HasPrefix(rel, "..") {
		fail("The new folder cannot be inside the current data folder")
		return
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		fail("Cannot create folder: " + err.Error())
		return
	}
	if _, err := os.Stat(filepath.Join(abs, "gotracker.db")); err == nil || core.IsEncryptedDB(abs) {
		fail("That folder already contains a GoTracker database — pick an empty folder")
		return
	}
	if PointerFile == "" {
		fail("This build cannot remember a data folder")
		return
	}
	dbName := "gotracker.db"
	if s.Store.Encrypted() {
		dbName = core.EncryptedDBName
	}
	if err := s.Store.BackupTo(filepath.Join(abs, dbName)); err != nil {
		fail("Copying the database failed: " + err.Error())
		return
	}
	for _, d := range []string{"images", "backups", "cache"} {
		if err := copyTree(filepath.Join(oldAbs, d), filepath.Join(abs, d)); err != nil {
			fail("Copying " + d + " failed: " + err.Error())
			return
		}
	}
	// verify the copy before switching
	var test *core.Store
	if s.Store.Encrypted() {
		test, err = core.OpenEncrypted(abs, s.Store.Passphrase())
	} else {
		test, err = core.Open(abs)
	}
	if err != nil {
		fail("The copied database could not be opened: " + err.Error())
		return
	}
	ok := test.Check().OK
	_ = test.Close()
	if !ok {
		fail("The copied database failed its integrity check — nothing was switched")
		return
	}
	_ = os.MkdirAll(filepath.Dir(PointerFile), 0o750)
	if err := os.WriteFile(PointerFile, []byte(abs+"\n"), 0o600); err != nil {
		fail("Could not save the new location: " + err.Error())
		return
	}
	if r.FormValue("delete_old") == "on" {
		_ = os.WriteFile(filepath.Join(abs, ".cleanup-old"), []byte(oldAbs), 0o600)
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: s.currentUser(r).ID, Action: "settings", Source: "system", Detail: "data folder moved from " + oldAbs + " to " + abs})
	msg := "Data copied to " + abs + "."
	if DataDirFromFlag {
		msg += " Note: GoTracker was started with -data / GOTRACKER_DATA, which overrides this — update your shortcut or variable."
	}
	s.restartPage(w, r, msg)
}

// restartPage tells the browser to wait, then restarts the process.
func (s *Server) restartPage(w http.ResponseWriter, r *http.Request, msg string) {
	if s.Restart == nil {
		redirectMsg(w, r, "/admin#database", msg+" Please restart GoTracker to use it.", "")
		return
	}
	p := s.page(r, "Restarting", "admin", map[string]any{"Msg": msg})
	s.render(w, "restart", p)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	s.Restart()
}

func (s *Server) restartNow(w http.ResponseWriter, r *http.Request) {
	s.restartPage(w, r, "Restarting GoTracker.")
}

// shutdownNow stops GoTracker (POST /admin/shutdown): the page says so, then
// the web server stops and the database is saved and closed.
func (s *Server) shutdownNow(w http.ResponseWriter, r *http.Request) {
	if s.Shutdown == nil {
		redirectMsg(w, r, "/admin#updates", "", "This copy of GoTracker can't stop itself — close it where it runs.")
		return
	}
	u := s.currentUser(r)
	log.Printf("shut down from the web page by %s", core.LogSafe(u.Username))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(stoppedPage))
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go func() {
		time.Sleep(500 * time.Millisecond) // let the page reach the browser first
		s.Shutdown()
	}()
}

const stoppedPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>GoTracker has stopped</title><style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0f1117;color:#e7e9ee;font:16px/1.5 system-ui,sans-serif}
main{max-width:440px;padding:32px;border:1px solid #2a2f3a;border-radius:16px;background:#161a22;text-align:center}h1{font-size:1.4rem;margin:0 0 8px}p{color:#a5acb8;margin:6px 0}</style></head>
<body><main><h1>GoTracker has stopped</h1><p>Your library was saved and the server is shut down.</p><p>Start GoTracker again to keep tracking. You can close this tab.</p></main></body></html>`

func (s *Server) ping(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

// CleanupOldDataDir removes a previous data folder after a move (called at start).
func CleanupOldDataDir(dataDir string) {
	marker := filepath.Join(dataDir, ".cleanup-old")
	b, err := os.ReadFile(marker) // #nosec G304 -- fixed file name inside the data folder
	if err != nil {
		return
	}
	_ = os.Remove(marker)
	old, err := core.CleanAbs(strings.TrimSpace(string(b)))
	if err != nil || strings.EqualFold(old, filepath.Clean(dataDir)) {
		return
	}
	// only ever clean a folder that really is an old GoTracker data folder
	if _, e1 := os.Stat(filepath.Join(old, "gotracker.db")); e1 != nil && !core.IsEncryptedDB(old) { // #nosec G703 -- checking that the old folder is a GoTracker data folder
		return
	}
	for _, f := range []string{"gotracker.db", "gotracker.db-wal", "gotracker.db-shm", core.EncryptedDBName} {
		_ = os.Remove(filepath.Join(old, f)) // #nosec G703 -- validated GoTracker data folder chosen by the admin
	}
	for _, d := range []string{"images", "backups", "cache"} {
		_ = os.RemoveAll(filepath.Join(old, d)) // #nosec G703 -- validated GoTracker data folder chosen by the admin
	}
	_ = os.Remove(old) // #nosec G703 -- only succeeds when empty
}

// ---------- update check (GitHub releases) ----------

// UpdateRepo is the GitHub repository checked for new releases.
const UpdateRepo = "DimonByte/GoTracker"

// UpdateInfo describes the newest release.
type UpdateInfo struct {
	Latest    string
	URL       string
	Notes     string
	Published string
	Newer     bool
	Err       string
	Checked   time.Time
	Assets    []struct{ Name, URL string }
}

var (
	updMu    sync.Mutex
	updCache UpdateInfo
)

func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

// newerVersion reports whether a is a newer version than b.
func newerVersion(a, b string) bool {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// CheckUpdate asks GitHub for the latest release (cached for 6 hours unless forced).
func (s *Server) CheckUpdate(ctx context.Context, force bool) UpdateInfo {
	updMu.Lock()
	c := updCache
	updMu.Unlock()
	if !force && !c.Checked.IsZero() && time.Since(c.Checked) < 6*time.Hour {
		return c
	}
	info := UpdateInfo{Checked: time.Now()}
	var rel struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	data, err := meta.Do(ctx, "GET", "https://api.github.com/repos/"+UpdateRepo+"/releases/latest", nil, map[string]string{"Accept": "application/vnd.github+json"})
	var he *meta.HTTPError
	switch {
	case errors.As(err, &he) && he.Status == 404:
		info.Err = "No releases have been published on GitHub yet."
	case err != nil:
		info.Err = err.Error()
	default:
		if err := json.Unmarshal(data, &rel); err != nil {
			info.Err = err.Error()
		} else {
			info.Latest, info.URL, info.Notes, info.Published = rel.TagName, rel.HTMLURL, rel.Body, rel.PublishedAt
			info.Newer = newerVersion(rel.TagName, Version)
			for _, a := range rel.Assets {
				info.Assets = append(info.Assets, struct{ Name, URL string }{a.Name, a.URL})
			}
		}
	}
	updMu.Lock()
	updCache = info
	updMu.Unlock()
	return info
}

func (s *Server) updateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	info := s.CheckUpdate(ctx, true)
	switch {
	case info.Err != "":
		redirectMsg(w, r, "/admin#updates", "", "Update check: "+info.Err)
	case info.Newer:
		redirectMsg(w, r, "/admin#updates", "GoTracker "+info.Latest+" is available (you have "+Version+").", "")
	default:
		redirectMsg(w, r, "/admin#updates", "You're up to date ("+Version+").", "")
	}
}

var _ = io.EOF
var _ = fmt.Sprint
