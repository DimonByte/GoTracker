// Package intro finds the opening and closing credits of a season's episodes
// by listening for the part that repeats: the theme song is the same audio in
// every episode. FFmpeg (when installed) reads a few minutes of sound from the
// start and the end of each file; each is turned into an audio fingerprint
// (one 32-bit number per 1/8 s, from how the energy moves between frequency
// bands), and two episodes' fingerprints are slid against each other to find
// the longest stretch that matches.
package intro

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"math"
	"math/bits"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
)

const (
	rate    = 8000 // samples a second (mono)
	frame   = 2048 // samples per fingerprint frame (~0.26 s)
	hop     = 1024 // a fingerprint every 0.128 s
	bands   = 33
	step    = float64(hop) / rate
	minLen  = 15.0  // an intro / credits at least this long (seconds)
	maxLen  = 150.0 // an intro at most this long
	headLen = 360.0 // how much of the start to listen to
	tailLen = 360.0 // and of the end
)

// Marks are where a file's intro and credits are, in seconds (-1 = not found).
type Marks struct {
	IntroStart, IntroEnd, Credits float64
}

var (
	ffOnce sync.Once
	ffPath string
)

// FFmpeg is the path of the ffmpeg program, "" when it isn't installed.
func FFmpeg() string {
	ffOnce.Do(func() {
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			ffPath = p
		}
	})
	return ffPath
}

// After maxFails failed runs of ffmpeg in a row, detection stops until
// GoTracker restarts, and the last error is kept to show in Settings.
const maxFails = 3

var fails struct {
	sync.Mutex
	n       int
	stopped bool
	last    string
}

// ErrStopped is returned once ffmpeg has failed maxFails times in a row.
var ErrStopped = errors.New("intro detection stopped after ffmpeg failed 3 times")

// Stopped says whether detection gave up, and ffmpeg's last error.
func Stopped() (bool, string) {
	fails.Lock()
	defer fails.Unlock()
	return fails.stopped, fails.last
}

func failed(err error) {
	fails.Lock()
	defer fails.Unlock()
	fails.n++
	fails.last = err.Error()
	if fails.n >= maxFails && !fails.stopped {
		fails.stopped = true
		log.Printf("intro detection stopped: ffmpeg failed %d times in a row; last error: %s", fails.n, fails.last)
	}
}

func worked() {
	fails.Lock()
	fails.n = 0
	fails.Unlock()
}

var durRe = regexp.MustCompile(`Duration: (\d+):(\d\d):(\d\d(?:\.\d+)?)`)

// clip is a piece of a file's sound as fingerprints, with where it starts.
type clip struct {
	at   float64 // seconds into the file
	fp   []uint32
	half []uint32 // the same, starting half a step later (for sound that isn't lined up)
	dur  float64  // the whole file's length
}

func newClip(pcm []float64) clip {
	c := clip{fp: fingerprint(pcm)}
	if len(pcm) > hop/2 {
		c.half = fingerprint(pcm[hop/2:])
	}
	return c
}

// found is a matching stretch in seconds: where it starts in each clip, and how long.
type found struct{ a, b, n float64 }

// matchClips matches two clips, trying the second one at both phases.
func matchClips(a, b clip) found {
	s := match(a.fp, b.fp)
	f := found{float64(s.a) * step, float64(s.b) * step, float64(s.n) * step}
	if b.half != nil {
		if h := match(a.fp, b.half); float64(h.n)*step > f.n {
			f = found{float64(h.a) * step, float64(h.b)*step + step/2, float64(h.n) * step}
		}
	}
	return f
}

// read decodes part of a file's sound with ffmpeg. fromEnd reads the last
// seconds instead of the first.
func read(ctx context.Context, path string, seconds float64, fromEnd bool) (clip, error) {
	ff := FFmpeg()
	if ff == "" {
		return clip{}, errors.New("ffmpeg isn't installed")
	}
	if st, _ := Stopped(); st {
		return clip{}, ErrStopped
	}
	c, err := run(ctx, ff, path, seconds, fromEnd)
	if err != nil && ctx.Err() == nil {
		failed(err)
	} else if err == nil {
		worked()
	}
	return c, err
}

