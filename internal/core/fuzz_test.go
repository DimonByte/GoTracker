package core

import (
	"path/filepath"
	"strings"
	"testing"
)

// A name from an archive or an import never leads out of its folder.
func FuzzSafeJoin(f *testing.F) {
	for _, s := range []string{"", "a.jpg", "../a", `..\a`, "/etc/passwd", `C:\Windows`, "C:a", "a/../../b", "a\x00b", "CON", "a:stream", `\\server\share`, "./a", "a/."} {
		f.Add(s)
	}
	base := f.TempDir()
	f.Fuzz(func(t *testing.T, name string) {
		p, err := SafeJoin(base, name)
		if err != nil {
			return
		}
		rel, err := filepath.Rel(base, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			t.Fatalf("%q leads to %q", name, p)
		}
	})
}
