package web

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Live search under the top bar: titles in your library, people (cast,
// staff, creators), characters, and genres / tags, as you type.

type findHit struct {
	Label string `json:"label"`
	Sub   string `json:"sub,omitempty"`
	URL   string `json:"url"`
	Img   string `json:"img,omitempty"`
	Done  bool   `json:"done,omitempty"` // a title with nothing left to mark: no "+1" for it
}

// findAll: GET /find?q= — JSON groups of matches.
func (s *Server) findAll(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := map[string][]findHit{"titles": {}, "people": {}, "characters": {}, "studios": {}, "tags": {}}
	if len([]rune(q)) < 2 {
		writeJSON(w, 200, out)
		return
	}
	lq := strings.ToLower(q)
	// titles
	if es, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Query: q, Limit: 6, Sort: "title", NoAdult: !u.Settings.ShowAdult, NoHidden: true}); err == nil {
		for _, e := range es {
			sub := e.Media.Type.Info().Name
			if e.Media.Year > 0 {
				sub += fmt.Sprintf(" · %d", e.Media.Year)
			}
			done := e.Media.TotalUnits > 0 && e.Progress >= e.Media.TotalUnits
			out["titles"] = append(out["titles"], findHit{e.Media.Title, sub, fmt.Sprintf("/entry/%d", e.ID), cacheImageURL(e.Media.CoverURL), done})
		}
	}
	// people and characters, from the titles you track
	like := "%" + strings.NewReplacer("%", "", "_", "").Replace(q) + "%"
	rows, err := s.Store.DB.Query(`SELECT m.cast_json, m.staff, m.creators FROM entries e JOIN media m ON m.id=e.media_id AND`+core.AgeOK+` WHERE e.user_id=? AND (m.cast_json LIKE ? OR m.staff LIKE ? OR m.creators LIKE ?) LIMIT 300`, u.ID, like, like, like)
	if err == nil {
		type pc struct {
			name, sub, img string
			n              int
		}
		people, chars := map[string]*pc{}, map[string]*pc{}
		bump := func(m map[string]*pc, name, sub, img string) {
			k := strings.ToLower(name)
			if x := m[k]; x != nil {
				x.n++
				if x.img == "" {
					x.img = img
				}
				return
			}
			m[k] = &pc{name, sub, img, 1}
		}
		for rows.Next() {
			var c, st, cr string
			if rows.Scan(&c, &st, &cr) != nil {
				continue
			}
			for i, raw := range []string{c, st, cr} {
				var ps []core.Person
				if json.Unmarshal([]byte(raw), &ps) != nil {
					continue
				}
				for _, p := range ps {
					if strings.Contains(strings.ToLower(p.Name), lq) || strings.Contains(strings.ToLower(p.Native), lq) {
						img := p.Image
						if i == 0 && p.ActorImage != "" {
							img = p.ActorImage
						}
						role := p.Role
						if i == 0 && role == "" {
							role = "Cast"
						}
						bump(people, p.Name, role, img)
					}
					if i == 0 && p.Character != "" && strings.Contains(strings.ToLower(p.Character), lq) {
						img := ""
						if p.ActorImage != "" {
							img = p.Image // the picture is the character when an actor photo is separate
						}
						bump(chars, p.Character, "Played by "+p.Name, img)
					}
				}
			}
		}
		_ = rows.Close()
		list := func(m map[string]*pc, param string) []findHit {
			var xs []*pc
			for _, v := range m {
				xs = append(xs, v)
			}
			sort.Slice(xs, func(i, j int) bool {
				if xs[i].n != xs[j].n {
					return xs[i].n > xs[j].n
				}
				return xs[i].name < xs[j].name
			})
			var hs []findHit
			for i, x := range xs {
				if i == 6 {
					break
				}
				sub := x.sub
				if x.n > 1 {
					sub = fmt.Sprintf("%s · %d titles", sub, x.n)
				}
				hs = append(hs, findHit{x.name, sub, "/library/all?" + param + "=" + url.QueryEscape(x.name), cacheImageURL(x.img), false})
			}
			return hs
		}
		if hs := list(people, "person"); hs != nil {
			out["people"] = hs
		}
		if hs := list(chars, "person"); hs != nil {
			out["characters"] = hs
		}
	}
	// studios, networks, publishers
	for _, st := range s.Store.StudioCounts(u.ID, u.Settings.ShowAdult, "", "") {
		if len(out["studios"]) == 6 {
			break
		}
		if strings.Contains(strings.ToLower(st.Name), lq) {
			out["studios"] = append(out["studios"], findHit{st.Name, fmt.Sprintf("Studio · %d %s", st.Count, plural(st.Count, "title", "titles")), tagURL("studio", st.Name), "", false})
		}
	}
	// genres and tags
	kinds := map[string]string{"genre": "Genre", "tag": "Tag", "mine": "Your tag"}
	for _, t := range s.Store.TagCounts(u.ID, "") {
		if len(out["tags"]) == 6 {
			break
		}
		if strings.Contains(strings.ToLower(t.Name), lq) {
			out["tags"] = append(out["tags"], findHit{t.Name, fmt.Sprintf("%s · %d", kinds[t.Kind], t.Count), "/tags?name=" + url.QueryEscape(t.Name) + "&kind=" + t.Kind, "", false})
		}
	}
	writeJSON(w, 200, out)
}

