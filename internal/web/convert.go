package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/intro"
)

// A video in another quality (the player's Quality list): ffmpeg converts it
// while it plays, into HLS with fragmented MP4 pieces of 6 seconds. The list
// of pieces is known beforehand, so seeking starts a new run of ffmpeg at the
// piece that is asked for. The pieces are kept in the cache folder's "stream"
// folder while somebody watches, and deleted half an hour later. The file
// itself is only read.

const (
	convAhead = 40               // pieces a run may be ahead of what is watched (4 minutes)
	convKeep  = 20               // pieces kept behind it, for skipping back
	convIdle  = 45 * time.Second // a run nobody asks anything of ends
	convWait  = 40 * time.Second // how long a request waits for its piece
	convOld   = 30 * time.Minute // a video's pieces go this long after the last one was asked for
)

var errConvBusy = errors.New("this server is already converting as many videos as it may at once. Try again later, or play the original")

// convStream is one video in one quality; its viewers share the pieces.
type convStream struct {
	dir  string
	last int // the piece asked for last
	used time.Time
	runs map[string]*convRun // viewer → the run that works for them
}

// convRun is one run of ffmpeg.
type convRun struct {
	dir     string
	next    int // the piece it works on
	want    int // the one its viewer asked for last
	touched time.Time
	cancel  context.CancelFunc
	done    chan struct{}
	err     error // once done is closed
}

func (r *convRun) running() bool {
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

type converter struct {
	mu      sync.Mutex
	streams map[string]*convStream
	tidying bool
}

// converters holds one converter per cache folder.
var converters sync.Map

func (s *Server) converter() *converter {
	v, _ := converters.LoadOrStore(s.cacheDir(), &converter{streams: map[string]*convStream{}})
	return v.(*converter)
}

func segName(n int) string { return fmt.Sprintf("%05d.m4s", n) }

// collect moves the pieces a run has finished to its stream (c.mu held).
func (c *converter) collect(st *convStream, r *convRun) {
	if b, err := os.ReadFile(filepath.Join(r.dir, "init.mp4")); err == nil { // #nosec G304 -- a folder made here, a fixed name
		out := filepath.Join(st.dir, "init.mp4")
		if _, err := os.Stat(out); err != nil && len(b) > 0 {
			if os.WriteFile(out+".part", intro.PlainInit(b), 0o600) == nil { // #nosec G703 -- st.dir is a folder made here from a hash
				_ = os.Rename(out+".part", out)
			}
		}
	}
	for {
		from, to := filepath.Join(r.dir, segName(r.next)), filepath.Join(st.dir, segName(r.next))
		if _, err := os.Stat(from); err != nil {
			return
		}
		if _, err := os.Stat(to); err == nil {
			_ = os.Remove(from) // made before, or by another viewer's run
		} else if os.Rename(from, to) != nil {
			return
		}
		r.next++
	}
}

// piece waits for one file of a stream ("init.mp4" is n = -1) and returns
// where it is, starting ffmpeg when no run is about to make it.
func (c *converter) piece(ctx context.Context, key, viewer string, n, most int, job intro.Convert) (string, error) {
	name := "init.mp4"
	if n >= 0 {
		name = segName(n)
	}
	c.mu.Lock()
	st := c.streams[key]
	if st == nil {
		dir := filepath.Join(job.Dir, key)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			c.mu.Unlock()
			return "", err
		}
		st = &convStream{dir: dir, runs: map[string]*convRun{}}
		c.streams[key] = st
	}
	if !c.tidying {
		c.tidying = true
		go c.tidy()
	}
	c.mu.Unlock()
	out := filepath.Join(st.dir, name)
	stop := time.Now().Add(convWait)
	for {
		c.mu.Lock()
		if c.streams[key] != st { // tidied away in the meantime
			c.mu.Unlock()
			return "", errors.New("the conversion was stopped")
		}
		st.used = time.Now()
		r := st.runs[viewer]
		if r != nil {
			c.collect(st, r)
			r.touched = time.Now()
			r.want = max(n, 0)
		}
		if n >= 0 {
			st.last = n
		}
		if _, err := os.Stat(out); err == nil {
			c.mu.Unlock()
			return out, nil
		}
		// a run that is close to the piece is waited for; otherwise one starts there
		if r != nil && !r.running() && r.err != nil && !errors.Is(r.err, context.Canceled) {
			err := r.err
			delete(st.runs, viewer)
			c.mu.Unlock()
			return "", err
		}
		if r == nil || !r.running() || (n >= 0 && (n < r.next || n > r.next+4)) {
			if r != nil {
				r.cancel()
			}
			if job.Quality.Height > 0 && c.busy(st, viewer) >= most { // sound alone is little work
				c.mu.Unlock()
				return "", errConvBusy
			}
			c.start(st, viewer, max(n, 0), job)
		}
		c.mu.Unlock()
		if time.Now().After(stop) {
			return "", errors.New("converting this part took too long. A lower quality is faster")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(80 * time.Millisecond):
		}
	}
}

