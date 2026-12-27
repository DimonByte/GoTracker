package web

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"gotracker/internal/imports"
)

// Starting a game from its folder: the game's own program, not its
// installer, uninstaller, crash reporter or redistributables.

var notTheGame = []string{"unins", "setup", "install", "crash", "redist", "vcredist", "vc_redist", "dxsetup", "directx", "dotnet",
	"ue4prereq", "prereq", "launcherhelper", "helper", "report", "update", "patch", "config", "settings", "easyanticheat", "battleye",
	"eac_", "cleanup", "touchup", "dxwebsetup", "oalinst", "physx", "benchmark", "server", "editor", "modtool", "7z", "unitycrashhandler"}

// gameExecutable finds the program that starts the game in dir ("" if none):
// on Windows an .exe, on macOS an .app, elsewhere a .sh, .x86_64 or AppImage.
// The best one is named like the folder or the title, and is near the top
// of the folder; otherwise the largest.
func gameExecutable(dir, title string) string {
	fi, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	if !fi.IsDir() {
		if isGameProgram(dir) {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	if p := imports.GOGProgram(dir); p != "" && isGameProgram(p) { // GOG says which one it starts
		return p
	}
	type cand struct {
		path  string
		score int
		size  int64
	}
	norm := func(s string) string {
		var b strings.Builder
		for _, r := range strings.ToLower(s) {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	want := []string{norm(filepath.Base(dir)), norm(title)}
	depth0 := strings.Count(filepath.Clean(dir), string(filepath.Separator))
	var cands []cand
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		depth := strings.Count(p, string(filepath.Separator)) - depth0
		if d.IsDir() {
			if depth > 3 || (p != dir && strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(d.Name()), ".app") {
				cands = append(cands, cand{path: p, score: rate(d.Name(), want, norm, depth)})
				return filepath.SkipDir
			}
			return nil
		}
		if !isGameProgram(p) {
			return nil
		}
		info, _ := d.Info()
		var size int64
		if info != nil {
			size = info.Size()
		}
		cands = append(cands, cand{p, rate(d.Name(), want, norm, depth), size})
		return nil
	})
	if len(cands) == 0 {
		return ""
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].size > cands[j].size
	})
	if cands[0].score < -50 {
		return ""
	}
	return cands[0].path
}

func rate(name string, want []string, norm func(string) string, depth int) int {
	low := strings.ToLower(name)
	base := norm(strings.TrimSuffix(name, filepath.Ext(name)))
	for _, bad := range notTheGame {
		if !strings.Contains(low, bad) {
			continue
		}
		own := false // the word is part of the game's name: "Observer" has "server" in it
		for _, w := range want {
			own = own || w != "" && strings.Contains(w, norm(bad))
		}
		if !own {
			return -100
		}
	}
	score := 10 - depth*3
	for _, w := range want {
		if w == "" || base == "" {
			continue
		}
		switch {
		case base == w:
			score += 40
		case strings.Contains(w, base) || strings.Contains(base, w):
			score += 20
		}
	}
	if strings.Contains(low, "launcher") {
		score -= 5
	}
	return score
}

func isGameProgram(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	switch runtime.GOOS {
	case "windows":
		return ext == ".exe"
	case "darwin":
		return ext == ".app"
	}
	return ext == ".sh" || ext == ".x86_64" || ext == ".appimage"
}

// findVLC looks for VLC where it's usually installed ("" when it isn't).
func findVLC() string {
	var tries []string
	switch runtime.GOOS {
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
			if d := os.Getenv(env); d != "" {
				tries = append(tries, filepath.Join(d, "VideoLAN", "VLC", "vlc.exe"), filepath.Join(d, "Programs", "VideoLAN", "VLC", "vlc.exe"))
			}
		}
	case "darwin":
		tries = append(tries, "/Applications/VLC.app/Contents/MacOS/VLC")
	}
	for _, t := range tries {
		if fi, err := os.Stat(t); err == nil && !fi.IsDir() { // #nosec G703 -- fixed install paths under the system folders, not user input
			return t
		}
	}
	if p, err := exec.LookPath("vlc"); err == nil {
		return p
	}
	return ""
}
