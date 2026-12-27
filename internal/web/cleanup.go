package web

import (
	"context"
	"fmt"
	"gotracker/internal/core"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Automatic cleanup: data and files nothing refers to any more. Deleting an
// entry removes it from the database right away; this pass then removes what
// it leaves behind: the title's metadata (when no one else tracks it), its
// episode list, downloaded covers and backgrounds, and cached pictures (cast,
// episode thumbnails…). It runs once a day and from Admin → Storage.

type cleanupResult struct {
	Media, Rows          int64
	Images, Cache        int
	ImageBytes, CacheBys int64
	Twice                int // cached pictures that were there twice
	TwiceBytes           int64
	Took                 time.Duration
}

func (c cleanupResult) String() string {
	return fmt.Sprintf("removed %d unused titles, %d leftover rows, %d images (%s), %d cached pictures (%s) and %d duplicate pictures (%s)",
		c.Media, c.Rows, c.Images, humanBytes(c.ImageBytes), c.Cache, humanBytes(c.CacheBys), c.Twice, humanBytes(c.TwiceBytes))
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

var (
	reImgName = regexp.MustCompile(`(?i)[A-Za-z0-9_\-./]+\.(?:jpe?g|png|webp|gif|avif|bmp|ico)`)
	reURL     = regexp.MustCompile(`https?://[^\s"'<>\\]+`)
	jsonEsc   = strings.NewReplacer("\\u0026", "&", "\\u003c", "<", "\\u003e", ">", "\\u003d", "=", "\\/", "/")
	cleanMu   sync.Mutex
)

// cleanableExt are the image files the reference scan recognises (reImgName).
var cleanableExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".avif": true, ".bmp": true, ".ico": true}

// fileGrace keeps files that were written recently (a download may not be
// in the database yet).
const fileGrace = 48 * time.Hour

// Cleanup removes unused data and files. With dry set it only counts them.
func (s *Server) Cleanup(dry bool) (cleanupResult, error) {
	cleanMu.Lock()
	defer cleanMu.Unlock()
	start := time.Now()
	var res cleanupResult
	if !dry {
		res.Media, res.Rows = s.Store.CleanupOrphans()
	}
	// everything the database still mentions
	names := map[string]bool{}
	keys := map[string]bool{}
	err := s.Store.EachText(func(v string) {
		if strings.Contains(v, "\\") {
			v = jsonEsc.Replace(v)
		}
		for _, n := range reImgName.FindAllString(v, -1) {
			n = strings.ToLower(n)
			names[strings.TrimPrefix(n, "/img/")] = true
			names[filepath.Base(n)] = true
		}
		for _, u := range reURL.FindAllString(v, -1) {
			keys[cacheKey(u)] = true
		}
	})
	if err != nil {
		return res, err // never delete files when the references could not all be read
	}
	// and every picture link in the titles' metadata, read as JSON: the scan
	// above cuts a link short at an apostrophe or a quote, which would make
	// a cast or character picture of a title in a library look unused
	eachTitleLink(context.Background(), s.Store.DB, false, func(u, _, _ string) { keys[cacheKey(u)] = true })
	if len(names) == 0 && len(keys) == 0 {
		return res, nil // an empty database: nothing to compare with, keep everything
	}
	cutoff := time.Now().Add(-fileGrace)
	// old covers and other cached pictures: as long as the admin wants them kept
	coverCut, dropCovers := lifeCutoff(s.lifeOf("life_covers"))
	otherCut, dropOther := lifeCutoff(s.lifeOf("life_other"))
	if coverCut.After(cutoff) {
		coverCut = cutoff
	}
	if otherCut.After(cutoff) {
		otherCut = cutoff
	}
	// downloaded covers, backgrounds, uploads
	images := s.Store.ImagesDir()
	imgRoot, rerr := os.OpenRoot(images) // deletes stay inside the folder, even through links
	if rerr != nil {
		return res, nil
	}
	defer imgRoot.Close()
	_ = filepath.WalkDir(images, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !dropCovers {
			return nil
		}
		rel, rerr := filepath.Rel(images, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !cleanableExt[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil // a kind of file the reference scan doesn't look for: never delete it
		}
		if names[strings.ToLower(rel)] || names[strings.ToLower(d.Name())] {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil || fi.ModTime().After(coverCut) {
			return nil
		}
		if dry || imgRoot.Remove(filepath.FromSlash(rel)) == nil {
			res.Images++
			res.ImageBytes += fi.Size()
		}
		return nil
	})
	// cached pictures ("x-<key>.<ext>")
	cacheRoot, cerr := os.OpenRoot(s.cacheDir())
	if cerr != nil {
		res.Took = time.Since(start)
		return res, nil
	}
	defer cacheRoot.Close()
	_ = filepath.WalkDir(s.cacheDir(), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !dropOther {
			return nil
		}
		n := d.Name()
		if !strings.HasPrefix(n, "x-") {
			return nil
		}
		k := strings.TrimSuffix(strings.TrimPrefix(n, "x-"), filepath.Ext(n))
		if keys[k] {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil || fi.ModTime().After(otherCut) {
			return nil
		}
		rel, rerr := filepath.Rel(s.cacheDir(), p)
		if rerr != nil {
			return nil
		}
		if dry || cacheRoot.Remove(rel) == nil {
			res.Cache++
			res.CacheBys += fi.Size()
		}
		return nil
	})
	res.Twice, res.TwiceBytes = s.tidyCache(context.Background(), dry)
	res.Took = time.Since(start)
	return res, nil
}

// cleanupPass is the daily automatic cleanup (called by the scheduler).
func (s *Server) cleanupPass() {
	core.Logf("Daily cleanup of unused data…")
	if s.Store.GetSetting("auto_cleanup") == "0" {
		return
	}
	last, _ := time.Parse(time.RFC3339, s.Store.GetSetting("last_cleanup"))
	if time.Since(last) < 24*time.Hour {
		return
	}
	_ = s.Store.SetSetting("last_cleanup", time.Now().UTC().Format(time.RFC3339))
	res, err := s.Cleanup(false)
	if err != nil {
		log.Printf("cleanup failed: %v", err)
		return
	}
	if res.Media+res.Rows > 0 || res.Images+res.Cache+res.Twice > 0 {
		log.Printf("cleanup: %s", res)
	}
	_ = s.Store.SetSetting("last_cleanup_result", res.String())
}

// adminCleanup runs the cleanup now (POST /admin/cleanup; dry=1 only counts).
func (s *Server) adminCleanup(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("auto") != "" {
		v := "1"
		if r.FormValue("auto") == "off" {
			v = "0"
		}
		_ = s.Store.SetSetting("auto_cleanup", v)
	}
	if r.FormValue("dry") != "1" {
		s.runQuick(w, r, "Clean up unused data", "/admin#cleanup", s.cleanupNow)
		return
	}
	s.runQuick(w, r, "Look for unused data", "/admin#cleanup", func(context.Context) (string, error) {
		res, err := s.Cleanup(true)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Would remove %d images (%s), %d cached pictures (%s) and %d duplicate pictures (%s); unused titles and leftover rows are removed too.", res.Images, humanBytes(res.ImageBytes), res.Cache, humanBytes(res.CacheBys), res.Twice, humanBytes(res.TwiceBytes)), nil
	})
}
