package meta

import (
	"time"

	"gotracker/internal/core"
)

// Begin counts one request to a metadata site ("metadata") or one picture
// download ("pictures") as running, for the activity window in the top bar.
// Call the returned func when it ends.
func Begin(kind, host string) func() { return core.Begin(kind, host) }

// ActivityNow: see core.ActivityNow.
func ActivityNow() (map[string]int, []string, time.Time) { return core.ActivityNow() }