// studiosPage: GET /studios — the studios, networks and publishers of your titles.
// Filters like a library page: a tab per library, search, sort, pages, and
// a Filters window (at least N titles, a status).
func (s *Server) studiosPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	qv := r.URL.Query()
	picked, design := strings.TrimSpace(qv.Get("name")), u.Settings.TagDesign
	if picked != "" && design != "" { // one studio: a page of its own (Stage), or the library filtered to it
		lib := core.MediaType(qv.Get("type"))
		if !lib.Valid() {
			lib = ""
		}
		if design == "a" {
			s.tagStage(w, r, u, lib, "studio", picked)
			return
		}
		http.Redirect(w, r, "/library/all?studio="+url.QueryEscape(picked), http.StatusSeeOther)
		return
	}
	tag := strings.TrimSpace(qv.Get("tag"))
	q := strings.ToLower(strings.TrimSpace(qv.Get("q")))
	if t, ok := hashTag(q); ok { // "#comfort" in the search box
		tag, q = t, ""
	}
	all := s.Store.StudioCounts(u.ID, u.Settings.ShowAdult, tag, "")
	lib := core.MediaType(qv.Get("type"))
	if !lib.Valid() {
		lib = ""
	}
	// games: only the developers, or only the publishers
	role := qv.Get("role")
	if role != "dev" && role != "pub" || !core.GameType(lib) {
		role = ""
	}
	shown := all
	if role != "" {
		shown = s.Store.StudioCounts(u.ID, u.Settings.ShowAdult, tag, role)
	}
	status := core.Status(qv.Get("status"))
	if !validStatus(status) {
		status = ""
	}
	minN, _ := strconv.Atoi(qv.Get("min"))
	sortBy := qv.Get("sort")
	switch sortBy {
	case "titles", "name", "score", "recent":
	default:
		sortBy = "titles"
	}
	desc := qv.Get("dir") != "asc"
	if qv.Get("dir") == "" && sortBy == "name" {
		desc = false // A to Z unless asked
	}
	per := qv.Get("per")
	switch per {
	case "24", "48", "96", "all":
	default:
		per = "48"
	}

	// a tab for each library that has studios, with how many
	tabs := map[core.MediaType]int{}
	for _, c := range all {
		for t := range c.Types {
			tabs[t]++
		}
	}
	type libTab struct {
		Key  core.MediaType
		Name string
		N    int
		Icon string
	}
	var libs []libTab
	for _, ti := range core.AllTypes() {
		if n := tabs[ti.Key]; n > 0 {
			libs = append(libs, libTab{ti.Key, ti.Name, n, ti.Icon})
		}
	}

	type studioView struct {
		core.StudioCount
		N     int // titles in the chosen library (or all)
		Shown []string
		Link  string
		Mean  string
		Logo  string // "" = none known (yet)
		Init  string // its initials, shown without a logo
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	var list []studioView
	for _, c := range shown {
		n, covers := c.Count, c.Covers
		if lib != "" {
			n, covers = c.Types[lib], c.TypeCovers[lib]
		}
		if n == 0 || n < minN || (status != "" && c.Statuses[status] == 0) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(c.Name), q) {
			continue
		}
		v := studioView{StudioCount: c, N: n, Shown: covers}
		name := strings.ReplaceAll(url.QueryEscape(c.Name), "+", "%20")
		v.Link = "/library/all?studio=" + name
		if lib != "" {
			v.Link = "/library/" + string(lib) + "?studio=" + name
		}
		if status != "" {
			v.Link += "&status=" + url.QueryEscape(string(status))
		}
		if tag != "" {
			v.Link += "&tag=" + url.QueryEscape(tag)
		}
		if design == "a" && status == "" && tag == "" {
			v.Link = "/studios?name=" + name
			if lib != "" {
				v.Link += "&type=" + string(lib)
			}
		}
		if m := c.MeanScore(); m > 0 {
			v.Mean = rs.FormatShort(m)
		}
		list = append(list, v)
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name)
		c := 0
		switch sortBy {
		case "name":
			c = cmp.Compare(an, bn)
		case "score":
			c = cmp.Compare(a.MeanScore(), b.MeanScore())
		case "recent":
			c = cmp.Compare(a.Latest, b.Latest)
		default:
			c = cmp.Compare(a.N, b.N)
		}
		if desc {
			c = -c
		}
		if c != 0 {
			return c < 0
		}
		return an < bn // ties: A to Z
	})
	adv := 0
	if minN > 1 {
		adv++
	}
	if status != "" {
		adv++
	}
	if qv.Get("tag") != "" {
		adv++
	}
	if design == "" {
		rows := make([]deskRow, 0, len(list))
		for _, x := range list {
			v := url.Values{"name": {x.Name}}
			for _, k := range []string{"q", "sort", "dir", "type", "status", "min", "tag", "role"} {
				if y := qv.Get(k); y != "" {
					v.Set(k, y)
				}
			}
			rows = append(rows, deskRow{Name: x.Name, Leaf: x.Name, Kind: "studio", N: x.N, URL: template.URL("/studios?" + v.Encode())}) // #nosec G203 -- produced by url.Values.Encode, so every value is escaped
		}
		tags, n := s.Store.TagCounts(u.ID, ""), map[string]int{}
		for _, c := range tags {
			n[c.Kind]++
		}
		every := all
		if tag != "" {
			every = s.Store.StudioCounts(u.ID, u.Settings.ShowAdult, "", "")
		}
		s.tagDesk(w, r, u, map[string]any{"Show": "studio", "Query": qv.Get("q"), "Sort": sortBy, "Libs": libs, "Lib": lib, "Role": role, "Games": core.GameType(lib),
			"Min": minN, "Status": string(status), "Statuses": core.Statuses, "Adv": adv, "Tag": strings.TrimSpace(qv.Get("tag")),
			"Kinds": deskKinds("studio", len(tags), n, len(s.myTags(u)), len(every))}, rows, lib, "studio", picked)
		return
	}
	total := len(list)
	page, _ := strconv.Atoi(qv.Get("page"))
	pages := 1
	if per != "all" {
		pp, _ := strconv.Atoi(per)
		pages = max(1, (total+pp-1)/pp)
		page = min(max(page, 1), pages)
		list = list[(page-1)*pp : min(page*pp, total)]
	} else {
		page = 1
	}
	for i := range list {
		t := lib
		if t == "" { // the library it made the most of your titles in
			for k, n := range list[i].Types {
				if n > list[i].Types[t] || n == list[i].Types[t] && k < t {
					t = k
				}
			}
		}
		s.wantLogo(r, list[i].Name, t)
		list[i].Logo, list[i].Init = s.studioLogo(list[i].Name), initials(list[i].Name)
	}
	s.render(w, "studios", s.page(r, "Studios", "studios", map[string]any{
		"Studios": list, "Total": total, "All": len(all), "Libs": libs, "Lib": lib, "Role": role, "Games": core.GameType(lib), "Q": qv.Get("q"),
		"Sort": sortBy, "Desc": desc, "Per": per, "Page": page, "Pages": pages,
		"Min": minN, "Status": string(status), "Statuses": core.Statuses, "Adv": adv, "Tag": strings.TrimSpace(qv.Get("tag")),
	}))
}

