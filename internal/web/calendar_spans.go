package web

import (
	"fmt"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Calendar bars: each title you started and finished (or are still on) is a
// bar from its start date to its finish date, drawn across those days of the
// week, under the day numbers. Several titles at once stack in lanes.

type calSpan struct {
	EntryID  int64
	Title    string
	Type     core.MediaType
	Status   core.Status
	From, To string // the whole span, YYYY-MM-DD
	Col, End int    // grid columns inside one week (1-based, End exclusive)
	OpenL    bool   // continues from the week before
	OpenR    bool   // continues into the next week
	Ongoing  bool   // not finished yet
	Lane     int    // row inside the week (1-based)
	Note     string // "paused after", "rewatch 2", … (from the status history)
	Rewatch  bool   // a second (or later) time through
	Paused   bool   // ends where it was paused or dropped
}

// maxLanes is how many bars a week shows; the rest go in "+n more".
const maxLanes = 3

// calendarSpans returns the start → finish spans that touch [from, to).
func (s *Server) calendarSpans(userID int64, from, to string, t core.MediaType) []calSpan {
	today := time.Now().Format("2006-01-02")
	q := `SELECT e.id, m.title, m.type, e.status, substr(e.start_date,1,10), substr(e.end_date,1,10)
		FROM entries e JOIN media m ON m.id=e.media_id AND` + core.AgeOK + `
		WHERE e.user_id=? AND e.start_date<>'' AND substr(e.start_date,1,10) < ?`
	args := []any{userID, to}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	rows, err := s.Store.DB.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []calSpan
	for rows.Next() {
		var sp calSpan
		var st string
		if rows.Scan(&sp.EntryID, &sp.Title, &sp.Type, &st, &sp.From, &sp.To) != nil {
			continue
		}
		sp.Status = core.Status(st)
		if sp.To == "" || sp.To < sp.From {
			switch sp.Status {
			case core.Current, core.Repeating:
				sp.To, sp.Ongoing = today, true
			default:
				sp.To = sp.From // no finish date: just the day it started
			}
		}
		out = append(out, sp)
	}
	_ = rows.Close()
	var cut []calSpan
	for _, sp := range out {
		for _, part := range s.spanParts(sp, today) {
			if part.To >= from && part.From < to {
				cut = append(cut, part)
			}
		}
	}
	return cut
}

// spanParts cuts one title's bar where its status history says it was
// paused or dropped and taken up again, and adds a bar for each time
// through again (a rewatch / reread) after it was finished.
func (s *Server) spanParts(sp calSpan, today string) []calSpan {
	rows, err := s.Store.DB.Query(`SELECT day, detail FROM activity WHERE entry_id=? AND kind='status' AND day>=? ORDER BY day, id`, sp.EntryID, sp.From)
	if err != nil {
		return []calSpan{sp}
	}
	defer rows.Close()
	type ev struct{ day, st string }
	var evs []ev
	for rows.Next() {
		var e ev
		if rows.Scan(&e.day, &e.st) == nil {
			evs = append(evs, ev{substrDay(e.day), e.st})
		}
	}
	if len(evs) == 0 {
		return []calSpan{sp}
	}
	var parts []calSpan
	cur := sp
	cur.To, cur.Ongoing = "", false
	running, times := true, 1
	closeAt := func(day string, paused bool) {
		c := cur
		c.To, c.Paused = day, paused
		if c.To < c.From {
			c.To = c.From
		}
		parts = append(parts, c)
		running = false
	}
	for _, e := range evs {
		switch core.Status(e.st) {
		case core.Paused, core.Dropped:
			if running {
				closeAt(e.day, true)
			}
		case core.Completed:
			if running {
				closeAt(e.day, false)
			}
		case core.Current, core.Repeating:
			if !running {
				rewatch := core.Status(e.st) == core.Repeating || (len(parts) > 0 && !parts[len(parts)-1].Paused)
				cur = sp
				cur.From, cur.To, cur.Ongoing, cur.Paused = e.day, "", false, false
				if rewatch {
					times++
					cur.Rewatch, cur.Note = true, fmt.Sprintf("time %d through", times)
				} else {
					cur.Note = "taken up again"
				}
				running = true
			}
		}
	}
	if running {
		switch sp.Status {
		case core.Current, core.Repeating:
			cur.To, cur.Ongoing = today, true
		default:
			if len(parts) == 0 { // the history has no finish: keep the dates you set
				cur.To = sp.To
			} else {
				cur.To = maxStr(sp.To, cur.From)
			}
		}
		parts = append(parts, cur)
	}
	// the first part keeps your own start and finish when the history has fewer
	if len(parts) == 1 {
		return []calSpan{sp}
	}
	for i := range parts {
		if parts[i].Paused {
			parts[i].Note = strings.TrimSpace(parts[i].Note + " · paused")
		}
	}
	return parts
}

func substrDay(d string) string {
	if len(d) > 10 {
		return d[:10]
	}
	return d
}

// weekSpans cuts the spans to one week (starting on weekStart), sorted so
// longer bars come first.
func weekSpans(all []calSpan, weekStart time.Time) []calSpan {
	ws := weekStart.Format("2006-01-02")
	we := weekStart.AddDate(0, 0, 6).Format("2006-01-02")
	var out []calSpan
	for _, sp := range all {
		if sp.To < ws || sp.From > we {
			continue
		}
		c := sp
		f, _ := time.ParseInLocation("2006-01-02", maxStr(sp.From, ws), time.Local)
		l, _ := time.ParseInLocation("2006-01-02", minStr(sp.To, we), time.Local)
		c.Col = int(f.Sub(weekStart).Hours()/24+0.5) + 1
		c.End = int(l.Sub(weekStart).Hours()/24+0.5) + 2
		c.OpenL, c.OpenR = sp.From < ws, sp.To > we
		out = append(out, c)
	}
	// longest first, then by start, so the lanes pack neatly
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && (out[j].End-out[j].Col > out[j-1].End-out[j-1].Col); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	// each bar takes the first lane where it doesn't overlap another
	var lanes [][]calSpan
	for i := range out {
		l := 0
		for ; l < len(lanes); l++ {
			free := true
			for _, o := range lanes[l] {
				if out[i].Col < o.End && o.Col < out[i].End {
					free = false
					break
				}
			}
			if free {
				break
			}
		}
		if l == len(lanes) {
			lanes = append(lanes, nil)
		}
		lanes[l] = append(lanes[l], out[i])
		out[i].Lane = l + 1
	}
	return out
}

func maxStr(a, b string) string {
	if a > b {
		return a
	}
	return b
}

func minStr(a, b string) string {
	if a < b {
		return a
	}
	return b
}

// tookText says how long a title took, from its start and finish dates:
// "Took 3 weeks to watch", "Finished in a day".
// i18n: text
func tookText(start, end, word string) string {
	if len(start) < 10 || len(end) < 10 {
		return ""
	}
	a, err1 := time.Parse("2006-01-02", start[:10])
	b, err2 := time.Parse("2006-01-02", end[:10])
	if err1 != nil || err2 != nil || b.Before(a) {
		return ""
	}
	days := int(b.Sub(a).Hours()/24) + 1 // both days count
	switch word {
	case "":
		word = "finish"
	case "listen":
		word = "listen to"
	}
	var n string
	switch {
	case days == 1:
		return "Finished in a single day"
	case days < 14:
		n = fmt.Sprintf("%d days", days)
	case days < 60:
		n = fmt.Sprintf("%d weeks", (days+3)/7)
	case days < 730:
		n = fmt.Sprintf("%d months", (days+15)/30)
	default:
		n = fmt.Sprintf("%.1f years", float64(days)/365.25)
	}
	return "Took " + n + " to " + word
}
