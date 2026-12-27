//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// The tray icon is Windows-only; elsewhere GoTracker runs as a normal console /
// service process (stop it with Ctrl+C or your service manager).

func startTray(url, dataDir string, onQuit func()) {}

func stopTray() {}

func prepareChild(cmd *exec.Cmd) {}

// execInPlace turns this process into the new copy when it is a container's
// main process: a container stops as soon as that one ends, so starting a
// second process beside it wouldn't survive. It returns only when it can't.
func execInPlace(cmd *exec.Cmd) {
	if os.Getpid() == 1 {
		_ = syscall.Exec(cmd.Path, cmd.Args, cmd.Env) // #nosec G204 G702 -- this same executable, with its own arguments
	}
}
