package web

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Offline mode and image settings.
//
// Offline mode (the switch in the top bar, admins only) stops every request to
// the internet: metadata, sync, update checks and image downloads. Pages only
// show what is already stored or cached.
//
// The image cache keeps a local copy of every remote image the UI shows. It can be
// turned off to save disk space; the browser then loads those images straight
// from the sites (which they can see). Covers and backgrounds of your own
// titles are always stored locally either way.

var imageCacheOff atomic.Bool

// applyNetSettings loads offline mode and the image-cache switch from settings.
func (s *Server) applyNetSettings() {
	meta.SetOffline(s.Store.GetSetting("offline_mode") == "1")
	imageCacheOff.Store(s.Store.GetSetting("image_cache") == "0")
	s.loadSitesOff()
}

// sitesOff are the sites at least one person turned off for themselves.
var sitesOff atomic.Pointer[map[string]bool]

func (s *Server) loadSitesOff() {
	off := map[string]bool{}
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		for k, v := range u.Settings.ProviderOff {
			if v {
				off[k] = true
			}
		}
	}
	sitesOff.Store(&off)
}

// offForSomeone: a page's picture links don't know who is looking, so with the
// cache off such a picture goes through /cache, which does.
func offForSomeone(u string) bool {
	off := sitesOff.Load()
	return off != nil && slices.ContainsFunc(meta.PictureSites(u), func(k string) bool { return (*off)[k] })
}

func (s *Server) adminImages(w http.ResponseWriter, r *http.Request) {
	set := func(k, v string) { _ = s.Store.SetSetting(k, v) }
	set("image_compress", map[bool]string{true: "1", false: "0"}[r.FormValue("image_compress") == "on"])
	// the schedule itself is on Scheduled jobs now; only a form that still
	// sends it changes it
	if r.Form.Has("image_compress_days") {
		set("image_compress_sched", map[bool]string{true: "1", false: "0"}[r.FormValue("image_compress_sched") == "on"])
		if d, err := strconv.Atoi(r.FormValue("image_compress_days")); err == nil {
			set("image_compress_days", strconv.Itoa(clamp(d, 1, 30)))
		}
	}
	if q, err := strconv.Atoi(r.FormValue("image_quality")); err == nil {
		set("image_quality", strconv.Itoa(clamp(q, 40, 95)))
	}
	s.applyNetSettings()
	redirectMsg(w, r, "/admin#images", "Image settings saved", "")
}

func (s *Server) adminCompressImages(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	job := s.Jobs.Start(u.ID, "Compress images", func(ctx context.Context, j *core.Job) error {
		files, saved := s.compressAll(ctx, func(msg string) { j.SetCurrent(msg) })
		j.Logf("Done: %d images made smaller, %s saved.", files, core.FormatBytes(saved))
		s.noteCompressed(files, saved)
		return nil
	})
	redirect(w, r, "/jobs/"+job.ID)
}

// compressAll compresses every JPEG/PNG in the images and cache folders.
func (s *Server) compressAll(ctx context.Context, progress func(string)) (files int, saved int64) {
	for _, dir := range []string{s.Store.ImagesDir(), s.cacheDir()} {
		if ctx.Err() != nil {
			break
		}
		progress("Compressing " + dir)
		n, b := meta.CompressDir(ctx, dir, func(done int, sv int64) {
			progress(fmt.Sprintf("Compressed %d files, saved %s", files+done, core.FormatBytes(saved+sv)))
		})
		files += n
		saved += b
	}
	return files, saved
}

func (s *Server) noteCompressed(files int, saved int64) {
	_ = s.Store.SetSetting("last_image_compress", time.Now().UTC().Format(time.RFC3339))
	_ = s.Store.SetSetting("last_image_compress_result", fmt.Sprintf("%s: %d images made smaller, %s saved", time.Now().Format("2006-01-02 15:04"), files, core.FormatBytes(saved)))
}

// compressDays is how often scheduled compression runs (0: it is off).
func (s *Server) compressDays() int {
	if s.Store.GetSetting("image_compress_sched") != "1" {
		return 0
	}
	return s.compressDaysShown()
}

var compressRunning atomic.Bool

// compressPass is the scheduled compression of images already on disk
// (called by the scheduler). It works only on local files: nothing is fetched.
func (s *Server) compressPass(ctx context.Context) {
	days := s.compressDays()
	if days == 0 {
		return
	}
	last, _ := time.Parse(time.RFC3339, s.Store.GetSetting("last_image_compress"))
	if time.Since(last) < time.Duration(days)*24*time.Hour || !compressRunning.CompareAndSwap(false, true) {
		return
	}
	_ = s.Store.SetSetting("last_image_compress", time.Now().UTC().Format(time.RFC3339))
	go func() {
		defer compressRunning.Store(false)
		core.Logf("Scheduled image compression…")
		files, saved := s.compressAll(ctx, func(string) {})
		s.noteCompressed(files, saved)
		core.Logf("Scheduled image compression: %d images made smaller, %s saved", files, core.FormatBytes(saved))
	}()
}

// compressDaysShown is the interval the form shows, also while it is off.
func (s *Server) compressDaysShown() int {
	d, err := strconv.Atoi(s.Store.GetSetting("image_compress_days"))
	if err != nil || d < 1 || d > 30 {
		return 7
	}
	return d
}
