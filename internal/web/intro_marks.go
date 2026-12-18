package web

import (
	"context"
	"net/http"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/intro"
)

// Intro and credits: when a video of a season is played, the season's files
// are listened to in the background (FFmpeg, when installed) to find the
// opening that repeats in every episode and where the end credits start.
// The players then offer "Skip intro" over the intro and "Next episode" at
// the credits; without FFmpeg (or when nothing is found) the fixed "Skip
// intro" jump from Settings stays.

// Seasons are listened to one at a time, in a line: a season someone is
// watching goes to the front. They're added when files are linked to an
// entry, when a video is played, and by "Find intros now" in Settings. What's
// found is saved for each file (by path and size), so it's only done once.
var introJobs = struct {
	sync.Mutex
	on    map[string]bool // season folders waiting or being listened to
	line  []seasonJob
	busy  bool
	done  int // seasons finished since the line was last empty
	total int
	now   string // the folder being listened to
}{on: map[string]bool{}}

// seasonJob is a season to listen to: its files, then (for a season with a
// single episode) a few borrowed from another season of the same show to
// compare with. Only the season's own files get their times saved.
type seasonJob struct {
	files []MediaFile
	own   int // files[:own] are the season's own
}

// queueSeason puts a season in the line; front: someone is watching it now.
// borrow are episodes of another season, for a season of one episode.
func (s *Server) queueSeason(group []MediaFile, front bool, borrow ...MediaFile) {
	if len(group)+len(borrow) < 2 || len(group) == 0 {
		return
	}
	job := seasonJob{files: append(append([]MediaFile{}, group...), borrow...), own: len(group)}
	key := filepath.Dir(group[0].Path)
	introJobs.Lock()
	defer introJobs.Unlock()
	if introJobs.on[key] {
		if front && introJobs.now != key {
			for i, g := range introJobs.line {
				if filepath.Dir(g.files[0].Path) == key {
					introJobs.line = append(introJobs.line[:i], introJobs.line[i+1:]...)
					introJobs.line = append([]seasonJob{g}, introJobs.line...)
					break
				}
			}
		}
		return
	}
	introJobs.on[key] = true
	introJobs.total++
	if front {
		introJobs.line = append([]seasonJob{job}, introJobs.line...)
	} else {
		introJobs.line = append(introJobs.line, job)
	}
	if !introJobs.busy {
		introJobs.busy = true
		go s.introWorker()
	}
}

func (s *Server) introWorker() {
	for {
		introJobs.Lock()
		if len(introJobs.line) == 0 {
			introJobs.busy, introJobs.done, introJobs.total, introJobs.now = false, 0, 0, ""
			introJobs.Unlock()
			return
		}
		g := introJobs.line[0]
		introJobs.line = introJobs.line[1:]
		key := filepath.Dir(g.files[0].Path)
		introJobs.now = key
		left := len(introJobs.line)
		introJobs.Unlock()
		debugf("intro: listening to %s (%d files, %d borrowed; %d seasons waiting)", key, g.own, len(g.files)-g.own, left)
		t := time.Now()
		s.listenSeason(g)
		debugf("intro: %s done in %s", key, time.Since(t).Round(time.Second))
		introJobs.Lock()
		delete(introJobs.on, key)
		introJobs.done++
		introJobs.Unlock()
	}
}

// introQueueState: how far the line has got (for Settings).
func introQueueState() (done, total int, now string) {
	introJobs.Lock()
	defer introJobs.Unlock()
	return introJobs.done, introJobs.total, introJobs.now
}

// listenSeason finds the intro and credits of a season's files and saves them.
func (s *Server) listenSeason(job seasonJob) {
	group := job.files
	if stopped, _ := intro.Stopped(); stopped || intro.FFmpeg() == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	paths := make([]string, len(group))
	for i, f := range group {
		paths[i] = f.Path
	}
	found := intro.Season(ctx, paths)
	if stopped, _ := intro.Stopped(); stopped || ctx.Err() != nil {
		// ffmpeg is broken: don't remember "nothing found" for these files
		return
	}
	for _, f := range group[:job.own] {
		m, ok := found[f.Path]
		if !ok {
			m = intro.Marks{IntroStart: -1, IntroEnd: -1, Credits: -1}
		}
		// found before: a later listen (with a new or doubled episode) doesn't undo it
		if old, had := s.Store.IntroMarkFor(f.Path, f.Size); had {
			if m.IntroStart < 0 && old.IntroStart >= 0 {
				m.IntroStart, m.IntroEnd = old.IntroStart, old.IntroEnd
			}
			if m.Credits < 0 && old.Credits >= 0 {
				m.Credits = old.Credits
			}
		}
		debugf("intro: %s intro %.1f–%.1f s, credits %.1f s (-1: not found)", filepath.Base(f.Path), m.IntroStart, m.IntroEnd, m.Credits)
		_ = s.Store.SaveIntroMark(core.IntroMark{Path: f.Path, Size: f.Size, IntroStart: m.IntroStart, IntroEnd: m.IntroEnd, Credits: m.Credits})
	}
}