func run(ctx context.Context, ff, path string, seconds float64, fromEnd bool) (clip, error) {
	args := []string{"-nostdin", "-hide_banner"}
	if fromEnd {
		args = append(args, "-sseof", "-"+strconv.FormatFloat(seconds, 'f', 0, 64))
	}
	args = append(args, "-i", path, "-vn", "-sn", "-dn", "-ac", "1", "-ar", strconv.Itoa(rate))
	if !fromEnd {
		args = append(args, "-t", strconv.FormatFloat(seconds, 'f', 0, 64))
	}
	args = append(args, "-f", "s16le", "pipe:1")
	cmd := exec.CommandContext(ctx, ff, args...) // #nosec G204 -- the ffmpeg program found on PATH, run without a shell; the file is one argument
	hide(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return clip{}, err
	}
	if err := cmd.Start(); err != nil {
		return clip{}, errors.New("ffmpeg didn't start: " + err.Error())
	}
	var pcm []float64
	br := bufio.NewReaderSize(out, 1<<16)
	buf := make([]byte, 2)
	for {
		if _, err := io.ReadFull(br, buf); err != nil {
			break
		}
		pcm = append(pcm, float64(int16(binary.LittleEndian.Uint16(buf)))/32768) // #nosec G115 -- s16le samples: the wrap to int16 is the decoding
	}
	if err := cmd.Wait(); err != nil && len(pcm) == 0 {
		return clip{}, errors.New("ffmpeg couldn't read the sound: " + lastLine(stderr.String()))
	}
	c := newClip(pcm)
	if m := durRe.FindStringSubmatch(stderr.String()); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		sec, _ := strconv.ParseFloat(m[3], 64)
		c.dur = float64(h*3600+mi*60) + sec
	}
	if fromEnd {
		c.at = math.Max(0, c.dur-float64(len(pcm))/rate)
	}
	return c, nil
}

