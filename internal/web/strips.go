package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/intro"
)

// Scrubbing previews made ahead of time (Admin → Streaming, on unless turned
// off): for each video, strips of small pictures that the player draws while
// the pointer moves along the seek bar, so a picture shows straight away
// instead of after the video has jumped there. Made one video at a time, in
// the background (automatic scans) and the first time a video is played;
// kept in the cache folder's "strips" folder.

type stripInfo struct {
	Interval float64 `json:"interval"` // seconds between pictures
	Cols     int     `json:"cols"`
	Rows     int     `json:"rows"`
	Sheets   int     `json:"sheets"`
	Src      string  `json:"src,omitempty"` // the video, for the Storage tab
}

// stripQueue makes strips one video at a time.
var stripQueue = struct {
	once    sync.Once
	ch      chan string
	pending sync.Map // path → true while queued or being made
}{ch: make(chan string, 512)}

func (s *Server) stripsOn() bool { return s.Store.GetSetting("scrub_strips") != "0" }

// stripDir is where a file's strips go: by path, size and time, so a
// changed file gets new ones.
func (s *Server) stripDir(p string, st os.FileInfo) string {
	sum := sha256.Sum256([]byte(p + "|" + strconv.FormatInt(st.Size(), 10) + "|" + st.ModTime().UTC().String()))
	return filepath.Join(s.Store.CacheDir(), "strips", hex.EncodeToString(sum[:])[:16])
}

// stripsReady returns a file's strips when they've been made.
func (s *Server) stripsReady(path string) (stripInfo, string, bool) {
	p, ok := localFile(path)
	if !ok {
		return stripInfo{}, "", false
	}
	st, err := os.Stat(p)
	if err != nil {
		return stripInfo{}, "", false
	}
	dir := s.stripDir(p, st)
	b, err := os.ReadFile(filepath.Join(dir, "strips.json")) // #nosec G304 -- inside the cache folder, named by a hash
	if err != nil {
		return stripInfo{}, dir, false
	}
	var in stripInfo
	if json.Unmarshal(b, &in) != nil || in.Sheets == 0 {
		return stripInfo{}, dir, false
	}
	return in, dir, true
}

// queueStrips asks for a file's strips to be made (once; it's skipped when
// they're there already). It reports false when the queue is full.
func (s *Server) queueStrips(path string) bool {
	if !s.stripsOn() || intro.FFmpeg() == "" {
		return false
	}
	if _, _, ok := s.stripsReady(path); ok {
		return true
	}
	if _, busy := stripQueue.pending.LoadOrStore(path, true); busy {
		return true
	}
	stripQueue.once.Do(func() { go s.stripWorker() })
	select {
	case stripQueue.ch <- path:
		return true
	default:
		stripQueue.pending.Delete(path)
		return false
	}
}

func (s *Server) stripWorker() {
	for path := range stripQueue.ch {
		if s.stripsOn() {
			if err := s.makeStrips(path); err != nil {
				debugf("strips: %s: %v", filepath.Base(path), err)
			}
		}
		stripQueue.pending.Delete(path)
	}
}

func (s *Server) makeStrips(path string) error {
	p, ok := localFile(path)
	if !ok {
		return fmt.Errorf("outside the folders GoTracker may use")
	}
	st, err := os.Stat(p)
	if err != nil {
		return err
	}
	dir := s.stripDir(p, st)
	if _, err := os.Stat(filepath.Join(dir, "strips.json")); err == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	dur := 0.0
	ck := p + "|" + strconv.FormatInt(st.Size(), 10) + "|" + st.ModTime().String()
	if v, ok := probeCache.Load(ck); ok {
		dur = v.(intro.Info).Duration
	} else if in, err := intro.Probe(ctx, p); err == nil {
		probeCache.Store(ck, in)
		dur = in.Duration
	}
	if dur <= 0 {
		return fmt.Errorf("couldn't tell how long it is")
	}
	// about 500 pictures for any length, never closer than 5 seconds apart
	interval := math.Max(5, math.Round(dur/500))
	tmp := dir + ".part"
	_ = os.RemoveAll(tmp)
	n, err := intro.Strips(ctx, p, interval, tmp)
	if err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	b, _ := json.Marshal(stripInfo{Interval: interval, Cols: intro.StripCols, Rows: intro.StripRows, Sheets: n, Src: p})
	if err := os.WriteFile(filepath.Join(tmp, "strips.json"), b, 0o600); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	_ = os.RemoveAll(dir)
	return os.Rename(tmp, dir)
}

// serveStrips: GET /media/{id}/{n}/strips — the strips of a video as JSON
// (202 while they're being made; 404 when they're turned off or can't be).
func (s *Server) serveStrips(w http.ResponseWriter, r *http.Request) {
	_, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	if !ok || f.Kind != "video" || !s.stripsOn() {
		http.NotFound(w, r)
		return
	}
	if in, dir, ok := s.stripsReady(f.Path); ok {
		useFile(filepath.Join(dir, "strips.json"))
		w.Header().Set("Cache-Control", "private, no-cache")
		writeJSON(w, 200, map[string]any{"interval": in.Interval, "cols": in.Cols, "rows": in.Rows, "sheets": in.Sheets,
			"base": fmt.Sprintf("/media/%d/%d/strips/", e.ID, f.Index)})
		return
	}
	if !s.queueStrips(f.Path) {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, 202, map[string]any{"pending": true})
}

// serveStripSheet: GET /media/{id}/{n}/strips/{i} — one sheet (1-based).
func (s *Server) serveStripSheet(w http.ResponseWriter, r *http.Request) {
	_, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	i, err := strconv.Atoi(r.PathValue("i"))
	if !ok || err != nil || i < 1 || i > 999 {
		http.NotFound(w, r)
		return
	}
	in, dir, ready := s.stripsReady(f.Path)
	if !ready || i > in.Sheets {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=604800")
	http.ServeFile(w, r, filepath.Join(dir, fmt.Sprintf("s%03d.jpg", i)))
}

// stripPass (automatic scans): queues strips for the videos of linked
// entries that don't have them yet, a few hundred per scan.
func (s *Server) stripPass(ctx context.Context, u *core.User) {
	if !s.stripsOn() || intro.FFmpeg() == "" {
		return
	}
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true, Limit: 100000})
	queued := 0
	for _, e := range entries {
		if ctx.Err() != nil || queued >= 300 {
			return
		}
		if e.Media == nil || !s.pathAllowed(u, e.LocalPath) {
			continue
		}
		files, _, err := s.entryMediaFiles(e)
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.Kind != "video" || f.Hidden {
				continue
			}
			if _, dir, ok := s.stripsReady(f.Path); ok || dir != "" && s.stripsExpired(dir) {
				continue
			}
			if !s.queueStrips(f.Path) {
				return // the queue is full; the next scan carries on
			}
			queued++
		}
	}
}
