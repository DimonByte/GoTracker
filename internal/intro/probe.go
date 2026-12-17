package intro

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Info is what ffmpeg says about a video file's streams (the player's
// details label). Zero values are unknown.
type Info struct {
	Container     string  `json:"container,omitempty"`
	TotalKbps     int     `json:"total_kbps,omitempty"`
	Duration      float64 `json:"duration,omitempty"`
	VideoCodec    string  `json:"video_codec,omitempty"`
	Width         int     `json:"width,omitempty"`
	Height        int     `json:"height,omitempty"`
	FPS           float64 `json:"fps,omitempty"`
	VideoKbps     int     `json:"video_kbps,omitempty"`
	PixFmt        string  `json:"pix_fmt,omitempty"`
	HDR           bool    `json:"hdr,omitempty"`
	AudioCodec    string  `json:"audio_codec,omitempty"`
	AudioKbps     int     `json:"audio_kbps,omitempty"`
	SampleRate    int     `json:"sample_rate,omitempty"`
	Channels      string  `json:"channels,omitempty"`
	AudioTracks   int     `json:"audio_tracks,omitempty"`
	SubtitleCount int     `json:"subtitle_tracks,omitempty"`
}

var (
	reInput  = regexp.MustCompile(`Input #0, ([^,\s]+)`)
	reDurBit = regexp.MustCompile(`Duration: (\d+):(\d\d):(\d\d(?:\.\d+)?).*?bitrate: (\d+) kb/s`)
	reStream = regexp.MustCompile(`(?m)^\s*Stream #\d+:\d+[^:]*: (Video|Audio|Subtitle): (.*)$`)
	reSize   = regexp.MustCompile(`\b(\d{2,5})x(\d{2,5})\b`)
	reFPS    = regexp.MustCompile(`([\d.]+) fps`)
	reKbps   = regexp.MustCompile(`(\d+) kb/s`)
	reHz     = regexp.MustCompile(`(\d+) Hz`)
)

// Probe asks ffmpeg about a file's streams. ffmpeg only reads the file's
// header (no output is given, so nothing is decoded) and its window stays
// hidden on Windows.
func Probe(ctx context.Context, path string) (Info, error) {
	ff := FFmpeg()
	if ff == "" {
		return Info{}, errors.New("ffmpeg isn't installed")
	}
	cmd := exec.CommandContext(ctx, ff, "-nostdin", "-hide_banner", "-i", path) // #nosec G204 -- the ffmpeg program found on PATH, run without a shell; the file is one argument
	hide(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	_ = cmd.Run() // ffmpeg exits 1 with no output file; the stream list is still printed
	out := stderr.String()
	if !strings.Contains(out, "Stream #") {
		return Info{}, errors.New("ffmpeg couldn't read the file: " + lastLine(out))
	}
	return parseProbe(out), nil
}

func parseProbe(out string) Info {
	var in Info
	if m := reInput.FindStringSubmatch(out); m != nil {
		in.Container = m[1]
	}
	if m := reDurBit.FindStringSubmatch(out); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		sec, _ := strconv.ParseFloat(m[3], 64)
		in.Duration = float64(h*3600+mi*60) + sec
		in.TotalKbps, _ = strconv.Atoi(m[4])
	}
	for _, m := range reStream.FindAllStringSubmatch(out, -1) {
		kind, desc := m[1], m[2]
		codec := strings.TrimSpace(strings.SplitN(strings.SplitN(desc, ",", 2)[0], " (", 2)[0])
		kbps := 0
		if k := reKbps.FindStringSubmatch(desc); k != nil {
			kbps, _ = strconv.Atoi(k[1])
		}
		switch kind {
		case "Video":
			if in.VideoCodec != "" || strings.Contains(desc, "attached pic") {
				continue // a cover picture, not the video
			}
			in.VideoCodec, in.VideoKbps = codec, kbps
			if s := reSize.FindStringSubmatch(desc); s != nil {
				in.Width, _ = strconv.Atoi(s[1])
				in.Height, _ = strconv.Atoi(s[2])
			}
			if f := reFPS.FindStringSubmatch(desc); f != nil {
				in.FPS, _ = strconv.ParseFloat(f[1], 64)
			}
			if parts := strings.Split(desc, ", "); len(parts) > 1 {
				in.PixFmt = strings.SplitN(parts[1], "(", 2)[0]
			}
			in.HDR = strings.Contains(desc, "smpte2084") || strings.Contains(desc, "arib-std-b67") || strings.Contains(desc, "bt2020")
		case "Audio":
			in.AudioTracks++
			if in.AudioTracks > 1 {
				continue
			}
			in.AudioCodec, in.AudioKbps = codec, kbps
			if h := reHz.FindStringSubmatch(desc); h != nil {
				in.SampleRate, _ = strconv.Atoi(h[1])
			}
			if parts := strings.Split(desc, ", "); len(parts) > 2 {
				in.Channels = strings.TrimSpace(parts[2])
			}
		case "Subtitle":
			in.SubtitleCount++
		}
	}
	return in
}
