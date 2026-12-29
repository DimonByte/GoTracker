package web

import (
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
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
	if p.User != nil {
		p.Types = tvTypes(p.User)
	}
	t := s.tmpl(pageLang(p), name)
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
	p.fillDesc()
	if err := t.ExecuteTemplate(w, "tvbase", p); err != nil && !goneAway(p.Req, err) {
		log.Printf("TV page %s failed to render: %v", name, err)
	}
}

// tvFilter is the base filter for every TV list: no hidden entries, and adult
// titles only when the user shows them.
func tvFilter(u *core.User) core.EntryFilter {
	f := core.EntryFilter{UserID: u.ID, NoHidden: true, NoAdult: !u.Settings.ShowAdult, HasLocal: !u.Settings.TVShowAll, LocalFirst: true}
	for _, t := range tvTypes(u) {
		f.Types = append(f.Types, t.Key)
	}
	return f
}

// tvTypes: the libraries that make sense on a TV — what you watch, listen to
// or play. Books, comics, manga, fanfiction and board games stay in the PC view.
func tvTypes(u *core.User) []core.TypeInfo {
	var out []core.TypeInfo
	for _, t := range core.AllTypes() {
		if u.Settings.TypeHidden(t.Key) || t.ConsumeWord == "read" || t.Key == core.BoardGame {
			continue
		}
		out = append(out, t)
	}
	return out
}

// tvPlayNow: GET /tv/playnow — everything with files on this computer that
// plays here, newest first; a tile starts it straight away.
func (s *Server) tvPlayNow(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	f := tvFilter(u)
	f.HasLocal, f.Sort, f.Desc, f.Limit = true, "updated", true, 60
	es, _, _ := s.Store.ListEntries(f)
	type item struct {
		E    *core.Entry
		Href string
	}
	var items []item
	for _, e := range es {
		href := ""
		if pn := s.playNow(u, e); pn != nil && pn.URL != "" {
			href = tvPlayLink(pn).URL
		}
		if href == "" || !strings.HasPrefix(href, "/") {
			href = "/tv/entry/" + strconv.FormatInt(e.ID, 10)
		}
		items = append(items, item{e, href})
	}
	p := s.page(r, "Play now", "tv-playnow", map[string]any{"Items": items})
	s.renderTV(w, "tvplaynow", p)
}

// tvRecommendations: GET /tv/recommendations — the Theatre view's rows for
// the couch: Continue, Because you watched …, your biggest genres.
func (s *Server) tvRecommendations(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	f := tvFilter(u)
	f.Sort, f.Desc, f.Limit = "updated", true, 0
	es, _, _ := s.Store.ListEntries(f)
	hero, rows := theatreRows(es, true)
	p := s.page(r, "Recommendations", "tv-recs", map[string]any{"Hero": hero, "Rows": rows})
	s.renderTV(w, "tvrecs", p)
}

