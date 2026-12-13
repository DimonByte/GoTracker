package meta

import (
	"testing"
	"time"
)

// A site's addresses share the 10 s connect budget, with at least 4 s each,
// so an unreachable site fails well inside a search's 25 s.
func TestDialWait(t *testing.T) {
	for n, want := range map[int]time.Duration{0: 10 * time.Second, 1: 10 * time.Second, 2: 5 * time.Second, 4: 4 * time.Second} {
		if got := dialWait(n); got != want {
			t.Errorf("dialWait(%d) = %v, want %v", n, got, want)
		}
	}
}
