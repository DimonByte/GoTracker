package intro

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Three made-up episodes with the same theme song and end credits at
// different places, made with ffmpeg (skipped when it isn't installed).
func TestSeasonWithFFmpeg(t *testing.T) {
	ff := FFmpeg()
	if ff == "" || testing.Short() {
		t.Skip("ffmpeg isn't installed")
	}
	dir := t.TempDir()
	themeSrc := "aevalsrc=0.5*sin(2*PI*(300+97*mod(floor(4*t)*7\\,13))*t):s=44100:d=30"
	credSrc := "aevalsrc=0.5*sin(2*PI*(500+61*mod(floor(3*t)*5\\,11))*t):s=44100:d=25"
	leads := []float64{8, 20, 3}
	var paths []string
	for i, lead := range leads {
		p := filepath.Join(dir, fmt.Sprintf("ep%d.m4a", i+1))
		body := 60.0 + float64(i)*10
		fc := fmt.Sprintf("[0][1][2][3]concat=n=4:v=0:a=1[a]")
		cmd := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y",
			"-f", "lavfi", "-i", fmt.Sprintf("anoisesrc=d=%g:c=pink:seed=%d:a=0.3:r=44100", lead, i+10),
			"-f", "lavfi", "-i", themeSrc,
			"-f", "lavfi", "-i", fmt.Sprintf("anoisesrc=d=%g:c=pink:seed=%d:a=0.3:r=44100", body, i+20),
			"-f", "lavfi", "-i", credSrc,
			"-filter_complex", fc, "-map", "[a]", "-c:a", "aac", "-b:a", "96k", p) // #nosec G204 -- test only
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("making %s: %v %s", p, err, out)
		}
		paths = append(paths, p)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	got := Season(ctx, paths)
	for i, p := range paths {
		m, ok := got[p]
		if !ok {
			t.Fatalf("episode %d: nothing found", i+1)
		}
		lead := leads[i]
		credits := lead + 30 + 60 + float64(i)*10
		if math.Abs(m.IntroStart-lead) > 1.5 || math.Abs(m.IntroEnd-(lead+30)) > 1.5 {
			t.Errorf("episode %d: intro %.1f–%.1f, want %.0f–%.0f", i+1, m.IntroStart, m.IntroEnd, lead, lead+30)
		}
		if math.Abs(m.Credits-credits) > 1.5 {
			t.Errorf("episode %d: credits at %.1f, want %.0f", i+1, m.Credits, credits)
		}
	}
}

// copies of one file aren't an intro
func TestSeasonOfCopies(t *testing.T) {
	ff := FFmpeg()
	if ff == "" || testing.Short() {
		t.Skip("ffmpeg isn't installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "a.m4a")
	if out, err := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "anoisesrc=d=240:c=pink:seed=3:a=0.3:r=44100", "-c:a", "aac", src).CombinedOutput(); err != nil { // #nosec G204 -- test only
		t.Fatalf("%v %s", err, out)
	}
	got := Season(context.Background(), []string{src, src, src})
	if m, ok := got[src]; ok {
		t.Fatalf("copies gave marks %+v", m)
	}
}
