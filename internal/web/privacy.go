package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gotracker/internal/core"
)

// Privacy:
//
//   - Private searching (Settings → Privacy, or always while incognito): the
//     top-bar search is sent as a form (POST), so what you search for is not
//     in the address bar, the browser's history or its autocomplete.
//   - Incognito: for this browser only, until you turn it off or close the
//     browser. Searches and previews aren't remembered, and the pictures they
//     load are deleted again when incognito ends (or when GoTracker next
//     starts, if it was stopped first). Pages are sent with "no-store" so the
//     browser keeps no copy either.

const incognitoCookie = "gt_incognito"

// incognito reports whether this browser is in incognito mode.
func incognito(r *http.Request) bool {
	c, err := r.Cookie(incognitoCookie)
	return err == nil && c.Value == "1"
}

// privateSearch says whether the top-bar search should be sent as a form.
func privateSearch(r *http.Request, u *core.User) bool {
	return incognito(r) || (u != nil && u.Settings.PrivateSearch)
}

var (
	incogMu    sync.Mutex
	incogFiles = map[string]bool{} // cached pictures loaded while incognito
)

// noteIncognitoFile remembers a picture fetched while incognito, so it can be
// deleted when incognito ends. The list is also saved, in case GoTracker is
// stopped first.
func (s *Server) noteIncognitoFile(path string) {
	incogMu.Lock()
	defer incogMu.Unlock()
	incogFiles[path] = true
	list := make([]string, 0, len(incogFiles))
	for p := range incogFiles {
		list = append(list, p)
	}
	b, _ := json.Marshal(list)
	_ = s.Store.SetSetting("incognito_files", string(b))
}

// forgetIncognito deletes the pictures loaded while incognito.
func (s *Server) forgetIncognito() int {
	incogMu.Lock()
	defer incogMu.Unlock()
	var saved []string
	_ = json.Unmarshal([]byte(s.Store.GetSetting("incognito_files")), &saved)
	for _, p := range saved {
		incogFiles[p] = true
	}
	n := 0
	dir := filepath.Clean(s.cacheDir()) + string(filepath.Separator)
	for p := range incogFiles {
		// only files inside the picture cache are ever removed
		if strings.HasPrefix(filepath.Clean(p), dir) {
			if os.Remove(p) == nil { // #nosec G122 -- p is a file this server wrote into its own cache folder
				n++
			}
		}
	}
	incogFiles = map[string]bool{}
	_ = s.Store.SetSetting("incognito_files", "")
	return n
}

// incognitoToggle: POST /incognito — on or off for this browser.
func (s *Server) incognitoToggle(w http.ResponseWriter, r *http.Request) {
	back := r.FormValue("back")
	if !strings.HasPrefix(back, "/") || strings.HasPrefix(back, "//") || strings.HasPrefix(back, "/\\") || strings.HasPrefix(back, "/search") || strings.HasPrefix(back, "/preview") {
		back = "/"
	}
	if r.FormValue("on") == "1" {
		// a session cookie: it ends when the browser closes
		http.SetCookie(w, &http.Cookie{Name: incognitoCookie, Value: "1", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)}) // #nosec G124 -- Secure is set whenever the site is served over HTTPS; a local http:// install would never get a Secure cookie back
		redirectMsg(w, r, back, "Incognito is on: searches and previews aren't remembered, and their pictures are deleted when you turn it off.", "")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: incognitoCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)}) // #nosec G124 -- Secure is set whenever the site is served over HTTPS; a local http:// install would never get a Secure cookie back
	n := s.forgetIncognito()
	searchCacheMu.Lock()
	searchCache = map[string]searchCacheEntry{}
	searchCacheMu.Unlock()
	previewMu.Lock()
	previewCache = map[string]previewItem{}
	previewMu.Unlock()
	msg := "Incognito is off"
	if n > 0 {
		msg += ". The pictures it loaded were deleted"
	}
	redirectMsg(w, r, back, msg, "")
}
