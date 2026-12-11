package web

import (
	"math/rand/v2"
	"sort"
	"time"

	"gotracker/internal/core"
)

// featItem is one slide of the featured banner: the entry and the line
// shown above its title ("You should watch…", "Rewatch?"…).
type featItem struct {
	E      *core.Entry
	Kicker string
}

func featuredKicker(mode string) string {
	for _, m := range core.FeaturedModes {
		if m.Key == mode {
			return m.Kicker
		}
	}
	return ""
}

// featuredEntries picks the banner's titles: only ones with a background
// picture, never adult titles, and no 18+ age ratings when no18 is set.
func (s *Server) featuredEntries(u *core.User, typ core.MediaType, mode string, limit int, no18 bool) []featItem {
	if limit <= 0 {
		limit = 8
	}
	f := core.EntryFilter{UserID: u.ID, Type: typ, NoAdult: !u.Settings.ShowAdult, NoHidden: true, Desc: true, Sort: "updated", Limit: 400}
	all, _, _ := s.Store.ListEntries(f)
	usable := all[:0:0]
	for _, e := range all {
		if e.Media == nil || e.Media.Backdrop() == "" || e.Media.IsAdult || e.Visibility == "blur" {
			continue
		}
		if no18 && e.Media.AgeMin >= 18 {
			continue
		}
		usable = append(usable, e)
	}
	score := func(e *core.Entry) float64 {
		if e.Score != nil {
			return *e.Score
		}
		return -1
	}
	year := time.Now().Year()
	pick := func(m string) []*core.Entry {
		var out []*core.Entry
		for _, e := range usable {
			switch m {
			case "suggest":
				if e.Status == core.Planned {
					out = append(out, e)
				}
			case "watching":
				if e.Status == core.Current || e.Status == core.Repeating {
					out = append(out, e)
				}
			case "rewatch":
				if e.Status == core.Completed && (score(e) >= 70 || e.Favorite) {
					out = append(out, e)
				}
			case "classic":
				if e.Media.Year > 0 && e.Media.Year <= year-20 && (e.Media.AvgRating >= 70 || score(e) >= 70 || e.Favorite) {
					out = append(out, e)
				}
			case "favorites":
				if e.Favorite {
					out = append(out, e)
				}
			default:
				out = append(out, e)
			}
		}
		rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		if m == "suggest" {
			// the best rated (by everyone, then by priority) come first, in a
			// different order each visit among similar ones
			sort.SliceStable(out, func(i, j int) bool {
				a, b := out[i], out[j]
				if a.Priority != b.Priority {
					return a.Priority > b.Priority
				}
				return int(a.Media.AvgRating/5) > int(b.Media.AvgRating/5)
			})
		}
		return out
	}
	var items []featItem
	seen := map[int64]bool{}
	add := func(es []*core.Entry, kicker string, max int) {
		for _, e := range es {
			if len(items) >= limit || max == 0 {
				return
			}
			if !seen[e.ID] {
				seen[e.ID] = true
				items = append(items, featItem{E: e, Kicker: kicker})
				max--
			}
		}
	}
	if mode == "mix" {
		// a couple of each, then random titles to fill up
		for _, m := range []string{"watching", "suggest", "rewatch", "classic", "favorites"} {
			add(pick(m), featuredKicker(m), 2)
		}
		add(pick(""), "", -1)
		rand.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
		return items
	}
	add(pick(mode), featuredKicker(mode), -1)
	return items
}
