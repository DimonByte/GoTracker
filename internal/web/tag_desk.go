package web

import (
	"fmt"
	"html/template"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// The tag and studio pages' own designs (Settings → Appearance → Page designs).
// Workbench, the one a new account gets, has them as tiles down the side and
// the picked one beside it: tags and genres on one page, studios on the other,
// both drawn by tagdesk.html. Stage opens a
// tag or studio as a page of its own under a wall of its covers. Classic is
// tags.html and studios.html as they were.

// deskRow is one tag, genre or studio in the list down the side.
type deskRow struct {
	Name, Leaf, Kind, Icon string
	Logo                   string // a studio's, when it's known
	Covers                 []string
	N, Depth               int
	Virtual, On            bool           // Virtual: a parent only through the tags under it
	Lib                    core.MediaType // a studio's: the library it is looked up in
	LogoSoon               bool           // its logo is being looked up (app.js puts it in)
	URL                    template.URL
}

// deskRowsMax keeps the list quick to draw; the search box finds the rest.
const deskRowsMax = 600

// deskCardsMax is how many covers the picked one shows before "Open in library".
const deskCardsMax = 240

// tagURL is a tag's or a studio's own page.
func tagURL(kind, name string) string {
	if kind == "studio" {
		return "/studios?name=" + url.QueryEscape(name)
	}
	return "/tags?" + url.Values{"name": {name}, "kind": {kind}}.Encode()
}

// tagEntries lists your titles that have the tag, genre or studio, best score first.
func (s *Server) tagEntries(u *core.User, t core.MediaType, kind, name string) []*core.Entry {
	f := core.EntryFilter{UserID: u.ID, Type: t, Sort: "score", Desc: true, NoAdult: !u.Settings.ShowAdult, NoHidden: true}
	switch kind {
	case "mine":
		f.Tag = name
	case "studio":
		f.Studio = name
	default:
		f.Genre = name
	}
	es, _, _ := s.Store.ListEntries(f)
	if kind == "studio" {
		return es
	}
	var exact []*core.Entry // the search is loose ("Action" also finds "Action Comedy")
	for _, e := range es {
		if hasFold(e.Media.Genres, name) || hasFold(e.Media.Tags, name) || hasFold(e.Tags, name) ||
			kind == "mine" && slices.ContainsFunc(e.Tags, func(x string) bool { return strings.HasPrefix(strings.ToLower(x), strings.ToLower(name)+"/") }) {
			exact = append(exact, e)
		}
	}
	return exact
}

// tagPicked fills in what the page shows about the picked tag, genre or studio.
func (s *Server) tagPicked(u *core.User, r *http.Request, t core.MediaType, kind, name string) map[string]any {
	es := s.tagEntries(u, t, kind, name)
	d := map[string]any{"Name": name, "NameKind": kind, "Count": len(es), "URL": template.URL(tagURL(kind, name))} // #nosec G203 -- tagURL escapes the name
	byType, with := map[core.MediaType]int{}, map[string]int{}
	var done, now, mins, scored int
	var sum float64
	for _, e := range es {
		byType[e.Media.Type]++
		mins += e.WatchedMinutes()
		switch e.Status {
		case core.Completed:
			done++
		case core.Current:
			now++
		}
		if e.Score != nil && *e.Score > 0 {
			scored++
			sum += *e.Score
		}
		for _, g := range e.Media.Genres {
			if !strings.EqualFold(g, name) {
				with[g]++
			}
		}
	}
	d["ByType"], d["Done"], d["Now"], d["Minutes"], d["Scored"] = byType, done, now, mins, scored
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	if scored > 0 {
		avg := sum / float64(scored)
		d["Avg"], d["AvgScore"] = rs.FormatShort(avg), &avg
		if usual, n := s.Store.MeanScore(u.ID, t, ""); n > scored && rs.Key != "point3" {
			d["Usual"] = rs.FormatShort(usual)
			if v := versusUsual(rs, avg, usual); v != "" {
				d["Versus"] = v
			}
		}
	}
	// the genres its titles share most
	var often []string
	for g, n := range with {
		if n > 1 {
			often = append(often, g)
		}
	}
	sort.Slice(often, func(i, j int) bool {
		if with[often[i]] != with[often[j]] {
			return with[often[i]] > with[often[j]]
		}
		return often[i] < often[j]
	})
	d["Often"] = often[:min(len(often), 5)]
	// your best three, and covers for the wall behind the name
	d["Best"] = es[:min(len(es), 3)]
	var wall []string
	for _, e := range es {
		if c := e.Cover(); c != "" && len(wall) < 18 {
			wall = append(wall, c)
		}
	}
	for n := len(wall); n > 0 && len(wall) < 18; { // few titles: go round again
		wall = append(wall, wall[len(wall)-n])
	}
	d["Wall"], d["Art"] = wall, deskBack(es)
	by := r.URL.Query().Get("by")
	list := append([]*core.Entry(nil), es...)
	switch by {
	case "title":
		sort.SliceStable(list, func(i, j int) bool {
			return strings.ToLower(u.Settings.DisplayTitle(list[i].Media)) < strings.ToLower(u.Settings.DisplayTitle(list[j].Media))
		})
	case "year":
		sort.SliceStable(list, func(i, j int) bool { return list[i].Media.Year > list[j].Media.Year })
	case "recent":
		sort.SliceStable(list, func(i, j int) bool { return list[i].UpdatedAt > list[j].UpdatedAt })
	default:
		by = ""
	}
	d["By"], d["Shown"] = by, list[:min(len(list), deskCardsMax)]
	switch kind {
	case "studio":
		s.wantLogo(r, name, mainLib(t, byType))
		d["Logo"], d["Init"], d["Following"] = s.studioLogo(name), initials(name), s.Store.IsFollowing(u.ID, "studio", name)
	case "mine":
		var rules []string
		for _, x := range u.Settings.AutoTags {
			if strings.EqualFold(x.Tag, name) {
				rules = append(rules, x.Describe())
			}
		}
		d["Given"], d["Color"] = rules, u.Settings.TagColors[strings.ToLower(name)]
	}
	return d
}

// deskBack picks a picture to blur behind the page: one of the titles'
// backgrounds, or a cover when none has one. Another one each time.
func deskBack(es []*core.Entry) string {
	var backs, covers []string
	for _, e := range es {
		if e.Visibility == "blur" || e.Media.IsAdult {
			continue
		}
		if b := e.Backdrop(); b != "" {
			backs = append(backs, b)
		} else if c := e.Cover(); c != "" {
			covers = append(covers, c)
		}
	}
	if len(backs) == 0 {
		backs = covers
	}
	if len(backs) == 0 {
		return ""
	}
	return backs[rand.IntN(len(backs))] // #nosec G404 -- picking a picture, not security
}

// tagDesk draws the Workbench page: rows down the side, the picked one beside it.
func (s *Server) tagDesk(w http.ResponseWriter, r *http.Request, u *core.User, data map[string]any, rows []deskRow, t core.MediaType, kind, name string) {
	if name == "" { // nothing picked: the first one
		for _, x := range rows {
			if !x.Virtual {
				kind, name = x.Kind, x.Name
				break
			}
		}
	}
	data["RowsLeft"] = 0
	on := -1
	for i, x := range rows {
		if on < 0 && x.Kind == kind && strings.EqualFold(x.Name, name) {
			on = i
		}
	}
	if on >= 0 {
		rows[on].On = true
	}
	if len(rows) > deskRowsMax {
		data["RowsLeft"] = len(rows) - deskRowsMax
		if on >= deskRowsMax { // the picked one stays in sight
			rows[deskRowsMax-1] = rows[on]
		}
		rows = rows[:deskRowsMax]
	}
	data["Filter"] = t
	if name != "" { // before the list, so its logo is looked up first
		data["Sel"] = s.tagPicked(u, r, t, kind, name)
	}
	s.deskArt(u, r, t, rows)
	data["Rows"] = rows
	title, nav := "Tags & genres", "tags"
	if data["Show"] == "studio" {
		title, nav = "Studios", "studios"
	}
	if name != "" {
		title = name
	}
	s.render(w, "tagdesk", s.page(r, title, nav, data))
}

// deskCovers is how many covers fade in behind a tile in the list.
const deskCovers = 2

// deskLogosMax is how many missing logos one visit has looked up.
const deskLogosMax = 100

// deskArt gives the tiles in the list their icons and covers. Studios bring
// their covers along; for tags it's one pass over the library, best scores first.
func (s *Server) deskArt(u *core.User, r *http.Request, t core.MediaType, rows []deskRow) {
	soon := 0
	key := func(kind, name string) string { return kind + "\x00" + strings.ToLower(name) }
	want := map[string]int{}
	for i := range rows {
		x := &rows[i]
		switch x.Kind {
		case "studio":
			x.Icon, x.Logo = "building", s.studioLogo(x.Name)
			// the ones nobody looked up yet, some at a time: the next visit asks for more
			if x.Logo == "" && soon < deskLogosMax && s.wantLogo(r, x.Name, x.Lib) {
				x.LogoSoon = true
				soon++
			}
			x.Covers = x.Covers[:min(len(x.Covers), deskCovers)]
			continue
		}
		if x.Icon = genreIcon(x.Name); x.Icon == "" {
			x.Icon = "tag"
		}
		want[key(x.Kind, x.Name)] = i
	}
	if len(want) == 0 {
		return
	}
	// a cover shows on one tile only while there are others to choose from
	used, again := map[string]bool{}, false
	add := func(kind, name, cover string) {
		i, ok := want[key(kind, name)]
		if ok && len(rows[i].Covers) < deskCovers && !slices.Contains(rows[i].Covers, cover) && (again || !used[cover]) {
			rows[i].Covers, used[cover] = append(rows[i].Covers, cover), true
		}
	}
	es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Sort: "score", Desc: true, NoAdult: !u.Settings.ShowAdult, NoHidden: true})
	for i := range 2 * len(es) {
		e := es[i%len(es)]
		again = i >= len(es)
		c := e.Cover()
		if c == "" || e.Visibility == "blur" {
			continue
		}
		for _, n := range e.Media.Genres {
			add("genre", n, c)
		}
		for _, n := range e.Media.Tags {
			add("tag", n, c)
		}
		for _, n := range e.Tags { // "Mood/Rainy day" counts for "Mood" too
			for n != "" {
				add("mine", n, c)
				n = n[:max(strings.LastIndex(n, "/"), 0)]
			}
		}
	}
}

