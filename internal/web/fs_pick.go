package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"gotracker/internal/core"
	"gotracker/internal/providers/local"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// The folder / file picker behind the "Browse…" button next to path boxes
// (Calibre library, media folders, players…). A web page can't read real
// paths from the computer's own folder dialog, so GoTracker lists the folders
// on the computer it runs on instead. Admins can look anywhere; other users
// only inside the media folders an admin allowed. Only names are listed:
// nothing is opened or read.

type fsItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
}

// fsBrowse: GET /fs/browse?path=&files=.exe,.db — the folders (and, when
// files= is given, the files with those extensions) in one folder.
func (s *Server) fsBrowse(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	exts := map[string]bool{}
	for _, e := range strings.Split(strings.ToLower(q.Get("files")), ",") {
		if e = strings.TrimSpace(e); e != "" {
			if !strings.HasPrefix(e, ".") {
				e = "." + e
			}
			exts[e] = true
		}
	}
	wantFiles := q.Get("files") != ""
	// the starting points: drives (or /) for admins, the media folders for everyone
	var roots []fsItem
	if u != nil && u.IsAdmin {
		if runtime.GOOS == "windows" {
			for c := 'C'; c <= 'Z'; c++ {
				d := string(c) + `:\`
				if _, err := os.Stat(d); err == nil {
					roots = append(roots, fsItem{d, d, true})
				}
			}
		} else {
			roots = append(roots, fsItem{"/", "/", true})
		}
		if h, err := os.UserHomeDir(); err == nil {
			roots = append(roots, fsItem{"Home", h, true})
		}
	}
	for _, m := range s.mediaRoots() {
		roots = append(roots, fsItem{filepath.Base(m), m, true})
	}
	out := map[string]any{"roots": roots}
	p := strings.TrimSpace(q.Get("path"))
	if p == "" {
		writeJSON(w, 200, out)
		return
	}
	abs, err := filepath.Abs(filepath.Clean(p))
	if err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error(), "roots": roots})
		return
	}
	if !s.pathAllowed(u, abs) {
		writeJSON(w, 403, map[string]any{"error": "That folder isn't one you can use (ask an admin to add it to the media folders).", "roots": roots})
		return
	}
	// rebuild it from the starting point that holds it, so only paths under one
	// of the roots above are ever opened
	abs, ok := underRoot(roots, abs)
	if !ok {
		writeJSON(w, 403, map[string]any{"error": "That folder isn't one you can use (ask an admin to add it to the media folders).", "roots": roots})
		return
	}
	if !pathWithinRoots(roots, abs) {
		writeJSON(w, 403, map[string]any{"error": "That folder isn't one you can use (ask an admin to add it to the media folders).", "roots": roots})
		return
	}
	// a file's path opens its folder
	if fi, err := os.Stat(abs); err == nil && !fi.IsDir() { // #nosec G703 -- abs is canonicalized, passed pathAllowed and lies under one of the roots
		abs = filepath.Dir(abs)
	}
	ents, err := os.ReadDir(abs)
	if err != nil {
		writeJSON(w, 404, map[string]any{"error": "Can't open this folder: " + err.Error(), "roots": roots, "path": abs})
		return
	}
	var items []fsItem
	for _, e := range ents {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
			continue
		}
		full := filepath.Join(abs, name)
		if e.IsDir() {
			items = append(items, fsItem{name, full, true})
		} else if wantFiles && (exts[".*"] || exts[strings.ToLower(filepath.Ext(name))]) {
			items = append(items, fsItem{name, full, false})
		}
		if len(items) >= 3000 {
			break
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Dir != items[j].Dir {
			return items[i].Dir
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	out["path"], out["items"] = abs, items
	if up := filepath.Dir(abs); up != abs && s.pathAllowed(u, up) {
		out["parent"] = up
	}
	writeJSON(w, 200, out)
}

// localCover: GET /localcover/{prov}/{id} — the cover of something a local
// data provider (Calibre, an .nfo poster, a comic's first page…) found. Only
// items those providers listed can be asked for.
func (s *Server) localCover(w http.ResponseWriter, r *http.Request) {
	b, mime, err := local.Cover(r.Context(), r.PathValue("prov"), r.PathValue("id"))
	if err != nil || len(b) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(b)
}

// takeLocalPath removes the file / folder a local provider put in the
// metadata (it belongs to the entry, not to the shared title) and returns it.
func takeLocalPath(m *core.Media) string {
	if m == nil || m.Extra == nil {
		return ""
	}
	p := m.Extra["local_path"]
	delete(m.Extra, "local_path")
	return p
}

// keepLocalCover copies a local provider's cover into GoTracker's own images,
// so the title keeps it even if the file it came from moves.
func (s *Server) keepLocalCover(ctx context.Context, m *core.Media) {
	rest, ok := strings.CutPrefix(m.CoverURL, "/localcover/")
	if !ok {
		return
	}
	prov, id, ok := strings.Cut(rest, "/")
	if !ok {
		return
	}
	b, mime, err := local.Cover(ctx, prov, id)
	if err != nil || len(b) == 0 {
		return
	}
	ext := map[string]string{"image/png": ".png", "image/webp": ".webp", "image/gif": ".gif"}[mime]
	if ext == "" {
		ext = ".jpg"
	}
	sum := sha256.Sum256(b)
	name := "l-" + hex.EncodeToString(sum[:10]) + ext
	rel := core.ImageRel(name)
	dst := filepath.Join(s.Store.ImagesDir(), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return
	}
	if err := os.WriteFile(dst, b, 0o600); err != nil {
		return
	}
	m.CoverLocal = rel
}

// pathWithinRoots checks whether p resolves inside at least one configured root.
// It resolves symlinks for both p and roots where possible before checking
// containment to avoid lexical-only bypasses.
func pathWithinRoots(roots []fsItem, p string) bool {
	cp, err := filepath.Abs(filepath.Clean(p))
	if err != nil {
		return false
	}
	if rp, err := filepath.EvalSymlinks(cp); err == nil {
		cp = rp
	}
	for _, r := range roots {
		cr, err := filepath.Abs(filepath.Clean(r.Path))
		if err != nil {
			continue
		}
		if rr, err := filepath.EvalSymlinks(cr); err == nil {
			cr = rr
		}
		rel, err := filepath.Rel(cr, cp)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		return true
	}
	return false
}

// underRoot returns p rebuilt from the root that contains it (a drive, / or
// home for admins, a media folder for everyone), or false when none does.
func underRoot(roots []fsItem, p string) (string, bool) {
	for _, r := range roots {
		rel, err := filepath.Rel(r.Path, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		return filepath.Join(r.Path, rel), true
	}
	return "", false
}
