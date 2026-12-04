package web

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

// entryVideo: GET /entry/{id}/video.json — the video shown on the entry page
// (Settings → Playback & sound → "On entry pages"): one of your own files
// first, otherwise the title's trailer, otherwise one looked up as for hover
// previews. "link" is where the "Go to video" button leads.
func (s *Server) entryVideo(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	m := e.Media
	out := map[string]any{"mode": u.Settings.EntryVideo}
	if u.Settings.EntryVideo == "" {
		writeJSON(w, 200, out)
		return
	}
	if e.LocalPath != "" && s.pathAllowed(u, e.LocalPath) {
		if files, err := listMediaFiles(e.LocalPath); err == nil {
			pick := -1
			for _, f := range files {
				ext := strings.ToLower(filepath.Ext(f.Name))
				if f.Kind != "video" || !(ext == ".mp4" || ext == ".m4v" || ext == ".webm" || ext == ".mkv" || ext == ".mov") {
					continue
				}
				if pick < 0 || f.Episode == e.Progress+1 {
					pick = f.Index
					if f.Episode == e.Progress+1 {
						break // the next episode you haven't watched
					}
				}
			}
			if pick >= 0 {
				out["kind"] = "local"
				out["src"] = fmt.Sprintf("/media/%d/%d", e.ID, pick)
				out["link"] = fmt.Sprintf("/play/%d?f=%d", e.ID, pick)
				writeJSON(w, 200, out)
				return
			}
		}
	}
	tr := m.Extra["trailer"]
	title := "Trailer"
	if !strings.HasPrefix(tr, "https://www.youtube.com/embed/") && !strings.HasPrefix(tr, "https://www.youtube-nocookie.com/embed/") {
		tr = ""
		if u.Settings.TrailerSearch != "" {
			if f := s.autoTrailer(r.Context(), u.Settings, m); f.URL != "" {
				tr, title = f.URL, f.Title
			}
		}
	}
	switch {
	case strings.HasPrefix(tr, "https://embed.nicovideo.jp/watch/"):
		id := tr[strings.LastIndex(tr, "/")+1:]
		out["kind"], out["src"], out["link"], out["title"] = "niconico", tr, "https://www.nicovideo.jp/watch/"+id, title
	case tr != "":
		id := strings.Split(tr[strings.LastIndex(tr, "/")+1:], "?")[0]
		out["kind"], out["src"], out["link"], out["title"] = "youtube", strings.Split(tr, "?")[0], "https://www.youtube.com/watch?v="+id, title
	}
	w.Header().Set("Cache-Control", "private, max-age=60")
	writeJSON(w, 200, out)
}
