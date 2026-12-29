package web

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// The other designs of Characters & people (Settings → Appearance → Page
// designs). Workbench is a table with counted filters and the picked one beside
// it. Casting board shows characters next to whoever plays them, title by title.
// Classic is people.html and person.html.

// personURL is a person's or a character's own page; from is the entry the link
// is on, which tells apart characters with one name.
func personURL(kind, name, variant string, from int64) template.URL {
	q := url.Values{"kind": {kind}, "name": {name}}
	if variant != "" {
		q.Set("v", variant)
	}
	if from > 0 {
		q.Set("from", itoa(from))
	}
	return template.URL("/people/view?" + q.Encode()) // #nosec G203 -- produced by url.Values.Encode, so every value is escaped
}

// Query names the person or character for a link of its own.
func (p *personAgg) Query() template.URL {
	return template.URL(strings.TrimPrefix(string(personURL(p.Kind, p.Name, p.Variant, 0)), "/people/view?")) // #nosec G203 -- from personURL, which escapes every value
}

// Mean is your average score of their titles (nil: none scored).
func (p *personAgg) Mean() *float64 {
	sum, n := 0.0, 0
	for _, t := range p.Titles {
		if t.Score != nil && *t.Score > 0 {
			sum += *t.Score
			n++
		}
	}
	if n == 0 {
		return nil
	}
	sum /= float64(n)
	return &sum
}

// castPair is two pictures side by side: a character and who plays them, or a
// character and the title they're from.
type castPair struct {
	Name, Image, Kind string // Kind: person, character
	URL               template.URL
	Side, SideImage   string
	SideKind          string // person, character, title
	SideURL           template.URL
	Note              string
}

// castSheet is one title with the characters in it.
type castSheet struct {
	personTitle
	Pairs []castPair
	More  int
}

const (
	sheetPairs    = 8  // characters a title shows before "all of them"
	sheetsPerPage = 12 // titles on a page
	facesMax      = 60 // roles on a person's page
)

// pairOf puts a person or character beside the first one they play or are played by.
func (x *peopleIndex) pairOf(p *personAgg) castPair {
	c := castPair{Name: p.Name, Image: p.Image, Kind: p.Kind, URL: personURL(p.Kind, p.Name, p.Variant, 0), Note: titleCount(len(p.Titles), uiText("1 title"), uiText("%s titles"))}
	for _, t := range p.Titles {
		if len(t.Parts) > 0 {
			c.Side, c.SideImage, c.SideKind = t.Parts[0].Name, t.Parts[0].Image, otherKind(p.Kind)
			c.SideURL = personURL(c.SideKind, c.Side, "", t.EntryID)
			break
		}
	}
	if c.Side == "" && len(p.Titles) > 0 { // a director, a writer…
		t := p.Titles[0]
		c.Side, c.SideImage, c.SideKind, c.SideURL = t.Title, t.Cover, "title", entryURL(t.EntryID)
	}
	return c
}

func entryURL(id int64) template.URL { return template.URL("/entry/" + itoa(id)) } // #nosec G203 -- a number

func otherKind(kind string) string {
	if kind == "character" {
		return "person"
	}
	return "character"
}

func titleCount(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, thousands(n))
}

// castSheets groups characters by title. keep says which of someone's titles count.
func (x *peopleIndex) castSheets(list []*personAgg, all bool, byName bool, keep func(*personAgg, personTitle) bool) []*castSheet {
	at := map[int64]*castSheet{}
	var out []*castSheet
	type ranked struct {
		castPair
		main bool
	}
	pairs := map[int64][]ranked{}
	for _, p := range list {
		if p.Kind != "character" {
			continue
		}
		for _, t := range p.Titles {
			if !keep(p, t) {
				continue
			}
			if at[t.EntryID] == nil {
				at[t.EntryID] = &castSheet{personTitle: t}
				out = append(out, at[t.EntryID])
			}
			c := castPair{Name: p.Name, Image: p.Image, Kind: p.Kind, URL: personURL(p.Kind, p.Name, p.Variant, t.EntryID)}
			if len(t.Parts) > 0 {
				c.Side, c.SideImage, c.SideKind = t.Parts[0].Name, t.Parts[0].Image, "person"
				c.SideURL = personURL("person", c.Side, "", t.EntryID)
				if o := x.find("person", c.Side, "", t.EntryID); o != nil {
					if c.SideImage == "" {
						c.SideImage = o.Image
					}
					if n := len(o.Titles) - 1; n > 0 {
						c.Note = uiText("Also in " + thousands(n) + " more of yours")
					}
				}
			}
			pairs[t.EntryID] = append(pairs[t.EntryID], ranked{c, strings.HasPrefix(t.Role, "Main")})
		}
	}
	for _, sh := range out {
		l := pairs[sh.EntryID]
		sort.SliceStable(l, func(i, j int) bool { return l[i].main && !l[j].main })
		for i, c := range l {
			if !all && i >= sheetPairs {
				sh.More = len(l) - i
				break
			}
			sh.Pairs = append(sh.Pairs, c.castPair)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !byName && out[i].Year != out[j].Year {
			return out[i].Year > out[j].Year
		}
		a, b := strings.ToLower(out[i].Title), strings.ToLower(out[j].Title)
		if a != b {
			return a < b
		}
		return out[i].EntryID < out[j].EntryID
	})
	return out
}

