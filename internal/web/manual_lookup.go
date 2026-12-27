package web

import (
	"context"
	"net/http"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// The Add / Edit metadata page can look a title up on a metadata site and
// fill its fields from the result, without leaving the page.

// manualLookup: GET /manual/lookup?q=&type=&provider= — search results (JSON).
func (s *Server) manualLookup(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	t := core.MediaType(qv.Get("type"))
	if !t.Valid() {
		t = core.Game
	}
	type prov struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	var provs []prov
	for _, p := range s.Reg.ForType(r.Context(), t) {
		provs = append(provs, prov{p.Key(), p.Name()})
	}
	out := map[string]any{"providers": provs, "results": []meta.Result{}}
	q := strings.TrimSpace(qv.Get("q"))
	if q == "" {
		writeJSON(w, 200, out)
		return
	}
	if meta.Offline() {
		out["error"] = "Online services are off, so metadata sites can't be searched."
		writeJSON(w, 200, out)
		return
	}
	only := qv.Get("provider")
	if only == "" && len(provs) > 0 {
		only = provs[0].Key
	}
	if s.Reg.Get(only) == nil {
		out["error"] = "No metadata site is available for this type."
		writeJSON(w, 200, out)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	groups := s.Reg.SearchAll(ctx, q, t, s.currentUser(r).Settings.ShowAdult, only)
	if len(groups) > 0 {
		if groups[0].Err != "" {
			out["error"] = groups[0].Err
		}
		res := groups[0].Results
		if len(res) > 12 {
			res = res[:12]
		}
		out["results"] = res
	}
	writeJSON(w, 200, out)
}

// manualFetch: GET /manual/fetch?provider=&id=&type= — one title's fields,
// named like the form's inputs (JSON).
func (s *Server) manualFetch(w http.ResponseWriter, r *http.Request) {
	qv := r.URL.Query()
	t := core.MediaType(qv.Get("type"))
	if !t.Valid() {
		t = core.Game
	}
	prov, id := qv.Get("provider"), qv.Get("id")
	if meta.Offline() || s.Reg.Get(prov) == nil || id == "" {
		writeJSON(w, 400, map[string]string{"error": "can't fetch that title"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	m, err := s.Reg.Fetch(ctx, prov, id, t)
	if err != nil || m == nil {
		msg := "not found"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, 502, map[string]string{"error": msg})
		return
	}
	var creators []string
	for _, c := range m.Creators {
		if strings.EqualFold(c.Role, "Developer") {
			continue
		}
		if c.Role != "" {
			creators = append(creators, c.Name+" ("+c.Role+")")
		} else {
			creators = append(creators, c.Name)
		}
	}
	join := func(xs []string) string { return strings.Join(xs, ", ") }
	f := map[string]string{
		"title": m.Title, "original_title": m.OriginalTitle, "alt_titles": join(m.AltTitles),
		"release_date": m.ReleaseDate, "end_date": m.EndDate, "description": m.Description,
		"format": m.Format, "air_status": m.AirStatus, "country": m.Country, "language": m.Language,
		"cover_url": m.CoverURL, "backdrop_url": m.BackdropURL,
		"genres": join(m.Genres), "media_tags": join(m.Tags), "studios": join(m.Studios), "platforms": join(m.Platforms),
		"creators": join(creators), "developers": roleList(m.Creators, "Developer"), "publishers": roleList(m.Staff, "Publisher"),
		"age_rating": m.AgeRating,
	}
	num := func(k string, v int) {
		if v > 0 {
			f[k] = itoa(int64(v))
		}
	}
	num("year", m.Year)
	num("runtime", m.Runtime)
	num("total_units", m.TotalUnits)
	num("total_seasons", m.TotalSeasons)
	if m.AvgRating > 0 {
		f["rating"] = itoa(int64(m.AvgRating + 0.5))
	}
	for _, k := range []string{"homepage", "dlc", "modes", "engine", "achievements", "game"} {
		if v := m.Extra[k]; v != "" {
			f[k] = v
		}
	}
	var ids []string
	for _, x := range m.IDs {
		ids = append(ids, x.Provider+":"+x.ID)
	}
	if len(ids) == 0 {
		ids = append(ids, providerIDKey(prov)+":"+id)
	}
	f["ids"] = strings.Join(ids, "\n")
	writeJSON(w, 200, map[string]any{"fields": f, "adult": m.IsAdult})
}

func roleList(people []core.Person, role string) string {
	var out []string
	for _, p := range people {
		if strings.EqualFold(p.Role, role) {
			out = append(out, p.Name)
		}
	}
	return strings.Join(out, ", ")
}
