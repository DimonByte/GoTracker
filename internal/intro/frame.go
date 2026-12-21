package intro

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
)

// hwAccel is ffmpeg's -hwaccel method for decoding when taking pictures
// ("" = none). Admin → Streaming sets it.
var hwAccel atomic.Value

// SetHWAccel sets the hardware decoding method ("" turns it off).
func SetHWAccel(m string) { hwAccel.Store(m) }

// hwArgs are the arguments that turn hardware decoding on, before -i.
func hwArgs() []string {
	if m, _ := hwAccel.Load().(string); m != "" {
		return []string{"-hwaccel", m}
	}
	return nil
}

// Frame saves one picture from a video, at sec seconds, as a small JPEG
// (320 pixels wide) at out. ffmpeg's window stays hidden on Windows.
func Frame(ctx context.Context, path string, sec float64, out string) error {
	ff := FFmpeg()
	if ff == "" {
		return errors.New("ffmpeg isn't installed")
	}
	run := func(hw []string) ([]byte, error) {
		args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}, hw...)
		args = append(args, "-ss", strconv.FormatFloat(sec, 'f', 1, 64), "-i", path, "-frames:v", "1", "-vf", "scale=320:-2", "-q:v", "6", out)
		cmd := exec.CommandContext(ctx, ff, args...) // #nosec G204 -- the ffmpeg program found on PATH, run without a shell; the paths are single arguments
		hide(cmd)
		return cmd.CombinedOutput()
	}
	b, err := run(hwArgs())
	if err != nil && hwArgs() != nil {
		b, err = run(nil) // the hardware method isn't there for this file: decode normally
	}
	if err != nil {
		return errors.New("ffmpeg couldn't take a picture: " + lastLine(string(b)))
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		_ = os.Remove(out)
		return errors.New("no picture at that time")
	}
	return nil
}
