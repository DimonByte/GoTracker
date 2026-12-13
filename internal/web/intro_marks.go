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

var introRuns = struct {
	sync.Mutex
	on map[string]bool // season folders being analysed now
}{on: map[string]bool{}}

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
	if m, ok := s.Store.IntroMarkFor(cur.Path, cur.Size); ok {
		writeJSON(w, 200, map[string]any{"found": m.IntroStart >= 0 || m.Credits >= 0, "intro_start": m.IntroStart, "intro_end": m.IntroEnd, "credits": m.Credits})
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
	group := seasonFiles(files, cur)
	if len(group) < 2 {
		_ = s.Store.SaveIntroMark(core.IntroMark{Path: cur.Path, Size: cur.Size, IntroStart: -1, IntroEnd: -1, Credits: -1})
		writeJSON(w, 200, map[string]any{"found": false})
		return
	}
	key := filepath.Dir(cur.Path)
	introRuns.Lock()
	running := introRuns.on[key]
	introRuns.on[key] = true
	introRuns.Unlock()
	if !running {
		go func() {
			defer func() { introRuns.Lock(); delete(introRuns.on, key); introRuns.Unlock() }()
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
			for _, f := range group {
				m, ok := found[f.Path]
				if !ok {
					m = intro.Marks{IntroStart: -1, IntroEnd: -1, Credits: -1}
				}
				_ = s.Store.SaveIntroMark(core.IntroMark{Path: f.Path, Size: f.Size, IntroStart: m.IntroStart, IntroEnd: m.IntroEnd, Credits: m.Credits})
			}
		}()
	}
	writeJSON(w, 200, map[string]any{"found": false, "pending": true})
}
