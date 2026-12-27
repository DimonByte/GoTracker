package intro

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

// StripCols and StripRows are how many small pictures one strip sheet holds.
const (
	StripCols = 10
	StripRows = 10
)

// Strips saves scrubbing previews for a video: one small picture (160 pixels
// wide) every interval seconds, put together StripCols × StripRows to a sheet,
// as dir/s001.jpg, s002.jpg… Only keyframes are decoded, so it is quick; a
// picture may be from up to a few seconds before its moment. It returns how
// many sheets were saved.
func Strips(ctx context.Context, path string, interval float64, dir string) (int, error) {
	ff := FFmpeg()
	if ff == "" {
		return 0, errors.New("ffmpeg isn't installed")
	}
	if interval <= 0 {
		return 0, errors.New("no interval")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return 0, err
	}
	vf := fmt.Sprintf("fps=1/%s,scale=160:-2,tile=%dx%d", strconv.FormatFloat(interval, 'f', 3, 64), StripCols, StripRows)
	run := func(hw []string) ([]byte, error) {
		args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}, hw...)
		args = append(args, "-skip_frame", "nokey", "-i", path, "-an", "-sn", "-dn", "-vf", vf, "-q:v", "5", filepath.Join(dir, "s%03d.jpg"))
		cmd := exec.CommandContext(ctx, ff, args...) // #nosec G204 -- the ffmpeg program found on PATH, run without a shell; the paths are single arguments
		hide(cmd)
		return cmd.CombinedOutput()
	}
	b, err := run(hwArgs())
	if err != nil && hwArgs() != nil && ctx.Err() == nil {
		b, err = run(nil) // the hardware method isn't there for this file: decode normally
	}
	if err != nil {
		return 0, errors.New("ffmpeg couldn't make the previews: " + lastLine(string(b)))
	}
	n := 0
	for {
		if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("s%03d.jpg", n+1))); err != nil {
			break
		}
		n++
	}
	if n == 0 {
		return 0, errors.New("no pictures came out")
	}
	return n, nil
}
