package web_test

import (
	"path/filepath"
	"testing"

	. "gotracker/internal/web"
)

// Local files are opened only from full, clean paths.
func TestLocalFileGuard(t *testing.T) {
	dir := t.TempDir()
	if p, ok := LocalFile(filepath.Join(dir, "Show", "Episode 01.mkv")); !ok || p != filepath.Join(dir, "Show", "Episode 01.mkv") {
		t.Fatalf("a normal path was refused or changed: %q %v", p, ok)
	}
	for _, bad := range []string{"", "relative/file.mkv", dir + "/../x.mkv", "Show\x00.mkv"} {
		if _, ok := LocalFile(bad); ok {
			t.Fatalf("%q should be refused", bad)
		}
	}
}
