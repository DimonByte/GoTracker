package web

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// ---------- watch order ----------

// woItem is one title in a watch order on the entry page.
type woItem struct {
	ID       int64
	Title    string
	Cover    string
	Year     int
	Status   string // label
	Done     bool   // completed
	Started  bool   // some progress
	Here     bool   // the title this page is for
	Next     bool   // the first one not finished, in story order
	Progress string // "4 / 12 ep"
}

// watchOrderView is the Watch order panel: your order (story order) and the
// order the titles came out in.
type watchOrderView struct {
	ID      int64
	Name    string
	Word    string // "Watch order", "Read order"…
	Story   []woItem
	Release []woItem
	Done    int
}

func (s *Server) watchOrderView(u *core.User, e *core.Entry) *watchOrderView {
	w := s.Store.WatchOrderFor(u.ID, e.ID)
	if w == nil {
		return nil
	}
	v := &watchOrderView{ID: w.ID, Name: w.Name}
	dates := map[int64]string{}
	var types []core.MediaType
	next := false
	for _, id := range w.Items {
		o, err := s.Store.GetEntry(u.ID, id)
		if err != nil {
			continue
		}
		it := woItem{ID: o.ID, Title: u.Settings.DisplayTitle(o.Media), Cover: o.Cover(), Year: o.Media.Year,
			Status: o.Status.Label(o.Media.Type), Done: o.Status == core.Completed, Started: o.Progress > 0, Here: o.ID == e.ID}
		if ti := o.Media.Type.Info(); ti.Unit != "" && o.Status != core.Completed {
			it.Progress = fmt.Sprintf("%d", o.Progress)
			if o.Media.TotalUnits > 0 {
				it.Progress += fmt.Sprintf(" / %d", o.Media.TotalUnits)
			}
			it.Progress += " " + ti.UnitShort
		}
		if !it.Done && !next {
			it.Next, next = true, true
		}
		if it.Done {
			v.Done++
		}
		d := o.Media.ReleaseDate
		if d == "" && o.Media.Year > 0 {
			d = fmt.Sprintf("%04d", o.Media.Year)
		}
		if d == "" {
			d = "9999"
		}
		dates[o.ID] = d
		types = append(types, o.Media.Type)
		v.Story = append(v.Story, it)
	}
	if len(v.Story) < 2 {
		return nil
	}
	v.Word = orderWord(types)
	v.Release = append([]woItem(nil), v.Story...)
	sort.SliceStable(v.Release, func(i, j int) bool { return dates[v.Release[i].ID] < dates[v.Release[j].ID] })
	return v
}

// watchOrderSuggest: titles in your library that look like the same
// franchise (same series, or the title starts the same way), to start an order.
func (s *Server) watchOrderSuggest(u *core.User, e *core.Entry) []titleHit {
	words := strings.Fields(e.Media.Title)
	if len(words) == 0 {
		return nil
	}
	stem := words[0]
	if len(words) > 1 && len([]rune(stem)) < 4 {
		stem += " " + words[1]
	}
	stem = strings.TrimRight(stem, ":,-")
	if len([]rune(stem)) < 3 {
		return nil
	}
	es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Query: stem, Limit: 30, Sort: "title", NoAdult: !u.Settings.ShowAdult})
	series := e.Media.Extra["series"]
	var out []titleHit
	for _, o := range es {
		if o.ID == e.ID {
			continue
		}
		same := series != "" && o.Media.Extra["series"] == series ||
			strings.HasPrefix(strings.ToLower(o.Media.Title), strings.ToLower(stem))
		if !same {
			continue
		}
		sub := o.Media.Type.Info().Singular
		if o.Media.Year > 0 {
			sub += fmt.Sprintf(" · %d", o.Media.Year)
		}
		title := u.Settings.DisplayTitle(o.Media)
		if strings.EqualFold(title, u.Settings.DisplayTitle(e.Media)) || o.Media.Type != e.Media.Type {
			// the manga or novel of the same name would read as this very page otherwise
			title += " (" + o.Media.Type.Info().Singular + ")"
		}
		out = append(out, titleHit{ID: o.ID, Title: title, Sub: sub})
		if len(out) == 12 {
			break
		}
	}
	return out
}

