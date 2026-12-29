package web

import (
	"html/template"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// The library's Workbench design (Settings → Appearance → Page designs): the
// filters with their counts on the left, the list, and the picked title beside
// it, where it can be changed without leaving the page.

// deskFacet is one filter in the left column.
type deskFacet struct {
	Name, Color string
	N           int
	Href        template.URL
	On          bool
}

// deskGroup is a heading with its filters; More holds the ones behind "more".
type deskGroup struct {
	Name        string
	Items, More []deskFacet
	MoreOpen    bool
}

// libDesk is the left column.
type libDesk struct{ Groups []deskGroup }

// deskGenres is how many genres show before "more".
const deskGenres = 8

// queryLink makes links to the same page with other filters: it sets the ones
// given in pairs (an empty value takes one away) and keeps the rest.
func queryLink(r *http.Request) func(kv ...string) template.URL {
	at := r.URL.Query()
	return func(kv ...string) template.URL {
		q := url.Values{}
		for k, v := range at {
			if k != "page" && len(v) > 0 && v[0] != "" {
				q.Set(k, v[0])
			}
		}
		for i := 0; i+1 < len(kv); i += 2 {
			if kv[i+1] == "" {
				q.Del(kv[i])
			} else {
				q.Set(kv[i], kv[i+1])
			}
		}
		return template.URL("?" + q.Encode()) // #nosec G203 -- produced by url.Values.Encode, so every value is escaped
	}
}

// libraryDesk counts the filters of a library page ("" = every library).
func (s *Server) libraryDesk(u *core.User, r *http.Request, t core.MediaType, d *libData) *libDesk {
	at, link := r.URL.Query(), queryLink(r)
	toggle := func(name, k, v string, n int) deskFacet {
		f := deskFacet{Name: name, N: n, On: at.Get(k) == v}
		if f.On {
			f.Href = link(k, "")
		} else {
			f.Href = link(k, v)
		}
		return f
	}

	rows := s.Store.FacetRows(u.ID, t, d.Kind, u.Settings.ShowAdult)
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	genres, status := map[string]int{}, map[core.Status]int{}
	decades := map[int]int{}
	var fav, owned, local int
	// your scores in three bands, in your own rating system
	type band struct {
		name, lo, hi string
		n            int
	}
	num := func(pct float64) string { return strconv.FormatFloat(math.Round(pct*rs.Max)/100, 'f', -1, 64) }
	bands := []*band{{name: num(90) + " and up", lo: num(90)}, {name: num(70) + " to " + num(90), lo: num(70), hi: num(89.9)}, {name: "Under " + num(70), hi: num(69.9)}}
	if rs.Key == "point3" { // three faces: one each
		bands = nil
		for _, v := range []string{"3", "2", "1"} {
			bands = append(bands, &band{name: rs.Format(rs.FromUser(parseFloat(v))), lo: v, hi: v})
		}
	}
	for _, x := range rows {
		status[x.Status]++
		for _, g := range x.Genres {
			genres[g]++
		}
		if x.Year > 1000 {
			decades[x.Year/10*10]++
		}
		if x.Favorite {
			fav++
		}
		if x.Owned {
			owned++
		}
		if x.Local {
			local++
		}
		if x.Score != nil {
			for _, b := range bands {
				if (b.lo == "" || *x.Score >= rs.FromUser(parseFloat(b.lo))) && (b.hi == "" || *x.Score <= rs.FromUser(parseFloat(b.hi))) { // as the list filters
					b.n++
				}
			}
		}
	}
	desk := &libDesk{}
	add := func(name string, items []deskFacet) {
		if len(items) > 0 {
			desk.Groups = append(desk.Groups, deskGroup{Name: name, Items: items})
		}
	}

	if t == "" { // one library has its status tabs instead
		all := deskFacet{Name: "All", N: len(rows), Href: link("status", ""), On: d.Status == ""}
		items := []deskFacet{all}
		for _, st := range core.Statuses {
			if n := status[st]; n > 0 {
				f := toggle(u.Settings.StatusLabelFor(st, core.Anime, ""), "status", string(st), n)
				f.Color = u.Settings.StatusColorFor(st, "")
				items = append(items, f)
			}
		}
		add(uiText("Status"), items)
	}

	names := make([]string, 0, len(genres))
	for g := range genres {
		names = append(names, g)
	}
	sort.Slice(names, func(i, j int) bool {
		if genres[names[i]] != genres[names[j]] {
			return genres[names[i]] > genres[names[j]]
		}
		return names[i] < names[j]
	})
	if len(names) > 0 {
		g := deskGroup{Name: "Genre"}
		for i, n := range names {
			f := toggle(n, "genre", n, genres[n])
			if i < deskGenres {
				g.Items = append(g.Items, f)
			} else {
				g.More = append(g.More, f)
				g.MoreOpen = g.MoreOpen || f.On
			}
		}
		desk.Groups = append(desk.Groups, g)
	}

	var items []deskFacet
	for _, b := range bands {
		if b.n == 0 {
			continue
		}
		f := deskFacet{Name: b.name, N: b.n, On: at.Get("score_min") == b.lo && at.Get("score_max") == b.hi}
		if f.On {
			f.Href = link("score_min", "", "score_max", "")
		} else {
			f.Href = link("score_min", b.lo, "score_max", b.hi)
		}
		items = append(items, f)
	}
	add(uiText("Your score"), items)

	var tens []int
	for y := range decades {
		tens = append(tens, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(tens)))
	items = nil
	for _, y := range tens {
		from, to := strconv.Itoa(y), strconv.Itoa(y+9)
		f := deskFacet{Name: from + "s", N: decades[y], On: at.Get("year_from") == from && at.Get("year_to") == to}
		if f.On {
			f.Href = link("year_from", "", "year_to", "")
		} else {
			f.Href = link("year_from", from, "year_to", to)
		}
		items = append(items, f)
	}
	if len(items) > 6 {
		desk.Groups = append(desk.Groups, deskGroup{Name: "Released", Items: items[:6], More: items[6:]})
	} else {
		add(uiText("Released"), items)
	}

	items = nil
	if fav > 0 {
		items = append(items, toggle("Favourites", "fav", "1", fav))
	}
	if owned > 0 {
		items = append(items, toggle("Owned", "owned", "1", owned))
	}
	if local > 0 {
		items = append(items, toggle("With files", "local", "1", local))
	}
	add(uiText("Also"), items)
	return desk
}

// entryPeek: GET /entry/{id}/peek — the picked title for the column beside the list.
func (s *Server) entryPeek(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	data := map[string]any{"E": e, "M": e.Media}
	if pn := s.playNow(u, e); pn != nil && strings.HasPrefix(pn.URL, "/") {
		data["Play"] = pn
	}
	p := s.page(r, "", string(e.Media.Type), data)
	p.Type = e.Media.Type
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl(s.langOf(r), "library").ExecuteTemplate(w, "peek", p); err != nil {
		core.Logf("Picked title: %v", err)
	}
}