// busy counts the runs of everybody else (c.mu held).
func (c *converter) busy(st *convStream, viewer string) int {
	n := 0
	for _, o := range c.streams {
		for v, r := range o.runs {
			if (o != st || v != viewer) && r.running() {
				n++
			}
		}
	}
	return n
}

// start begins a run at piece n (c.mu held). When the piece before it is
// there, the run starts with that one, so the sound joins without a click.
func (c *converter) start(st *convStream, viewer string, n int, job intro.Convert) {
	first := n
	if n > 0 {
		if _, err := os.Stat(filepath.Join(st.dir, segName(n-1))); err == nil {
			first--
		}
	}
	dir, err := os.MkdirTemp(st.dir, "run-")
	ctx, cancel := context.WithCancel(context.Background())
	r := &convRun{dir: dir, next: first, want: n, touched: time.Now(), cancel: cancel, done: make(chan struct{}), err: err}
	st.runs[viewer] = r
	if err != nil {
		close(r.done)
		cancel()
		return
	}
	job.Dir, job.First = dir, first
	go func() {
		defer cancel()
		err := job.Run(ctx)
		if err != nil && ctx.Err() == nil && job.Encoder != "" {
			// the graphics card can't do it (now): the processor does
			core.Logf("Converting with %s didn't work (%v); using the processor", job.Encoder, err)
			job.Encoder = ""
			err = job.Run(ctx)
		}
		c.mu.Lock()
		if ctx.Err() != nil {
			err = context.Canceled
		}
		c.collect(st, r)
		r.err = err
		c.mu.Unlock()
		_ = os.RemoveAll(dir)
		close(r.done)
	}()
}

