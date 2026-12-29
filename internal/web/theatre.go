package web

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// The Theatre view (Play now, the libraries, and Recommendations in the TV
// view): instead of one grid, a big picture of what to watch next, then rows
// that sort your titles the way a streaming service would: "Continue",
// "Because you watched …", "Most rewatched", "Give it another go", and a row
// for each of your biggest genres ("TV Shows: Sci-Fi & Fantasy").

type theatreItem struct {
	E    *core.Entry
	Play string // the player, when it has files on this computer
	Href string // where picking it goes (the entry page, or the TV one)
}

type theatreRow struct {
	Key, Name string
	Items     []theatreItem
}

const theatreRowMax = 24

// theatreRows builds the rows from entries (already filtered by the page);
// tv: links go to the TV pages.
// i18n: text
func theatreRows(entries []*core.Entry, tv bool) (*theatreItem, []theatreRow) {
	item := func(e *core.Entry) theatreItem {
		it := theatreItem{E: e, Href: "/entry/" + strconv.FormatInt(e.ID, 10)}
		if tv {
			it.Href = "/tv" + it.Href
		}
		if e.LocalPath != "" && playsHere(e.Media.Type) {
			it.Play = "/play/" + strconv.FormatInt(e.ID, 10)
			if tv {
				it.Play = "/tv" + it.Play
			}
		}
		return it
	}
	var rows []theatreRow
	add := func(key, name string, es []*core.Entry, min int) {
		if len(es) < min {
			return
		}
		r := theatreRow{Key: key, Name: name}
		for _, e := range es {
			if len(r.Items) >= theatreRowMax {
				break
			}
			r.Items = append(r.Items, item(e))
		}
		rows = append(rows, r)
	}
	byUpdated := func(es []*core.Entry) []*core.Entry {
		sort.SliceStable(es, func(i, j int) bool { return es[i].UpdatedAt > es[j].UpdatedAt })
		return es
	}
	pick := func(ok func(e *core.Entry) bool) []*core.Entry {
		var out []*core.Entry
		for _, e := range entries {
			if ok(e) {
				out = append(out, e)
			}
		}
		return out
	}
	score := func(e *core.Entry) float64 {
		if e.Score == nil {
			return -1
		}
		return *e.Score
	}
	because := func(m *core.Media) string {
		s := uiText("Because you watched %s")
		switch m.Type.Info().ConsumeWord {
		case "read":
			s = uiText("Because you read %s")
		case "play":
			s = uiText("Because you played %s")
		case "listen":
			s = uiText("Because you listened to %s")
		}
		return fmt.Sprintf(s, m.Title)
	}

	cont := byUpdated(pick(func(e *core.Entry) bool { return e.Status == core.Current || e.Status == core.Repeating }))
	add("continue", "Continue", cont, 1)

	// because you watched …: the titles you finished last (scored well, if
	// scored), and what shares the most genres with them
	done := byUpdated(pick(func(e *core.Entry) bool {
		return e.Status == core.Completed && len(e.Media.Genres) > 0 && (e.Score == nil || *e.Score >= 60)
	}))
	used := map[int64]bool{}
	for _, src := range done {
		if len(rows) > 0 && countKey(rows, "because") >= 2 {
			break
		}
		type cand struct {
			e *core.Entry
			n int
		}
		var cs []cand
		for _, e := range entries {
			if e.ID == src.ID || used[e.ID] {
				continue
			}
			n := 0
			for _, g := range e.Media.Genres {
				if hasFold(src.Media.Genres, g) {
					n++
				}
			}
			if n >= 2 || (n == 1 && len(src.Media.Genres) == 1) {
				cs = append(cs, cand{e, n})
			}
		}
		sort.SliceStable(cs, func(i, j int) bool {
			// what you haven't finished first, then the closest match, then your score
			fi, fj := cs[i].e.Status == core.Completed, cs[j].e.Status == core.Completed
			if fi != fj {
				return !fi
			}
			if cs[i].n != cs[j].n {
				return cs[i].n > cs[j].n
			}
			return score(cs[i].e) > score(cs[j].e)
		})
		if len(cs) < 4 {
			continue
		}
		var es []*core.Entry
		for _, c := range cs {
			es = append(es, c.e)
			if len(es) <= 6 {
				used[c.e.ID] = true // the next "because" row brings others
			}
		}
		add("because", because(src.Media), es, 4)
	}

	rew := pick(func(e *core.Entry) bool { return e.Repeats > 0 || e.Status == core.Repeating })
	sort.SliceStable(rew, func(i, j int) bool { return rew[i].Repeats > rew[j].Repeats })
	add("rewatched", "Most rewatched", rew, 2)

	best := pick(func(e *core.Entry) bool { return e.Score != nil && *e.Score >= 80 })
	sort.SliceStable(best, func(i, j int) bool { return score(best[i]) > score(best[j]) })
	add("best", "Rated highest by you", best, 4)

	again := byUpdated(pick(func(e *core.Entry) bool { return e.Status == core.Paused || e.Status == core.Dropped }))
	add("again", "Give it another go", again, 2)

	planned := byUpdated(pick(func(e *core.Entry) bool { return e.Status == core.Planned }))
	add("planned", "Waiting for you", planned, 2)

	// your biggest genres, per library when the page mixes libraries
	types := map[core.MediaType]bool{}
	for _, e := range entries {
		types[e.Media.Type] = true
	}
	counts := map[string]int{}
	for _, e := range entries {
		for _, g := range e.Media.Genres {
			counts[string(e.Media.Type)+"\x00"+g]++
		}
	}
	type gk struct {
		t core.MediaType
		g string
		n int
	}
	var gs []gk
	for k, n := range counts {
		if n >= 4 {
			t, g, _ := strings.Cut(k, "\x00")
			gs = append(gs, gk{core.MediaType(t), g, n})
		}
	}
	sort.Slice(gs, func(i, j int) bool {
		if gs[i].n != gs[j].n {
			return gs[i].n > gs[j].n
		}
		return gs[i].g < gs[j].g
	})
	for i, g := range gs {
		if i >= 8 {
			break
		}
		es := pick(func(e *core.Entry) bool { return e.Media.Type == g.t && hasFold(e.Media.Genres, g.g) })
		sort.SliceStable(es, func(a, b int) bool {
			// what you haven't seen first, then by score
			fa, fb := es[a].Status == core.Completed, es[b].Status == core.Completed
			if fa != fb {
				return !fa
			}
			return score(es[a]) > score(es[b])
		})
		name := g.g
		if len(types) > 1 {
			name = g.t.Info().Name + ": " + g.g
		}
		add("genre", name, es, 4)
	}

	// the big picture: what you're in the middle of, else your best, else anything
	var hero *theatreItem
	for _, list := range [][]*core.Entry{cont, best, entries} {
		for _, e := range list {
			if e.Media.Backdrop() != "" || e.Cover() != "" {
				h := item(e)
				hero = &h
				break
			}
		}
		if hero != nil {
			break
		}
	}
	// like TV Home: a title without pictures still gets the big spot (on a
	// flat background) rather than no hero at all
	for _, list := range [][]*core.Entry{cont, best, entries} {
		if hero == nil && len(list) > 0 {
			h := item(list[0])
			hero = &h
		}
	}
	// whatever no row shows yet, so the view still has everything
	shown := map[int64]bool{}
	for _, r := range rows {
		for _, it := range r.Items {
			shown[it.E.ID] = true
		}
	}
	rest := pick(func(e *core.Entry) bool { return !shown[e.ID] })
	name := "Everything else"
	if len(rows) == 0 {
		name = "Everything here"
	}
	add("rest", name, rest, 1)
	return hero, rows
}

func countKey(rows []theatreRow, key string) int {
	n := 0
	for _, r := range rows {
		if r.Key == key {
			n++
		}
	}
	return n
}

// playsHere: titles GoTracker's player opens (films, shows, music…).
func playsHere(t core.MediaType) bool {
	switch t {
	case core.Movie, core.TV, core.Anime, core.Music, core.Podcast, core.Course:
		return true
	}
	return false
}

// playWay is how a title with local files opens from its card: "play" in the
// player, "read" in the reader, "game" by starting it, "" not at all.
func playWay(t core.MediaType) string {
	switch {
	case playsHere(t):
		return "play"
	case t == core.Game || t == core.VN || t == core.Mod:
		return "game"
	case t.Info().ConsumeWord == "read":
		return "read"
	case t.Info().ConsumeWord == "watch" || t.Info().ConsumeWord == "listen": // libraries of your own
		return "play"
	}
	return ""
}
