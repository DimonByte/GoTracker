package web

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

// Sound effects are files: internal/web/static/sounds/<name>.wav is built
// into the program (replace one there and rebuild), and a file of the same
// name in <data folder>/sounds (.wav, .mp3 or .ogg) is used instead, with
// no rebuild. The page asks for /sounds/<name>.

var soundName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

var soundTypes = map[string]string{".wav": "audio/wav", ".mp3": "audio/mpeg", ".ogg": "audio/ogg"}

// SoundInfo is one sound effect: its file name, the view it belongs to, and
// when it plays (Settings → Previews & sounds → Use your own sounds).
type SoundInfo struct{ Name, Group, When string }

// SoundNames: every sound the page plays.
// i18n: text
var SoundNames = []SoundInfo{
	{"completed", "PC view", "A title is marked completed"},
	{"score-given", "PC view", "You give a score (higher scores play it higher)"},
	{"progress-plus", "PC view", "+1 episode or chapter"},
	{"panel-open", "PC view", "A menu, panel or the sidebar opens"},
	{"panel-close", "PC view", "It closes again"},
	{"title-open", "PC view", "You open a title from its cover"},
	{"tv-focus-move", "TV view", "Focus moves to the next button or item"},
	{"tv-focus-title", "TV view", "Focus lands on a title in a row or grid"},
	{"tv-button-press", "TV view", "You press OK on a button"},
	{"tv-title-open", "TV view", "You open a title's details"},
	{"tv-back", "TV view", "You go back (B, Back or Esc)"},
	{"tv-menu-open", "TV view", "The side menu opens (Home button)"},
	{"tv-keyboard-key", "TV view", "A key on the search keyboard"},
	{"tv-panel-open", "TV view", "A player panel opens (subtitles, volume, episodes…)"},
	{"tv-video-start", "TV view", "A video starts playing"},
	{"tv-saved", "TV view", "An episode counts as watched, or a status is saved"},
	{"tv-score-change", "TV view", "You change a score"},
	{"tv-switch", "TV view", "You switch something on or off (favourite, status)"},
	{"tv-error", "TV view", "There's nowhere to move"},
}

// soundRenamed: the short names the pages ask for (and the old file names,
// so your own sounds made before the rename keep working) → today's file names.
var soundRenamed = map[string]string{
	"complete": "completed", "score": "score-given", "plus": "progress-plus", "open": "panel-open", "close": "panel-close",
	"tick": "title-open", "tv-move": "tv-focus-move", "tv-hover": "tv-focus-title", "tv-select": "tv-button-press",
	"tv-open": "tv-title-open", "tv-rate": "tv-score-change", "tv-toggle": "tv-switch", "tv-menu": "tv-menu-open",
	"tv-key": "tv-keyboard-key", "tv-panel": "tv-panel-open", "tv-play": "tv-video-start", "tv-watched": "tv-saved",
}

func (s *Server) soundFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !soundName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	// the file name today, and the old one your own file may still have
	file, old := name, ""
	if n, ok := soundRenamed[name]; ok {
		file, old = n, name
	} else {
		for o, n := range soundRenamed {
			if n == name {
				old = o
			}
		}
	}
	if dir := s.Store.DataDir; dir != "" {
		for _, nm := range []string{file, old} {
			if nm == "" {
				continue
			}
			for ext, ct := range soundTypes {
				p := filepath.Join(dir, "sounds", nm+ext)
				if b, err := os.ReadFile(p); err == nil && len(b) < 4<<20 { // #nosec G304 -- name is [a-z0-9-] only
					w.Header().Set("Content-Type", ct)
					w.Header().Set("Cache-Control", "no-cache")
					_, _ = w.Write(b)
					return
				}
			}
		}
	}
	b, err := fs.ReadFile(staticFS, "static/sounds/"+file+".wav")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}
