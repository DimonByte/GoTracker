//go:build !windows

package intro

import "os/exec"

func hide(*exec.Cmd) {}
