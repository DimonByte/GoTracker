package web

import (
	"fmt"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// moreStats are totals the statistics page shows beyond core.Stats.
type moreStats struct {
	Rewatched      int // entries watched/read more than once
	Rewatches      int // how many extra times in total
	UnitsTotal     int // episodes/chapters in everything tracked (known counts)
	UnitsDone      int // episodes/chapters actually watched/read (incl. rewatches)
	CompletedMins  int // time spent on completed entries
	InProgressMins int // time spent on entries in progress
	LeftMins       int // time left on what you're watching now
	BacklogMins    int // time to get through your plan list
	Dropped        int
	Scored         int
	CompletionRate int // % of finished-or-dropped entries that were finished
	Higher, Lower  []disagree
	Badges         []badge
	NextBadges     []badge
}

type disagree struct {
	E        *core.Entry
	You, Avg string
	Diff     float64
}

type badge struct {
	Name, Desc, Icon string
	Earned           bool
	Have, Need, Pct  int
}

func (s *Server) moreStats(u *core.User, t core.MediaType, longestStreak int) moreStats {
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t})
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	var x moreStats
	var finished, ended int
	completedBy := map[core.MediaType]int{}
	var owned, hours int
	for _, e := range entries {
		m := e.Media
		if m == nil {
			continue
		}
		mins := e.WatchedMinutes()
		hours += mins
		if e.Repeats > 0 {
			x.Rewatched++
			x.Rewatches += e.Repeats
		}
		if m.Type.Info().Unit != "" {
			x.UnitsTotal += m.TotalUnits
			x.UnitsDone += e.Progress
			if e.Repeats > 0 && m.TotalUnits > 0 {
				x.UnitsDone += e.Repeats * m.TotalUnits
			}
		}
		switch e.Status {
		case core.Completed:
			x.CompletedMins += mins
			finished++
			ended++
			completedBy[m.Type]++
		case core.Dropped:
			x.Dropped++
			ended++
		case core.Current, core.Repeating:
			x.InProgressMins += mins
			if m.TotalUnits > e.Progress && m.Runtime > 0 && m.Type.Info().Unit != "" {
				x.LeftMins += (m.TotalUnits - e.Progress) * m.Runtime
			}
		case core.Planned:
			if m.Runtime > 0 {
				x.BacklogMins += max(m.TotalUnits, 1) * m.Runtime
			}
		}
		if e.Owned {
			owned++
		}
		if e.Score != nil {
			x.Scored++
			if m.AvgRating > 0 {
				d := disagree{E: e, You: rs.Format(*e.Score), Avg: rs.Format(m.AvgRating), Diff: *e.Score - m.AvgRating}
				if d.Diff >= 10 {
					x.Higher = append(x.Higher, d)
				} else if d.Diff <= -10 {
					x.Lower = append(x.Lower, d)
				}
			}
		}
	}
	if ended > 0 {
		x.CompletionRate = finished * 100 / ended
	}
	sort.Slice(x.Higher, func(i, j int) bool { return x.Higher[i].Diff > x.Higher[j].Diff })
	sort.Slice(x.Lower, func(i, j int) bool { return x.Lower[i].Diff < x.Lower[j].Diff })
	if len(x.Higher) > 5 {
		x.Higher = x.Higher[:5]
	}
	if len(x.Lower) > 5 {
		x.Lower = x.Lower[:5]
	}
	if !u.Settings.NoBadges {
		x.Badges, x.NextBadges = buildBadges(t, completedBy, x.UnitsDone, hours/60, x.Rewatches, x.Scored, owned, longestStreak)
	}
	return x
}

// buildBadges turns totals into earned badges and the next few to aim for.
func buildBadges(t core.MediaType, completedBy map[core.MediaType]int, units, hours, rewatches, scored, owned, streak int) (earned, next []badge) {
	type track struct {
		name, desc, icon string
		have             int
		steps            []int
		one              string // name for a step of 1 ("1 TV Show watched")
	}
	var tracks []track
	for _, ti := range core.Types {
		if t != "" && ti.Key != t {
			continue
		}
		n := completedBy[ti.Key]
		if n == 0 && t == "" {
			continue
		}
		tracks = append(tracks, track{"%d " + ti.Name + " " + doneWord(ti), "Finish %d " + ti.Name, ti.Icon, n, []int{1, 10, 25, 50, 100, 250, 500, 1000},
			"First " + ti.Singular + " " + doneWord(ti)})
	}
	unit := "episodes & chapters"
	if t != "" && t.Info().Unit != "" {
		unit = t.Info().Unit
	}
	tracks = append(tracks,
		track{"%d " + unit, "Get through %d " + unit, "layers", units, []int{100, 500, 1000, 5000, 10000, 25000}, ""},
		track{"%d hours", "Spend %d hours on what you track", "clock", hours, []int{24, 100, 250, 500, 1000, 2500, 5000}, ""},
		track{"Rewatcher ×%d", "Watch, read or play things again %d times", "refresh", rewatches, []int{1, 10, 50, 100}, ""},
		track{"Critic: %d scores", "Score %d titles", "star", scored, []int{10, 50, 100, 500, 1000}, ""},
	)
	if t == "" {
		tracks = append(tracks,
			track{"Collector: %d owned", "Own %d titles", "owned", owned, []int{10, 50, 100, 250, 500}, ""},
			track{"%d-day streak", "Track something %d days in a row", "flame", streak, []int{7, 30, 100, 365}, ""},
		)
	}
	for _, tr := range tracks {
		var best *badge
		for _, st := range tr.steps {
			b := badge{Name: fmt.Sprintf(tr.name, st), Desc: fmt.Sprintf(tr.desc, st), Icon: tr.icon, Have: tr.have, Need: st}
			if st == 1 && tr.one != "" {
				b.Name, b.Desc = tr.one, "Finish your first "+strings.ToLower(tr.one[len("First "):])
			}
			if tr.have >= st {
				b.Earned, b.Pct = true, 100
				best = &b
				continue
			}
			b.Pct = tr.have * 100 / st
			next = append(next, b)
			break
		}
		if best != nil {
			earned = append(earned, *best)
		}
	}
	sort.SliceStable(next, func(i, j int) bool { return next[i].Pct > next[j].Pct })
	if len(next) > 6 {
		next = next[:6]
	}
	return earned, next
}

func doneWord(ti core.TypeInfo) string {
	switch ti.ConsumeWord {
	case "read":
		return "read"
	case "play":
		return "played"
	case "listen":
		return "listened to"
	}
	return "watched"
}
