package web

import (
	"context"
	"crypto/sha1" // #nosec G505 -- cache keys only
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// The image cache keeps a local copy of every remote image the UI shows
// (cast photos, character art, search results...). Covers and backgrounds of
// tracked titles are stored separately in images/ and never expire.

func (s *Server) cacheDir() string { return s.Store.CacheDir() }

func cacheKey(u string) string {
	h := sha1.Sum([]byte(u)) // #nosec G401 -- cache key, not security (changing it would orphan existing offline copies)
	return hex.EncodeToString(h[:6])
}

// cachedAt remembers where each cached picture is, so showing one costs a look
// at that file instead of listing its whole folder (cache folder + key → path).
var cachedAt sync.Map

func (s *Server) cachedFile(u string) string {
	k := cacheKey(u)
	return pictureFile(filepath.Join(s.cacheDir(), k[:2]), "x-"+k)
}

// savedPicture finds the cover or background of a title that was downloaded
// from the address with this cache key: it is shown instead of getting the
// same picture again for the cache.
func (s *Server) savedPicture(k string) string {
	if len(k) != 12 || strings.Trim(k, "0123456789abcdef") != "" {
		return ""
	}
	for _, name := range []string{"c-" + k, "b-" + k} {
		dir := filepath.Dir(filepath.Join(s.Store.ImagesDir(), filepath.FromSlash(core.ImageRel(name))))
		if p := pictureFile(dir, name); p != "" {
			return p
		}
	}
	return ""
}

// pictureFile finds a picture by its name without the ending.
func pictureFile(dir, name string) string {
	id := dir + "|" + name
	if p, ok := cachedAt.Load(id); ok {
		if _, err := os.Stat(p.(string)); err == nil { // #nosec G703 -- a path found below, by its hashed name
			return p.(string)
		}
		cachedAt.Delete(id) // cleaned up, or replaced by a copy of another format
	}
	matches, _ := filepath.Glob(filepath.Join(dir, name+".*"))
	if len(matches) > 0 {
		cachedAt.Store(id, matches[0])
		return matches[0]
	}
	return ""
}

// dropCached deletes the copy of one picture.
func (s *Server) dropCached(u string) {
	root, err := os.OpenRoot(s.cacheDir()) // the delete stays inside the cache folder
	if err != nil {
		return
	}
	defer root.Close()
	if p := s.cachedFile(u); p != "" {
		_ = root.Remove(filepath.Join(cacheKey(u)[:2], filepath.Base(p)))
	}
}

// cacheImageURL returns the URL the browser should use for a remote image.
func cacheImageURL(u string) string {
	if u == "" || strings.HasPrefix(u, "data:") {
		return u
	}
	if strings.HasPrefix(u, "/") {
		// a path on this server; "//host" and "/\host" would be another site
		if len(u) > 1 && (u[1] == '/' || u[1] == '\\') {
			return ""
		}
		return u
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		// with the cache off the browser loads the image itself — except in
		// offline mode, or from a site that is off, where only what's already
		// cached may be shown
		if imageCacheOff.Load() && !meta.Offline() && meta.PictureOn(context.Background(), u) && !offForSomeone(u) {
			return u
		}
		return "/cache?u=" + url.QueryEscape(u)
	}
	return ""
}

// cacheImageURLStrict is like cacheImageURL, but a missing image gives a 404
// (so the page can show its own fallback) instead of the grey placeholder.
func cacheImageURLStrict(u string) string {
	v := cacheImageURL(u)
	if strings.HasPrefix(v, "/cache?") {
		v += "&strict=1"
	}
	return v
}

// publicHost refuses to fetch from loopback/private networks (SSRF protection).
func publicHost(ctx context.Context, raw string) error {
	pu, err := url.Parse(raw)
	if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") {
		return errors.New("bad url")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, pu.Hostname())
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if ip.IP.IsLoopback() || ip.IP.IsPrivate() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsUnspecified() || ip.IP.IsMulticast() {
			return errors.New("refusing to fetch from a private address")
		}
	}
	return nil
}

var fetchLocks sync.Map // url -> *sync.Mutex (avoid fetching the same image twice at once)

