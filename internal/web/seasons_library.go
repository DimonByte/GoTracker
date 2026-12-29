package web

import (
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// The Seasons library: every season of every show in your libraries — as a
// tree (the title, its seasons under it), as cards (one per season) or as a
// table. Tabs per library (All, TV, Anime…), filters and sorts. Settings →
// Appearance can take it out of the sidebar.

// seasonTitle is one title with its seasons on the Seasons page.
type seasonTitle struct {
	E       *core.Entry
	Seasons []seasonCard
	All     int     // seasons it has (before the season filters)
	Done    int     // seasons you finished
	Mean    float64 // your mean season score, 0–100 (0 = none)
	MeanTxt string  // the same in your rating system
	Latest  string  // when its newest season first aired
}

type seasonTab struct {
	Key   core.MediaType
	Name  string
	Icon  string
	Count int
	Href  template.URL
}

type seasonOpt struct{ Key, Label string }

// seasonStates are the season filters (the state of each season).
// i18n: text
var seasonStates = []seasonOpt{
	{"", "Every season"}, {"current", "Watching"}, {"paused", "Paused"}, {"dropped", "Dropped"}, {"todo", "Not started"},
	{"done", "Watched"}, {"airing", "Still airing"}, {"upcoming", "Not aired yet"}, {"rated", "Rated"}, {"unrated", "Not rated yet"},
}

// i18n: text
var seasonSorts = []seasonOpt{
	{"", "Recently updated"}, {"title", "Title"}, {"seasons", "Most seasons"}, {"seasons-asc", "Fewest seasons"},
	{"score", "Your season scores"}, {"aired", "Newest season"}, {"progress", "Most watched"},
}

// i18n: text
var seasonViews = []seasonOpt{{"tree", "Tree"}, {"cards", "Cards"}, {"table", "Table"}}

// seasonsOf builds an entry's seasons; a show without a season split or an
// episode list still gets one season from its episode count.
func (s *Server) seasonsOf(u *core.User, e *core.Entry) []seasonCard {
	eps := s.Store.MediaEpisodes(e.Media.ID)
	cards := buildSeasons(u, e, eps, s.Store.EpisodeRatings(u.ID, e.ID))
	if len(cards) == 0 && e.Media.TotalUnits > 0 {
		c := seasonCard{Number: 1, Episodes: e.Media.TotalUnits, Watched: max(0, min(e.Progress, e.Media.TotalUnits))}
		switch {
		case c.Watched >= c.Episodes:
			c.State, c.StateLabel = "done", "Watched"
		case c.Watched > 0 && e.Status == core.Paused:
			c.State, c.StateLabel = "paused", "Paused"
		case c.Watched > 0 && e.Status == core.Dropped:
			c.State, c.StateLabel = "dropped", "Dropped"
		case c.Watched > 0:
			c.State, c.StateLabel = "current", "Watching"
		default:
			c.State, c.StateLabel = "todo", "Not started"
		}
		cards = []seasonCard{c}
	}
	return s.withSeasonScores(u, e, cards)
}

// seasonTypes are the libraries whose titles have seasons.
func seasonTypes() map[core.MediaType]bool {
	return map[core.MediaType]bool{core.TV: true, core.Anime: true}
}

// seasonMatch says whether one season passes the season filter.
func seasonMatch(c seasonCard, state string) bool {
	switch state {
	case "":
		return true
	case "rated":
		return c.MyScore != ""
	case "unrated":
		return c.MyScore == ""
	case "airing":
		return c.Upcoming > 0 && c.State != "upcoming"
	}
	return c.State == state
}

// seasonsPage: GET /seasons?type=&q=&state=&status=&year=&multi=1&sort=&view=
func (s *Server) seasonsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	data := map[string]any{"Off": u.Settings.SeasonsLibOff, "States": seasonStates, "Sorts": seasonSorts, "Views": seasonViews}
	if u.Settings.SeasonsLibOff {
		s.render(w, "seasons", s.page(r, "Seasons", "seasons", data))
		return
	}
	// the view you pick is remembered
	view := q.Get("view")
	switch view {
	case "tree", "cards", "table":
		if view != u.Settings.SeasonsView {
			st := u.Settings
			st.SeasonsView = view
			_ = s.Store.SaveUserSettings(u.ID, st)
		}
	default:
		view = u.Settings.SeasonsView
		if view == "" {
			view = "tree"
		}
	}
	typ := core.MediaType(q.Get("type"))
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))
	state, status, year, order := q.Get("state"), core.Status(q.Get("status")), q.Get("year"), q.Get("sort")
	// "More than one season only" is on unless switched off (multi=0)
	multi := q.Get("multi") != "0"
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Sort: "updated", Limit: 100000})
	kinds := seasonTypes()
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	counts := map[core.MediaType]int{}
	years := map[string]bool{}
	var titles []seasonTitle
	total := 0
	for _, e := range all {
		if e.Media == nil || (!kinds[e.Media.Type] && len(e.Media.Seasons) == 0) {
			continue
		}
		cards := s.seasonsOf(u, e)
		if len(cards) == 0 {
			continue
		}
		// the library tabs count what the filter shows
		if multi && len(cards) < 2 {
			continue
		}
		counts[e.Media.Type] += len(cards)
		total += len(cards)
		for _, c := range cards {
			if len(c.FirstAired) >= 4 {
				years[c.FirstAired[:4]] = true
			}
		}
		if typ != "" && e.Media.Type != typ {
			continue
		}
		if status != "" && e.Status != status {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(e.Media.Title+" "+e.Media.OriginalTitle), search) {
			continue
		}
		t := seasonTitle{E: e, All: len(cards)}
		var sum float64
		n := 0
		for _, c := range cards {
			if c.State == "done" {
				t.Done++
			}
			if c.MyScoreRaw > 0 {
				sum += c.MyScoreRaw
				n++
			}
			if c.FirstAired > t.Latest {
				t.Latest = c.FirstAired
			}
		}
		if n > 0 {
			t.Mean = sum / float64(n)
			t.MeanTxt = rs.Format(t.Mean)
		}
		for _, c := range cards {
			if seasonMatch(c, state) && (year == "" || strings.HasPrefix(c.FirstAired, year)) {
				t.Seasons = append(t.Seasons, c)
			}
		}
		if len(t.Seasons) == 0 {
			continue
		}
		titles = append(titles, t)
	}
	pct := func(t seasonTitle) float64 { return float64(t.Done) / float64(max(1, t.All)) }
	less := map[string]func(a, b seasonTitle) bool{
		"title": func(a, b seasonTitle) bool {
			return strings.ToLower(a.E.Media.Title) < strings.ToLower(b.E.Media.Title)
		},
		"seasons":     func(a, b seasonTitle) bool { return a.All > b.All },
		"seasons-asc": func(a, b seasonTitle) bool { return a.All < b.All },
		"score":       func(a, b seasonTitle) bool { return a.Mean > b.Mean },
		"aired":       func(a, b seasonTitle) bool { return a.Latest > b.Latest },
		"progress":    func(a, b seasonTitle) bool { return pct(a) > pct(b) },
	}
	if f, ok := less[order]; ok {
		sort.SliceStable(titles, func(i, j int) bool { return f(titles[i], titles[j]) })
	}
	// links that keep the other filters: library tabs and views
	link := func(set map[string]string) template.URL {
		v := url.Values{}
		for _, k := range []string{"type", "q", "state", "status", "year", "multi", "sort"} {
			if x := q.Get(k); x != "" {
				v.Set(k, x)
			}
		}
		for k, x := range set {
			if x == "" {
				v.Del(k)
			} else {
				v.Set(k, x)
			}
		}
		if len(v) == 0 {
			return "/seasons"
		}
		return template.URL("/seasons?" + v.Encode()) // #nosec G203 -- built by url.Values.Encode from fixed keys
	}
	tabs := []seasonTab{{Name: "All", Count: total, Href: link(map[string]string{"type": ""})}}
	for _, ti := range core.AllTypes() {
		if n := counts[ti.Key]; n > 0 {
			tabs = append(tabs, seasonTab{ti.Key, ti.Name, ti.Icon, n, link(map[string]string{"type": string(ti.Key)})})
		}
	}
	viewLinks := map[string]template.URL{}
	for _, v := range seasonViews {
		viewLinks[v.Key] = link(map[string]string{"view": v.Key})
	}
	var yearList []string
	for y := range years {
		yearList = append(yearList, y)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(yearList)))
	var statuses []seasonOpt
	for _, st := range core.Statuses {
		statuses = append(statuses, seasonOpt{string(st), st.Label(core.TV)})
	}
	shown := 0
	for _, t := range titles {
		shown += len(t.Seasons)
	}
	filtered := search != "" || state != "" || status != "" || year != "" || !multi
	data["Titles"], data["Tabs"], data["Total"], data["Shown"] = titles, tabs, total, shown
	data["Type"], data["Query"], data["State"], data["Sort"] = string(typ), q.Get("q"), state, order
	data["Status"], data["Year"], data["Years"], data["Multi"], data["Statuses"] = string(status), year, yearList, multi, statuses
	data["View"], data["ViewLinks"], data["Filtered"] = view, viewLinks, filtered
	data["Clear"] = link(map[string]string{"q": "", "state": "", "status": "", "year": "", "multi": "", "sort": ""})
	s.render(w, "seasons", s.page(r, "Seasons", "seasons", data))
}
