package web

import (
	"fmt"
	"sort"
	"time"

	"gotracker/internal/core"
)

// seasonCard is one season on an entry's Seasons tab.
type seasonCard struct {
	Number, Episodes, Watched int
	Title, Thumb, State       string // State: done, current, airing, upcoming, todo
	StateLabel                string
	FirstAired, LastAired     string
	RuntimeMin, WatchedMin    int
	AvgRating                 string
	Rated                     int
	NextEp                    string  // the next episode to watch in this season
	Upcoming                  int     // episodes not aired yet
	MyScore                   string  // your score for the whole season (display)
	MyScoreRaw                float64 // the same, 0–100 (0 = not rated)
	MyScoreUser               string  // the same in your rating scale, for the input
}

// buildSeasons describes each season of a show: air dates, runtime, how far
// you are, your average episode rating. Seasons come from the season split, or
// from the episode list when there is none.
func buildSeasons(u *core.User, e *core.Entry, eps []core.Episode, ratings map[int]core.EpisodeRating) []seasonCard {
	m := e.Media
	seasons := m.Seasons
	if len(seasons) == 0 { // derive from the episode list
		count := map[int]int{}
		for _, ep := range eps {
			if ep.Season > 0 {
				count[ep.Season]++
			}
		}
		for n, c := range count {
			seasons = append(seasons, core.Season{Number: n, Episodes: c})
		}
		sort.Slice(seasons, func(i, j int) bool { return seasons[i].Number < seasons[j].Number })
	}
	if len(seasons) == 0 {
		return nil
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	today := time.Now().Format("2006-01-02")
	bySeason := map[int][]core.Episode{}
	for _, ep := range eps {
		bySeason[ep.Season] = append(bySeason[ep.Season], ep)
	}
	var out []seasonCard
	start := 0 // absolute number of the episode before this season
	for _, s := range seasons {
		c := seasonCard{Number: s.Number, Episodes: s.Episodes, Title: s.Title, FirstAired: s.AirDate}
		list := bySeason[s.Number]
		sort.Slice(list, func(i, j int) bool { return list[i].Number < list[j].Number })
		if c.Episodes == 0 {
			c.Episodes = len(list)
		}
		watched := e.Progress - start
		watched = max(0, min(watched, c.Episodes))
		c.Watched = watched
		var sum float64
		for i, ep := range list {
			if i == 0 || c.Thumb == "" {
				c.Thumb = firstNonEmptyStr(ep.Thumb, ep.ThumbAlt)
			}
			if d := core.NormDate(ep.Aired); d != "" {
				if c.FirstAired == "" || d < c.FirstAired {
					c.FirstAired = d
				}
				if d > c.LastAired {
					c.LastAired = d
				}
				if d > today {
					c.Upcoming++
				}
			}
			rt := ep.Runtime
			if rt == 0 {
				rt = m.Runtime
			}
			c.RuntimeMin += rt
			abs := ep.Abs
			if abs == 0 {
				abs = start + ep.Number
			}
			if abs <= e.Progress {
				c.WatchedMin += rt
			} else if c.NextEp == "" {
				c.NextEp = "E" + itoa(int64(ep.Number))
				if ep.Title != "" {
					c.NextEp += " · " + ep.Title
				}
			}
			if r, ok := ratings[abs]; ok && r.Score != nil {
				sum += *r.Score
				c.Rated++
			}
		}
		if len(list) == 0 && m.Runtime > 0 { // no episode list: estimate
			c.RuntimeMin = c.Episodes * m.Runtime
			c.WatchedMin = c.Watched * m.Runtime
		}
		if c.Rated > 0 {
			c.AvgRating = rs.Format(sum / float64(c.Rated))
		}
		switch {
		case c.Episodes > 0 && c.Watched >= c.Episodes:
			c.State, c.StateLabel = "done", "Watched"
		case c.Watched > 0 && e.Status == core.Paused:
			c.State, c.StateLabel = "paused", "Paused"
		case c.Watched > 0 && e.Status == core.Dropped:
			c.State, c.StateLabel = "dropped", "Dropped"
		case c.Watched > 0:
			c.State, c.StateLabel = "current", "Watching"
		case c.FirstAired > today:
			c.State, c.StateLabel = "upcoming", "Not aired yet"
		default:
			c.State, c.StateLabel = "todo", "Not started"
		}
		if c.Upcoming > 0 && c.State != "upcoming" {
			c.StateLabel += " · airing"
		}
		out = append(out, c)
		start += c.Episodes
	}
	return out
}

// withSeasonScores adds your score for each whole season.
func (s *Server) withSeasonScores(u *core.User, e *core.Entry, cards []seasonCard) []seasonCard {
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	scores := s.Store.SeasonScores(e.ID)
	for i := range cards {
		if v, ok := scores[cards[i].Number]; ok {
			cards[i].MyScore, cards[i].MyScoreUser, cards[i].MyScoreRaw = rs.Format(v), fmt.Sprint(rs.ToUser(v)), v
		}
	}
	return cards
}
