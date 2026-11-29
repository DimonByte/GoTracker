package core_test

import (
	. "gotracker/internal/core"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestErrLog(t *testing.T) {
	old := log.Writer()
	defer func() {
		log.SetOutput(old)
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	}()
	dir := t.TempDir()
	path, closeLog := SetupErrLog(dir)
	defer closeLog()
	if path != filepath.Join(dir, ErrLogName) {
		t.Fatalf("path = %q", path)
	}
	log.Printf("AniList sync failed: timeout")
	log.Printf("GoTracker running at http://127.0.0.1:8085")
	log.Printf("panic GET /entry/1: boom")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, "sync failed") || !strings.Contains(got, "panic GET") {
		t.Fatalf("errors missing from err.log:\n%s", got)
	}
	if strings.Contains(got, "running at") {
		t.Fatalf("ordinary line written to err.log:\n%s", got)
	}
}
