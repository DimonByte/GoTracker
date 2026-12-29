package web

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"gotracker/internal/core"
)

// entryDay is one square of an entry's own activity calendar.
type entryDay struct {
	Day    string
	Level  int // 0 none, 1-4 like the main heatmap
	Tip    string
	Future bool
}

// entryCalendar is the per-entry activity grid on the Statistics tab.
type entryCalendar struct {
	Weeks      [][]entryDay
	Months     []string
	Milestones []milestone
	From, To   string
}

type milestone struct {
	Day  string
	Text string
	Kind string // start | finish | progress | other
}

// describeActivity turns a logged activity into words, e.g. "Finished episode 4".
// i18n: text
func describeActivity(a core.Activity, ti core.TypeInfo, total int) (string, string) {
	unit := strings.ToLower(ti.Unit)
	one := strings.TrimSuffix(unit, "s")
	if one == "" {
		one = "part"
	}
	switch a.Kind {
	case "progress":
		var from, to int
		_, _ = fmt.Sscanf(a.Detail, "%d → %d", &from, &to)
		if a.Amount < 0 {
			return fmt.Sprintf("Progress set back to %s %d", one, to), "other"
		}
		if to > 0 && a.Amount > 1 && from+1 < to {
			return fmt.Sprintf("Finished %ss %d–%d", one, from+1, to), "progress"
		}
		if to > 0 {
			if total > 0 && to >= total {
				return fmt.Sprintf("Finished %s %d (the last one)", one, to), "progress"
			}
			return fmt.Sprintf("Finished %s %d", one, to), "progress"
		}
		return fmt.Sprintf("+%d %s", a.Amount, ti.UnitShort), "progress"
	case "status":
		switch core.Status(a.Detail) {
		case core.Completed:
			if total > 1 && ti.Unit != "" {
				return fmt.Sprintf("Completed — all %d %s", total, unit), "finish"
			}
			return "Completed", "finish"
		case core.Current:
			return "Started " + strings.ToLower(core.Current.Label(ti.Key)), "start"
		case core.Repeating:
			return "Started again", "start"
		default:
			return "Status → " + core.Status(a.Detail).Label(ti.Key), "other"
		}
	case "add":
		switch core.Status(a.Detail) {
		case core.Current, core.Repeating:
			return "Added and started", "start"
		case core.Completed:
			return "Added as completed", "finish"
		}
		return "Added to the library", "other"
	case "score":
		return "Scored " + a.Detail, "other"
	case "playtime":
		return "+" + core.FormatMinutes(a.Minutes) + " played", "progress"
	case "import":
		return "Imported", "other"
	}
	if a.Detail != "" {
		return strings.Title(a.Kind) + " " + a.Detail, "other" //nolint:staticcheck
	}
	return strings.Title(a.Kind), "other" //nolint:staticcheck
}

// buildEntryCalendar lays an entry's activity out as week columns, from its first
// activity to its last (at most a year), with a description per day.
func buildEntryCalendar(acts []core.Activity, m *core.Media, weekStart int) *entryCalendar {
	if len(acts) == 0 {
		return nil
	}
	ti := m.Type.Info()
	byDay := map[string][]string{}
	weight := map[string]int{}
	var days []string
	cal := &entryCalendar{}
	sorted := append([]core.Activity(nil), acts...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Day != sorted[j].Day {
			return sorted[i].Day < sorted[j].Day
		}
		return sorted[i].ID < sorted[j].ID
	})
	for _, a := range sorted {
		if len(a.Day) < 10 {
			continue
		}
		d := a.Day[:10]
		txt, kind := describeActivity(a, ti, m.TotalUnits)
		if _, ok := byDay[d]; !ok {
			days = append(days, d)
		}
		byDay[d] = append(byDay[d], txt)
		w := 1
		if a.Kind == "progress" && a.Amount > 1 {
			w = a.Amount
		}
		weight[d] += w
		if kind == "start" || kind == "finish" {
			cal.Milestones = append(cal.Milestones, milestone{d, txt, kind})
		}
	}
	if len(days) == 0 {
		return nil
	}
	first, _ := time.Parse("2006-01-02", days[0])
	last, _ := time.Parse("2006-01-02", days[len(days)-1])
	if last.Sub(first) > 371*24*time.Hour {
		first = last.AddDate(0, 0, -364)
	}
	// a little breathing room on both sides, at least ~3 months shown
	start := first.AddDate(0, 0, -7)
	end := last.AddDate(0, 0, 7)
	if end.Sub(start) < 13*7*24*time.Hour {
		end = start.AddDate(0, 0, 13*7)
	}
	for int(start.Weekday()) != weekStart {
		start = start.AddDate(0, 0, -1)
	}
	cal.From, cal.To = first.Format("2006-01-02"), last.Format("2006-01-02")
	today := time.Now().Format("2006-01-02")
	var week []entryDay
	lastMonth := ""
	for d := start; !d.After(end) || len(week) > 0; d = d.AddDate(0, 0, 1) {
		ds := d.Format("2006-01-02")
		if len(week) == 0 {
			label := ""
			if mo := d.Format("Jan"); mo != lastMonth {
				label, lastMonth = mo, mo
			}
			cal.Months = append(cal.Months, label)
		}
		ed := entryDay{Day: ds, Future: ds > today}
		if txts := byDay[ds]; len(txts) > 0 {
			ed.Tip = d.Format("Mon 2 Jan 2006") + ": " + strings.Join(txts, " · ")
			switch w := weight[ds]; {
			case w >= 6:
				ed.Level = 4
			case w >= 3:
				ed.Level = 3
			case w == 2:
				ed.Level = 2
			default:
				ed.Level = 1
			}
		} else {
			ed.Tip = d.Format("Mon 2 Jan 2006")
		}
		week = append(week, ed)
		if len(week) == 7 {
			cal.Weeks = append(cal.Weeks, week)
			week = nil
			if d.After(end) {
				break
			}
		}
	}
	// month labels need ~3 columns of room
	lastCol := -10
	for i, l := range cal.Months {
		if l == "" {
			continue
		}
		if i-lastCol < 3 {
			cal.Months[i] = ""
			continue
		}
		lastCol = i
	}
	return cal
}