// watchOrderSave: POST /watch-orders — id (0 = new), name, items (ids in
// story order, comma separated); "delete" removes it. Answers JSON for the
// page's script, or goes back to the entry.
func (s *Server) watchOrderSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	// back to the entry page it came from: rebuilt from the number, so it can't
	// point anywhere else
	back := "/"
	if r.FormValue("back") == "/watch-orders" {
		back = "/watch-orders"
	}
	if n, err := strconv.ParseInt(strings.TrimPrefix(r.FormValue("back"), "/entry/"), 10, 64); err == nil && n > 0 && strings.HasPrefix(r.FormValue("back"), "/entry/") {
		back = "/entry/" + strconv.FormatInt(n, 10)
	}
	if r.FormValue("delete") != "" {
		_ = s.Store.DeleteWatchOrder(u.ID, id)
		if wantsJSON(r) {
			writeJSON(w, 200, map[string]any{"ok": true})
			return
		}
		http.Redirect(w, r, back+"#watch-order", http.StatusSeeOther)
		return
	}
	var items []int64
	for _, p := range strings.Split(r.FormValue("items"), ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && n > 0 {
			items = append(items, n)
		}
		if len(items) >= 200 {
			break
		}
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	nid, err := s.Store.SaveWatchOrder(u.ID, core.WatchOrder{ID: id, Name: name, Items: items})
	if wantsJSON(r) {
		if err != nil {
			writeJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "id": nid})
		return
	}
	_ = err
	http.Redirect(w, r, back+"#watch-order", http.StatusSeeOther)
}

// ---------- finish by ----------

// finishBy is "at your pace you'll finish on…", plus what's left for the
// page's own "finish by a date" sum.
type finishBy struct {
	Left    int     // episodes / chapters left
	Unit    string  // "episodes"
	Pace    float64 // per day, over the last 60 days
	PaceTxt string  // "1.5 episodes a day" / "about 3 a week"
	ETA     string  // YYYY-MM-DD
	Days    int
	Minutes int // per unit, for the time per day
}

func finishByFor(e *core.Entry, acts []core.Activity, now time.Time) *finishBy {
	ti := e.Media.Type.Info()
	if ti.Unit == "" || e.Media.TotalUnits <= e.Progress || e.Status == core.Completed || e.Status == core.Dropped {
		return nil
	}
	f := &finishBy{Left: e.Media.TotalUnits - e.Progress, Unit: strings.ToLower(ti.Unit), Minutes: e.Media.Runtime}
	from := now.AddDate(0, 0, -60).Format("2006-01-02")
	sum, first := 0, ""
	for _, a := range acts {
		if a.Kind != "progress" || a.Amount <= 0 || len(a.Day) < 10 || a.Day[:10] < from {
			continue
		}
		sum += a.Amount
		if first == "" || a.Day[:10] < first {
			first = a.Day[:10]
		}
	}
	if sum == 0 {
		return f
	}
	start, _ := time.ParseInLocation("2006-01-02", first, now.Location())
	span := math.Max(14, math.Ceil(now.Sub(start).Hours()/24)+1)
	f.Pace = float64(sum) / span
	f.Days = int(math.Ceil(float64(f.Left) / f.Pace))
	f.ETA = now.AddDate(0, 0, f.Days).Format("2006-01-02")
	one := strings.TrimSuffix(f.Unit, "s")
	switch {
	case f.Pace >= 1:
		f.PaceTxt = fmt.Sprintf("%.1f %s a day", f.Pace, f.Unit)
		f.PaceTxt = strings.Replace(f.PaceTxt, ".0 ", " ", 1)
	default:
		n := int(math.Round(f.Pace * 7))
		if n <= 1 {
			f.PaceTxt = "about one " + one + " a week"
		} else {
			f.PaceTxt = fmt.Sprintf("about %d %s a week", n, f.Unit)
		}
	}
	return f
}

// ---------- your history with this title ----------