func lastLine(s string) string {
	s = string(bytes.TrimSpace([]byte(s)))
	if i := bytes.LastIndexByte([]byte(s), '\n'); i >= 0 {
		s = s[i+1:]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// ---------- fingerprints ----------

var (
	window   []float64
	bandEdge [bands + 1]int
)

func init() {
	window = make([]float64, frame)
	for i := range window {
		window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(frame-1))
	}
	// log-spaced bands from 300 Hz to 2 kHz, where music and voices are
	lo, hi := math.Log(300), math.Log(2000)
	for b := 0; b <= bands; b++ {
		f := math.Exp(lo + (hi-lo)*float64(b)/bands)
		bandEdge[b] = int(f * frame / rate)
	}
}

// fingerprint turns sound into one 32-bit number per hop: bit b says whether
// the energy difference between bands b and b+1 grew since the last frame.
func fingerprint(pcm []float64) []uint32 {
	if len(pcm) < frame {
		return nil
	}
	n := (len(pcm)-frame)/hop + 1
	out := make([]uint32, 0, n)
	re, im := make([]float64, frame), make([]float64, frame)
	var prev [bands]float64
	for f := 0; f < n; f++ {
		seg := pcm[f*hop : f*hop+frame]
		for i := range re {
			re[i], im[i] = seg[i]*window[i], 0
		}
		fft(re, im)
		var e [bands]float64
		for b := 0; b < bands; b++ {
			for k := bandEdge[b]; k < bandEdge[b+1] && k < frame/2; k++ {
				e[b] += re[k]*re[k] + im[k]*im[k]
			}
		}
		var h uint32
		for b := 0; b < bands-1; b++ {
			d := e[b] - e[b+1]
			if f > 0 && d-(prev[b]-prev[b+1]) > 0 {
				h |= 1 << b
			}
		}
		prev = e
		out = append(out, h)
	}
	return out
}

// fft is an in-place radix-2 FFT (len must be a power of two).
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		ang := -2 * math.Pi / float64(size)
		wr, wi := math.Cos(ang), math.Sin(ang)
		for start := 0; start < n; start += size {
			cr, ci := 1.0, 0.0
			for k := 0; k < size/2; k++ {
				a, b := start+k, start+k+size/2
				tr := re[b]*cr - im[b]*ci
				ti := re[b]*ci + im[b]*cr
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a], im[a] = re[a]+tr, im[a]+ti
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
}

// ---------- matching ----------

// at most 8 of 32 bits different, and up to 2 s of difference inside a match
// (tuned on test sound where the episodes aren't lined up to the sample)
const bitTol, gapTol = 8, 16

// span is a matching stretch: where it starts in a and in b, and how long it is (frames).
type span struct{ a, b, n int }

// match slides two fingerprints against each other and returns the longest
// stretch where they agree (frames with at most 8 of 32 bits different,
// allowing short gaps of noise).
func match(a, b []uint32) span {
	best := span{}
	for off := -len(b) + 1; off < len(a); off++ {
		start, gap, streak := -1, 0, 0
		for i := max(0, off); i < len(a) && i-off < len(b); i++ {
			if bits.OnesCount32(a[i]^b[i-off]) > bitTol {
				streak = 0
				if start >= 0 {
					if gap++; gap > gapTol {
						start, gap = -1, 0
					}
				}
				continue
			}
			streak++
			gap = 0
			// a stretch starts and ends on a few frames in a row that agree,
			// so a stray frame of noise doesn't stretch it
			if start < 0 {
				if streak >= 3 {
					start = i - 2
				} else {
					continue
				}
			}
			if streak >= 2 && i-start+1 > best.n {
				best = span{a: start, b: start - off, n: i - start + 1}
			}
		}
	}
	return best
}

// Season finds the intro and credits of each file of a season (paths in
// episode order). Files that can't be read get no marks.
func Season(ctx context.Context, paths []string) map[string]Marks {
	heads := make([]*clip, len(paths))
	tails := make([]*clip, len(paths))
	for i, p := range paths {
		if ctx.Err() != nil {
			break
		}
		c, err := read(ctx, p, headLen, false)
		if errors.Is(err, ErrStopped) {
			break
		}
		if err == nil {
			heads[i] = &c
		}
		// the end only: on a short file the last minutes would reach back into the intro
		tl := tailLen
		if heads[i] != nil && heads[i].dur > 0 {
			tl = min(tailLen, max(30, heads[i].dur*0.4))
		}
		t, err := read(ctx, p, tl, true)
		if errors.Is(err, ErrStopped) {
			break
		}
		if err == nil {
			tails[i] = &t
		}
	}
	out := map[string]Marks{}
	for i, p := range paths {
		m := Marks{IntroStart: -1, IntroEnd: -1, Credits: -1}
		// compare with the neighbours (the episode before and after, then two away)
		var bestI, bestC found
		for _, d := range []int{1, -1, 2, -2} {
			if (d == 2 || d == -2) && bestI.n >= minLen && bestC.n >= minLen {
				break // the next-door episodes were enough
			}
			j := i + d
			if j < 0 || j >= len(paths) {
				continue
			}
			if heads[i] != nil && heads[j] != nil {
				if f := matchClips(*heads[i], *heads[j]); f.n >= minLen && f.n > bestI.n {
					bestI = f
				}
			}
			if tails[i] != nil && tails[j] != nil {
				if f := matchClips(*tails[i], *tails[j]); f.n >= minLen && f.n > bestC.n {
					bestC = f
				}
			}
		}
		// a "match" much longer than any intro means the files are the same
		// sound (copies, or a recap): no marks rather than wrong ones
		copies := bestI.n > maxLen*1.2
		if bestI.n >= minLen && !copies {
			m.IntroStart = round(bestI.a)
			m.IntroEnd = round(bestI.a + min(bestI.n, maxLen))
		}
		if bestC.n >= minLen && bestC.n <= 300 && !copies && tails[i] != nil {
			c := round(tails[i].at + bestC.a)
			// credits come after the intro, in the second half of the file
			if c > m.IntroEnd && (tails[i].dur == 0 || c > tails[i].dur/2) {
				m.Credits = c
			}
		}
		if m.IntroStart >= 0 || m.Credits >= 0 {
			out[p] = m
		}
	}
	return out
}

func round(f float64) float64 { return math.Round(f*10) / 10 }
