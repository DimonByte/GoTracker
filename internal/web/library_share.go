package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Share a list: the library as it is filtered, laid out as one page to send to
// somebody, saved as a web page, a PDF or pictures. The browser makes the file
// (static/share.js), so nothing is published or kept here. Notes, tags, files
// and anything else private never reach this page.

type shareItem struct {
	Title    string  `json:"t"`
	Year     int     `json:"y,omitempty"`
	Cover    string  `json:"c,omitempty"`
	Score    string  `json:"s,omitempty"`
	ScoreN   float64 `json:"n,omitempty"`
	Status   string  `json:"g"`
	Library  string  `json:"l"`
	Progress string  `json:"p,omitempty"`
	End      string  `json:"e,omitempty"`
	Fav      bool    `json:"f,omitempty"`
	Adult    bool    `json:"a,omitempty"`
}

type shareStatus struct {
	Key, Name string
	N         int
}

type sharePage struct {
	Items    []shareItem
	Total    int
	Heading  string
	Back     string
	Status   string
	Statuses []shareStatus
	Keep     url.Values // the other filters, carried along when the status changes
	Filtered bool
	Adult    int
}

const shareMax = 3000

// i18n: text
func (s *Server) librarySharePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.PathValue("type"))
	all := t == "all"
	if !all && !t.Valid() {
		http.NotFound(w, r)
		return
	}
	// read the filters as the library page itself would, minus what is only
	// about that page
	q := r.URL.Query()
	for _, k := range []string{"view", "page", "per", "hidden", "similar", "playable"} {
		q.Del(k)
	}
	lib := r.Clone(r.Context())
	lib.URL.Path, lib.URL.RawQuery = "/library/"+string(t), q.Encode()
	f, d := s.libraryFilter(lib, u)
	f.Type, f.Limit, f.Offset, f.LocalFirst = t, shareMax, 0, false
	if all {
		f.Type = ""
		if x := core.MediaType(q.Get("type")); x.Valid() {
			f.Type = x
		}
	}
	entries, total, err := s.Store.ListEntries(f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := &sharePage{Total: total, Status: d.Status, Filtered: d.AdvOn || d.Query != "" || d.Genre != "", Keep: url.Values{}}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	for _, e := range entries {
		m := e.Media
		it := shareItem{Title: u.Settings.DisplayTitle(m), Year: m.Year, Cover: cacheImageURL(e.Cover()), Library: m.Type.Info().Name,
			Status: u.Settings.StatusLabelFor(e.Status, m.Type, e.CustomStatus), End: e.EndDate, Fav: e.Favorite, Adult: m.IsAdult}
		if all { // Watched, Read, Played…: one word for every library
			it.Status = u.Settings.StatusLabelFor(e.Status, "", e.CustomStatus)
		}
		if e.Score != nil {
			it.Score, it.ScoreN = rs.Format(*e.Score), *e.Score
		}
		if e.Progress > 0 {
			it.Progress = strconv.Itoa(e.Progress)
			if m.TotalUnits > 0 {
				it.Progress += "/" + strconv.Itoa(m.TotalUnits)
			}
		}
		if m.IsAdult {
			p.Adult++
		}
		p.Items = append(p.Items, it)
	}
	name := f.Type.Info().Name
	if f.Type == "" {
		name = "All libraries"
	}
	switch d.Kind {
	case core.AnimeShows:
		name = "Anime shows"
	case core.AnimeMovies:
		name = "Anime movies"
	}
	counts := s.Store.StatusCounts(u.ID, f.Type, d.Kind)
	for _, st := range core.Statuses {
		if n := counts[string(st)]; n > 0 || string(st) == d.Status {
			p.Statuses = append(p.Statuses, shareStatus{string(st), u.Settings.StatusLabelFor(st, f.Type, ""), n})
		}
	}
	p.Heading = name
	switch base, custom, _ := strings.Cut(d.Status, ":"); {
	case base == "":
	case validStatus(core.Status(base)):
		p.Heading = name + ": " + u.Settings.StatusLabelFor(core.Status(base), f.Type, custom)
	}
	for k, v := range q {
		if k != "status" && len(v) > 0 && v[0] != "" {
			p.Keep.Set(k, v[0])
		}
	}
	p.Back = "/library/" + string(t)
	if enc := q.Encode(); enc != "" {
		p.Back += "?" + enc
	}
	s.render(w, "share", s.page(r, "Share a list", string(t), p))
}