// peopleCounts are the numbers behind the Workbench filters.
type peopleCounts struct {
	roles, langs map[string]int
	libs         map[core.MediaType]int
	fav          int
	min          [3]int // in at least 2, 3 and 5 titles
}

var peopleMins = [3]int{2, 3, 5}

func (c *peopleCounts) add(p *personAgg, fav bool) {
	for _, r := range p.Roles {
		c.roles[r]++
	}
	seen := map[core.MediaType]bool{}
	for _, t := range p.Titles {
		if !seen[t.Type] {
			seen[t.Type] = true
			c.libs[t.Type]++
		}
	}
	for i, n := range peopleMins {
		if len(p.Titles) >= n {
			c.min[i]++
		}
	}
	if fav {
		c.fav++
	}
}

// peopleFacets is the Workbench's left column.
// i18n: text
func peopleFacets(r *http.Request, kind string, c *peopleCounts, langs []langTab, nChars, nPeople, removed int) []deskGroup {
	at, link := r.URL.Query(), queryLink(r)
	toggle := func(name, k, v string, n int) deskFacet {
		f := deskFacet{Name: name, N: n, On: strings.EqualFold(at.Get(k), v), Href: link(k, v)}
		if f.On {
			f.Href = link(k, "")
		}
		return f
	}
	hidden := at.Get("hidden") == "1"
	show := deskGroup{Name: "Show"}
	for _, k := range []struct {
		key, name string
		n         int
	}{{"character", "Characters", nChars}, {"person", "People", nPeople}, {"all", "Everyone", nChars + nPeople}} {
		// a role belongs to one kind, so it doesn't come along
		show.Items = append(show.Items, deskFacet{Name: k.name, N: k.n, On: kind == k.key, Href: link("kind", k.key, "role", "")})
	}
	if c.fav > 0 || at.Get("fav") == "1" {
		show.Items = append(show.Items, toggle("Favourites", "fav", "1", c.fav))
	}
	if removed > 0 || hidden {
		show.Items = append(show.Items, toggle("Removed", "hidden", "1", removed))
	}
	out := []deskGroup{show}
	ranked := func(name, k string, m map[string]int) {
		g := deskGroup{Name: name}
		var keys []string
		for v := range m {
			keys = append(keys, v)
		}
		sort.Slice(keys, func(i, j int) bool {
			if m[keys[i]] != m[keys[j]] {
				return m[keys[i]] > m[keys[j]]
			}
			return keys[i] < keys[j]
		})
		for i, v := range keys {
			f := toggle(v, k, v, m[v])
			if i < deskGenres {
				g.Items = append(g.Items, f)
			} else if i < 40 {
				g.More, g.MoreOpen = append(g.More, f), g.MoreOpen || f.On
			}
		}
		if len(keys) > 1 || at.Get(k) != "" {
			out = append(out, g)
		}
	}
	ranked("Role", "role", c.roles)
	lib := deskGroup{Name: "Library"}
	for _, t := range core.AllTypes() {
		if n := c.libs[t.Key]; n > 0 {
			lib.Items = append(lib.Items, toggle(t.Name, "type", string(t.Key), n))
		}
	}
	if len(lib.Items) > 1 {
		out = append(out, lib)
	}
	most := deskGroup{Name: "Titles with you"}
	for i, n := range peopleMins {
		if c.min[i] > 0 {
			most.Items = append(most.Items, toggle(thousands(n)+" and up", "min", thousands(n), c.min[i]))
		}
	}
	if len(most.Items) > 0 {
		out = append(out, most)
	}
	if len(langs) > 1 || at.Get("lang") != "" {
		ranked("Language", "lang", c.langs)
	}
	return out
}

