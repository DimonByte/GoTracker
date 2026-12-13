package web

import (
	"net/http"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// The Seasons library: every season of every show in your libraries, as a
// tree — the title, and under it its seasons with your progress in each and
// your score for each. Tabs per library (All, TV, Anime…). Settings →
// Appearance can take it out of the sidebar.

// seasonTitle is one title with its seasons on the Seasons page.
type seasonTitle struct {
	E       *core.Entry
	Seasons []seasonCard
	Done    int // seasons you finished
}

type seasonTab struct {
	Key   core.MediaType
	Name  string
	Icon  string
	Count int
}

// seasonStates are the filters, with the card states they keep.
var seasonStates = []struct{ Key, Label string }{
	{"", "Every season"}, {"current", "Watching"}, {"todo", "Not started"}, {"done", "Watched"}, {"upcoming", "Not aired yet"}, {"unrated", "Not rated yet"},
}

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

// seasonsPage: GET /seasons?type=&q=&state=&sort=
func (s *Server) seasonsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	data := map[string]any{"Off": u.Settings.SeasonsLibOff, "States": seasonStates}
	if u.Settings.SeasonsLibOff {
		s.render(w, "seasons", s.page(r, "Seasons", "seasons", data))
		return
	}
	typ := core.MediaType(q.Get("type"))
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))
	state := q.Get("state")
	order := q.Get("sort")
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Sort: "updated", Limit: 100000})
	kinds := seasonTypes()
	counts := map[core.MediaType]int{}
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
		counts[e.Media.Type] += len(cards)
		total += len(cards)
		if typ != "" && e.Media.Type != typ {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(e.Media.Title+" "+e.Media.OriginalTitle), search) {
			continue
		}
		if state != "" {
			var keep []seasonCard
			for _, c := range cards {
				if c.State == state || (state == "unrated" && c.MyScore == "") {
					keep = append(keep, c)
				}
			}
			if len(keep) == 0 {
				continue
			}
			cards = keep
		}
		t := seasonTitle{E: e, Seasons: cards}
		for _, c := range cards {
			if c.State == "done" {
				t.Done++
			}
		}
		titles = append(titles, t)
	}
	if order == "title" {
		sort.SliceStable(titles, func(i, j int) bool {
			return strings.ToLower(titles[i].E.Media.Title) < strings.ToLower(titles[j].E.Media.Title)
		})
	}
	var tabs []seasonTab
	for _, ti := range core.AllTypes() {
		if n := counts[ti.Key]; n > 0 {
			tabs = append(tabs, seasonTab{ti.Key, ti.Name, ti.Icon, n})
		}
	}
	shown := 0
	for _, t := range titles {
		shown += len(t.Seasons)
	}
	data["Titles"], data["Tabs"], data["Total"], data["Shown"] = titles, tabs, total, shown
	data["Type"], data["Query"], data["State"], data["Sort"] = string(typ), q.Get("q"), state, order
	s.render(w, "seasons", s.page(r, "Seasons", "seasons", data))
}
