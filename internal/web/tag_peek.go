package web

import (
	"net/http"
	"strings"

	"gotracker/internal/core"
)

// tagPeek: GET /tags/peek?tag=… or ?genre=… — a few of your entries with
// that tag or genre, for the card that opens when you rest on a tag (JSON).
func (s *Server) tagPeek(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	qv := r.URL.Query()
	f := core.EntryFilter{UserID: u.ID, Sort: "score", Limit: 8, NoAdult: !u.Settings.ShowAdult}
	name := strings.TrimSpace(qv.Get("tag"))
	if name != "" {
		f.Tag = name
	} else if name = strings.TrimSpace(qv.Get("genre")); name != "" {
		f.Genre = name
	}
	if t := core.MediaType(qv.Get("type")); t.Valid() {
		f.Type = t
	}
	if name == "" || len(name) > 200 {
		writeJSON(w, 400, map[string]string{"error": "missing tag"})
		return
	}
	// the LIKE match is loose ("Action" also finds "Action Comedy"): keep the
	// exact ones, as the Tags & Genres page does
	f.Limit = 1000
	entries, total, _ := s.Store.ListEntries(f)
	var exact []*core.Entry
	for _, e := range entries {
		if hasFold(e.Media.Genres, name) || hasFold(e.Media.Tags, name) || hasFold(e.Tags, name) {
			exact = append(exact, e)
		}
	}
	if len(exact) > 0 {
		entries, total = exact, len(exact)
	}
	if len(entries) > 8 {
		entries = entries[:8]
	}
	type hit struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
		Cover string `json:"cover"`
		Year  int    `json:"year,omitempty"`
	}
	out := []hit{}
	for _, e := range entries {
		out = append(out, hit{e.ID, u.Settings.DisplayTitle(e.Media), cacheImageURL(e.Cover()), e.Media.Year})
	}
	writeJSON(w, 200, map[string]any{"name": name, "total": total, "entries": out})
}
