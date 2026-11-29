//go:build windows

package main

import (
	"io"
	"log"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

// Release builds for Windows are linked as GUI programs (-H windowsgui), so
// double-clicking gotracker.exe opens no console window at all (hiding one
// afterwards only minimised it under Windows Terminal). Logs are kept in
// memory; the tray's "Show console" opens a log window on demand and
// "Hide console" closes it again. Started from a terminal, GoTracker attaches
// to it and logs there as before.
//
// Development builds (plain `go build`) are console programs; then the old
// show/hide of the existing window is used.

var (
	procAllocConsole    = kernel32.NewProc("AllocConsole")
	procFreeConsole     = kernel32.NewProc("FreeConsole")
	procAttachConsole   = kernel32.NewProc("AttachConsole")
	procSetConsoleTitle = kernel32.NewProc("SetConsoleTitleW")
	procGetSystemMenu   = user32.NewProc("GetSystemMenu")
	procDeleteMenu      = user32.NewProc("DeleteMenu")

	// guiStart: Windows started us without a console (a GUI-subsystem build).
	guiStart  bool
	consoleMu sync.Mutex
	logOut    swapWriter
	recentLog ringLog
)

const (
	attachParentProcess = ^uint32(0) // ATTACH_PARENT_PROCESS
	scClose             = 0xF060
)

func init() {
	if consoleWindow() != 0 {
		return // a console program, or started with a console: nothing to do
	}
	guiStart = true
	log.SetOutput(io.MultiWriter(&recentLog, &logOut))
	// started from cmd / PowerShell: print there
	if r, _, _ := procAttachConsole.Call(uintptr(attachParentProcess)); r != 0 {
		useConsole()
	}
}

// useConsole points stdout, stderr and the log at the current console —
// except where they were redirected (`gotracker -version > file`), which keep
// going where they were sent.
func useConsole() {
	f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	unset := func(x *os.File) bool { h := x.Fd(); return h == 0 || h == ^uintptr(0) }
	if unset(os.Stdout) {
		os.Stdout = f
	}
	if unset(os.Stderr) {
		os.Stderr = f
	}
	logOut.set(os.Stderr)
}

// showConsole opens a log window (GUI builds) or shows the existing console.
func showConsole() {
	if !guiStart {
		setConsoleVisible(true)
		return
	}
	consoleMu.Lock()
	defer consoleMu.Unlock()
	if consoleWindow() != 0 {
		return
	}
	if r, _, _ := procAllocConsole.Call(); r == 0 {
		return
	}
	title, _ := syscall.UTF16PtrFromString("GoTracker — log")
	_, _, _ = procSetConsoleTitle.Call(uintptr(unsafe.Pointer(title))) // #nosec G103 -- Windows API call with a UTF-16 string
	// closing this window would end the process: remove its close button
	// (classic console windows) and say how to hide it instead
	if h := consoleWindow(); h != 0 {
		if m, _, _ := procGetSystemMenu.Call(h, 0); m != 0 {
			_, _, _ = procDeleteMenu.Call(m, scClose, 0)
		}
	}
	useConsole()
	_, _ = os.Stdout.Write(recentLog.bytes())
	_, _ = os.Stdout.WriteString("\r\n--- GoTracker is running. Use the tray icon → Hide console to close this window; closing it here stops GoTracker. ---\r\n\r\n")
}

// hideConsole closes the log window (GUI builds) or hides the console.
func hideConsole() {
	if !guiStart {
		setConsoleVisible(false)
		return
	}
	consoleMu.Lock()
	defer consoleMu.Unlock()
	logOut.set(nil)
	if null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		old := os.Stdout
		os.Stdout, os.Stderr = null, null
		_ = old.Close()
	}
	_, _, _ = procFreeConsole.Call()
}

// consoleShown reports whether the log window / console is visible.
func consoleShown() bool {
	if !guiStart {
		return consoleVisible()
	}
	return consoleWindow() != 0
}

// swapWriter forwards writes to a writer that can be changed (or nil).
type swapWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *swapWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.w != nil {
		_, _ = s.w.Write(p) // a closed console must never break logging
	}
	return len(p), nil
}

func (s *swapWriter) set(w io.Writer) {
	s.mu.Lock()
	s.w = w
	s.mu.Unlock()
}

// ringLog keeps the last 64 KB of log output for when the window opens.
type ringLog struct {
	mu  sync.Mutex
	buf []byte
}

func (r *ringLog) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, p...)
	if over := len(r.buf) - 64<<10; over > 0 {
		r.buf = append([]byte(nil), r.buf[over:]...)
	}
	return len(p), nil
}

func (r *ringLog) bytes() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.buf...)
}
