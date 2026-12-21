package web

import (
	"context"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Watching the media folders (Data Providers → This computer, admins): every
// 30 seconds the folders' modification times are compared with the last look.
// A folder's time changes when something is added, removed or renamed in it,
// so new episodes and albums are noticed without reading every file. Once a
// change has settled (nothing more for a while, so a copy still running isn't
// scanned half-way), each user's automatic scan runs: what they ticked under
// "Scanning" is added or linked.

var folderWatch struct {
	mu   sync.Mutex
	stop chan struct{}
}

const watchEvery = 30 * time.Second

// startFolderWatch starts (or stops) watching, as the setting says. Safe to
// call again after the media folders change.
func (s *Server) startFolderWatch() {
	folderWatch.mu.Lock()
	defer folderWatch.mu.Unlock()
	if folderWatch.stop != nil {
		close(folderWatch.stop)
		folderWatch.stop = nil
	}
	if s.Store.GetSetting("watch_folders") != "1" || len(s.mediaRoots()) == 0 {
		return
	}
	stop := make(chan struct{})
	folderWatch.stop = stop
	go s.watchFolders(stop)
}

func (s *Server) watchFolders(stop chan struct{}) {
	prev := s.folderSnapshot()
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	var changed time.Time
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		cur := s.folderSnapshot()
		if cur != prev {
			prev, changed = cur, time.Now()
			continue // wait for it to settle
		}
		if !changed.IsZero() {
			changed = time.Time{}
			core.Logf("The media folders changed: running the automatic scans")
			s.folderChanged()
		}
	}
}

// folderSnapshot sums up the folders (paths and modification times) of the
// media folders, four levels down: "Show/Season 1" and "Artist/Album" are
// covered. Excluded folders are left out.
func (s *Server) folderSnapshot() uint64 {
	h := fnv.New64a()
	excludes := s.mediaExcludes()
	n := 0
	for _, root := range s.mediaRoots() {
		root = filepath.Clean(root)
		depth0 := strings.Count(root, string(filepath.Separator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if p != root && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "$") || excludedPath(p, excludes)) {
				return filepath.SkipDir
			}
			if n++; n > 50000 {
				return filepath.SkipAll // a huge tree: what's been seen is enough
			}
			if fi, err := d.Info(); err == nil {
				_, _ = io.WriteString(h, p)
				_, _ = io.WriteString(h, strconv.FormatInt(fi.ModTime().UnixNano(), 36))
			}
			if strings.Count(p, string(filepath.Separator))-depth0 >= 4 {
				return filepath.SkipDir
			}
			return nil
		})
	}
	return h.Sum64()
}

// folderChanged runs the automatic scans of the users who chose what to scan
// (and weren't scanned in the last minute).
func (s *Server) folderChanged() {
	forgetMediaLists()
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		st := u.Settings
		if !st.AutoScanGames && len(st.AutoScanTypes) == 0 {
			continue
		}
		if on, unlocked := s.Store.VaultState(u.ID); on && !unlocked {
			continue
		}
		if last, err := time.Parse(time.RFC3339, st.LastAutoScan); err == nil && time.Since(last) < time.Minute {
			continue
		}
		s.startAutoScan(u)
	}
}

// ---------- artwork in the media folders ----------

// artToFolders: with "Save artwork into the media folders" on (admins), each
// linked title's cover and background are copied next to its files, as
// poster.jpg and fanart.jpg in its folder (or "Name-poster.jpg" beside a
// single film file), so other programs and you can see and change them. A file
// already there is never overwritten.
func (s *Server) artToFolders(ctx context.Context, u *core.User, j *core.Job) int {
	if s.Store.GetSetting("art_to_folders") != "1" {
		return 0
	}
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true, Limit: 100000})
	n := 0
	for _, e := range entries {
		if ctx.Err() != nil {
			break
		}
		if e.Media == nil || !s.pathAllowed(u, e.LocalPath) {
			continue
		}
		lp, ok := localFile(e.LocalPath)
		if !ok {
			continue
		}
		fi, err := os.Stat(lp)
		if err != nil {
			continue
		}
		dir, prefix := lp, ""
		if !fi.IsDir() {
			dir = filepath.Dir(lp)
			prefix = strings.TrimSuffix(filepath.Base(lp), filepath.Ext(lp)) + "-"
		}
		for _, a := range []struct{ local, name string }{{e.Media.CoverLocal, "poster"}, {e.Media.BackdropLocal, "fanart"}} {
			if a.local == "" {
				continue
			}
			rel := filepath.FromSlash(a.local) // "ab/abcdef.jpg", inside the images folder
			if !filepath.IsLocal(rel) {
				continue
			}
			src := filepath.Join(s.Store.ImagesDir(), rel)
			ext := strings.ToLower(filepath.Ext(src))
			if ext == "" {
				ext = ".jpg"
			}
			to, ok := inFolder(dir, prefix+a.name+ext)
			if !ok {
				continue
			}
			if _, err := os.Lstat(to); err == nil {
				continue // there already: yours, or from another program
			}
			if copyNewFile(src, to) == nil {
				n++
			}
		}
	}
	if n > 0 && j != nil {
		j.Logf("Saved %d pictures into the media folders", n)
	}
	return n
}

// copyNewFile copies src to a new file dst (failing if dst exists).
func copyNewFile(src, dst string) error {
	in, err := os.Open(src) // #nosec G304 -- a picture in GoTracker's own images folder
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 G304 -- a picture next to the user's media, readable like the media
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}
