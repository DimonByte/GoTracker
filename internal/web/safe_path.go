package web

import (
	"gotracker/internal/core"
	"runtime"
	"strings"
)

// Paths of local files come from entries and settings (typed in or picked by
// a user). Before one is opened it goes through localFile: it must be a full,
// clean path with no ".." in it, and it is rebuilt from the drive (or "/") it
// lives on, so what reaches the file system is never a string taken as-is from
// a request. Who may open which folder is checked separately (pathAllowed).

// fsVolumes are the starting points every full path lives under: the drive
// letters on Windows, "/" elsewhere. They are fixed strings, not user input.
var fsVolumes = func() []fsItem {
	if runtime.GOOS != "windows" {
		return []fsItem{{"/", "/", true}}
	}
	var out []fsItem
	for c := 'A'; c <= 'Z'; c++ {
		d := string(c) + `:\`
		out = append(out, fsItem{d, d, true})
	}
	return out
}()

// localFile returns the clean, rebuilt form of a full path, or false when it
// isn't one that may be opened.
func localFile(p string) (string, bool) {
	abs, err := core.CleanAbs(p)
	if err != nil {
		return "", false
	}
	if runtime.GOOS == "windows" && len(abs) >= 2 && abs[1] == ':' {
		abs = strings.ToUpper(abs[:1]) + abs[1:] // c:\ and C:\ are the same drive
	}
	if clean, ok := underRoot(fsVolumes, abs); ok {
		return clean, true
	}
	// network shares (\\server\share\…) have no fixed starting point: accept
	// them only without any ".." at all
	if strings.Contains(abs, "..") {
		return "", false
	}
	return abs, true
}
