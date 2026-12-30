package web

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	"gotracker/internal/providers/animethemes"
	"gotracker/internal/providers/tmdb"
)

// Extra panels on an entry page, loaded after the page: where to watch it
// (TMDB / JustWatch, in your country), the rest of its film collection, and
// anime opening / ending videos (AnimeThemes, kept for good: see themesFor). Answers are kept for 6 hours;
// a failed lookup only for a minute, so one bad moment doesn't hide the panel.

var extraCache = struct {
	sync.Mutex
	m map[string]extraHit
}{m: map[string]extraHit{}}

type extraHit struct {
	at  time.Time
	v   any
	err error
}

func cachedExtra(key string, fill func() (any, error)) (any, error) {
	extraCache.Lock()
	h, ok := extraCache.m[key]
	extraCache.Unlock()
	keep := 6 * time.Hour
	if h.err != nil {
		keep = time.Minute
	}
	if ok && time.Since(h.at) < keep {
		return h.v, h.err
	}
	v, err := fill()
	if errors.Is(err, context.Canceled) { // the page was closed: nothing to remember
		return v, err
	}
	extraCache.Lock()
	extraCache.m[key] = extraHit{time.Now(), v, err}
	extraCache.Unlock()
	return v, err
}

// tmdbLookup reports whether one of the panels TMDB fills may be asked for.
func tmdbLookup(ctx context.Context, key string) bool {
	return meta.LookupOn(ctx, key) && meta.On(ctx, "tmdb") && meta.Setting(ctx, "tmdb_api_key") != ""
}

func (s *Server) entryExtraSources(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if meta.Offline() {
		writeJSON(w, 200, map[string]any{})
		return
	}
	m := e.Media
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	switch r.PathValue("what") {
	case "watch":
		id := m.ExtID("tmdb")
		if id == "" || !tmdbLookup(ctx, "watch") {
			writeJSON(w, 200, map[string]any{})
			return
		}
		region := u.Settings.Region
		if region == "" {
			region = meta.Region(ctx)
		}
		v, _ := cachedExtra("watch|"+id+"|"+region, func() (any, error) {
			list, link, err := tmdb.WatchProviders(ctx, id, region)
			if err != nil {
				return map[string]any{}, err
			}
			return map[string]any{"region": region, "providers": list, "link": link}, nil
		})
		out := map[string]any{} // (what is kept is everybody's; the subscriptions are yours)
		if kept, ok := v.(map[string]any); ok {
			for k, x := range kept {
				out[k] = x
			}
			if list, ok := kept["providers"].([]tmdb.WatchProvider); ok {
				out["mine"] = s.myProviders(u, m, list)
			}
		}
		writeJSON(w, 200, out)
	case "collection":
		id := m.ExtID("tmdb")
		if id == "" || m.Type != core.Movie || !tmdbLookup(ctx, "collection") {
			writeJSON(w, 200, map[string]any{})
			return
		}
		v, _ := cachedExtra("coll|"+id, func() (any, error) {
			name, parts, err := tmdb.Collection(ctx, id)
			if err != nil || len(parts) < 2 {
				return map[string]any{}, err
			}
			return map[string]any{"name": name, "parts": parts}, nil
		})
		// which ones are in your library, and finished (not cached: it's yours)
		out, _ := v.(map[string]any)
		parts, _ := out["parts"].([]tmdb.Part)
		type row struct {
			tmdb.Part
			Entry  int64  `json:"entry,omitempty"`
			Status string `json:"status,omitempty"`
			Done   bool   `json:"done,omitempty"`
		}
		var rows []row
		done := 0
		for _, p := range parts {
			x := row{Part: p}
			if mm, err := s.Store.FindMediaByExternal("tmdb", p.ID); err == nil {
				if u.Limits.Hides(mm) {
					continue
				}
				if en, err := s.entryOf(u, mm.ID); err == nil {
					x.Entry, x.Status, x.Done = en.ID, en.Status.Label(core.Movie), en.Status == core.Completed
					if x.Done {
						done++
					}
				}
			}
			rows = append(rows, x)
		}
		if len(rows) == 0 {
			writeJSON(w, 200, map[string]any{})
			return
		}
		writeJSON(w, 200, map[string]any{"name": out["name"], "parts": rows, "done": done})
	case "themes":
		if !u.Can(core.FeatTrailer) { // they play from animethemes.moe
			writeJSON(w, 200, map[string]any{})
			return
		}
		al, mal := m.ExtID("anilist"), m.ExtID("mal")
		if al == "" && mal == "" || m.Type != core.Anime || !meta.On(ctx, "animethemes") {
			writeJSON(w, 200, map[string]any{})
			return
		}
		v, err := s.themesFor(m, func() (map[string]any, error) {
			var last error
			for _, try := range [][2]string{{"ANILIST", al}, {"MAL", mal}} {
				if try[1] == "" {
					continue
				}
				list, page, err := animethemes.ForAnime(ctx, try[0], try[1])
				if err != nil {
					last = err
					continue
				}
				if len(list) > 0 {
					return map[string]any{"themes": list, "page": page}, nil
				}
			}
			return map[string]any{}, last
		})
		if err != nil {
			v = map[string]any{"error": "AnimeThemes didn't answer, so its opening and ending videos aren't shown."}
		}
		writeJSON(w, 200, v)
	default:
		http.NotFound(w, r)
	}
}
