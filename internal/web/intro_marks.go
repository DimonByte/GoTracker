package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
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
			if old.Manual() {
				continue // typed in by someone: kept as it is
			}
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
	if had && ((m.IntroStart >= 0 && m.Credits >= 0) || m.Manual()) {
		writeJSON(w, 200, map[string]any{"found": true, "intro_start": m.IntroStart, "intro_end": m.IntroEnd, "credits": m.Credits})
		return
	}
	// chapters called "Opening" or "Credits" say it exactly, with no listening
	if !u.Settings.IntroDetectOff && intro.FFmpeg() != "" {
		if fp, ok := localFile(cur.Path); ok {
			if st, err := os.Stat(fp); err == nil {
				if in, err := probeFile(r.Context(), fp, st); err == nil {
					a, b, c := intro.NamedParts(in.Chapters)
					if had && a < 0 {
						a, b = m.IntroStart, m.IntroEnd
					}
					if had && c < 0 {
						c = m.Credits
					}
					if a >= 0 && c >= 0 || !had && (a >= 0 || c >= 0) {
						writeJSON(w, 200, map[string]any{"found": true, "intro_start": a, "intro_end": b, "credits": c, "chapters": true})
						return
					}
				}
			}
		}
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
		redirectMsg(w, r, "/settings#player", "", "Intro detection needs FFmpeg and “Find intros and end credits” turned on.")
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
	redirectMsg(w, r, "/settings#player", "Looking for intros and credits in your linked videos. It runs in the background, one season at a time.", "")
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

// introSet: POST /play/{id}/intro (f=N in the form) — times typed in for a file's intro
// (intro_start, intro_end) and end credits (credits), in seconds; an empty
// value keeps what was there, "-" clears it. Typed-in times are kept and not
// looked for again.
func (s *Server) introSet(w http.ResponseWriter, r *http.Request) {
	if q := r.URL.Query(); q.Get("f") == "" { // the file's number, sent in the form
		q.Set("f", r.FormValue("f"))
		r.URL.RawQuery = q.Encode()
	}
	_, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	cur, ok := fileAt(files, r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	m, had := s.Store.IntroMarkFor(cur.Path, cur.Size)
	if !had {
		m = core.IntroMark{IntroStart: -1, IntroEnd: -1, Credits: -1}
	}
	val := func(field string, old float64) (float64, error) {
		v := strings.TrimSpace(r.FormValue(field))
		switch v {
		case "":
			return old, nil
		case "-":
			return -1, nil
		}
		t, err := parseClock(v)
		if err != nil {
			return 0, fmt.Errorf("%q isn't a time (like 1:30 or 90)", v)
		}
		return t, nil
	}
	var err error
	if m.IntroStart, err = val("intro_start", m.IntroStart); err == nil {
		if m.IntroEnd, err = val("intro_end", m.IntroEnd); err == nil {
			m.Credits, err = val("credits", m.Credits)
		}
	}
	if err == nil && (m.IntroStart >= 0) != (m.IntroEnd >= 0) {
		err = errors.New("the intro needs both a start and an end")
	}
	if err == nil && m.IntroStart >= 0 && m.IntroEnd <= m.IntroStart {
		err = errors.New("the intro has to end after it starts")
	}
	if err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	m.Path, m.Size, m.Analysed = cur.Path, cur.Size, core.ManualIntro
	if err := s.Store.SaveIntroMark(m); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"found": true, "intro_start": m.IntroStart, "intro_end": m.IntroEnd, "credits": m.Credits, "manual": true})
}

// parseClock reads "1:02:03", "1:30" or "90" (seconds, decimals allowed).
func parseClock(v string) (float64, error) {
	parts := strings.Split(v, ":")
	if len(parts) > 3 {
		return 0, errors.New("too many parts")
	}
	t := 0.0
	for i, p := range parts {
		n, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || n < 0 || (i > 0 && n >= 60) {
			return 0, errors.New("not a time")
		}
		t = t*60 + n
	}
	return t, nil
}
