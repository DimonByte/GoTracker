package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"gotracker/internal/core"
)

// Purge: remove an entry as if it never existed (no history line, its
// activity and history go too, and its metadata, downloaded images and cached
// pictures when nobody else uses them). Admins can turn this off.

func (s *Server) purgeAllowed() bool { return s.Store.GetSetting("allow_purge") != "0" }

func (s *Server) entryPurge(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	back := "/library/" + string(e.Media.Type)
	if !s.purgeAllowed() {
		redirectMsg(w, r, back, "", "Purging is turned off on this server (Admin → Features).")
		return
	}
	texts, err := s.Store.PurgeEntry(u.ID, e.ID)
	if err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	go s.removeUnusedFiles(texts)
	if r.Header.Get("Accept") == "application/json" {
		writeJSON(w, 200, map[string]string{"ok": "Purged", "back": back})
		return
	}
	redirectMsg(w, r, back, "Purged — no trace of it is left in GoTracker.", "")
}

// removeUnusedFiles deletes the image files and cached pictures mentioned in
// texts that nothing in the database refers to any more.
func (s *Server) removeUnusedFiles(texts []string) {
	cleanMu.Lock()
	defer cleanMu.Unlock()
	names := map[string]bool{}
	urls := map[string]bool{}
	for _, v := range texts {
		if strings.Contains(v, "\\") {
			v = jsonEsc.Replace(v)
		}
		for _, u := range reURL.FindAllString(v, -1) {
			urls[u] = true
		}
		for _, n := range reImgName.FindAllString(reURL.ReplaceAllString(v, " "), -1) {
			n = strings.TrimPrefix(n, "/img/")
			if n == "" || strings.HasPrefix(n, "/") || strings.HasPrefix(n, ".") || strings.Contains(n, "..") || strings.Contains(n, ":") {
				continue
			}
			names[n] = true
		}
	}
	if len(names) == 0 && len(urls) == 0 {
		return
	}
	// what the database still uses
	used := map[string]bool{}
	usedKeys := map[string]bool{}
	if err := s.Store.EachText(func(v string) {
		if strings.Contains(v, "\\") {
			v = jsonEsc.Replace(v)
		}
		for _, n := range reImgName.FindAllString(v, -1) {
			n = strings.ToLower(n)
			used[strings.TrimPrefix(n, "/img/")] = true
			used[filepath.Base(n)] = true
		}
		for _, u := range reURL.FindAllString(v, -1) {
			usedKeys[cacheKey(u)] = true
		}
	}); err != nil {
		return // never delete when the references could not all be read
	}
	removed := 0
	if root, err := os.OpenRoot(s.Store.ImagesDir()); err == nil {
		for n := range names {
			ln := strings.ToLower(n)
			if used[ln] || used[filepath.Base(ln)] || !cleanableExt[filepath.Ext(ln)] {
				continue
			}
			if root.Remove(filepath.FromSlash(n)) == nil {
				removed++
			}
		}
		_ = root.Close()
	}
	if root, err := os.OpenRoot(s.cacheDir()); err == nil {
		for u := range urls {
			if usedKeys[cacheKey(u)] {
				continue
			}
			if p := s.cachedFile(u); p != "" {
				if rel, err := filepath.Rel(s.cacheDir(), p); err == nil && root.Remove(rel) == nil {
					removed++
				}
			}
		}
		_ = root.Close()
	}
	core.Logf("Purge: removed %d unused image files", removed)
}

// adminFeatures saves server-wide feature switches (Admin → Features).
func (s *Server) adminFeatures(w http.ResponseWriter, r *http.Request) {
	_ = s.Store.SetSetting("allow_purge", map[bool]string{true: "1", false: "0"}[r.FormValue("allow_purge") == "on"])
	if k := strings.TrimSpace(r.FormValue("youtube_api_key")); k != "" {
		_ = s.Store.SetSetting("youtube_api_key", k)
	}
	if r.FormValue("youtube_api_key_clear") == "on" {
		_ = s.Store.SetSetting("youtube_api_key", "")
	}
	redirectMsg(w, r, "/admin#features", "Saved", "")
}