// seasons splits an entry's videos into seasons (one per folder).
func seasons(files []MediaFile) [][]MediaFile {
	by := map[string][]MediaFile{}
	var order []string
	for _, f := range files {
		if f.Kind != "video" || f.Hidden {
			continue
		}
		d := filepath.Dir(f.Rel)
		if _, ok := by[d]; !ok {
			order = append(order, d)
		}
		by[d] = append(by[d], f)
	}
	var out [][]MediaFile
	for _, d := range order {
		g := by[d]
		sort.SliceStable(g, func(i, j int) bool { return g[i].Index < g[j].Index })
		out = append(out, g)
	}
	return out
}

// borrowFor picks up to 3 episodes from the season nearest to g (by season
// number, else by folder order), so a season with one episode so far can be
// compared with the rest of the show: the intro is usually the same.
func borrowFor(all [][]MediaFile, g []MediaFile) []MediaFile {
	if len(g) == 0 {
		return nil
	}
	pos, sn := -1, g[0].Season
	for i, x := range all {
		if len(x) > 0 && filepath.Dir(x[0].Path) == filepath.Dir(g[0].Path) {
			pos = i
		}
	}
	best, bestD := -1, 1<<30
	for i, x := range all {
		if i == pos || len(x) == 0 {
			continue
		}
		d := abs(i - pos)
		if sn > 0 && x[0].Season > 0 {
			d = abs(x[0].Season-sn)*1000 + d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	if best < 0 {
		return nil
	}
	return all[best][:min(3, len(all[best]))]
}

// queueEntryIntros lines up an entry's seasons that haven't been listened to;
// again: also those where nothing was found before. A season of one episode
// is compared with another season of the show; one where nothing was found
// is tried again after a day (more episodes may have arrived). It returns how
// many seasons were lined up.
func (s *Server) queueEntryIntros(u *core.User, e *core.Entry, again bool) int {
	if u.Settings.IntroDetectOff || intro.FFmpeg() == "" || e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		return 0
	}
	files, _, err := s.entryMediaFiles(e)
	if err != nil {
		return 0
	}
	all := seasons(files)
	n := 0
	for _, g := range all {
		var borrow []MediaFile
		if len(g) < 2 {
			if borrow = borrowFor(all, g); len(borrow) == 0 {
				continue
			}
		}
		need := false
		for _, f := range g {
			m, ok := s.Store.IntroMarkFor(f.Path, f.Size)
			stale := false
			if t, err := time.Parse(time.RFC3339, m.Analysed); ok && err == nil && m.IntroStart < 0 && m.Credits < 0 {
				stale = time.Since(t) > 24*time.Hour && (len(g) < 2 || time.Since(t) > 30*24*time.Hour)
			}
			if !ok || stale || (again && m.IntroStart < 0 && m.Credits < 0) {
				need = true
				break
			}
		}
		if need {
			s.queueSeason(g, false, borrow...)
			n++
		}
	}
	return n
}

// introSweep: every few hours, every user's linked shows are checked for
// episodes whose intro hasn't been looked for (new files, never played).
func (s *Server) introSweep() {
	if intro.FFmpeg() == "" {
		return
	}
	if t, err := time.Parse(time.RFC3339, s.Store.GetSetting("intro_sweep")); err == nil && time.Since(t) < 6*time.Hour {
		return
	}
	_ = s.Store.SetSetting("intro_sweep", core.Now())
	us, err := s.Store.ListUsers()
	if err != nil {
		return
	}
	for _, u := range us {
		if u.Settings.IntroDetectOff {
			continue
		}
		es, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true, Limit: 100000})
		if err != nil {
			continue
		}
		for _, e := range es {
			if t := e.Media.Type; t == core.TV || t == core.Anime {
				s.queueEntryIntros(u, e, false)
			}
		}
	}
}

