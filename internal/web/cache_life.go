package web

import (
	"context"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// How long cached pictures are kept (Admin → Storage → Cached pictures).
// The days count from when a picture was last shown, not from when it was
// saved: useFile moves a file's date on, at most once a day. 0 = forever.

type cacheLife struct {
	Key, Label, Hint string
	Def              int // days when nothing was chosen
	Days             int
}

// cacheLives are the kinds of picture with a lifespan of their own.
// i18n: text
var cacheLives = []cacheLife{
	{Key: "life_library", Label: "Pictures of titles in a library", Hint: "Cast, characters, staff and episode pictures. Downloaded again the next time they're shown"},
	{Key: "life_other", Label: "Everything else that was looked at", Hint: "Search results, recommendations and pictures of titles nobody has any more", Def: 2},
	{Key: "life_strips", Label: "Picture strips", Hint: "The previews along a video's seek bar. Made again the next time the video is played"},
	{Key: "life_frames", Label: "Video frames and audio tracks", Hint: "Pictures taken from your own videos and sound converted for the browser. Made again when needed"},
	{Key: "life_covers", Label: "Old covers and backgrounds", Hint: "Ones that were replaced, or whose title was deleted. Covers in use are always kept", Def: 2},
}

// lifeDays offered in the lists.
var lifeDays = []int{2, 7, 14, 30, 60, 90, 180, 365, 0}

// i18n: text
func lifeLabel(d int) string {
	switch d {
	case 0:
		return "Keep forever"
	case 365:
		return "1 year"
	}
	return strconv.Itoa(d) + " days"
}

func (s *Server) lifeOf(key string) int {
	for _, l := range cacheLives {
		if l.Key == key {
			if v, err := strconv.Atoi(s.Store.GetSetting(key)); err == nil && v >= 0 {
				return v
			}
			return l.Def
		}
	}
	return 0
}

func (s *Server) cacheLifeView() []cacheLife {
	out := append([]cacheLife(nil), cacheLives...)
	for i := range out {
		out[i].Days = s.lifeOf(out[i].Key)
	}
	return out
}

// lifeCutoff: files last used before it have outlived days. ok is false for "forever".
func lifeCutoff(days int) (time.Time, bool) {
	return time.Now().Add(-time.Duration(days) * 24 * time.Hour), days > 0
}

// useFile notes that a cached file was used today.
func useFile(p string) {
	// #nosec G703 -- p is a file the caller found in the cache folder by its hashed name, never a path from the request
	if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) > 24*time.Hour {
		now := time.Now()
		_ = os.Chtimes(p, now, now) // #nosec G703 -- see above
	}
}

// expireCache deletes the cached pictures that outlived their time; it
// returns how many files went and their size. ("Everything else" and old
// covers are Cleanup's: it knows what nothing uses any more.)
func (s *Server) expireCache(ctx context.Context) (n int, size int64) {
	base := s.cacheDir()
	root, err := os.OpenRoot(base) // deletes stay inside the folder
	if err != nil {
		return 0, 0
	}
	defer root.Close()
	drop := func(p string) {
		rel, err := filepath.Rel(base, p)
		if err != nil {
			return
		}
		fi, err := os.Stat(p)
		if err == nil && root.Remove(rel) == nil {
			n++
			size += fi.Size()
		}
	}
	older := func(d fs.DirEntry, cut time.Time) bool {
		fi, err := d.Info()
		return err == nil && fi.ModTime().Before(cut)
	}
	if cut, ok := lifeCutoff(s.lifeOf("life_library")); ok {
		lib := libraryCacheURLs(ctx, s.Store.DB)
		_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || ctx.Err() != nil {
				return nil
			}
			if d.IsDir() {
				if p != base && (d.Name() == "strips" || d.Name() == ".fresh") {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if !strings.HasPrefix(name, "x-") || !older(d, cut) {
				return nil
			}
			if _, ok := lib[strings.TrimSuffix(strings.TrimPrefix(name, "x-"), filepath.Ext(name))]; ok {
				drop(p)
			}
			return nil
		})
	}
	if cut, ok := lifeCutoff(s.lifeOf("life_frames")); ok {
		for _, sub := range []string{"frames", "audio"} {
			ds, _ := os.ReadDir(filepath.Join(base, sub))
			for _, d := range ds {
				if !d.IsDir() && older(d, cut) {
					drop(filepath.Join(base, sub, d.Name()))
				}
			}
		}
	}
	if cut, ok := lifeCutoff(s.lifeOf("life_strips")); ok {
		ds, _ := os.ReadDir(filepath.Join(base, "strips"))
		for _, d := range ds {
			dir := filepath.Join(base, "strips", d.Name())
			fi, err := os.Stat(filepath.Join(dir, "strips.json"))
			if !d.IsDir() || err != nil || !fi.ModTime().Before(cut) {
				continue
			}
			// noted, so a scan doesn't make them again straight away; playing the video does
			_ = root.MkdirAll(expiredStrips, 0o750)
			if f, err := root.Create(filepath.Join(expiredStrips, d.Name())); err == nil {
				_ = f.Close()
			}
			files, _ := os.ReadDir(dir)
			for _, f := range files {
				drop(filepath.Join(dir, f.Name()))
			}
			_ = root.Remove(filepath.Join("strips", d.Name()))
		}
	}
	return n, size
}

// expiredStrips holds an empty file for each video whose strips ran out.
const expiredStrips = "strips-expired"

// stripsExpired: these strips were removed for being old, not never made.
func (s *Server) stripsExpired(dir string) bool {
	if s.lifeOf("life_strips") == 0 {
		return false
	}
	_, err := os.Stat(filepath.Join(s.cacheDir(), expiredStrips, filepath.Base(dir)))
	return err == nil
}

// expirePass runs once a day (the scheduler), whether or not Clean up is on:
// a lifespan is something the admin chose.
func (s *Server) expirePass() {
	last, _ := time.Parse(time.RFC3339, s.Store.GetSetting("last_cache_expiry"))
	if time.Since(last) < 24*time.Hour {
		return
	}
	_ = s.Store.SetSetting("last_cache_expiry", time.Now().UTC().Format(time.RFC3339))
	if n, size := s.expireCache(context.Background()); n > 0 {
		log.Printf("cache: removed %d pictures not shown for a while (%s)", n, humanBytes(size))
	}
}

// adminCacheLife: POST /admin/cache/life — saves the lifespans and applies them now.
func (s *Server) adminCacheLife(w http.ResponseWriter, r *http.Request) {
	for _, l := range cacheLives {
		if v, err := strconv.Atoi(r.FormValue(l.Key)); err == nil && v >= 0 && v <= 3650 {
			_ = s.Store.SetSetting(l.Key, strconv.Itoa(v))
		}
	}
	n, size := s.expireCache(r.Context())
	msg := "Saved"
	if n > 0 {
		msg += ". Removed " + strconv.Itoa(n) + " " + plural(n, "file", "files") + " (" + humanBytes(size) + ") past their time"
	}
	redirectMsg(w, r, "/admin#cache", msg, "")
}
