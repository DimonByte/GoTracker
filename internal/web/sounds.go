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

// SoundNames: the sounds the page plays, with what each is for.
var SoundNames = [][2]string{
	{"complete", "Marking a title completed"}, {"score", "Giving a score (higher scores play it higher)"},
	{"plus", "+1 progress"}, {"open", "Opening a menu or panel"}, {"close", "Closing it"}, {"tick", "Opening a title from a cover"},
	{"tv-move", "TV view: moving to the next item"}, {"tv-hover", "TV view: resting on a title"}, {"tv-select", "TV view: pressing a button"},
	{"tv-open", "TV view: opening a title"}, {"tv-back", "TV view: going back"}, {"tv-rate", "TV view: rating"},
	{"tv-toggle", "TV view: ticking a box or switching"}, {"tv-error", "TV view: nowhere to move"},
}

func (s *Server) soundFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !soundName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	if dir := s.Store.DataDir; dir != "" {
		for ext, ct := range soundTypes {
			p := filepath.Join(dir, "sounds", name+ext)
			if b, err := os.ReadFile(p); err == nil && len(b) < 4<<20 { // #nosec G304 -- name is [a-z0-9-] only
				w.Header().Set("Content-Type", ct)
				w.Header().Set("Cache-Control", "no-cache")
				_, _ = w.Write(b)
				return
			}
		}
	}
	b, err := fs.ReadFile(staticFS, "static/sounds/"+name+".wav")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}
