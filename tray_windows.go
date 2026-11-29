//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"image"
	"image/color"
	"log"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"fyne.io/systray"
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
		return
	}
	trayMu.Lock()
	trayStarted = true
	trayMu.Unlock()
	hide := ownsConsole() && os.Getenv("GOTRACKER_SHOW_CONSOLE") == ""
	go func() {
		runtime.LockOSThread()
		systray.Run(func() {
			systray.SetIcon(trayIcon())
			systray.SetTitle("GoTracker")
			systray.SetTooltip("GoTracker — running at " + url)
			mOpen := systray.AddMenuItem("Open GoTracker", "Open GoTracker in your browser")
			mConsole := systray.AddMenuItem("Show console", "Show or hide the log window")
			if consoleWindow() == 0 {
				mConsole.Disable()
			}
			mFolder := systray.AddMenuItem("Open data folder", dataDir)
			systray.AddSeparator()
			mQuit := systray.AddMenuItem("Stop server && exit", "Stop GoTracker")
			if hide {
				setConsoleVisible(false)
				log.Printf("running in the system tray (the console is hidden; use the tray icon to show it)")
			} else if consoleVisible() {
				mConsole.SetTitle("Hide console")
			}
			go func() {
				for {
					select {
					case <-mOpen.ClickedCh:
						openBrowser(url)
					case <-mConsole.ClickedCh:
						show := !consoleVisible()
						setConsoleVisible(show)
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
		if !consoleVisible() && consoleWindow() != 0 {
			setConsoleVisible(true)
		}
		systray.Quit()
	}
}

// prepareChild: the restarted process reuses this console.
func prepareChild(cmd *exec.Cmd) {}

// trayIcon draws the GoTracker logo (gradient tile, white bookmark, play mark)
// as a 32×32 Windows .ico, so no image file has to ship with the binary.
func trayIcon() []byte {
	const n, ss = 32, 4 // size, supersampling
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	from, to := [3]float64{0x8b, 0x6c, 0xff}, [3]float64{0xe2, 0x56, 0x9f}
	inRounded := func(x, y float64) bool { // logo space 0..128, radius 30
		const r = 30.0
		cx, cy := clamp(x, r, 128-r), clamp(y, r, 128-r)
		dx, dy := x-cx, y-cy
		return x >= 0 && y >= 0 && x <= 128 && y <= 128 && dx*dx+dy*dy <= r*r
	}
	bookmark := [][2]float64{{32, 28}, {96, 28}, {96, 102}, {64, 84}, {32, 102}}
	play := [][2]float64{{56, 46}, {78, 59}, {56, 72}}
	for py := 0; py < n; py++ {
		for px := 0; px < n; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) * 128 / n
					y := (float64(py) + (float64(sy)+0.5)/ss) * 128 / n
					if !inRounded(x, y) {
						continue
					}
					t := (x + y) / 256
					c := [3]float64{from[0] + (to[0]-from[0])*t, from[1] + (to[1]-from[1])*t, from[2] + (to[2]-from[2])*t}
					switch {
					case inPoly(x, y, play):
						c = from
					case inPoly(x, y, bookmark):
						c = [3]float64{255, 255, 255}
					}
					r, g, b, a = r+c[0], g+c[1], b+c[2], a+1
				}
			}
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / (ss * ss) * 255)})
			}
		}
	}
	return encodeICO(img)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func inPoly(x, y float64, p [][2]float64) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		if (p[i][1] > y) != (p[j][1] > y) && x < (p[j][0]-p[i][0])*(y-p[i][1])/(p[j][1]-p[i][1])+p[i][0] {
			in = !in
		}
	}
	return in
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
