package intro

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
)

// Frame saves one picture from a video, at sec seconds, as a small JPEG
// (320 pixels wide) at out. ffmpeg's window stays hidden on Windows.
func Frame(ctx context.Context, path string, sec float64, out string) error {
	ff := FFmpeg()
	if ff == "" {
		return errors.New("ffmpeg isn't installed")
	}
	cmd := exec.CommandContext(ctx, ff, "-nostdin", "-hide_banner", "-loglevel", "error", "-y", // #nosec G204 -- the ffmpeg program found on PATH, run without a shell; the paths are single arguments
		"-ss", strconv.FormatFloat(sec, 'f', 1, 64), "-i", path, "-frames:v", "1", "-vf", "scale=320:-2", "-q:v", "6", out)
	hide(cmd)
	if b, err := cmd.CombinedOutput(); err != nil {
		return errors.New("ffmpeg couldn't take a picture: " + lastLine(string(b)))
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		_ = os.Remove(out)
		return errors.New("no picture at that time")
	}
	return nil
}