// peopleSort are the links of the table's headings: the same one again turns
// the order round.
func peopleSort(r *http.Request, by string, desc bool) map[string]template.URL {
	link, out := queryLink(r), map[string]template.URL{}
	for _, k := range []string{"name", "titles", "score"} {
		dir := "desc"
		if k == "name" {
			dir = "asc"
		}
		if k == by && desc == (dir == "desc") {
			dir = map[string]string{"desc": "asc", "asc": "desc"}[dir]
		}
		out[k] = link("sort", k, "dir", dir)
	}
	return out
}

// BestTitles are the n titles of theirs you scored highest.
func (p *personAgg) BestTitles(n int) []personTitle {
	l := append([]personTitle(nil), p.Titles...)
	val := func(t personTitle) float64 {
		if t.Score == nil {
			return -1
		}
		return *t.Score
	}
	sort.SliceStable(l, func(i, j int) bool { return val(l[i]) > val(l[j]) })
	return l[:min(len(l), n)]
}

// personFacts is what the other designs say about somebody at a glance.
type personFacts struct {
	Titles, Done, Minutes int
	Avg, Versus           string // "8.4", "0.9 above your usual"
}

func (s *Server) personFacts(u *core.User, p *personAgg, titles []personTitle) personFacts {
	f := personFacts{Titles: len(titles), Done: doneCount(titles)}
	for _, t := range titles {
		f.Minutes += t.Minutes
	}
	if avg := (&personAgg{Titles: titles}).Mean(); avg != nil {
		rs := core.GetRatingSystem(u.Settings.RatingSystem)
		f.Avg = rs.FormatShort(*avg)
		if usual, n := s.Store.MeanScore(u.ID, "", ""); n > 0 {
			f.Versus = versusUsual(rs, *avg, usual)
		}
	}
	return f
}

// personPeek is the picked person or character beside the Workbench's table.
func (s *Server) personPeek(u *core.User, p *personAgg, back string) map[string]any {
	titles := append([]personTitle(nil), p.Titles...)
	s.freshStatus(u, titles)
	sort.SliceStable(titles, func(i, j int) bool { return titles[i].Year > titles[j].Year })
	var media int64
	if p.Kind == "character" && len(p.Titles) > 0 {
		media = p.Titles[0].MediaID
	}
	return map[string]any{"P": p, "Titles": titles[:min(len(titles), 7)], "Facts": s.personFacts(u, p, titles), "Back": back,
		"URL": personURL(p.Kind, p.Name, p.Variant, 0), "FavMedia": media, "Fav": s.Store.FavPeopleKeys(u.ID)[core.FavKey(p.Kind, p.Name, media)],
		"CanFollow": p.Kind != "character", "Following": p.Kind != "character" && s.Store.IsFollowing(u.ID, "person", p.Name)}
}

// peoplePeek: GET /people/peek?kind=&name=&v= — the part of the page that shows
// the picked one.
func (s *Server) peoplePeek(w http.ResponseWriter, r *http.Request) {
	u, q := s.currentUser(r), r.URL.Query()
	kind := q.Get("kind")
	if kind != "character" {
		kind = "person"
	}
	p := s.peopleOf(u).find(kind, q.Get("name"), q.Get("v"), 0)
	if p == nil {
		http.NotFound(w, r)
		return
	}
	pg := s.page(r, "", "people", map[string]any{"Pick": s.personPeek(u, p, localBack(q.Get("back"), "/people"))})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl(s.langOf(r), "peopledesk").ExecuteTemplate(w, "personPeek", pg); err != nil {
		core.Logf("Picked person: %v", err)
	}
}

// face is a role on the Casting board: a character somebody has been.
type face struct {
	Name, Image, Title, Cover string
	URL                       template.URL
	Score                     *float64
	N                         int // in how many of your titles
}

// heardAs is somebody with the language they are heard in.
type heardAs struct {
	Name, Image, Lang string
	Flag              template.HTML
	URL               template.URL
	N                 int
	Mean              *float64
}