// titleHit: one of your titles for a "pick a title" box (cover, kind, year
// and the start of its description).
type titleHit struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Sub   string `json:"sub"`
	Img   string `json:"img,omitempty"`
	Desc  string `json:"desc,omitempty"`
}

// findTitles: GET /find/titles?q= — your titles matching the words, with a
// picture and a description, for the title filter and the add-entry form.
func (s *Server) findTitles(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []titleHit{}
	if len([]rune(q)) >= 2 {
		es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Query: q, Limit: 8, Sort: "title", NoAdult: !u.Settings.ShowAdult, NoHidden: true})
		for _, e := range es {
			sub := e.Media.Type.Info().Singular
			if e.Media.Year > 0 {
				sub += fmt.Sprintf(" · %d", e.Media.Year)
			}
			if e.Media.AgeRating != "" {
				sub += " · " + e.Media.AgeRating
			}
			d := []rune(strings.TrimSpace(e.Media.Description))
			if len(d) > 170 {
				d = append(d[:167], '…')
			}
			img := ""
			if c := e.Cover(); c != "" {
				img = cacheImageURL(c)
			}
			out = append(out, titleHit{e.ID, u.Settings.DisplayTitle(e.Media), sub, img, string(d)})
		}
	}
	writeJSON(w, 200, out)
}