func (s *Server) ensureCached(ctx context.Context, u string) (string, error) {
	if p := s.cachedFile(u); p != "" {
		return p, nil
	}
	if p := s.savedPicture(cacheKey(u)); p != "" {
		return p, nil
	}
	mu, _ := fetchLocks.LoadOrStore(u, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	defer fetchLocks.Delete(u)
	if p := s.cachedFile(u); p != "" {
		return p, nil
	}
	if p := s.savedPicture(cacheKey(u)); p != "" {
		return p, nil
	}
	if meta.Offline() {
		return "", meta.ErrOffline
	}
	if !meta.PictureOn(ctx, u) { // before its name is even looked up
		return "", meta.ErrOff
	}
	if err := meta.CheckURL(u); err != nil {
		return "", err
	}
	if err := publicHost(ctx, u); err != nil {
		return "", err
	}
	_ = os.MkdirAll(s.cacheDir(), 0o750)
	name, err := meta.DownloadImage(ctx, u, s.cacheDir(), "x")
	if err != nil {
		return "", err
	}
	return filepath.Join(s.cacheDir(), filepath.FromSlash(name)), nil
}

const missingImageSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 60"><rect width="40" height="60" fill="#1d2330"/><path d="M14 26h12M14 32h8" stroke="#3d475c" stroke-width="2" stroke-linecap="round"/></svg>`

// serveCache serves /cache?u=<remote url>, downloading it on first use.
func (s *Server) serveCache(w http.ResponseWriter, r *http.Request) {
	u := r.URL.Query().Get("u")
	s.takeFresh(u) // a newer copy from a cache refresh replaces the old one now
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	had := s.cachedFile(u) != "" || s.savedPicture(cacheKey(u)) != ""
	p, err := s.ensureCached(ctx, u)
	// a picture site can turn a download away when the entry page asks for many
	// at once (and the background copy is busy with the same ones): try again
	// twice, so the first visit shows every face instead of a grey square
	for try := 1; err != nil && !errors.Is(err, meta.ErrOff) && try <= 2 && !meta.Offline() && ctx.Err() == nil; try++ {
		select {
		case <-ctx.Done():
		case <-time.After(time.Duration(try) * 700 * time.Millisecond):
			p, err = s.ensureCached(ctx, u)
		}
	}
	if err == nil && !had && incognito(r) {
		s.noteIncognitoFile(p) // deleted again when incognito ends
	} else if err == nil && !had && imageCacheOff.Load() {
		defer s.dropCached(u) // only passed on: no copies are kept
	}
	if err != nil {
		if r.URL.Query().Get("strict") == "1" {
			http.Error(w, "image not available", http.StatusNotFound)
			return
		}
		// offline and never cached: placeholder (short cache so it retries later);
		// online, the browser mustn't keep it at all, so the next look tries again
		w.Header().Set("Content-Type", "image/svg+xml")
		if meta.Offline() {
			w.Header().Set("Cache-Control", "private, max-age=300")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
		_, _ = w.Write([]byte(missingImageSVG))
		return
	}
	// the browser shows its own copy at once and looks for a newer one behind
	// it, so a picture a cache refresh replaced still turns up by itself
	if incognito(r) {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=3600, stale-while-revalidate=2592000")
	}
	useFile(p)
	http.ServeFile(w, r, p) // #nosec G703 -- p comes from cachedFile: a glob inside the cache folder for a hex key
}

// prefetchPeople makes an entry work offline: in the background it fetches the
// episode list if there is none yet (shows and anime) and caches every image an
// entry page can show — cast, characters, voice actors, staff, episode
// thumbnails (and their fallbacks) and recommendation covers. Covers and
// backgrounds are stored separately when the title is saved.
func (s *Server) prefetchPeople(ctx context.Context, m *core.Media) {
	if m == nil || meta.Offline() || imageCacheOff.Load() {
		return
	}
	go func() { // #nosec G118 -- outlives the request on purpose
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		defer cancel()
		var urls []string
		add := func(u string) {
			if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
				urls = append(urls, u)
			}
		}
		for _, list := range [][]core.Person{m.Cast, m.Staff, m.Creators} {
			for _, p := range list {
				add(p.Image)
				add(p.ActorImage)
			}
		}
		add(m.Extra["cover_fallback"])
		var recs []map[string]any
		if json.Unmarshal([]byte(m.Extra["recs"]), &recs) == nil {
			for _, r := range recs {
				if c, ok := r["c"].(string); ok {
					add(c)
				}
			}
		}
		if m.ID != 0 && (m.Type == core.TV || m.Type == core.Anime) {
			eps := s.Store.MediaEpisodes(m.ID)
			if len(eps) == 0 {
				c, cancelEp := context.WithTimeout(ctx, 90*time.Second)
				if fresh, err := s.Reg.FetchEpisodes(c, m); err == nil && len(fresh) > 0 {
					if err := s.Store.SaveMediaEpisodes(m.ID, fresh); err == nil {
						eps = fresh
					}
				}
				cancelEp()
			}
			for _, e := range eps {
				add(e.Thumb)
				add(e.ThumbAlt)
			}
		}
		s.cacheURLs(ctx, urls)
	}()
}

// cacheURLs downloads images into the offline cache, four at a time.
func (s *Server) cacheURLs(ctx context.Context, urls []string) {
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	seen := map[string]bool{}
	for _, u := range urls {
		if seen[u] || ctx.Err() != nil {
			continue
		}
		seen[u] = true
		wg.Add(1)
		sem <- struct{}{}
		go func(u string) {
			defer wg.Done()
			defer func() { <-sem }()
			_, _ = s.ensureCached(ctx, u)
		}(u)
	}
	wg.Wait()
}

// CacheSize returns the size of the image cache in bytes and file count.
func (s *Server) CacheSize() (int64, int) {
	var total int64
	n := 0
	_ = filepath.WalkDir(s.cacheDir(), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
				n++
			}
		}
		return nil
	})
	return total, n
}

func (s *Server) clearCache(w http.ResponseWriter, r *http.Request) {
	s.emptyCache(r.Context(), s.keepLibraryCache())
	redirectMsg(w, r, "/admin#storage", "Image cache cleared", "")
}