// seasonFiles are the playable videos in the same folder as cur, in order.
func seasonFiles(files []MediaFile, cur MediaFile) []MediaFile {
	dir := filepath.Dir(cur.Rel)
	var out []MediaFile
	for _, f := range files {
		if f.Kind == "video" && !f.Hidden && filepath.Dir(f.Rel) == dir {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

// introGet: GET /play/{id}/intro?f= — where this file's intro and credits are.
func (s *Server) introGet(w http.ResponseWriter, r *http.Request) {
	u, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	cur, ok := fileAt(files, r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	m, had := s.Store.IntroMarkFor(cur.Path, cur.Size)
	if had && m.IntroStart >= 0 && m.Credits >= 0 {
		writeJSON(w, 200, map[string]any{"found": true, "intro_start": m.IntroStart, "intro_end": m.IntroEnd, "credits": m.Credits})
		return
	}
	// the intro or the credits weren't found: playing it looks again (at most
	// once an hour, so replaying doesn't keep FFmpeg busy)
	if had {
		res := map[string]any{"found": m.IntroStart >= 0 || m.Credits >= 0, "intro_start": m.IntroStart, "intro_end": m.IntroEnd, "credits": m.Credits}
		t, err := time.Parse(time.RFC3339, m.Analysed)
		if !u.Settings.IntroDetectOff && intro.FFmpeg() != "" && (err != nil || time.Since(t) > time.Hour) {
			if stopped, _ := intro.Stopped(); !stopped && s.queueForPlay(files, cur) {
				res["pending"] = true
				debugf("intro: looking again at %s (nothing found %s)", cur.Rel, m.Analysed)
			}
		}
		writeJSON(w, 200, res)
		return
	}
	if stopped, why := intro.Stopped(); stopped && !u.Settings.IntroDetectOff {
		writeJSON(w, 200, map[string]any{"found": false, "error": "Intro detection stopped: ffmpeg failed 3 times. " + why})
		return
	}
	if u.Settings.IntroDetectOff || intro.FFmpeg() == "" {
		writeJSON(w, 200, map[string]any{"found": false, "ffmpeg": intro.FFmpeg() != ""})
		return
	}
	if !s.queueForPlay(files, cur) {
		writeJSON(w, 200, map[string]any{"found": false, "alone": true})
		return
	}
	writeJSON(w, 200, map[string]any{"found": false, "pending": true})
}

// queueForPlay puts the season of the file being played at the front of the
// line. The only episode of its season is compared with another season of
// the show; with none it returns false (nothing is remembered, so it's tried
// again later).
func (s *Server) queueForPlay(files []MediaFile, cur MediaFile) bool {
	group := seasonFiles(files, cur)
	var borrow []MediaFile
	if len(group) < 2 {
		if borrow = borrowFor(seasons(files), group); len(borrow) == 0 {
			return false
		}
	}
	s.queueSeason(group, true, borrow...)
	return true
}

// findIntrosNow: POST /settings/find-intros — line up every season of your
// linked videos that hasn't been listened to, and those where nothing was
// found before (more episodes may have been added since).
func (s *Server) findIntrosNow(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u.Settings.IntroDetectOff || intro.FFmpeg() == "" {
		redirectMsg(w, r, "/settings#playback", "", "Intro detection needs FFmpeg and “Find intros and end credits” turned on.")
		return
	}
	go func() {
		es, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true, Limit: 100000})
		if err != nil {
			return
		}
		for _, e := range es {
			if t := e.Media.Type; t == core.TV || t == core.Anime || t == core.Movie {
				s.queueEntryIntros(u, e, true)
			}
		}
	}()
	redirectMsg(w, r, "/settings#playback", "Looking for intros and credits in your linked videos. It runs in the background, one season at a time.", "")
}

// introState: GET /settings/intros.json — how far "Find intros now" has got.
func (s *Server) introState(w http.ResponseWriter, r *http.Request) {
	done, total, now := introQueueState()
	name := ""
	if now != "" {
		name = filepath.Base(filepath.Dir(now)) + " › " + filepath.Base(now) // "She-ra › Season 5"
	}
	writeJSON(w, 200, map[string]any{"done": done, "total": total, "now": name})
}

// debugf logs only in debug mode (Admin → Console).
func debugf(format string, args ...any) { core.Debugf(format, args...) }
