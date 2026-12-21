package intro

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// AudioStream is one of a file's audio tracks (for the player's Audio button).
type AudioStream struct {
	Index    int    `json:"index"` // among the audio tracks, from 0
	Lang     string `json:"lang,omitempty"`
	Title    string `json:"title,omitempty"`
	Codec    string `json:"codec,omitempty"`
	Channels string `json:"channels,omitempty"`
	Default  bool   `json:"default,omitempty"`
}

var (
	reAudioLine = regexp.MustCompile(`^\s*Stream #\d+:\d+(?:\[[^\]]*\])?(?:\(([A-Za-z]+)\))?(?:\[[^\]]*\])?: Audio: (.*)$`)
	reAnyStream = regexp.MustCompile(`^\s*Stream #\d+:\d+`)
	reTitleLine = regexp.MustCompile(`^\s*title\s*:\s*(.+)$`)
)

// parseAudio lists the audio tracks in ffmpeg's description of a file, with
// each track's language and name (from the lines under it).
func parseAudio(out string) []AudioStream {
	var list []AudioStream
	cur := -1
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := reAudioLine.FindStringSubmatch(line); m != nil {
			desc := m[2]
			a := AudioStream{Index: len(list), Lang: strings.ToLower(m[1]), Default: strings.Contains(desc, "(default)")}
			a.Codec = strings.TrimSpace(strings.SplitN(strings.SplitN(desc, ",", 2)[0], " (", 2)[0])
			if parts := strings.Split(desc, ", "); len(parts) > 2 {
				a.Channels = strings.TrimSpace(parts[2])
			}
			list = append(list, a)
			cur = len(list) - 1
			continue
		}
		if reAnyStream.MatchString(line) {
			cur = -1
			continue
		}
		if cur >= 0 && list[cur].Title == "" {
			if m := reTitleLine.FindStringSubmatch(line); m != nil {
				list[cur].Title = strings.TrimSpace(m[1])
			}
		}
	}
	return list
}

// AudioTracks lists a file's audio tracks.
func AudioTracks(ctx context.Context, path string) ([]AudioStream, error) {
	ff := FFmpeg()
	if ff == "" {
		return nil, errors.New("ffmpeg isn't installed")
	}
	cmd := exec.CommandContext(ctx, ff, "-nostdin", "-hide_banner", "-i", path) // #nosec G204 -- the ffmpeg program found on PATH, run without a shell; the file is one argument
	hide(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	_ = cmd.Run()
	if !strings.Contains(stderr.String(), "Stream #") {
		return nil, errors.New("ffmpeg couldn't read the file: " + lastLine(stderr.String()))
	}
	return parseAudio(stderr.String()), nil
}

// AudioTrack saves one audio track (k among the audio tracks) as an .m4a the
// browser can play: copied when it is AAC already, else made AAC stereo.
func AudioTrack(ctx context.Context, path string, k int, codec, out string) error {
	ff := FFmpeg()
	if ff == "" {
		return errors.New("ffmpeg isn't installed")
	}
	tmp := out + ".part"
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-i", path, "-map", "0:a:" + strconv.Itoa(k), "-vn", "-sn", "-dn"}
	if strings.EqualFold(codec, "aac") {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "192k", "-ac", "2")
	}
	args = append(args, "-movflags", "+faststart", "-f", "mp4", tmp)
	cmd := exec.CommandContext(ctx, ff, args...) // #nosec G204 -- the ffmpeg program found on PATH, run without a shell; the paths are single arguments
	hide(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmp)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("ffmpeg: " + lastLine(stderr.String()))
	}
	return os.Rename(tmp, out)
}
