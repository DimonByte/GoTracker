package web

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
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

func (s *Server) cacheDir() string { return filepath.Join(s.Store.DataDir, "cache") }

func cacheKey(u string) string {
	h := sha1.Sum([]byte(u))
	return hex.EncodeToString(h[:6])
}

func (s *Server) cachedFile(u string) string {
	k := cacheKey(u)
	matches, _ := filepath.Glob(filepath.Join(s.cacheDir(), k[:2], "x-"+k+".*"))
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

// cacheImageURL returns the URL the browser should use for a remote image.
func cacheImageURL(u string) string {
	if u == "" || strings.HasPrefix(u, "/") || strings.HasPrefix(u, "data:") {
		return u
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return "/cache?u=" + url.QueryEscape(u)
	}
	return ""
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
	mu, _ := fetchLocks.LoadOrStore(u, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	defer fetchLocks.Delete(u)
	if p := s.cachedFile(u); p != "" {
		return p, nil
	}
	if err := publicHost(ctx, u); err != nil {
		return "", err
	}
	os.MkdirAll(s.cacheDir(), 0o755)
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
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	p, err := s.ensureCached(ctx, u)
	if err != nil {
		// offline and never cached: placeholder (short cache so it retries later)
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Write([]byte(missingImageSVG))
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=2592000, immutable")
	http.ServeFile(w, r, p)
}

// prefetchPeople caches cast/staff/creator images of m in the background.
func (s *Server) prefetchPeople(m *core.Media) {
	var urls []string
	for _, list := range [][]core.Person{m.Cast, m.Staff, m.Creators} {
		for _, p := range list {
			if p.Image != "" {
				urls = append(urls, p.Image)
			}
		}
	}
	if len(urls) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for _, u := range urls {
			wg.Add(1)
			sem <- struct{}{}
			go func(u string) {
				defer wg.Done()
				defer func() { <-sem }()
				s.ensureCached(ctx, u)
			}(u)
		}
		wg.Wait()
	}()
}

// CacheSize returns the size of the image cache in bytes and file count.
func (s *Server) CacheSize() (int64, int) {
	var total int64
	n := 0
	filepath.WalkDir(s.cacheDir(), func(_ string, d os.DirEntry, err error) error {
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
	os.RemoveAll(s.cacheDir())
	os.MkdirAll(s.cacheDir(), 0o755)
	redirectMsg(w, r, "/admin#database", "Image cache cleared", "")
}
