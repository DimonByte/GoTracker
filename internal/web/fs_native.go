package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// The computer's own folder / file dialog for "Browse…", when the browser
// runs on the same computer as GoTracker (an admin at http://localhost…):
// GoTracker opens Windows' / macOS' / the Linux desktop's dialog and hands
// the chosen path back to the page. From another computer — or when
// GoTracker runs as a service with no desktop — the page uses its own
// folder browser instead (fs_pick.go).

// nativePickOK: the request comes from this computer, straight (not through
// a proxy), from an admin, and this OS has a dialog GoTracker can open.
func (s *Server) nativePickOK(r *http.Request) bool {
	u := s.currentUser(r)
	if u == nil || !u.IsAdmin || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return false
	}
	switch runtime.GOOS {
	case "windows", "darwin":
		return true
	case "linux", "freebsd", "openbsd", "netbsd":
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return false
		}
		_, e1 := exec.LookPath("zenity")
		_, e2 := exec.LookPath("kdialog")
		return e1 == nil || e2 == nil
	}
	return false
}

var reExt = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

// fsNative: POST /fs/native — kind=folder|file, ext=.json,.db (files),
// start=the current path. Answers {path}, {cancelled: true}, or
// {unavailable: true} when the page should use its own browser.
func (s *Server) fsNative(w http.ResponseWriter, r *http.Request) {
	if !s.nativePickOK(r) {
		writeJSON(w, 200, map[string]any{"unavailable": true})
		return
	}
	file := r.FormValue("kind") == "file"
	var exts []string
	for _, e := range strings.Split(strings.ToLower(r.FormValue("ext")), ",") {
		if e = strings.TrimSpace(e); reExt.MatchString(e) {
			exts = append(exts, e)
		}
	}
	start := ""
	if st := strings.TrimSpace(r.FormValue("start")); st != "" {
		// Accept only absolute, cleaned local paths for the dialog start location.
		if filepath.IsAbs(st) {
			cleaned := filepath.Clean(st)
			if cleaned != "" && cleaned != "." && cleaned != ".." && !strings.Contains(cleaned, ".."+string(os.PathSeparator)) {
				if fi, err := os.Stat(cleaned); err == nil { // only a real folder (or a file's folder) is passed on
					if fi.IsDir() {
						start = cleaned
					} else {
						start = strings.TrimRight(cleaned[:len(cleaned)-len(fi.Name())], `\/`)
					}
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	path, err := nativeDialog(ctx, file, exts, start)
	switch {
	case errors.Is(err, errNoDialog):
		writeJSON(w, 200, map[string]any{"unavailable": true})
	case err != nil:
		writeJSON(w, 200, map[string]any{"unavailable": true, "error": err.Error()})
	case path == "":
		writeJSON(w, 200, map[string]any{"cancelled": true})
	default:
		writeJSON(w, 200, map[string]any{"path": path})
	}
}

var errNoDialog = errors.New("no folder dialog on this computer")

// psQuote makes a PowerShell single-quoted string.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// asQuote makes an AppleScript string.
func asQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func nativeDialog(ctx context.Context, file bool, exts []string, start string) (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		var script string
		if file {
			filter := "All files (*.*)|*.*"
			if len(exts) > 0 {
				pats := make([]string, len(exts))
				for i, e := range exts {
					pats[i] = "*" + e
				}
				filter = strings.Join(pats, ";") + "|" + strings.Join(pats, ";") + "|" + filter
			}
			script = `$d = New-Object System.Windows.Forms.OpenFileDialog; $d.Title = 'Choose a file for GoTracker'; $d.Filter = ` + psQuote(filter) + `; $d.CheckFileExists = $true;`
			if start != "" {
				script += ` $d.InitialDirectory = ` + psQuote(start) + `;`
			}
			script += ` if ($d.ShowDialog($f) -eq 'OK') { [Console]::Out.Write($d.FileName) }`
		} else {
			script = `$d = New-Object System.Windows.Forms.FolderBrowserDialog; $d.Description = 'Choose a folder for GoTracker'; $d.ShowNewFolderButton = $false;`
			if start != "" {
				script += ` $d.SelectedPath = ` + psQuote(start) + `;`
			}
			script += ` if ($d.ShowDialog($f) -eq 'OK') { [Console]::Out.Write($d.SelectedPath) }`
		}
		script = `[Console]::OutputEncoding = [Text.Encoding]::UTF8; Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.Application]::EnableVisualStyles(); ` +
			`$f = New-Object System.Windows.Forms.Form -Property @{TopMost = $true; ShowInTaskbar = $false; Opacity = 0; StartPosition = 'CenterScreen'; FormBorderStyle = 'None'; Width = 1; Height = 1}; $f.Show(); $f.Activate(); ` + script + `; $f.Close()`
		cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-ExecutionPolicy", "Bypass", "-Command", script) // #nosec G204 -- a fixed script; the only values in it are quoted with psQuote
	case "darwin":
		as := `POSIX path of (choose folder with prompt "Choose a folder for GoTracker"`
		if file {
			as = `POSIX path of (choose file with prompt "Choose a file for GoTracker"`
		}
		if start != "" {
			as += ` default location (POSIX file ` + asQuote(start) + `)`
		}
		as += `)`
		cmd = exec.CommandContext(ctx, "osascript", "-e", as) // #nosec G204 -- a fixed script; the start folder is quoted with asQuote
	default:
		if p, err := exec.LookPath("zenity"); err == nil {
			args := []string{"--file-selection", "--title=Choose a " + map[bool]string{true: "file", false: "folder"}[file] + " for GoTracker"}
			if !file {
				args = append(args, "--directory")
			}
			if start != "" {
				args = append(args, "--filename="+strings.TrimRight(start, "/")+"/")
			}
			if file && len(exts) > 0 {
				f := "--file-filter="
				for _, e := range exts {
					f += " *" + e
				}
				args = append(args, f)
			}
			cmd = exec.CommandContext(ctx, p, args...) // #nosec G204 -- zenity found on PATH, with GoTracker's own arguments
		} else if p, err := exec.LookPath("kdialog"); err == nil {
			mode := "--getexistingdirectory"
			if file {
				mode = "--getopenfilename"
			}
			dir := start
			if dir == "" {
				dir, _ = os.UserHomeDir()
			}
			cmd = exec.CommandContext(ctx, p, mode, dir) // #nosec G204 -- kdialog found on PATH, with GoTracker's own arguments
		} else {
			return "", errNoDialog
		}
	}
	out, err := cmd.Output()
	path := strings.TrimSpace(string(out))
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && path == "" { // cancelled: the dialog tools exit non-zero
			return "", nil
		}
		if ctx.Err() != nil {
			return "", errors.New("the folder dialog was open too long, or couldn't be shown on this computer")
		}
		return "", err
	}
	if runtime.GOOS == "darwin" && !file {
		path = strings.TrimRight(path, "/")
	}
	return path, nil
}
