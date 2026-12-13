package intro

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// After three failed ffmpeg runs in a row, detection stops and keeps the error.
func TestStopsAfterThreeFailures(t *testing.T) {
	if FFmpeg() == "" {
		t.Skip("ffmpeg isn't installed")
	}
	defer func() { fails.Lock(); fails.n, fails.stopped, fails.last = 0, false, ""; fails.Unlock() }()
	missing := filepath.Join(t.TempDir(), "missing.mkv")
	for i := 0; i < maxFails; i++ {
		if _, err := read(context.Background(), missing, 10, false); err == nil || errors.Is(err, ErrStopped) {
			t.Fatalf("run %d: want an ffmpeg error, got %v", i+1, err)
		}
	}
	stopped, why := Stopped()
	if !stopped || why == "" {
		t.Fatalf("want stopped with an error, got %v %q", stopped, why)
	}
	if _, err := read(context.Background(), missing, 10, false); !errors.Is(err, ErrStopped) {
		t.Fatalf("a fourth run should not start ffmpeg, got %v", err)
	}
	if m := Season(context.Background(), []string{missing, missing}); len(m) != 0 {
		t.Fatalf("Season should find nothing once stopped, got %v", m)
	}
}
