package web

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Cached pictures of titles that are in someone's library (cast, characters,
// episode thumbnails…) can be kept when the cache is cleared, and refreshed:
// a refresh downloads each one again into cache/.fresh while the old copy
// keeps being shown, and a picture that changed replaces the old one the next
// time it is asked for (opening or reloading the entry).

func (s *Server) keepLibraryCache() bool { return s.Store.GetSetting("cache_keep_library") != "0" }

func (s *Server) freshDir() string { return filepath.Join(s.cacheDir(), ".fresh") }

var (
	freshOnce  sync.Once
	freshCount atomic.Int64 // pictures waiting in .fresh (0: skip the lookup)
)

// takeFresh swaps in a newer copy of u fetched by a cache refresh, if there is one.
func (s *Server) takeFresh(u string) {
	s.countFresh()
	if freshCount.Load() <= 0 {
		return
	}
	k := cacheKey(u) // hex: the names below never leave the cache folder
	news, _ := filepath.Glob(filepath.Join(s.freshDir(), k[:2], "x-"+k+".*"))
	if len(news) == 0 {
		return
	}
	root, err := os.OpenRoot(s.cacheDir()) // every change stays inside the cache folder
	if err != nil {
		return
	}
	defer root.Close()
	name := filepath.Base(news[0])
	olds, _ := filepath.Glob(filepath.Join(s.cacheDir(), k[:2], "x-"+k+".*"))
	for _, o := range olds {
		_ = root.Remove(filepath.Join(k[:2], filepath.Base(o)))
	}
	_ = root.MkdirAll(k[:2], 0o750)
	if root.Rename(filepath.Join(".fresh", k[:2], name), filepath.Join(k[:2], name)) == nil {
		freshCount.Add(-1)
	}
}

// countFresh counts, once, the newer copies waiting from before a restart.
func (s *Server) countFresh() {
	freshOnce.Do(func() {
		n := 0
		_ = filepath.WalkDir(s.freshDir(), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasPrefix(d.Name(), "x-") {
				n++
			}
			return nil
		})
		freshCount.Store(int64(n))
	})
}

// emptyCache empties the picture cache; with keep set the pictures of titles
// in a library stay. It returns how many files were removed.
func (s *Server) emptyCache(ctx context.Context, keep bool) int {
	if !keep {
		n, _ := countFiles(s.cacheDir())
		_ = os.RemoveAll(s.cacheDir())
		_ = os.MkdirAll(s.cacheDir(), 0o750)
		freshCount.Store(0)
		return n
	}
	lib := libraryCacheURLs(ctx, s.Store.DB)
	root, err := os.OpenRoot(s.cacheDir()) // deletes stay inside the folder
	if err != nil {
		return 0
	}
	defer root.Close()
	n := 0
	_ = filepath.WalkDir(s.cacheDir(), func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == "strips" && p != s.cacheDir() {
			return filepath.SkipDir // picture strips are their own part of Storage
		}
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		k := strings.TrimSuffix(strings.TrimPrefix(name, "x-"), filepath.Ext(name))
		if _, ok := lib[k]; ok && strings.HasPrefix(name, "x-") {
			return nil
		}
		if rel, err := filepath.Rel(s.cacheDir(), p); err == nil && root.Remove(rel) == nil {
			n++
		}
		return nil
	})
	return n
}

func countFiles(dir string) (int, error) {
	n := 0
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n, err
}

// refreshCache downloads every cached picture of the library titles again;
// the ones that changed wait in .fresh until they are next shown.
func (s *Server) refreshCache(ctx context.Context, j *core.Job) (checked, changed int) {
	lib := libraryCacheURLs(ctx, s.Store.DB)
	var urls []string
	for _, u := range lib {
		if s.cachedFile(u) != "" {
			urls = append(urls, u)
		}
	}
	j.SetProgress(0, len(urls))
	j.Logf("Checking %d cached pictures of titles in a library…", len(urls))
	fresh := s.freshDir()
	_ = os.MkdirAll(fresh, 0o750)
	var mu sync.Mutex
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, u := range urls {
		if ctx.Err() != nil || meta.Offline() {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(u string) {
			defer func() { <-sem; wg.Done(); j.Step() }()
			c, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if !meta.PictureOn(c, u) || publicHost(c, u) != nil { // the old copy stays
				return
			}
			name, err := meta.DownloadImage(c, u, fresh, "x")
			if err != nil {
				return
			}
			p := filepath.Join(fresh, filepath.FromSlash(name))
			nb, err1 := os.ReadFile(p)               // #nosec G304 -- inside the cache folder
			ob, err2 := os.ReadFile(s.cachedFile(u)) // #nosec G304 -- inside the cache folder
			mu.Lock()
			defer mu.Unlock()
			checked++
			if err1 == nil && err2 == nil && bytes.Equal(nb, ob) {
				_ = os.Remove(p) // unchanged
				return
			}
			changed++
			freshCount.Add(1)
		}(u)
	}
	wg.Wait()
	return checked, changed
}

// adminCacheRefresh: POST /admin/cache/refresh
func (s *Server) adminCacheRefresh(w http.ResponseWriter, r *http.Request) {
	if meta.Offline() {
		redirectMsg(w, r, "/admin#cache", "", "Online services are off. Turn them on in the network menu at the top first, then refresh the cache.")
		return
	}
	u := s.currentUser(r)
	s.countFresh()
	job := s.Jobs.Start(u.ID, "Refresh cached pictures", func(ctx context.Context, j *core.Job) error {
		checked, changed := s.refreshCache(ctx, j)
		j.Logf("Done: %d pictures checked, %d changed. The new ones are shown the next time their entry is opened.", checked, changed)
		return nil
	})
	redirect(w, r, "/jobs/"+job.ID)
}

// adminCacheSettings: POST /admin/cache — keep library pictures when clearing.
func (s *Server) adminCacheSettings(w http.ResponseWriter, r *http.Request) {
	v := "0"
	if r.FormValue("cache_keep_library") == "on" {
		v = "1"
	}
	_ = s.Store.SetSetting("cache_keep_library", v)
	_ = s.Store.SetSetting("image_cache", map[bool]string{true: "1", false: "0"}[r.FormValue("image_cache") == "on"])
	s.applyNetSettings()
	redirectMsg(w, r, "/admin#cache", "Cache settings saved", "")
}

func cacheClearNote(keep bool) string {
	if keep {
		return "Offline copies of cast and character photos, search results and episode thumbnails. Clearing keeps the ones of titles in a library (see Cached pictures below); the rest are downloaded again when shown"
	}
	return "Offline copies of cast and character photos, search results and episode thumbnails. Downloaded again when shown"
}
