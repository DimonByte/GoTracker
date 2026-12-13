//go:build windows

package intro

import (
	"os/exec"
	"syscall"
)

// hide keeps ffmpeg from opening a console window for every file it reads.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
