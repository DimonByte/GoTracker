package web

import (
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/intro"
)

// Streaming (Admin → Streaming): how many videos may play at once, how fast
// each is sent, and when a video continues where it stopped or counts as
// watched. Server-wide; an admin sets them.

type streamSettings struct {
	Limit      int    // videos playing at once on this server (0: no limit)
	UserLimit  int    // … per person
	Mbps       int    // each video sent at most this fast (0: as fast as it goes)
	RemoteOnly bool   // the speed cap only for devices outside this network
	ResumeMin  int    // % played before it continues there next time
	ResumeMax  int    // % played after which it starts from the beginning
	WatchedAt  int    // % played that counts as watched
	HWAccel    string // ffmpeg's hardware decoding for pictures it takes ("" off, "auto", or a method)
	Convert    bool   // videos may be converted to another quality while they play
	ConvertOff bool   // … turned off by an admin (Convert is also false without FFmpeg)
	Cast       bool   // people at home may play videos on the network's TVs
	ConvertMax int    // … so many at once
	Encoder    string // ffmpeg's H.264 encoder for that ("" is the processor)
	Strips     bool   // scrubbing previews made ahead of time as picture strips (on unless turned off)
}

// hwMethods are the hardware decoding choices offered (ffmpeg's -hwaccel names).
// i18n: text
var hwMethods = []struct{ Key, Label string }{
	{"", "Off (the processor decodes)"}, {"auto", "Automatic (whatever this computer has)"},
	{"d3d11va", "Direct3D 11 (Windows)"}, {"dxva2", "DXVA2 (older Windows)"}, {"cuda", "NVIDIA (CUDA)"}, {"qsv", "Intel Quick Sync"},
	{"vaapi", "VA-API (Linux)"}, {"videotoolbox", "VideoToolbox (macOS)"},
}

// encoders are the choices for converting videos (ffmpeg's encoder names).
// i18n: text
var encoders = []struct{ Key, Label string }{
	{"", "The processor (works everywhere)"}, {"h264_nvenc", "NVIDIA (NVENC)"}, {"h264_qsv", "Intel Quick Sync"},
	{"h264_amf", "AMD (AMF)"}, {"h264_videotoolbox", "VideoToolbox (macOS)"},
}

func validHW(v string) bool {
	for _, m := range hwMethods {
		if m.Key == v {
			return true
		}
	}
	return false
}

func (s *Server) streaming() streamSettings {
	n := func(key string, def, lo, hi int) int {
		v, err := strconv.Atoi(strings.TrimSpace(s.Store.GetSetting(key)))
		if err != nil || v < lo || v > hi {
			return def
		}
		return v
	}
	return streamSettings{
		Limit:      n("stream_limit", 0, 0, 100),
		UserLimit:  n("stream_user_limit", 0, 0, 100),
		Mbps:       n("stream_mbps", 0, 0, 10000),
		RemoteOnly: s.Store.GetSetting("stream_mbps_remote") != "0",
		ResumeMin:  n("resume_min", 2, 0, 50),
		ResumeMax:  n("resume_max", 92, 50, 100),
		WatchedAt:  n("watched_at", 85, 50, 100),
		HWAccel:    s.Store.GetSetting("ffmpeg_hwaccel"),
		Convert:    s.Store.GetSetting("convert_off") != "1" && intro.FFmpeg() != "",
		ConvertOff: s.Store.GetSetting("convert_off") == "1",
		Cast:       s.Store.GetSetting("cast_off") != "1",
		ConvertMax: n("convert_max", 2, 1, 20),
		Encoder:    s.Store.GetSetting("convert_encoder"),
		Strips:     s.Store.GetSetting("scrub_strips") != "0",
	}
}