// tidy ends the runs nobody waits for and deletes old pieces, until nothing
// is left.
func (c *converter) tidy() {
	for {
		time.Sleep(time.Second)
		c.mu.Lock()
		for key, st := range c.streams {
			going := 0
			for v, r := range st.runs {
				if !r.running() {
					if time.Since(r.touched) > convIdle {
						delete(st.runs, v)
					}
					continue
				}
				going++
				c.collect(st, r)
				if time.Since(r.touched) > convIdle || r.next > r.want+convAhead {
					r.cancel()
				}
			}
			// far behind what is watched: made again if it's ever needed
			if len(st.runs) <= 1 {
				for n := st.last - convKeep - 1; n >= 0; n-- {
					if os.Remove(filepath.Join(st.dir, segName(n))) != nil {
						break
					}
				}
			}
			if going == 0 && time.Since(st.used) > convOld {
				_ = os.RemoveAll(st.dir)
				delete(c.streams, key)
			}
		}
		if len(c.streams) == 0 {
			c.tidying = false
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
	}
}

// StopConverting ends every conversion (GoTracker closes: on Windows ffmpeg
// would go on without it).
func StopConverting() {
	converters.Range(func(_, v any) bool {
		v.(*converter).stop()
		return true
	})
}

func (c *converter) stop() {
	c.mu.Lock()
	var runs []*convRun
	var dirs []string
	for key, st := range c.streams {
		for _, r := range st.runs {
			r.cancel()
			runs = append(runs, r)
		}
		dirs = append(dirs, st.dir)
		delete(c.streams, key)
	}
	c.mu.Unlock()
	for _, r := range runs {
		select {
		case <-r.done:
		case <-time.After(3 * time.Second):
		}
	}
	for _, d := range dirs {
		_ = os.RemoveAll(d) // folders made by piece()
	}
}

var (
	reSeg    = regexp.MustCompile(`^(\d{5})\.m4s$`)
	reViewer = regexp.MustCompile(`^[a-z0-9]{6,20}$`)
)

// serveConverted: GET /media/{id}/{n}/hls/{q}/{file} — a video in quality q
// (720 is 720p, "sound" its sound alone): index.m3u8, init.mp4 or a piece. ?c= names the page that
// plays it, ?a= the audio track.
func (s *Server) serveConverted(w http.ResponseWriter, r *http.Request) {
	u, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	set := s.streaming()
	f, ok := fileAt(files, r)
	qh, _ := strconv.Atoi(r.PathValue("q"))
	q, known := intro.QualityOf(qh)
	if r.PathValue("q") == "sound" { // only the sound, for a track the browser can't play
		known = true
	}
	if !ok || f.Kind != "video" || !known {
		http.NotFound(w, r)
		return
	}
	if !set.Convert {
		http.Error(w, "Converting videos is turned off on this server", http.StatusForbidden)
		return
	}
	p, ok := localFile(f.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	fi, err := os.Stat(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	in, err := probeFile(r.Context(), p, fi)
	if err != nil || in.Duration <= 0 {
		http.Error(w, "FFmpeg can't read this video", http.StatusUnprocessableEntity)
		return
	}
	pieces := int(math.Ceil(in.Duration / intro.SegSecs))
	viewer, track := r.URL.Query().Get("c"), max(0, formInt(r, "a"))
	if !reViewer.MatchString(viewer) {
		viewer = "browser"
	}
	w.Header().Set("Cache-Control", "private, no-store")
	name := r.PathValue("file")
	if name == "index.m3u8" {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = w.Write(playlist(in.Duration, pieces, fmt.Sprintf("?c=%s&a=%d", viewer, track)))
		return
	}
	n := -1
	if m := reSeg.FindStringSubmatch(name); m != nil {
		n, _ = strconv.Atoi(m[1])
	} else if name != "init.mp4" {
		http.NotFound(w, r)
		return
	}
	if n >= pieces || track > 64 {
		http.NotFound(w, r)
		return
	}
	sess, ip := core.SessionID(s.sessionToken(r)), clientIP(r)
	if err := s.startStream(u, sess, e, f.Name, f.EpLong(), ip); err != nil {
		http.Error(w, err.Error(), http.StatusTooManyRequests)
		return
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%d|%d|%s", p, fi.Size(), fi.ModTime().UnixNano(), qh, track, set.Encoder)))
	job := intro.Convert{Path: p, Dir: filepath.Join(s.cacheDir(), "stream"), Quality: q, Audio: track, HDR: in.HDR, Encoder: set.Encoder}
	out, err := s.converter().piece(r.Context(), hex.EncodeToString(sum[:12]), sess+viewer, n, set.ConvertMax, job)
	switch {
	case errors.Is(err, context.Canceled):
		return // the browser moved on
	case errors.Is(err, errConvBusy):
		http.Error(w, "This server is already converting as many videos as it may at once. Try again later, or play the original", http.StatusTooManyRequests)
		return
	case err != nil:
		core.Logf("Couldn't convert %s: %v", f.Name, err)
		http.Error(w, "This video couldn't be converted", http.StatusInternalServerError)
		return
	}
	b, err := os.ReadFile(out) // #nosec G304 -- a name made here, inside the cache folder
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", map[bool]string{true: "video/mp4", false: "audio/mp4"}[q.Height > 0])
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	var to http.ResponseWriter = w
	if set.Mbps > 0 && (!set.RemoteOnly || !localIP(ip)) {
		to = &capped{ResponseWriter: w, rate: float64(set.Mbps) * 1e6 / 8, start: time.Now()}
	}
	_, _ = to.Write(b)
}

// playlist lists every piece of a video that is secs long.
func playlist(secs float64, pieces int, query string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXT-X-INDEPENDENT-SEGMENTS\n#EXT-X-MAP:URI=\"init.mp4%s\"\n", intro.SegSecs, query)
	for i := range pieces {
		d := min(intro.SegSecs, secs-float64(i*intro.SegSecs))
		fmt.Fprintf(&b, "#EXTINF:%.3f,\n%s%s\n", d, segName(i), query)
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return []byte(b.String())
}

// convertChoice is one line of the player's Quality list.
type convertChoice struct {
	Height int    `json:"height"`
	Label  string `json:"label"`
	Kbps   int    `json:"kbps"`
}

func (s *Server) convertChoices(in intro.Info) []convertChoice {
	out := []convertChoice{}
	if !s.streaming().Convert || in.Duration <= 0 || in.VideoCodec == "" {
		return out
	}
	for _, q := range intro.QualitiesFor(in.Width, in.Height) {
		l := strconv.Itoa(q.Height) + "p"
		if q.Height == 2160 {
			l = "4K"
		}
		out = append(out, convertChoice{q.Height, l, q.Kbps + 192})
	}
	return out
}
