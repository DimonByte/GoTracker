package web

import (
	"sort"
	"strings"

	"gotracker/internal/core"
)

// driftYear is one year on the Statistics page's "How your taste changed":
// what you finished that year, your average score for it, and its top genres.
type driftYear struct {
	Year     string
	Finished int
	Mean     string  // your average score, in your rating system ("" = none scored)
	MeanPct  float64 // 0-100, for the bar
	Genres   []driftGenre
}

type driftGenre struct {
	Name string
	Pct  int  // share of that year's finished titles
	New  bool // in the top three this year but not the year before
}

// tasteDrift works out, per year you finished things (from the finish
// date), your average score and top three genres, newest year first.
func (s *Server) tasteDrift(u *core.User, t core.MediaType, rs core.RatingSystem) []driftYear {
	es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Status: core.Completed, NoAdult: !u.Settings.ShowAdult})
	type acc struct {
		n, scored int
		sum       float64
		genres    map[string]int
		names     map[string]string
	}
	years := map[string]*acc{}
	for _, e := range es {
		if len(e.EndDate) < 4 {
			continue
		}
		y := e.EndDate[:4]
		a := years[y]
		if a == nil {
			a = &acc{genres: map[string]int{}, names: map[string]string{}}
			years[y] = a
		}
		a.n++
		if e.Score != nil {
			a.scored++
			a.sum += *e.Score
		}
		for _, g := range e.Media.Genres {
			k := strings.ToLower(strings.TrimSpace(g))
			if k == "" {
				continue
			}
			a.genres[k]++
			a.names[k] = g
		}
	}
	keys := make([]string, 0, len(years))
	for y := range years {
		keys = append(keys, y)
	}
	sort.Strings(keys) // oldest first, to see what's new each year
	var out []driftYear
	var prevTop map[string]bool
	for _, y := range keys {
		a := years[y]
		d := driftYear{Year: y, Finished: a.n}
		if a.scored > 0 {
			m := a.sum / float64(a.scored)
			d.Mean, d.MeanPct = rs.FormatShort(m), m
		}
		type kv struct {
			k string
			n int
		}
		var gs []kv
		for k, n := range a.genres {
			gs = append(gs, kv{k, n})
		}
		sort.Slice(gs, func(i, j int) bool {
			if gs[i].n != gs[j].n {
				return gs[i].n > gs[j].n
			}
			return gs[i].k < gs[j].k
		})
		top := map[string]bool{}
		for i := 0; i < len(gs) && i < 3; i++ {
			top[gs[i].k] = true
			d.Genres = append(d.Genres, driftGenre{Name: a.names[gs[i].k], Pct: gs[i].n * 100 / a.n, New: prevTop != nil && !prevTop[gs[i].k]})
		}
		prevTop = top
		out = append(out, d)
	}
	if len(out) < 2 { // one year shows no change
		return nil
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}
