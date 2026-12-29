package web

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"gotracker/internal/core"
)

// calWeek is one row of the month: its days and the start → finish bars.
type calWeek struct {
	Days  []calDay
	Spans []calSpan
	More  []string // titles of the bars left out (too many that week)
	Lanes int      // rows of bars under the day numbers
}

type calDay struct {
	Date    string
	Num     int
	InMonth bool
	Today   bool
	Events  []core.CalendarEvent
}

// calendarPage shows a month of episode air dates and release dates for
// everything you track (paused and dropped entries are left out).
func (s *Server) calendarPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	now := time.Now()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	if m, err := time.ParseInLocation("2006-01", r.URL.Query().Get("m"), time.Local); err == nil {
		month = m
	}
	// the grid starts on the user's first day of the week
	start := month
	for int(start.Weekday()) != u.Settings.WeekStart%7 {
		start = start.AddDate(0, 0, -1)
	}
	end := month.AddDate(0, 1, 0)
	for int(end.Weekday()) != u.Settings.WeekStart%7 {
		end = end.AddDate(0, 0, 1)
	}
	t := core.MediaType(r.URL.Query().Get("type"))
	events := s.Store.CalendarEvents(u.ID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	byDay := map[string][]core.CalendarEvent{}
	count := 0
	for _, ev := range events {
		if t != "" && ev.Type != t {
			continue
		}
		byDay[ev.Day] = append(byDay[ev.Day], ev)
		if ev.Day >= month.Format("2006-01-02") && ev.Day < month.AddDate(0, 1, 0).Format("2006-01-02") {
			count++
		}
	}
	today := now.Format("2006-01-02")
	showSpans := r.URL.Query().Get("spans") != "0"
	var spans []calSpan
	if showSpans {
		spans = s.calendarSpans(u.ID, start.Format("2006-01-02"), end.Format("2006-01-02"), t)
	}
	var weeks []calWeek
	for d := start; d.Before(end); d = d.AddDate(0, 0, 7) {
		var wk calWeek
		for i := 0; i < 7; i++ {
			day := d.AddDate(0, 0, i)
			k := day.Format("2006-01-02")
			wk.Days = append(wk.Days, calDay{Date: k, Num: day.Day(), InMonth: day.Month() == month.Month(), Today: k == today, Events: byDay[k]})
		}
		if showSpans {
			for _, sp := range weekSpans(spans, d) {
				if sp.Lane > maxLanes { // named in the "+n more" tooltip
					wk.More = append(wk.More, sp.Title)
					continue
				}
				wk.Spans = append(wk.Spans, sp)
				wk.Lanes = max(wk.Lanes, sp.Lane)
			}
		}
		weeks = append(weeks, wk)
	}
	// the bars in this month (for the heading)
	spanCount := 0
	ms, me := month.Format("2006-01-02"), month.AddDate(0, 1, 0).Format("2006-01-02")
	for _, sp := range spans {
		if sp.To >= ms && sp.From < me {
			spanCount++
		}
	}
	var names []string
	for i := 0; i < 7; i++ {
		names = append(names, time.Weekday((u.Settings.WeekStart + i) % 7).String()[:3])
	}
	// the agenda: from today on (or the whole month when looking at another one)
	from := month.Format("2006-01-02")
	if month.Year() == now.Year() && month.Month() == now.Month() {
		from = today
	}
	var agenda []calDay
	for d := month; d.Before(month.AddDate(0, 1, 0)); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		if k >= from && len(byDay[k]) > 0 {
			agenda = append(agenda, calDay{Date: k, Num: d.Day(), Today: k == today, Events: byDay[k]})
		}
	}
	s.render(w, "calendar", s.page(r, "Calendar", "calendar", map[string]any{
		"Month": month.Format("January 2006"), "Prev": month.AddDate(0, -1, 0).Format("2006-01"), "Next": month.AddDate(0, 1, 0).Format("2006-01"),
		"This": now.Format("2006-01"), "Weeks": weeks, "DayNames": names, "Count": count, "Agenda": agenda, "Filter": t, "M": month.Format("2006-01"), "Spans": showSpans, "SpanCount": spanCount,
	}))
}

