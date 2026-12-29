package web

import (
	"fmt"
	"gotracker/internal/core"
	"net/http"
	"path/filepath"
	"strings"
)

// entryVideo: GET /entry/{id}/video.json — the video shown on the entry page
// (Settings → Previews & sounds → "On entry pages"): one of your own files
// first, otherwise the title's trailer, otherwise one looked up as for hover
// previews. "link" is where the "Go to video" button leads.
func (s *Server) entryVideo(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	m := e.Media
	set := u.Settings
	out := map[string]any{"mode": "side", "volume": set.TrailerVolume}
	load := r.URL.Query().Get("load") == "1"
	// your own file: instead of the background unless you chose otherwise
	if lm := set.LocalVideoMode(); (lm != "" || load) && u.Can(core.FeatPlay) && e.LocalPath != "" && s.pathAllowed(u, e.LocalPath) {
		if lm == "" {
			lm = "side"
		}
		out["mode"] = lm
		if files, err := s.entryFileList(e); err == nil {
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
				out["start"] = u.Settings.EntryVideoStartSecs()
				for _, f := range files {
					if f.Index == pick {
						if k := pickSub(u.Settings, f); k != nil {
							out["sub"] = fmt.Sprintf("/media/%d/%d/sub/%d", e.ID, pick, *k)
						}
					}
				}
				writeJSON(w, 200, out)
				return
			}
		}
	}
	out["mode"] = "side"
	// trailers: nothing loads from YouTube / Niconico before you agree to it;
	// until then the page shows a box asking (unless you hid it)
	trailersOff := set.EntryVideo == "" && !load
	if !set.TrailersOn() && set.TrailerAskHidden || set.TrailersOn() && trailersOff {
		writeJSON(w, 200, out)
		return
	}
	tr := trailerOf(m)
	title := "Trailer"
	_, custom := customTrailer(m)
	if !strings.HasPrefix(tr, "https://www.youtube.com/embed/") && !strings.HasPrefix(tr, "https://www.youtube-nocookie.com/embed/") && !(custom && strings.HasPrefix(tr, "https://embed.nicovideo.jp/watch/")) {
		tr = ""
		if u.Settings.TrailerSearch != "" && !custom {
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
	if !set.TrailersOn() && out["src"] != nil {
		delete(out, "src") // the page shows the ask box, with the link to watch it there
		out["consent"] = true
	}
	// always asked again: a trailer chosen for one setting (Niconico, say)
	// mustn't be shown from the browser's copy after switching to YouTube
	w.Header().Set("Cache-Control", "private, no-cache")
	writeJSON(w, 200, out)
}

// entryTrailer: GET /entry/{id}/trailer.json — the trailer found for a title
// that has none of its own (as hover previews find it), for the entry page's
// Trailer section.
func (s *Server) entryTrailer(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	out := map[string]any{}
	if !u.Settings.TrailersOn() {
		out["consent"] = true
	} else if u.Settings.TrailerSearch != "" {
		if f := s.autoTrailer(r.Context(), u.Settings, e.Media); f.URL != "" {
			kind := "youtube"
			if strings.HasPrefix(f.URL, "https://embed.nicovideo.jp/watch/") {
				kind = "niconico"
			}
			out["kind"], out["src"], out["title"] = kind, strings.Split(f.URL, "?")[0], f.Title
		}
	}
	// always asked again: a trailer chosen for one setting (Niconico, say)
	// mustn't be shown from the browser's copy after switching to YouTube
	w.Header().Set("Cache-Control", "private, no-cache")
	writeJSON(w, 200, out)
}

// entryVisibility: POST /entry/{id}/visibility — show, blur or hide one entry.
func (s *Server) entryVisibility(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	v := r.FormValue("v")
	if err := s.Store.SetEntryVisibility(u.ID, e.ID, v); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "", err.Error())
		return
	}
	msg := map[string]string{"": "Shown normally", "blur": "Its pictures are blurred (hover to see them)", "hidden": "Hidden: it's now only on the Hidden page"}[v]
	redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), msg, "")
}