// adminStreaming: POST /admin/streaming
func (s *Server) adminStreaming(w http.ResponseWriter, r *http.Request) {
	num := func(field string, lo, hi int) (string, error) {
		v := strings.TrimSpace(r.FormValue(field))
		if v == "" {
			return "0", nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || n > hi {
			return "", fmt.Errorf("%q: a number from %d to %d", v, lo, hi)
		}
		return strconv.Itoa(n), nil
	}
	fields := []struct {
		field, key string
		lo, hi     int
	}{
		{"stream_limit", "stream_limit", 0, 100}, {"stream_user_limit", "stream_user_limit", 0, 100}, {"stream_mbps", "stream_mbps", 0, 10000},
		{"resume_min", "resume_min", 0, 50}, {"resume_max", "resume_max", 50, 100}, {"watched_at", "watched_at", 50, 100}, {"convert_max", "convert_max", 1, 20},
	}
	vals := map[string]string{}
	for _, f := range fields {
		v, err := num(f.field, f.lo, f.hi)
		if err != nil {
			redirectMsg(w, r, "/admin#streaming", "", err.Error())
			return
		}
		vals[f.key] = v
	}
	for k, v := range vals {
		_ = s.Store.SetSetting(k, v)
	}
	_ = s.Store.SetSetting("stream_mbps_remote", boolSetting(r.FormValue("stream_mbps_remote") == "on"))
	_ = s.Store.SetSetting("scrub_strips", boolSetting(r.FormValue("scrub_strips") == "on"))
	_ = s.Store.SetSetting("convert_off", boolSetting(r.FormValue("convert") != "on"))
	_ = s.Store.SetSetting("cast_off", boolSetting(r.FormValue("cast") != "on"))
	if enc := r.FormValue("convert_encoder"); slices.Contains(intro.Encoders, enc) {
		_ = s.Store.SetSetting("convert_encoder", enc)
	}
	if hw := r.FormValue("hwaccel"); validHW(hw) {
		_ = s.Store.SetSetting("ffmpeg_hwaccel", hw)
		intro.SetHWAccel(hw)
	}
	redirectMsg(w, r, "/admin#streaming", "Streaming settings saved", "")
}

// ---------- videos playing now ----------

// streams are the videos being played: one per signed-in browser (a new
// file in the same browser replaces the old one), alive while it asks for
// more within the last 45 seconds.
type streamTrack struct {
	mu  sync.Mutex
	now map[string]streamInfo // session ID → what it plays
}

type streamInfo struct {
	User  int64
	Entry int64
	File  string
	Ep    string // "Season 1 · Episode 3", or ""
	IP    string
	Seen  time.Time
	Start time.Time // when this video started (Discord's "elapsed")
}

var playing streamTrack

const streamAlive = 45 * time.Second

// startStream says whether one more request of a video may go ahead, and
// records it. A browser that's already playing always may (seeking, the next
// episode).
func (s *Server) startStream(u *core.User, sess string, e *core.Entry, file, ep, ip string) error {
	set := s.streaming()
	playing.mu.Lock()
	defer playing.mu.Unlock()
	if playing.now == nil {
		playing.now = map[string]streamInfo{}
	}
	now := time.Now()
	total, mine := 0, 0
	for id, st := range playing.now {
		if now.Sub(st.Seen) > streamAlive {
			delete(playing.now, id)
			continue
		}
		if id == sess {
			continue
		}
		total++
		if st.User == u.ID {
			mine++
		}
	}
	prev, already := playing.now[sess]
	if !already {
		if set.Limit > 0 && total >= set.Limit {
			return fmt.Errorf("%d %s already playing on this server, the most it allows (Admin → Streaming)", total, plural(total, "video is", "videos are"))
		}
		if set.UserLimit > 0 && mine >= set.UserLimit {
			return fmt.Errorf("you're already playing %d %s on other devices, the most allowed per person", mine, plural(mine, "video", "videos"))
		}
	}
	start := now
	if already && prev.Entry == e.ID && prev.File == file {
		start = prev.Start
	}
	playing.now[sess] = streamInfo{User: u.ID, Entry: e.ID, File: file, Ep: ep, IP: ip, Seen: now, Start: start}
	if !already || prev.Entry != e.ID || prev.File != file {
		discordKick()
	}
	return nil
}

// playingNow lists the videos playing right now (Admin → Streaming).
func playingNow() []streamInfo {
	playing.mu.Lock()
	defer playing.mu.Unlock()
	var out []streamInfo
	for _, st := range playing.now {
		if time.Since(st.Seen) <= streamAlive {
			out = append(out, st)
		}
	}
	return out
}

// localIP says whether a request comes from this computer or its network.
func localIP(ip string) bool {
	p := net.ParseIP(strings.Trim(ip, "[]"))
	return p != nil && (p.IsLoopback() || p.IsPrivate() || p.IsLinkLocalUnicast())
}

// capped sends at most bytesPerSec (Admin → Streaming → speed cap).
type capped struct {
	http.ResponseWriter
	rate  float64
	sent  float64
	start time.Time
}

func (c *capped) Write(b []byte) (int, error) {
	written := 0
	for len(b) > 0 {
		n := len(b)
		if n > 32<<10 {
			n = 32 << 10
		}
		k, err := c.ResponseWriter.Write(b[:n])
		written += k
		c.sent += float64(k)
		if err != nil {
			return written, err
		}
		b = b[n:]
		if ahead := time.Duration(c.sent/c.rate*float64(time.Second)) - time.Since(c.start); ahead > 0 {
			time.Sleep(ahead)
		}
	}
	return written, nil
}

type playingRow struct {
	User, Title, IP string
	Entry           int64
}

func (s *Server) playingRows() []playingRow {
	var out []playingRow
	for _, st := range playingNow() {
		row := playingRow{IP: st.IP, Entry: st.Entry, Title: st.File}
		if u, err := s.Store.GetUser(st.User); err == nil {
			row.User = u.Username
		}
		if e, err := s.Store.GetEntry(st.User, st.Entry); err == nil && e.Media != nil {
			row.Title = e.Media.Title
		}
		out = append(out, row)
	}
	return out
}