// tagStage draws one tag, genre or studio in the Stage design.
func (s *Server) tagStage(w http.ResponseWriter, r *http.Request, u *core.User, t core.MediaType, kind, name string) {
	data := map[string]any{"Stage": true, "Filter": t, "Sel": s.tagPicked(u, r, t, kind, name), "Mine": s.myTags(u)}
	nav := "tags"
	if kind == "studio" {
		nav = "studios"
	}
	s.render(w, "tagdesk", s.pageNamed(r, name, nav, data))
}

// tagsDesk: GET /tags in the Workbench design. "show" is which kind the list
// holds ("" = all three); "name" and "kind" say which one is picked.
func (s *Server) tagsDesk(w http.ResponseWriter, r *http.Request, u *core.User, t core.MediaType, all []core.TagCount) {
	q := r.URL.Query()
	name, kind := strings.TrimSpace(q.Get("name")), q.Get("kind")
	show := q.Get("show")
	if !q.Has("show") && name == "" {
		show = kind
	}
	if show != "genre" && show != "tag" && show != "mine" {
		show = ""
	}
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))
	order := q.Get("sort")
	link := func(k, n string) template.URL {
		v := url.Values{"name": {n}, "kind": {k}, "show": {show}}
		for _, x := range []string{"q", "sort", "type"} {
			if y := q.Get(x); y != "" {
				v.Set(x, y)
			}
		}
		return template.URL("/tags?" + v.Encode()) // #nosec G203 -- produced by url.Values.Encode, so every value is escaped
	}
	count := map[string]int{}
	for _, c := range all {
		count[c.Kind]++
	}
	mine := s.myTags(u)
	var rows []deskRow
	if show == "mine" && t == "" && order != "name" { // your own tags as the tree they are, unused ones too
		for _, m := range mine {
			if search == "" || strings.Contains(strings.ToLower(m.Name), search) {
				rows = append(rows, deskRow{Name: m.Name, Leaf: m.Leaf, Kind: "mine", N: m.Total, Depth: m.Depth, Virtual: m.Virtual, URL: link("mine", m.Name)})
			}
		}
	} else {
		for _, c := range all {
			if (show == "" || c.Kind == show) && (search == "" || strings.Contains(strings.ToLower(c.Name), search)) {
				rows = append(rows, deskRow{Name: c.Name, Leaf: c.Name, Kind: c.Kind, N: c.Count, URL: link(c.Kind, c.Name)})
			}
		}
		sort.SliceStable(rows, func(i, j int) bool {
			if order != "name" && rows[i].N != rows[j].N {
				return rows[i].N > rows[j].N
			}
			return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name)
		})
	}
	if name != "" && kind == "" { // a plain link: find out what it is
		for _, x := range rows {
			if strings.EqualFold(x.Name, name) {
				kind = x.Kind
				break
			}
		}
	}
	s.tagDesk(w, r, u, map[string]any{"Show": show, "Query": q.Get("q"), "Sort": order, "Libs": s.tagLibTabs(u), "Mine": mine,
		"AutoPrune": u.Settings.AutoPruneTags, "Rules": u.Settings.AutoTags, "RuleFields": core.AutoTagFields,
		"Kinds": deskKinds(show, len(all), count, len(mine))}, rows, t, kind, name)
}

// deskKind is one of the choices over the list: all tags, your own, genres, the rest.
type deskKind struct {
	Name, URL string
	N         int
	On        bool
}

func deskKinds(show string, all int, n map[string]int, mine int) []deskKind {
	return []deskKind{{"All tags", "/tags", all, show == ""}, {"Mine", "/tags?kind=mine", mine, show == "mine"}, {"Genres", "/tags?kind=genre", n["genre"], show == "genre"},
		{"Metadata", "/tags?kind=tag", n["tag"], show == "tag"}}
}

// versusUsual compares an average with your usual one: "0.9 above your usual",
// or nothing when they are about the same.
// i18n: text
func versusUsual(rs core.RatingSystem, avg, usual float64) string {
	if rs.Key == "point3" {
		return ""
	}
	diff, word := rs.ToUser(avg)-rs.ToUser(usual), "above"
	if diff < 0 {
		diff, word = -diff, "below"
	}
	if diff < 0.05*rs.Max/10 {
		return ""
	}
	return fmt.Sprintf("%.1f %s your usual", diff, word)
}
