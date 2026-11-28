//go:build !windows

package main

import "os/exec"

// The tray icon is Windows-only; elsewhere GoTracker runs as a normal console /
// service process (stop it with Ctrl+C or your service manager).

func startTray(url, dataDir string, onQuit func()) {}

func stopTray() {}

func prepareChild(cmd *exec.Cmd) {}