// histItem is one moment in "Your history with this title".
type histItem struct {
	Day  string
	Text string
	Kind string // add | start | finish | score | note | episode | other
	Href string // a note: the player at that moment
}

// scorePoint is one step of the score-over-time line.
type scorePoint struct {
	Day   string
	Score float64
	Label string
}

type entryHistory struct {
	Items  []histItem
	Points []scorePoint
	Line   string // SVG polyline points in a 300 × 60 box ("" = fewer than two scores)
}

func (s *Server) entryHistory(u *core.User, e *core.Entry, acts []core.Activity, rs core.RatingSystem) *entryHistory {
	h := &entryHistory{}
	add := func(day, text, kind, href string) {
		if len(day) >= 10 {
			h.Items = append(h.Items, histItem{day[:10], text, kind, href})
		}
	}
	add(e.CreatedAt, "Added to your library", "add", "")
	if e.StartDate != "" {
		add(e.StartDate, "Started", "start", "")
	}
	if e.EndDate != "" {
		add(e.EndDate, "Finished", "finish", "")
	}
	for _, rw := range s.Store.Rewatches(u.ID, e.ID) {
		if rw.Started != "" {
			add(rw.Started, "Started again ("+ordinalWord(rw.Cycle)+" time)", "start", "")
		}
		if rw.Finished != "" && rw.Finished != "stopped" {
			t := "Finished again (" + ordinalWord(rw.Cycle) + " time)"
			if rw.Score != nil {
				t += ", scored " + rs.FormatShort(*rw.Score)
			}
			add(rw.Finished, t, "finish", "")
		}
	}
	for i := len(acts) - 1; i >= 0; i-- { // oldest first
		a := acts[i]
		switch a.Kind {
		case "score":
			v, err := strconv.ParseFloat(a.Detail, 64)
			if err != nil {
				continue
			}
			lbl := rs.FormatShort(v)
			add(a.Day, "Scored "+lbl, "score", "")
			if len(a.Day) >= 10 {
				h.Points = append(h.Points, scorePoint{a.Day[:10], v, lbl})
			}
		case "status":
			switch core.Status(a.Detail) {
			case core.Paused, core.Dropped:
				add(a.Day, core.Status(a.Detail).Label(e.Media.Type), "other", "")
			}
		}
	}
	ti := e.Media.Type.Info()
	one := strings.TrimSuffix(strings.ToLower(ti.Unit), "s")
	for ep, r := range s.Store.EpisodeRatings(u.ID, e.ID) {
		if r.Note == "" && r.Score == nil {
			continue
		}
		t := fmt.Sprintf("%s %d", strings.ToUpper(one[:min(1, len(one))])+one[min(1, len(one)):], ep)
		if r.Score != nil {
			t += ": " + rs.FormatShort(*r.Score)
		}
		if r.Note != "" {
			t += " — " + r.Note
		}
		add(r.RatedAt, t, "episode", "")
	}
	if shots, err := s.Store.ListShots(core.ShotFilter{UserID: u.ID, EntryID: e.ID, Markers: true, Limit: 200}); err == nil {
		var notes []*core.Shot
		for _, sh := range shots {
			if sh.Title == "Note" && sh.Description != "" {
				notes = append(notes, sh)
			}
		}
		for _, v := range s.shotViews(u, notes) {
			add(v.CreatedAt, "Note at "+v.When+": "+v.Description, "note", v.Play)
		}
	}
	if len(h.Items) <= 1 {
		return nil
	}
	sort.SliceStable(h.Items, func(i, j int) bool { return h.Items[i].Day < h.Items[j].Day })
	if n := len(h.Points); n >= 2 {
		var b strings.Builder
		for i, p := range h.Points {
			x := float64(i) / float64(n-1) * 300
			y := 56 - p.Score/100*52
			fmt.Fprintf(&b, "%.1f,%.1f ", x, y)
		}
		h.Line = strings.TrimSpace(b.String())
	}
	return h
}

func ordinalWord(n int) string {
	switch n {
	case 2:
		return "2nd"
	case 3:
		return "3rd"
	}
	return fmt.Sprintf("%dth", n)
}