// tagsPage explores genres and tags: every one in your library with how many
// entries have it, a search box, and the entries for the one you pick.
func (s *Server) tagsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	t := core.MediaType(q.Get("type"))
	if !t.Valid() {
		t = ""
	}
	all := s.Store.TagCounts(u.ID, t)
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))
	kind := q.Get("kind")
	if u.Settings.TagDesign == "" {
		s.tagsDesk(w, r, u, t, all)
		return
	}
	if name := strings.TrimSpace(q.Get("name")); name != "" && u.Settings.TagDesign == "a" {
		s.tagStage(w, r, u, t, kind, name)
		return
	}
	var shown []core.TagCount
	for _, c := range all {
		if kind != "" && c.Kind != kind {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(c.Name), search) {
			continue
		}
		shown = append(shown, c)
	}
	// most used first (the default) or A to Z; the biggest count sizes the pills
	order := q.Get("sort")
	if order == "name" {
		sort.SliceStable(shown, func(i, j int) bool { return strings.ToLower(shown[i].Name) < strings.ToLower(shown[j].Name) })
	} else {
		order = ""
		sort.SliceStable(shown, func(i, j int) bool { return shown[i].Count > shown[j].Count })
	}
	most := 0
	for _, c := range shown {
		most = max(most, c.Count)
	}
	data := map[string]any{"Tags": shown, "Total": len(all), "Query": q.Get("q"), "Kind": kind, "Filter": t, "Mine": s.myTags(u), "AutoPrune": u.Settings.AutoPruneTags, "Rules": u.Settings.AutoTags, "RuleFields": core.AutoTagFields, "Colors": u.Settings.TagColors,
		"Sort": order, "Most": most, "Libs": s.tagLibTabs(u), "AllCount": len(s.Store.TagCounts(u.ID, ""))}
	// the view: picture tiles for every tag (the default) or Basic (pills
	// only); picking one remembers it with the account
	view := u.Settings.TagsView
	if v := q.Get("view"); v == "basic" || v == "tiles" {
		if v == "tiles" {
			v = ""
		}
		if v != view {
			st := u.Settings
			st.TagsView = v
			_ = s.Store.SaveUserSettings(u.ID, st)
		}
		view = v
	}
	data["View"] = view
	if view == "" && q.Get("name") == "" {
		data["Tiles"] = s.tagTiles(u, t, shown)
	}
	if name := strings.TrimSpace(q.Get("name")); name != "" {
		f := core.EntryFilter{UserID: u.ID, Type: t, Sort: "title", Limit: 1000}
		if q.Get("kind") == "mine" {
			f.Tag = name
		} else {
			f.Genre = name
		}
		entries, total, _ := s.Store.ListEntries(f)
		// the LIKE match is loose ("Action" also finds "Action Comedy"): keep exact ones
		var exact []*core.Entry
		for _, e := range entries {
			if hasFold(e.Media.Genres, name) || hasFold(e.Media.Tags, name) || hasFold(e.Tags, name) {
				exact = append(exact, e)
			}
		}
		if len(exact) > 0 {
			entries, total = exact, len(exact)
		}
		byType := map[core.MediaType]int{}
		for _, e := range entries {
			byType[e.Media.Type]++
		}
		data["Name"], data["Entries"], data["Count"], data["ByType"], data["NameKind"] = name, entries, total, byType, q.Get("kind")
	}
	s.render(w, "tags", s.page(r, "Tags & genres", "tags", data))
}

func hasFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(strings.TrimSpace(x), s) {
			return true
		}
	}
	return false
}

// tagLibTab is one library tab on Tags & Genres, with how many tags it has.
type tagLibTab struct {
	Key  core.MediaType
	Name string
	N    int
	Icon string
}

// tagLibTabs lists the libraries that have tags or genres, like the Studios page.
func (s *Server) tagLibTabs(u *core.User) []tagLibTab {
	var out []tagLibTab
	for _, ti := range core.AllTypes() {
		n := len(s.Store.TagCounts(u.ID, ti.Key))
		if n > 0 {
			out = append(out, tagLibTab{ti.Key, ti.Name, n, ti.Icon})
		}
	}
	return out
}

// tagTile is one tag on the Tags & genres page's picture view: its name, an
// icon for a genre, and up to three of your best-scored covers that have it.
type tagTile struct {
	Name, Kind, Icon string
	Count            int
	Covers           []string
	URL              string // where it goes (the Tags page makes its own)
}

// tagTilesMax keeps the picture view quick on big libraries; Basic lists the rest.
const tagTilesMax = 240

// tagTiles makes the tiles for the tags shown, from one pass over the library
// (best scores first) rather than a query per tag.
func (s *Server) tagTiles(u *core.User, t core.MediaType, shown []core.TagCount) []tagTile {
	key := func(kind, name string) string { return kind + "\x00" + strings.ToLower(name) }
	want := map[string]int{}
	tiles := make([]tagTile, 0, min(len(shown), tagTilesMax))
	for _, c := range shown {
		if len(tiles) >= tagTilesMax {
			break
		}
		want[key(c.Kind, c.Name)] = len(tiles)
		icon := ""
		if c.Kind == "genre" {
			icon = genreIcon(c.Name)
		}
		tiles = append(tiles, tagTile{Name: c.Name, Kind: c.Kind, Icon: icon, Count: c.Count})
	}
	if len(tiles) == 0 {
		return nil
	}
	es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Sort: "score", Desc: true, NoAdult: !u.Settings.ShowAdult, NoHidden: true})
	add := func(kind string, names []string, cv string) {
		for _, n := range names {
			if i, ok := want[key(kind, n)]; ok && len(tiles[i].Covers) < 3 {
				tiles[i].Covers = append(tiles[i].Covers, cv)
			}
		}
	}
	for _, e := range es {
		cv := e.Cover()
		if cv == "" {
			continue
		}
		add("genre", e.Media.Genres, cv)
		add("tag", e.Media.Tags, cv)
		add("mine", e.Tags, cv)
	}
	return tiles
}
