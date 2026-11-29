//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"image"
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"fyne.io/systray"

	"gotracker/internal/logo"
)

// System tray icon (Windows): GoTracker runs quietly in the notification area with
// its console hidden. The menu opens the app, shows/hides the console, opens the
// data folder, or stops the server.

var (
	noTray      = flag.Bool("no-tray", os.Getenv("GOTRACKER_NO_TRAY") != "", "don't show the system tray icon (and keep the console window visible)")
	trayStarted bool
	trayMu      sync.Mutex

	kernel32              = syscall.NewLazyDLL("kernel32.dll")
	user32                = syscall.NewLazyDLL("user32.dll")
	procGetConsoleWindow  = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcess = kernel32.NewProc("GetConsoleProcessList")
	procShowWindow        = user32.NewProc("ShowWindow")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
)

const (
	swHide = 0
	swShow = 5
)

func consoleWindow() uintptr {
	h, _, _ := procGetConsoleWindow.Call()
	return h
}

// ownsConsole is true when GoTracker was started by double-clicking (it got its
// own console), not from an existing terminal — only then is hiding it safe.
func ownsConsole() bool {
	if consoleWindow() == 0 {
		return false
	}
	var pids [4]uint32
	n, _, _ := procGetConsoleProcess.Call(uintptr(unsafe.Pointer(&pids[0])), 4) // #nosec G103 -- Windows API call with a fixed-size local buffer
	return n == 1
}

func setConsoleVisible(show bool) {
	if h := consoleWindow(); h != 0 {
		cmd := swHide
		if show {
			cmd = swShow
		}
		_, _, _ = procShowWindow.Call(h, uintptr(cmd))
	}
}

func consoleVisible() bool {
	h := consoleWindow()
	if h == 0 {
		return false
	}
	v, _, _ := procIsWindowVisible.Call(h)
	return v != 0
}

func startTray(url, dataDir string, onQuit func()) {
	if *noTray {
		if guiStart && consoleWindow() == 0 {
			showConsole() // no tray icon: show the log instead
		}
		return
	}
	trayMu.Lock()
	trayStarted = true
	trayMu.Unlock()
	hide := !guiStart && ownsConsole() && os.Getenv("GOTRACKER_SHOW_CONSOLE") == ""
	if guiStart && os.Getenv("GOTRACKER_SHOW_CONSOLE") != "" {
		showConsole()
	}
	go func() {
		runtime.LockOSThread()
		systray.Run(func() {
			systray.SetIcon(trayIcon())
			systray.SetTitle("GoTracker")
			systray.SetTooltip("GoTracker — running at " + url)
			mOpen := systray.AddMenuItem("Open GoTracker", "Open GoTracker in your browser")
			mConsole := systray.AddMenuItem("Show console", "Show or hide the log window")
			if consoleWindow() == 0 && !guiStart {
				mConsole.Disable()
			}
			mFolder := systray.AddMenuItem("Open data folder", dataDir)
			systray.AddSeparator()
			mQuit := systray.AddMenuItem("Stop server && exit", "Stop GoTracker")
			if hide {
				setConsoleVisible(false)
				log.Printf("running in the system tray (the console is hidden; use the tray icon to show it)")
			} else if consoleShown() {
				mConsole.SetTitle("Hide console")
			}
			go func() {
				for {
					select {
					case <-mOpen.ClickedCh:
						openBrowser(url)
					case <-mConsole.ClickedCh:
						show := !consoleShown()
						if show {
							showConsole()
						} else {
							hideConsole()
						}
						if show {
							mConsole.SetTitle("Hide console")
						} else {
							mConsole.SetTitle("Show console")
						}
					case <-mFolder.ClickedCh:
						_ = exec.Command("explorer", dataDir).Start() // #nosec G204 -- opens GoTracker's own data folder
					case <-mQuit.ClickedCh:
						mQuit.Disable()
						systray.SetTooltip("GoTracker — stopping…")
						onQuit()
						return
					}
				}
			}()
		}, func() {})
	}()
}

func stopTray() {
	trayMu.Lock()
	defer trayMu.Unlock()
	if trayStarted {
		trayStarted = false
		// bring the console back for whoever started us from it
		if !guiStart && !consoleVisible() && consoleWindow() != 0 {
			setConsoleVisible(true)
		}
		systray.Quit()
	}
}

// prepareChild: the restarted process reuses this console.
func prepareChild(cmd *exec.Cmd) {}

// trayIcon is the GoTracker logo as a 32×32 Windows .ico.
func trayIcon() []byte {
	return encodeICO(logo.Image(32))
}

// encodeICO writes a single 32-bit BGRA bitmap icon.
func encodeICO(img *image.NRGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var dib bytes.Buffer
	le := func(v any) { _ = binary.Write(&dib, binary.LittleEndian, v) }
	le(uint32(40))
	le(int32(w))     // #nosec G115 -- icon is 32 px
	le(int32(h * 2)) // #nosec G115 -- colour + mask, icon is 32 px
	le(uint16(1))
	le(uint16(32))
	le(uint32(0))
	le(uint32(0))
	le(int32(0))
	le(int32(0))
	le(uint32(0))
	le(uint32(0))
	for y := h - 1; y >= 0; y-- { // bottom-up
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			dib.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	dib.Write(make([]byte, ((w+31)/32)*4*h)) // AND mask: alpha does the work
	var out bytes.Buffer
	o := func(v any) { _ = binary.Write(&out, binary.LittleEndian, v) }
	o(uint16(0))
	o(uint16(1))
	o(uint16(1))
	out.WriteByte(byte(w)) // #nosec G115 -- 32
	out.WriteByte(byte(h)) // #nosec G115 -- 32
	out.WriteByte(0)
	out.WriteByte(0)
	o(uint16(1))
	o(uint16(32))
	o(uint32(dib.Len())) // #nosec G115 -- a few KB
	o(uint32(6 + 16))
	out.Write(dib.Bytes())
	return out.Bytes()
}
