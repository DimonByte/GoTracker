package web

import (
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// tvPlayLink sends video and audio to the TV player; books, comics and other
// files keep the PC reader.
func tvPlayLink(pn *playNowInfo) *playNowInfo {
	if strings.HasPrefix(pn.URL, "/play/") && (pn.Label == "Play now" || strings.HasPrefix(pn.Label, "Play episode")) {
		c := *pn
		c.URL = "/tv" + pn.URL
		return &c
	}
	return pn
}

// TV view: its own pages for a TV, a remote or a game controller (design kit
// §10, docs/design/README.md). They share the data with the PC pages but use
// their own frame ("tvbase"): a glass top bar instead of the sidebar, big
// artwork, and only what matters from the couch.

// tvRow is one shelf on the TV home page.
type tvRow struct {
	Name    string
	More    string // "See all" link
	Wide    bool   // landscape tiles (things in progress)
	Entries []*core.Entry
}

// renderTV draws a TV page inside the TV frame.
func (s *Server) renderTV(w http.ResponseWriter, name string, p *Page) {
	t := s.pages[name]
	if t == nil {
		http.Error(w, "template "+name+" missing", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if p.Incognito {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if err := t.ExecuteTemplate(w, "tvbase", p); err != nil {
		log.Printf("TV page %s failed to render: %v", name, err)
	}
}

// tvFilter is the base filter for every TV list: no hidden entries, and adult
// titles only when the user shows them.
func tvFilter(u *core.User) core.EntryFilter {
	return core.EntryFilter{UserID: u.ID, NoHidden: true, NoAdult: !u.Settings.ShowAdult}
}

// tvHome: GET /tv
func (s *Server) tvHome(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	list := func(mod func(*core.EntryFilter)) []*core.Entry {
		f := tvFilter(u)
		f.Limit = 24
		mod(&f)
		es, _, _ := s.Store.ListEntries(f)
		return es
	}
	var rows []tvRow
	add := func(name, more string, wide bool, es []*core.Entry) {
		if len(es) > 0 {
			rows = append(rows, tvRow{Name: name, More: more, Wide: wide, Entries: es})
		}
	}
	add("Continue", "/tv/library/all?status=current", true, list(func(f *core.EntryFilter) { f.Status, f.Sort, f.Desc = core.Current, "updated", true }))
	add("Up next", "/tv/library/all?status=planned", false, list(func(f *core.EntryFilter) { f.Status, f.Sort, f.Desc = core.Planned, "added", true }))
	add("Recently updated", "/tv/library/all", false, list(func(f *core.EntryFilter) { f.Sort, f.Desc = "updated", true }))
	add("Favourites", "", false, list(func(f *core.EntryFilter) { f.Favorite, f.Sort, f.Desc = true, "score", true }))
	add("Your highest rated", "/tv/library/all?status=completed", false, list(func(f *core.EntryFilter) { f.Status, f.Sort, f.Desc = core.Completed, "score", true }))
	hero := s.featuredEntries(u, "", "watching", 1, !u.Settings.ShowAdult)
	if len(hero) == 0 {
		hero = s.featuredEntries(u, "", "", 1, !u.Settings.ShowAdult)
	}
	var top *core.Entry
	if len(hero) > 0 {
		top = hero[0].E
	} else if len(rows) > 0 {
		top = rows[0].Entries[0]
	}
	data := map[string]any{"Rows": rows, "Hero": top}
	if top != nil {
		if pn := s.playNow(u, top); pn != nil && pn.URL != "" {
			data["HeroPlay"] = tvPlayLink(pn)
		}
	}
	p := s.page(r, "TV", "tv-home", data)
	s.renderTV(w, "tvhome", p)
}

// tvLibrary: GET /tv/library/{type} ("all" for every library), ?status=
func (s *Server) tvLibrary(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	f := tvFilter(u)
	key := r.PathValue("type")
	name := "Everything"
	if key != "all" {
		t := core.MediaType(key)
		if !t.Valid() {
			http.NotFound(w, r)
			return
		}
		f.Type, name = t, t.Info().Name
	}
	st := core.Status(r.URL.Query().Get("status"))
	if st != "" && !validStatus(st) {
		st = ""
	}
	f.Status, f.Sort, f.Desc = st, "updated", true
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const per = 60
	f.Limit, f.Offset = per, (page-1)*per
	es, total, _ := s.Store.ListEntries(f)
	p := s.page(r, name, "tv-library", map[string]any{"Entries": es, "Name": name, "Key": key, "Status": string(st),
		"Total": total, "Page": page, "Next": page*per < total})
	s.renderTV(w, "tvlibrary", p)
}

// tvSearch: GET /tv/search?q=
func (s *Server) tvSearch(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var es []*core.Entry
	if q != "" {
		f := tvFilter(u)
		f.Query, f.Limit, f.Sort, f.Desc = q, 60, "updated", true
		es, _, _ = s.Store.ListEntries(f)
	}
	p := s.page(r, "Search", "tv-search", map[string]any{"Entries": es, "Query": q})
	s.renderTV(w, "tvsearch", p)
}

// tvEntry: GET /tv/entry/{id} — the details page: what it is, play it, and
// keep its status, score and progress right.
func (s *Server) tvEntry(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	m := e.Media
	data := map[string]any{"E": e, "M": m}
	if tr := trailerOf(m); strings.HasPrefix(tr, "https://www.youtube.com/embed/") || strings.HasPrefix(tr, "https://www.youtube-nocookie.com/embed/") {
		data["Trailer"] = template.URL(tr) // #nosec G203 -- only YouTube embed links, checked above
	}
	if pn := s.playNow(u, e); pn != nil {
		pn = tvPlayLink(pn)
		data["PlayNow"] = pn
	}
	// episodes on disk: one tile each, played in the TV player
	if e.LocalPath != "" && s.pathAllowed(u, e.LocalPath) {
		if files, _, err := s.entryMediaFiles(e); err == nil {
			eps := tvEpisodes(files)
			if len(eps) > 1 && len(eps) <= 500 {
				data["Episodes"] = eps
			}
		}
	}
	cast := m.Cast
	if len(cast) > 8 {
		cast = cast[:8]
	}
	data["Cast"] = cast
	tags := m.Genres
	if len(tags) > 6 {
		tags = tags[:6]
	}
	data["Tags"] = tags
	p := s.page(r, u.Settings.DisplayTitle(m), "tv-entry", data)
	data["Step"] = tvScoreStep(p.RS)
	s.renderTV(w, "tventry", p)
}

// tvScoreStep is how far one press of − / + moves the score on a remote: a
// whole point (10 on a 100-point scale), never finer than the scale allows.
func tvScoreStep(rs core.RatingSystem) string {
	step := 1.0
	if rs.Max >= 100 {
		step = 10
	}
	if rs.Step > step {
		step = rs.Step
	}
	return strconv.FormatFloat(step, 'f', -1, 64)
}

// tvPlayer: GET /tv/play/{id}?f= — a full-screen player for a remote or a
// controller. Anything that isn't video or audio opens in the PC reader.
func (s *Server) tvPlayer(w http.ResponseWriter, r *http.Request) {
	u, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	data := s.playerData(u, e, files, r)
	cur, _ := data["Cur"].(MediaFile)
	if cur.Kind != "video" && cur.Kind != "audio" {
		http.Redirect(w, r, "/play/"+strconv.FormatInt(e.ID, 10)+"?f="+strconv.Itoa(cur.Index), http.StatusSeeOther)
		return
	}
	data["Episodes"] = tvEpisodes(files)
	p := s.page(r, u.Settings.DisplayTitle(e.Media), "tv-player", data)
	s.renderTV(w, "tvplayer", p)
}

// tvEpisodes lists what can play, one file per episode: other qualities of
// the same episode are picked in the player (Picture → Version).
func tvEpisodes(files []MediaFile) []MediaFile {
	var eps []MediaFile
	seen := map[int]bool{}
	for _, f := range files {
		if f.Hidden || (f.Kind != "video" && f.Kind != "audio") {
			continue
		}
		if f.Episode > 0 {
			if seen[f.Episode] {
				continue
			}
			seen[f.Episode] = true
		}
		eps = append(eps, f)
	}
	return eps
}