// personHit: someone (or a character) from the titles you track, for the
// cast fields of the add / edit form.
type personHit struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`          // person | character
	Img   string `json:"img,omitempty"` // to show it (from the picture cache)
	Src   string `json:"src,omitempty"` // the picture's own address, to keep with the entry
	Desc  string `json:"desc,omitempty"`
	Other string `json:"other,omitempty"` // who plays them / whom they play (first one)
}

// findPeople: GET /find/people?q=&kind= — people or characters whose name
// matches, with their picture and where they're from.
func (s *Server) findPeople(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	kind := r.URL.Query().Get("kind")
	out := []personHit{}
	if len([]rune(q)) >= 2 {
		for _, p := range s.peopleOf(u).list {
			if kind != "" && p.Kind != kind {
				continue
			}
			if !strings.Contains(strings.ToLower(p.Name+" "+p.Native), q) {
				continue
			}
			h := personHit{Name: p.Name, Kind: p.Kind}
			if p.Image != "" {
				h.Img, h.Src = cacheImageURL(p.Image), p.Image
			}
			var in []string
			for i, t := range p.Titles {
				if i == 3 {
					break
				}
				in = append(in, t.Title)
			}
			h.Desc = strings.TrimSpace(p.About)
			if h.Desc == "" && len(in) > 0 {
				if p.Kind == "character" {
					h.Desc = "Character in " + strings.Join(in, ", ")
				} else {
					h.Desc = "In " + strings.Join(in, ", ")
				}
			}
			if d := []rune(h.Desc); len(d) > 150 {
				h.Desc = string(d[:147]) + "…"
			}
			if len(p.Others) > 0 {
				h.Other = p.Others[0]
			}
			out = append(out, h)
			if len(out) == 8 {
				break
			}
		}
	}
	writeJSON(w, 200, out)
}