// facesOf lists the characters somebody plays, the ones in most titles first,
// then your best scored.
func facesOf(p *personAgg, titles []personTitle) (out []face, rest []personTitle) {
	at := map[string]int{}
	for _, t := range titles {
		if len(t.Parts) == 0 {
			rest = append(rest, t)
		}
		for _, c := range t.Parts {
			k := strings.ToLower(c.Name)
			if i, ok := at[k]; ok {
				out[i].N++
				if out[i].Image == "" {
					out[i].Image = c.Image
				}
				if t.Score != nil && (out[i].Score == nil || *t.Score > *out[i].Score) {
					out[i].Score = t.Score
				}
				continue
			}
			at[k] = len(out)
			out = append(out, face{Name: c.Name, Image: c.Image, Title: t.Title, Cover: t.Cover, URL: personURL(otherKind(p.Kind), c.Name, "", t.EntryID), Score: t.Score, N: 1})
		}
	}
	val := func(f face) float64 {
		if f.Score == nil {
			return -1
		}
		return *f.Score
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return val(out[i]) > val(out[j])
	})
	return out, rest
}

// voicesFor lists who plays a character, by language where that is known.
func (x *peopleIndex) voicesFor(p *personAgg, langs []langTab) []heardAs {
	var from int64
	if len(p.Titles) > 0 {
		from = p.Titles[0].EntryID
	}
	var out []heardAs
	done := map[string]bool{}
	add := func(name string, l langTab) {
		h := heardAs{Name: name, Lang: l.Lang, Flag: l.Flag, URL: personURL("person", name, "", 0)}
		if o := x.find("person", name, "", from); o != nil {
			h.Image, h.N, h.Mean = o.Image, len(o.Titles), o.Mean()
		}
		done[strings.ToLower(name)] = true
		out = append(out, h)
	}
	for _, l := range langs {
		for _, n := range l.Names {
			add(n, l)
		}
	}
	for _, n := range p.Others {
		if !done[strings.ToLower(n)] {
			add(n, langTab{})
		}
	}
	return out
}

// together lists who shares titles with somebody: people who worked on the same
// ones, or the other characters in them.
func (x *peopleIndex) together(p *personAgg, least, most int) []castPair {
	here := map[int64]bool{}
	for _, t := range p.Titles {
		here[t.EntryID] = true
	}
	type hit struct {
		p    *personAgg
		n    int
		main bool
	}
	var hits []hit
	for _, o := range x.list {
		if o == p || o.Kind != p.Kind || strings.EqualFold(o.Name, p.Name) {
			continue
		}
		h := hit{p: o}
		for _, t := range o.Titles {
			if here[t.EntryID] {
				h.n++
				h.main = h.main || strings.HasPrefix(t.Role, "Main")
			}
		}
		if h.n >= least {
			hits = append(hits, h)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].n != hits[j].n {
			return hits[i].n > hits[j].n
		}
		return hits[i].main && !hits[j].main
	})
	var out []castPair
	for _, h := range hits[:min(len(hits), most)] {
		c := x.pairOf(h.p)
		c.Note = titleCount(h.n, uiText("1 title together"), uiText("%s titles together"))
		out = append(out, c)
	}
	return out
}

// alsoAs lists the other characters of whoever plays this one.
func (x *peopleIndex) alsoAs(p *personAgg, actor string, from int64) []castPair {
	a := x.find("person", actor, "", from)
	if a == nil {
		return nil
	}
	faces, _ := facesOf(a, a.Titles)
	faces = slices.DeleteFunc(faces, func(f face) bool { return strings.EqualFold(f.Name, p.Name) })
	var out []castPair
	for _, f := range faces[:min(len(faces), 8)] {
		out = append(out, castPair{Name: f.Name, Image: f.Image, Kind: "character", URL: f.URL, Side: f.Title, SideImage: f.Cover, SideKind: "title"})
	}
	return out
}

// personDesk adds what the Workbench and Casting board pages show.
func (s *Server) personDesk(u *core.User, x *peopleIndex, p *personAgg, titles []personTitle, langs []langTab, data map[string]any) {
	data["Facts"], data["Design"] = s.personFacts(u, p, titles), u.Settings.PeopleDesign
	if p.Kind == "character" {
		voices := x.voicesFor(p, langs)
		data["Voices"], data["Together"] = voices, x.together(p, 1, 12)
		if len(voices) > 0 && len(p.Titles) > 0 {
			data["Actor"], data["AlsoAs"] = voices[0].Name, x.alsoAs(p, voices[0].Name, p.Titles[0].EntryID)
		}
		return
	}
	faces, rest := facesOf(p, titles)
	data["NFaces"], data["Faces"], data["Rest"], data["Together"] = len(faces), faces[:min(len(faces), facesMax)], rest, x.together(p, 2, 12)
}

// MainRole is the first role they are known for ("" for somebody in none of
// your titles).
func (p *personAgg) MainRole() string {
	if len(p.Roles) == 0 {
		return ""
	}
	return p.Roles[0]
}
