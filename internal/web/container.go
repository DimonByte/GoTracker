package web

import (
	"os"
	"sync/atomic"
)

// InContainer says GoTracker runs in Docker, Podman or the like. There it has
// no screen, no programs to start and none of the computer's drives, so the
// pages grey out what needs them (see docs/docker.md). Only for display and
// defaults: what guards starting programs is isLocalRequest.
var InContainer atomic.Bool

func init() { InContainer.Store(detectContainer()) }

// detectContainer: GoTracker's own image sets GOTRACKER_DOCKER; images made by
// others are known by the files Docker and Podman put in every container.
func detectContainer() bool {
	if v := os.Getenv("GOTRACKER_DOCKER"); v != "" {
		return v != "0"
	}
	for _, p := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}