// tvHome: GET /tv
// i18n: text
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
	shown := map[int64]bool{}
	// each title shows once: a later row leaves out what an earlier row has
	add := func(name, more string, wide bool, es []*core.Entry) {
		var keep []*core.Entry
		for _, e := range es {
			if !shown[e.ID] {
				keep = append(keep, e)
			}
		}
		for _, e := range keep {
			shown[e.ID] = true
		}
		if len(keep) > 0 {
			rows = append(rows, tvRow{Name: name, More: more, Wide: wide, Entries: keep})
		}
	}
	add("Continue", "/tv/library/all?status=current", true, onThisComputer(list(func(f *core.EntryFilter) { f.Status, f.Sort, f.Desc = core.Current, "updated", true })))
	add("Up next", "/tv/library/all?status=planned", false, list(func(f *core.EntryFilter) { f.Status, f.Sort, f.Desc = core.Planned, "added", true }))
	add("Recently updated", "/tv/library/all", false, list(func(f *core.EntryFilter) { f.Sort, f.Desc = "updated", true }))
	add("Favourites", "", false, list(func(f *core.EntryFilter) { f.Favorite, f.Sort, f.Desc = true, "score", true }))
	add("Your highest rated", "/tv/library/all?status=completed", false, list(func(f *core.EntryFilter) { f.Status, f.Sort, f.Desc = core.Completed, "score", true }))
	// the big picture: something the TV view itself would list (a TV library,
	// and with files on this computer unless everything is shown), with a backdrop
	fits := func(e *core.Entry) bool {
		if e == nil || e.Media == nil || (!u.Settings.TVShowAll && e.LocalPath == "") {
			return false
		}
		for _, t := range tvTypes(u) {
			if t.Key == e.Media.Type {
				return true
			}
		}
		return false
	}
	var top *core.Entry
	for _, mode := range []string{"watching", ""} {
		for _, it := range s.featuredEntries(u, "", mode, 12, !u.Settings.ShowAdult) {
			if fits(it.E) {
				top = it.E
				break
			}
		}
		if top != nil {
			break
		}
	}
	if top == nil && len(rows) > 0 {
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
		f.Type, f.Types, name = t, nil, t.Info().Name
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
	// showing everything (a setting): what plays here first, then "Not playable"
	split := -1
	if !f.HasLocal {
		lf := f
		lf.HasLocal, lf.Limit, lf.Offset = true, 1, 0
		if _, n, err := s.Store.ListEntries(lf); err == nil && n > 0 && n < total {
			if at := n - f.Offset; at >= 0 && at < len(es) {
				split = at
			}
		}
	}
	p := s.page(r, name, "tv-library", map[string]any{"Entries": es, "Name": name, "Key": key, "Type": f.Type, "Status": string(st), "Split": split,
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
	_ = s.peopleFor(r.Context(), e.Media) // the actors' photos
	m := e.Media
	data := map[string]any{"E": e, "M": m}
	if tr := trailerOf(m); u.Settings.TrailersOn() && (strings.HasPrefix(tr, "https://www.youtube.com/embed/") || strings.HasPrefix(tr, "https://www.youtube-nocookie.com/embed/")) {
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
			// the background: your own video of the next episode, muted, instead of the picture
			if pick := tvBackgroundFile(files, e.Progress); pick >= 0 {
				data["BgVideo"] = "/media/" + strconv.FormatInt(e.ID, 10) + "/" + strconv.Itoa(pick)
			}
			if len(eps) > 1 && len(eps) <= 500 {
			}
		}
	}
	// pictures and titles of each episode from the metadata (by its overall number)
	info := map[int]core.Episode{}
	data["EpInfo"] = info
	if meta := s.Store.MediaEpisodes(m.ID); len(meta) > 0 {
		for _, ep := range meta {
			if ep.Abs > 0 {
				if ep.Thumb == "" {
					ep.Thumb = ep.ThumbAlt
				}
				info[ep.Abs] = ep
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
	p := s.pageNamed(r, u.Settings.DisplayTitle(m)+" · "+TText(s.langOf(r), m.Type.Info().Name), "tv-entry", data)
	p.Desc = metaDesc(m.Description)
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
	p := s.pageNamed(r, u.Settings.DisplayTitle(e.Media), "tv-player", data)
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

var (
	reEpNoise   = regexp.MustCompile(`(?i)\[[^\]]*\]|\([^)]*\)|\b(s\d{1,2}[ ._-]?e\d{1,4}|e\d{1,4}|ep(isode)?[ ._-]?\d{1,4}|\d{3,4}p|x26[45]|h\.?26[45]|hevc|web[ -]?(dl|rip)|bluray|bdrip|hdtv|aac|flac|10bit)\b`)
	reEpSpacing = regexp.MustCompile(`[._]+|\s{2,}`)
)

// epTitle turns a file name into an episode title for the TV view:
// "Red Planet S01E02 The Long Night 1080p.mkv" → "The Long Night". It drops the
// show's name, episode codes, quality tags and the extension; "" when nothing
// is left (the page then says "Episode 2").
func epTitle(f MediaFile, show string) string {
	n := strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
	if show != "" && len(n) >= len(show) && strings.EqualFold(n[:len(show)], show) {
		n = n[len(show):]
	}
	n = reEpNoise.ReplaceAllString(n, " ")
	n = reEpSpacing.ReplaceAllString(n, " ")
	n = strings.Trim(n, " -–—·:")
	if f.Episode > 0 {
		// "2", "02" or "Chapter 02" only repeat the number the page shows already
		if m := reOnlyNumber.FindStringSubmatch(n); m != nil {
			if k, err := strconv.Atoi(m[1]); err == nil && k == f.Episode {
				return ""
			}
		}
	}
	return n
}

// reOnlyNumber: a name that is just a number, maybe after "Chapter", "Ch." or 第.
var reOnlyNumber = regexp.MustCompile(`(?i)^(?:(?:chapter|chap|ch)\.?\s*|第\s*)?0*(\d{1,4})(?:\s*話)?$`)

// tvBackgroundFile: the video to show behind a details page — the next
// episode, else the first video; -1 when there is none.
func tvBackgroundFile(files []MediaFile, progress int) int {
	first := -1
	for _, f := range files {
		if f.Hidden || f.Kind != "video" {
			continue
		}
		if first < 0 {
			first = f.Index
		}
		if f.Episode == progress+1 {
			return f.Index
		}
	}
	return first
}
