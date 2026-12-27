package web

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	apis "gotracker/internal/apis"
	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// ---------- home ----------

type homeSection struct {
	Key     string
	Type    core.MediaType
	Name    string
	Entries []*core.Entry
	Weeks   [][]core.HeatDay
	Stats   *core.Stats
	Acts    []core.Activity
	Counts  map[core.MediaType]int
	Pics    map[core.MediaType]string // Library by type: a picture from each library
	Feat    []featItem
	Width   string // "" full, "twothird", "half", "third"
	Off     bool   // hidden (only drawn while customizing)
	Empty   bool   // nothing to show yet (only drawn while customizing)
	More    string // "All →" link (smart lists)
	SmartID int64
	Goals   []core.Goal
	Years   []dayYear    // On this day: earlier years, newest first
	TRows   []theatreRow // Theatre: rows of titles
	Bars    []statusBars // Status bars: one card per library
	WOs     []woProgress // Watch orders under way
}

// statusBars is one library's card in the home page's Status bars.
type statusBars struct {
	Type      core.MediaType
	Days      float64
	Mean      float64
	Total     int
	Rewatched int
	Units     int
	Rows      []statusBar
}

type statusBar struct {
	Key, Label string
	Color      template.CSS
	N          int
	Pct        float64
}

// dayYear is one earlier year in the home page's On this day.
type dayYear struct {
	Label string // "1 year ago", "3 years ago"
	Year  int
	Acts  []core.Activity
}

// onThisDay groups activity from this date in earlier years by year.
func onThisDay(acts []core.Activity, now time.Time) []dayYear {
	var out []dayYear
	for _, a := range acts {
		y, _ := strconv.Atoi(a.Day[:4])
		if len(out) == 0 || out[len(out)-1].Year != y {
			ago := now.Year() - y
			label := fmt.Sprintf("%d years ago", ago)
			if ago == 1 {
				label = "1 year ago"
			}
			out = append(out, dayYear{Label: label, Year: y})
		}
		if g := &out[len(out)-1]; len(g.Acts) < 8 {
			g.Acts = append(g.Acts, a)
		}
	}
	return out
}

func (s *Server) homePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	noAdult := !u.Settings.ShowAdult
	var secs []homeSection
	// while customizing, every section is drawn (hidden ones dimmed) so it
	// can be placed and switched on where it is
	customize := r.URL.Query().Get("customize") == "1"
	for _, h := range u.Settings.Home {
		if !h.Enabled && !customize {
			continue
		}
		if _, ok := core.HomeWidths[h.Width]; !ok {
			h.Width = ""
		}
		sec := homeSection{Key: h.Key, Name: core.HomeSectionNames[h.Key], Type: h.Type, Width: h.Width, Off: !h.Enabled}
		if h.Title != "" {
			sec.Name = h.Title
		}
		limit := h.Limit
		if limit <= 0 {
			limit = 18
		}
		f := core.EntryFilter{UserID: u.ID, Limit: limit, NoAdult: noAdult, NoHidden: true, Desc: true, Type: h.Type}
		switch h.Key {
		case "featured":
			// titles of the chosen library that have a background picture:
			// random, or what to watch next, rewatch, a classic… (Customize home)
			if h.Limit <= 0 {
				limit = 8
			}
			sec.Feat = s.featuredEntries(u, h.Type, h.Mode, limit, h.No18)
			for _, it := range sec.Feat {
				sec.Entries = append(sec.Entries, it.E)
			}
			if sec.Name == core.HomeSectionNames["featured"] {
				sec.Name = ""
			}
		case "nextup":
			// what you're watching or reading, with the next episode / chapter
			list := []*core.Entry{}
			for _, st := range []core.Status{core.Current, core.Repeating} {
				f.Status, f.Sort = st, "updated"
				es, _, _ := s.Store.ListEntries(f)
				for _, e := range es {
					if e.Media.Type.Info().Unit != "" && (e.Media.TotalUnits == 0 || e.Progress < e.Media.TotalUnits) {
						list = append(list, e)
					}
				}
			}
			sort.SliceStable(list, func(i, j int) bool { return list[i].UpdatedAt > list[j].UpdatedAt })
			list = onThisComputer(list)
			if len(list) > min(limit, 12) {
				list = list[:min(limit, 12)]
			}
			sec.Entries = list
		case "continue":
			list := []*core.Entry{}
			for _, st := range []core.Status{core.Current, core.Repeating} {
				f.Status, f.Sort = st, "updated"
				e, _, _ := s.Store.ListEntries(f)
				list = append(list, e...)
			}
			sort.SliceStable(list, func(i, j int) bool { return list[i].UpdatedAt > list[j].UpdatedAt })
			list = onThisComputer(list)
			if len(list) > limit {
				list = list[:limit]
			}
			sec.Entries = list
		case "upcoming":
			sec.Entries = s.Store.UpcomingEntries(u.ID, 12)
		case "heatmap":
			sec.Weeks = s.Store.Heatmap(u.ID, h.Type, 365, u.Settings.WeekStart)
		case "summary":
			st := s.Store.ComputeStats(u.ID, h.Type)
			sec.Stats = &st
		case "recent":
			f.Sort = "updated"
			sec.Entries, _, _ = s.Store.ListEntries(f)
		case "added":
			f.Sort = "added"
			sec.Entries, _, _ = s.Store.ListEntries(f)
		case "planned":
			f.Status, f.Sort = core.Planned, "added"
			sec.Entries, _, _ = s.Store.ListEntries(f)
		case "favorites":
			f.Favorite, f.Sort = true, "score"
			sec.Entries, _, _ = s.Store.ListEntries(f)
		case "owned":
			f.Owned, f.Status, f.Sort = true, core.Planned, "added"
			sec.Entries, _, _ = s.Store.ListEntries(f)
		case "activity":
			sec.Acts = s.Store.ListActivity(u.ID, 0, 15)
		case "typecounts":
			sec.Counts, sec.Pics = s.Store.TypeCounts(u.ID), s.libraryPictures(u)
		case "statusbars":
			counts, reps, customs := s.Store.TypeCounts(u.ID), s.Store.RepeatTotals(u.ID), s.Store.CustomStatusCounts(u.ID)
			order := statusBarOrder(u.Settings)
			for _, ti := range core.AllTypes() {
				t := ti.Key
				if counts[t] == 0 || (h.Type != "" && t != h.Type) {
					continue
				}
				st := s.Store.ComputeStats(u.ID, t)
				b := statusBars{Type: t, Days: float64(st.TotalMinutes) / 1440, Mean: st.MeanScore, Total: st.TotalEntries, Rewatched: reps[t], Units: st.UnitsTotal}
				// a custom status's entries are counted there, not in the status it lives in
				n := map[string]int{}
				for x, c := range st.ByStatus {
					n[string(x)] = c
				}
				for k, c := range customs[t] {
					base, _, _ := strings.Cut(k, ":")
					n[k] += c
					n[base] -= c
				}
				for _, k := range order {
					if n[k] > 0 && st.TotalEntries > 0 {
						l, c := statusBarLabel(u.Settings, k, t)
						b.Rows = append(b.Rows, statusBar{Key: k, Label: l, Color: safeColor(c), N: n[k], Pct: float64(n[k]) * 100 / float64(st.TotalEntries)})
					}
				}
				sec.Bars = append(sec.Bars, b)
			}
		case "watchorder":
			sec.WOs = s.woProgressList(u)
		case "onthisday":
			sec.Years = onThisDay(s.Store.ActivityOnThisDay(u.ID, time.Now()), time.Now())
		case "theatre":
			// the library pages' Theatre rows, from every library (or the one picked);
			// the Featured banner above is the big picture, so no hero here
			tf := core.EntryFilter{UserID: u.ID, NoAdult: noAdult, NoHidden: true, Desc: true, Type: h.Type, Sort: "updated", Limit: 600}
			es, _, _ := s.Store.ListEntries(tf)
			_, sec.TRows = theatreRows(es, false)
			rows := h.Limit
			if rows <= 0 {
				rows = 6
			}
			if len(sec.TRows) > rows {
				sec.TRows = sec.TRows[:rows]
			}
		}
		empty := sec.Entries == nil && sec.Weeks == nil && sec.Stats == nil && sec.Acts == nil && sec.Counts == nil && sec.Years == nil
		switch h.Key {
		case "featured", "nextup", "continue", "upcoming", "recent", "added", "planned", "favorites", "owned":
			empty = empty || len(sec.Entries) == 0
		case "activity":
			empty = empty || len(sec.Acts) == 0
		case "theatre":
			empty = len(sec.TRows) == 0
		case "statusbars":
			empty = len(sec.Bars) == 0
		case "watchorder":
			empty = len(sec.WOs) == 0
		}
		if empty {
			if !customize {
				continue
			}
			sec.Empty = true
			if sec.Name == "" {
				sec.Name = core.HomeSectionNames[h.Key]
			}
		}
		secs = append(secs, sec)
	}
	// Continue leaves out what Next up already shows (they were the same titles twice)
	inNext := map[int64]bool{}
	for _, sec := range secs {
		if sec.Key == "nextup" && !sec.Off {
			for _, e := range sec.Entries {
				inNext[e.ID] = true
			}
		}
	}
	if len(inNext) > 0 {
		kept := secs[:0]
		for _, sec := range secs {
			if sec.Key == "continue" {
				var rest []*core.Entry
				for _, e := range sec.Entries {
					if !inNext[e.ID] {
						rest = append(rest, e)
					}
				}
				sec.Entries = rest
				if len(rest) == 0 {
					if !customize {
						continue
					}
					sec.Empty = true
				}
			}
			kept = append(kept, sec)
		}
		secs = kept
	}
	// goals first, then the pinned smart lists after the chosen sections
	if !customize {
		if gs := s.Store.Goals(u.ID); len(gs) > 0 {
			for i := range gs {
				s.Store.GoalProgress(u.ID, &gs[i])
			}
			secs = append([]homeSection{{Key: "goals", Name: "Goals", Goals: gs, More: "/goals"}}, secs...)
		}
		for _, l := range s.Store.SmartLists(u.ID) {
			if !l.Pinned {
				continue
			}
			if es, _ := s.smartEntries(r, u, l, 18); len(es) > 0 {
				secs = append(secs, homeSection{Key: "smart", Name: l.Name, Entries: es, More: l.URL, SmartID: l.ID})
			}
		}
	}
	total := 0
	for _, n := range s.Store.TypeCounts(u.ID) {
		total += n
	}
	s.render(w, "home", s.page(r, "Home", "home", map[string]any{"Sections": secs, "Total": total, "Customize": customize,
		"Layout": u.Settings.Home, "Names": core.HomeSectionNames, "Hints": core.HomeSectionHints, "Modes": core.FeaturedModes,
		"Bg": s.homeBackground(u)}))
}

// ---------- library ----------

type favTab struct {
	Key, Label, Icon, Href string
	N                      int
	On                     bool
}

type favCount struct {
	Name, Href string
	N          int
}

// hiddenTab: one library's tab on the Hidden page
type hiddenTab struct {
	Key, Name, Icon string
	N               int
}

type libData struct {
	// the filters a link on an entry's Details opened this page with, each
	// with the address without it
	Picked []filterChip
	// the Theatre view: rows instead of the grid (theatre.go)
	TheatreHero *theatreItem
	TheatreRows []theatreRow
	HiddenTabs  []hiddenTab
	HiddenAll   int
	// playable first: how many titles on this page come before "Not playable"
	// (LocalSplit), and whether the "Playable on this computer" label starts the page
	LocalSplit   int
	HasSplit     bool
	LocalTop     bool
	Playable     bool // the "Playable first" switch is on
	FavTabs      []favTab
	FavPane      string         // characters | staff | studios | tags | genres: that instead of the titles
	FavCount     []favCount     // studios, tags or genres of your favourite titles
	Physical     map[int64]bool // entries with a physical copy (their owned badge is green)
	Entries      []*core.Entry
	Total        int
	Counts       map[string]int
	Status       string
	Sort         string
	Desc         bool
	View         string
	Query        string
	Genre        string
	Genres       []string
	HasGames     bool // a library of games: installed filter, disk space
	Disk         map[int64]core.DiskSize
	Stores       []core.NameCount // games: which shop the copies are from
	Platforms    []core.NameCount
	Page         int
	Pages        int
	Per          string // entries per page: 25, 50, 100 or all
	Tabs         []libTab
	Grade        string // a friendly label for the mean score
	BaseURL      string
	Heading      string
	ShowType     bool
	List         *core.List
	Adv          map[string]string // advanced filter values (for the form)
	AdvOn        bool
	FollowStudio string // the studio filter, for the Follow button
	Following    bool
	Banner       string
	Banners      []string   // backgrounds to fade between (Settings → Appearance → Library banner)
	Feat         []featItem // the Featured banner at the top (Settings → Appearance → Library banner)
	Custom       string     // custom status filter
	Lists        []core.List
	Chips        []filterChip // smart lists of this library, as quick filters
	Inventory    []*core.InventoryItem
	Totals       map[string]float64
	Owned        *ownedView // Owned & inventory: titles or copies, and the local-files filter
	People       []core.FavPerson
	Keep         template.URL // "&view=…&sort=…" carried over by the status tabs
	Kind         string       // Anime only: "shows" or "movies" (Settings → Appearance puts both in the menu)
	Hidden       bool         // the Hidden page
	Similar      *simPage     // "Find similar": the options and why each matched
	Mean         float64      // mean score 0-100 (0 = nothing scored)
	MeanN        int
	TypeTabs     []libTab   // Owned & inventory: one tab per library
	StrayEnd     int        // entries with a finish date that aren't completed
	DefaultTab   string     // the tab this page opens on when no tab is chosen ("" = All)
	Grouped      bool       // favourites: grouped
	FavGroups    []favGroup // favourites: one group per library / kind of person
	Path         string     // this page's path (the default tab is kept per page)
}

func (s *Server) libraryFilter(r *http.Request, u *core.User) (core.EntryFilter, *libData) {
	q := r.URL.Query()
	d := &libData{Status: q.Get("status"), Sort: q.Get("sort"), View: q.Get("view"), Query: q.Get("q"), Genre: q.Get("genre"), Path: r.URL.Path}
	// the default tab: opening a library without choosing a tab shows the one
	// the user picked (the pin next to the tabs)
	d.DefaultTab = u.Settings.DefaultTabs[r.URL.Path]
	if st := strings.TrimSpace(q.Get("studio")); st != "" {
		d.FollowStudio, d.Following = st, s.Store.IsFollowing(u.ID, "studio", st)
	}
	// a studio, person, tag or "similar" link shows everything that matches,
	// whatever tab the page normally opens on
	filtered := q.Has("similar") || q.Has("hidden")
	for _, k := range []string{"studio", "person", "tag", "genre", "q", "season", "country", "age_only"} {
		filtered = filtered || q.Get(k) != ""
	}
	if !q.Has("status") && d.DefaultTab != "" && !filtered {
		d.Status = d.DefaultTab
	}
	if d.Status == "all" {
		d.Status = ""
	}
	// the view sticks: remember the last one chosen for this page, and carry
	// view/sort/filters over when switching status tabs
	viewKey := r.URL.Path
	if d.View != "" {
		if u.Settings.ViewByType[viewKey] != d.View {
			st := u.Settings
			m := map[string]string{}
			for k, v := range st.ViewByType {
				m[k] = v
			}
			m[viewKey] = d.View
			st.ViewByType = m
			_ = s.Store.SaveUserSettings(u.ID, st)
			u.Settings = st
		}
	} else if v := u.Settings.ViewByType[viewKey]; v != "" {
		d.View = v
	}
	if d.View == "" {
		d.View = u.Settings.DefaultView
	}
	// the sort sticks the same way
	dir := q.Get("dir")
	if d.Sort != "" {
		if saved := d.Sort + "|" + dir; u.Settings.SortByType[viewKey] != saved {
			st := u.Settings
			m := map[string]string{}
			for k, v := range st.SortByType {
				m[k] = v
			}
			m[viewKey] = saved
			st.SortByType = m
			_ = s.Store.SaveUserSettings(u.ID, st)
			u.Settings = st
		}
	} else if v := u.Settings.SortByType[viewKey]; v != "" {
		d.Sort, dir, _ = strings.Cut(v, "|")
	}
	keep := url.Values{}
	for k, vs := range q {
		if k != "status" && k != "page" && len(vs) > 0 && vs[0] != "" {
			keep.Set(k, vs[0])
		}
	}
	if enc := keep.Encode(); enc != "" {
		d.Keep = template.URL("&" + enc) // #nosec G203 -- produced by url.Values.Encode, so every value is escaped
	}
	if d.Sort == "" {
		d.Sort = "updated"
		d.Desc = true
	} else {
		d.Desc = dir != "asc"
		if (d.Sort == "title" || d.Sort == "status") && dir == "" {
			d.Desc = false
		}
	}
	d.Page, _ = strconv.Atoi(q.Get("page"))
	if d.Page < 1 {
		d.Page = 1
	}
	// entries per page: chosen in the toolbar and remembered for every library
	d.Per = u.Settings.PerPage
	if v := q.Get("per"); v == "25" || v == "50" || v == "100" || v == "all" || v == "scroll" {
		d.Per = v
		if u.Settings.PerPage != v {
			st := u.Settings
			st.PerPage = v
			_ = s.Store.SaveUserSettings(u.ID, st)
			u.Settings = st
		}
	}
	per := 50
	switch d.Per {
	case "25":
		per = 25
	case "100":
		per = 100
	case "all":
		per = 0 // no limit
	case "scroll": // seamless scrolling: 50 at a time, the next 50 load as you reach the end
	default:
		d.Per = "50"
	}
	f := core.EntryFilter{UserID: u.ID, Status: core.Status(d.Status), Sort: d.Sort, Desc: d.Desc, Query: d.Query, Genre: d.Genre,
		Limit: per, Offset: (d.Page - 1) * per, NoAdult: !u.Settings.ShowAdult, NoHidden: true}
	if q.Get("hidden") == "1" { // the Hidden page: what you've hidden, and adult titles
		f.NoAdult, f.NoHidden, f.OnlyHidden, d.Hidden = false, false, true, true
		// a tab for each library that has something hidden
		for _, t := range core.AllTypes() {
			hf := core.EntryFilter{UserID: u.ID, Type: t.Key, OnlyHidden: true, Limit: 1}
			if _, n, err := s.Store.ListEntries(hf); err == nil && n > 0 {
				d.HiddenTabs = append(d.HiddenTabs, hiddenTab{Key: string(t.Key), Name: t.Name, Icon: t.Icon, N: n})
				d.HiddenAll += n
			}
		}
	}
	if d.Status == "unrated" {
		f.Status, f.Unrated = "", true
	}
	if d.Status == "noscore" { // finished but not scored yet
		f.Status, f.Unrated = core.Completed, true
	}
	if d.Status == "strayend" { // a finish date on something not finished
		f.Status, f.StrayEndDate = "", true
	}
	if i := strings.Index(d.Status, ":"); i > 0 { // custom status "paused:might-continue"
		f.Status, f.CustomStatus, d.Custom = core.Status(d.Status[:i]), d.Status[i+1:], d.Status[i+1:]
	}
	// advanced filters
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	d.Adv = map[string]string{}
	for _, k := range []string{"tag", "person", "studio", "store", "platform", "installed", "season", "country", "format", "age_only", "notes", "age_max", "age_min", "score_min", "score_max", "avg_min", "avg_max", "prog_min", "prog_max", "len_min", "len_max", "year_from", "year_to", "priority", "local", "source", "nosource", "missing", "owned", "fav"} {
		if v := strings.TrimSpace(q.Get(k)); v != "" {
			d.Adv[k] = v
			d.AdvOn = true
		}
	}
	num := func(k string) float64 { return parseFloat(d.Adv[k]) }
	f.Person, f.Format, f.Studio = d.Adv["person"], d.Adv["format"], d.Adv["studio"]
	f.Season, f.Country = d.Adv["season"], d.Adv["country"]
	f.Store, f.Platform, f.Installed = d.Adv["store"], d.Adv["platform"], d.Adv["installed"]
	if k := q.Get("kind"); r.PathValue("type") == string(core.Anime) && core.KindSQL(k) != "" {
		d.Kind, f.Kind = k, k
	}
	d.Picked = pickedFilters(r.URL, d.Adv)
	if v, ok := d.Adv["age_only"]; ok {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			f.AgeExact, f.AgeExactSet = n, true
		}
	}
	f.Tag, f.Notes, f.Provider, f.NoProvider, f.Missing = d.Adv["tag"], d.Adv["notes"], d.Adv["source"], d.Adv["nosource"], d.Adv["missing"]
	f.AgeMax, f.AgeMin = int(num("age_max")), int(num("age_min"))
	if v := num("score_min"); v > 0 {
		f.ScoreMin = rs.FromUser(v)
	}
	if v := num("score_max"); v > 0 {
		f.ScoreMax = rs.FromUser(v)
	}
	f.AvgMin, f.AvgMax = num("avg_min")*10, num("avg_max")*10 // average ratings are entered out of 10
	f.ProgMin, f.ProgMax = int(num("prog_min")), int(num("prog_max"))
	f.LenMin, f.LenMax = int(num("len_min")), int(num("len_max"))
	f.YearFrom, f.YearTo = int(num("year_from")), int(num("year_to"))
	f.Priority = int(num("priority"))
	f.HasLocal = d.Adv["local"] == "1"
	f.Owned = f.Owned || d.Adv["owned"] == "1"
	f.Favorite = f.Favorite || d.Adv["fav"] == "1"
	if d.View == "mal" || d.View == "theatre" { // grouped by status, or in rows: show everything, not one page
		f.Limit, f.Offset = 0, 0
	} else if s.playableFirst(u, viewKey, q) {
		// the "Playable first" switch: what plays from this computer first, then the rest under "Not playable"
		f.LocalFirst, d.Playable = true, true
	}
	return f, d
}

// playableFirst reads the "Playable first" switch and remembers it for this
// page, as the view and the sort are.
func (s *Server) playableFirst(u *core.User, page string, q url.Values) bool {
	on := u.Settings.PlayFirst[page]
	if v := q.Get("playable"); (v == "1" || v == "0") && (v == "1") != on {
		on = v == "1"
		st := u.Settings
		m := map[string]bool{}
		for k := range st.PlayFirst {
			m[k] = true
		}
		if on {
			m[page] = true
		} else {
			delete(m, page)
		}
		st.PlayFirst = m
		_ = s.Store.SaveUserSettings(u.ID, st)
		u.Settings = st
	}
	return on
}

func (s *Server) finishLib(d *libData, f core.EntryFilter) {
	var err error
	d.Entries, d.Total, err = s.Store.ListEntries(f)
	if err != nil {
		log.Printf("list entries: %v", err)
	}
	if d.View == "theatre" {
		d.TheatreHero, d.TheatreRows = theatreRows(d.Entries, false)
	}
	d.Pages = 1
	if f.Limit > 0 {
		d.Pages = (d.Total + f.Limit - 1) / f.Limit
	}
	if f.LocalFirst && len(d.Entries) > 0 {
		lf := f
		lf.HasLocal, lf.LocalFirst, lf.Limit, lf.Offset = true, false, 1, 0
		if _, nLocal, err := s.Store.ListEntries(lf); err == nil && nLocal > 0 && nLocal < d.Total {
			d.LocalTop = f.Offset == 0
			if at := nLocal - f.Offset; at >= 0 && at < len(d.Entries) {
				d.HasSplit, d.LocalSplit = true, at
			}
		}
	}
}

func (s *Server) libraryPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.PathValue("type"))
	if t == "all" {
		s.allLibrariesPage(w, r)
		return
	}
	if !t.Valid() {
		http.NotFound(w, r)
		return
	}
	f, d := s.libraryFilter(r, u)
	f.Type = t
	d.Mean, d.MeanN = s.Store.MeanScore(u.ID, t, d.Kind)
	if core.GameType(t) {
		if f.Installed != "" {
			s.checkInstalled(u)
		}
		s.measureGames(u)
		d.Disk = s.Store.DiskSizes(u.ID)
		d.HasGames = true
	}
	s.finishLib(d, f)
	d.Counts = s.Store.StatusCounts(u.ID, t, d.Kind)
	d.Genres = s.Store.Genres(u.ID, t)
	if core.GameType(t) {
		d.Stores, d.Platforms = s.Store.GameFacets(u.ID, t, u.Settings.ShowAdult)
	}
	d.BaseURL = "/library/" + string(t)
	d.Heading = t.Info().Name
	switch d.Kind {
	case core.AnimeShows:
		d.Heading = "Anime shows"
	case core.AnimeMovies:
		d.Heading = "Anime movies"
	}
	if u.Settings.BannerFeatured {
		// the Featured banner (titles, turning by itself) instead of the faint
		// background; it follows the home page's Featured choices
		mode, no18 := "", false
		for _, h := range u.Settings.Home {
			if h.Key == "featured" {
				mode, no18 = h.Mode, h.No18
			}
		}
		d.Feat = s.featuredEntries(u, t, mode, 8, no18)
	} else if u.Settings.BannerRotate > 0 {
		d.Banners = s.bannersFor(u, t, 30)
		if len(d.Banners) > 0 {
			d.Banner = d.Banners[0]
		}
	} else {
		d.Banner = s.bannerFor(u, t)
	}
	d.Lists = s.Store.Lists(u.ID)
	kind := "" // the counts below are of the part shown
	if c := core.KindSQL(d.Kind); c != "" {
		kind = " AND " + c
	}
	for _, c := range u.Settings.CustomStatuses {
		var n int
		_ = s.Store.DB.QueryRow(`SELECT count(*) FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND m.type=? AND e.custom_status=?`+kind, u.ID, t, c.Key).Scan(&n)
		d.Counts[string(c.Base)+":"+c.Key] = n
	}
	var noScore int
	_ = s.Store.DB.QueryRow(`SELECT count(*) FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND m.type=? AND e.status='completed' AND e.score IS NULL`+kind, u.ID, t).Scan(&noScore)
	var strayEnd int
	_ = s.Store.DB.QueryRow(`SELECT count(*) FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND m.type=? AND `+core.StrayEndDateSQL+kind, u.ID, t).Scan(&strayEnd) // #nosec G202 -- a constant condition
	d.StrayEnd = strayEnd
	d.Tabs = buildTabs(u.Settings, t, d, noScore, strayEnd)
	d.Chips = s.filterChips(u, d.BaseURL, r.URL.RequestURI())
	if !u.Settings.NoMeanGrade {
		d.Grade = meanGrade(d.Mean)
	}
	p := s.page(r, d.Heading, string(t), d)
	p.Type, p.Kind = t, d.Kind
	p.Q = d.Query
	if d.Physical == nil {
		d.Physical = s.Store.PhysicalEntries(u.ID)
	}
	s.render(w, "library", p)
}

// allLibrariesPage searches and filters every library at once (also the
// target of the top bar's "My libraries" search).
func (s *Server) allLibrariesPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	f, d := s.libraryFilter(r, u)
	if t := core.MediaType(r.URL.Query().Get("type")); t.Valid() {
		f.Type = t
	}
	var similarTo *core.Entry
	if id, err := strconv.ParseInt(r.URL.Query().Get("similar"), 10, 64); err == nil && id > 0 {
		// "Find similar": everything that matches the other filters, ranked by
		// how much it has in common with this entry
		if src, err := s.Store.GetEntry(u.ID, id); err == nil {
			similarTo = src
			all := f
			all.Limit, all.Offset = 100000, 0
			list, _, _ := s.Store.ListEntries(all)
			q := r.URL.Query()
			o := parseSimOptions(q)
			sp := &simPage{Src: src, Opts: o, Features: simFeatures(src, o), Results: similarEntries(src, list, 120, o)}
			sp.ExTags = strings.Join(q["sx_tag"], ", ")
			byID := map[int64]*core.Entry{}
			for _, e := range list {
				byID[e.ID] = e
			}
			for id := range o.ExcludeIDs {
				if e := byID[id]; e != nil && e.Media != nil {
					sp.ExList = append(sp.ExList, simItem{id, u.Settings.DisplayTitle(e.Media)})
				}
			}
			sort.Slice(sp.ExList, func(i, j int) bool { return sp.ExList[i].Title < sp.ExList[j].Title })
			d.Entries = make([]*core.Entry, len(sp.Results))
			for i, x := range sp.Results {
				d.Entries[i] = x.E
			}
			d.Similar = sp
			d.Total, d.Pages, d.Page = len(d.Entries), 1, 1
		}
	}
	if similarTo == nil {
		s.finishLib(d, f)
	}
	d.Counts = s.Store.StatusCounts(u.ID, "", "")
	d.Genres = s.Store.Genres(u.ID, "")
	d.Mean, d.MeanN = s.Store.MeanScore(u.ID, "", "")
	d.BaseURL, d.Heading, d.ShowType = "/library/all", "All libraries", true
	d.Chips = s.filterChips(u, d.BaseURL, r.URL.RequestURI())
	if d.Query != "" {
		d.Heading = "“" + d.Query + "” in your libraries"
	}
	nav := "all"
	if similarTo != nil {
		d.Heading = "Similar to " + u.Settings.DisplayTitle(similarTo.Media)
	}
	if d.Hidden {
		d.Heading, nav = "Hidden", "hidden"
		if d.Query != "" {
			d.Heading = "“" + d.Query + "” in Hidden"
		}
	}
	p := s.page(r, d.Heading, nav, d)
	p.Q = d.Query
	if d.Physical == nil {
		d.Physical = s.Store.PhysicalEntries(u.ID)
	}
	s.render(w, "library", p)
}

// ownedView: Owned & inventory lists your copies in three tabs by their
// format — Physical, Digital and Other — Physical first. An entry marked
// owned without a copy yet is listed too, under its format (Other when it
// has none), with a link to add the details. Digital copies GoTracker added
// by itself from local files can be left out.
type ownedView struct {
	Kind       string        // "physical", "digital" or "other"
	Kinds      []ownedTab    // the three tabs
	HideAuto   bool          // leave out copies that only come from local files
	N          int           // copies listed
	Bare       int           // of them, entries marked owned without a copy
	Auto       int           // copies added from local files (in this library tab)
	PerEntry   map[int64]int // copies per entry, for the covers
	ToggleAuto template.URL
	Gone       []goneCopy // copies from local files whose files have gone
}

type ownedTab struct {
	Key, Label, Icon string
	N                int
	Href             template.URL
	On               bool
}

func (s *Server) ownedPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	f, d := s.libraryFilter(r, u)
	f.Owned = true
	if t := core.MediaType(q.Get("type")); t.Valid() {
		f.Type = t
	}
	ov := &ownedView{Kind: q.Get("show"), HideAuto: q.Get("auto") == "hide", PerEntry: map[int64]int{}}
	switch ov.Kind {
	case "physical", "digital", "other":
	default:
		ov.Kind = "physical"
	}
	f.NoAutoOnly = ov.HideAuto
	s.finishLib(d, f)
	d.Counts = map[string]int{}
	d.BaseURL, d.Heading, d.ShowType = "/owned", "Owned & inventory", true
	// links keep the library tab, the copy tab and the local-files choice
	link := func(t core.MediaType, kind string, hide bool) template.URL {
		v := url.Values{}
		if t != "" {
			v.Set("type", string(t))
		}
		if kind != "physical" {
			v.Set("show", kind)
		}
		if hide {
			v.Set("auto", "hide")
		}
		if len(v) == 0 {
			return "/owned"
		}
		return template.URL("/owned?" + v.Encode()) // #nosec G203 -- built from fixed keys and a built-in type
	}
	// every copy, and the entries marked owned that have none yet
	rows := s.Store.AllInventory(u.ID)
	hasCopy := map[int64]bool{}
	for _, i := range rows {
		hasCopy[i.EntryID] = true
	}
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Owned: true, Limit: 100000})
	for _, e := range all {
		if e.Owned && !hasCopy[e.ID] {
			rows = append(rows, &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: e.OwnedFormat, Quantity: 1,
				Title: e.Media.Title, Type: e.Media.Type, Cover: e.Cover(), Bare: true})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return strings.ToLower(rows[i].Title) < strings.ToLower(rows[j].Title) })
	ov.Gone = s.goneAutoCopies(u, rows)
	kindN := map[string]int{}
	typeN := map[core.MediaType]int{}
	var keep []*core.InventoryItem
	for _, i := range rows {
		if i.Auto() {
			if f.Type == "" || i.Type == f.Type {
				ov.Auto++
			}
			if ov.HideAuto {
				continue
			}
		}
		k := core.CopyKind(i.Format)
		if k == ov.Kind {
			typeN[i.Type]++
		}
		if f.Type != "" && i.Type != f.Type {
			continue
		}
		kindN[k]++
		if k != ov.Kind {
			continue
		}
		keep = append(keep, i)
		if i.Bare {
			ov.Bare++
		}
	}
	for _, t := range []ownedTab{{Key: "physical", Label: "Physical copies", Icon: "box"}, {Key: "digital", Label: "Digital copies", Icon: "download"}, {Key: "other", Label: "Other copies", Icon: "layers"}} {
		t.N, t.Href, t.On = kindN[t.Key], link(f.Type, t.Key, ov.HideAuto), t.Key == ov.Kind
		ov.Kinds = append(ov.Kinds, t)
	}
	// library tabs: copies of this kind per library
	total := 0
	for _, n := range typeN {
		total += n
	}
	d.TypeTabs = append(d.TypeTabs, libTab{Label: "All", Href: link("", ov.Kind, ov.HideAuto), Icon: "layers", Active: f.Type == "", Count: total})
	for _, ti := range core.AllTypes() {
		if n, ok := typeN[ti.Key]; ok {
			d.TypeTabs = append(d.TypeTabs, libTab{Label: ti.Name, Href: link(ti.Key, ov.Kind, ov.HideAuto), Icon: ti.Icon, Active: f.Type == ti.Key, Count: n})
		}
	}
	if len(d.TypeTabs) < 3 { // "All" and one library show the same thing: no tab row (kit §12: no filler)
		d.TypeTabs = nil
	}
	d.Inventory = keep
	d.Totals = core.InventoryTotals(keep)
	ov.N = len(keep)
	ov.ToggleAuto = link(f.Type, ov.Kind, !ov.HideAuto)
	d.Owned = ov
	d.Physical = s.Store.PhysicalEntries(u.ID)
	s.render(w, "library", s.page(r, "Owned & inventory", "owned", d))
}

func (s *Server) favoritesPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	// grouped by library and kind of person (remembered)
	if v := r.URL.Query().Get("group"); v == "1" || v == "0" {
		if (v == "1") != u.Settings.FavGroup {
			st := u.Settings
			st.FavGroup = v == "1"
			_ = s.Store.SaveUserSettings(u.ID, st)
			u.Settings = st
		}
	}
	f, d := s.libraryFilter(r, u)
	f.Favorite = true
	tab := r.URL.Query().Get("tab")
	if t := core.MediaType(tab); t.Valid() {
		f.Type = t
	}
	if u.Settings.FavGroup {
		f.Limit, f.Offset = 0, 0
	}
	s.finishLib(d, f)
	d.BaseURL, d.Heading, d.ShowType = "/favorites", "Favorites", true
	s.syncFavDuplicates(u) // the same character in a sequel or film of the series
	d.People = s.mergeFavCharacters(s.Store.FavPeople(u.ID))
	s.favTabs(u, d, tab)
	d.Grouped = u.Settings.FavGroup && d.FavPane == ""
	if d.Grouped {
		d.FavGroups = favGroups(d.Entries, d.People)
	}
	s.render(w, "library", s.page(r, "Favorites", "favorites", d))
}

type upCount struct {
	n    int
	days int
	ver  string // the library's state when counted (entries and the latest change)
	at   time.Time
}

// upcomingDays is how far ahead Upcoming (and its sidebar number) looks.
func upcomingDays(st core.UserSettings) int {
	if st.UpcomingDays > 0 {
		return st.UpcomingDays
	}
	return 30
}

// upcomingCount is the number on the sidebar's Upcoming button: how many
// titles have an episode or a release within the Upcoming window (what the
// Upcoming page lists). It's counted again when the library changes, and at
// least every ten minutes (air dates refresh in the background).
func (s *Server) upcomingCount(u *core.User) int {
	days := upcomingDays(u.Settings)
	var n int
	var latest string
	_ = s.Store.DB.QueryRow(`SELECT count(*), coalesce(max(updated_at),'') FROM entries WHERE user_id=?`, u.ID).Scan(&n, &latest)
	ver := strconv.Itoa(n) + "|" + latest
	s.upMu.Lock()
	c, ok := s.upCache[u.ID]
	s.upMu.Unlock()
	if ok && c.days == days && c.ver == ver && time.Since(c.at) < 10*time.Minute {
		return c.n
	}
	now := time.Now()
	seen := map[int64]bool{}
	for _, ev := range s.Store.CalendarEvents(u.ID, now.Format("2006-01-02"), now.AddDate(0, 0, days+1).Format("2006-01-02")) {
		if !ev.Watched {
			seen[ev.EntryID] = true
		}
	}
	s.upMu.Lock()
	if s.upCache == nil {
		s.upCache = map[int64]upCount{}
	}
	s.upCache[u.ID] = upCount{len(seen), days, ver, now}
	s.upMu.Unlock()
	return len(seen)
}

// resetUpcoming forgets the sidebar's Upcoming numbers (after a change to what's tracked).
func (s *Server) resetUpcoming() {
	s.upMu.Lock()
	s.upCache = nil
	s.upMu.Unlock()
}

func (s *Server) upcomingPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	days := u.Settings.UpcomingDays
	if v, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && v > 0 && v <= 730 {
		if v != days { // remember the choice
			st := u.Settings
			st.UpcomingDays = v
			_ = s.Store.SaveUserSettings(u.ID, st)
		}
		days = v
	}
	if days <= 0 {
		days = 30
	}
	s.resetUpcoming()
	now := time.Now()
	events := s.Store.CalendarEvents(u.ID, now.Format("2006-01-02"), now.AddDate(0, 0, days+1).Format("2006-01-02"))
	sort.SliceStable(events, func(i, j int) bool { return events[i].Day < events[j].Day })
	type day struct {
		Label, Date, Until string
		Events             []core.CalendarEvent
	}
	var out []day
	idx := map[string]int{}
	for _, ev := range events {
		if ev.Watched {
			continue
		}
		if i, ok := idx[ev.Day]; ok {
			out[i].Events = append(out[i].Events, ev)
			continue
		}
		t, err := time.ParseInLocation("2006-01-02", ev.Day, time.Local)
		if err != nil {
			continue
		}
		n := int(t.Sub(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)).Hours() / 24)
		until := fmt.Sprintf("in %d days", n)
		switch n {
		case 0:
			until = "today"
		case 1:
			until = "tomorrow"
		}
		idx[ev.Day] = len(out)
		out = append(out, day{t.Format("Monday, Jan 2"), ev.Day, until, []core.CalendarEvent{ev}})
	}
	s.render(w, "upcoming", s.page(r, "Upcoming", "upcoming", map[string]any{"Days": out, "Range": days, "Ranges": []int{7, 14, 30, 60, 90, 180, 365}}))
}

// ---------- search & add ----------

func (s *Server) searchType(r *http.Request) core.MediaType {
	t := core.MediaType(r.URL.Query().Get("type"))
	if !t.Valid() {
		t = core.Anime
	}
	return t
}

// searchPage renders instantly; each provider's results are then loaded in
// parallel by the browser from /search/results (see app.js), so one slow
// source never blocks the others.
func (s *Server) searchPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if r.Method == http.MethodPost {
		// a private search: read the form as if it were the address
		_ = r.ParseForm()
		v := r.PostForm
		v.Del("csrf")
		if strings.HasPrefix(v.Get("type"), "web:") {
			redirect(w, r, "/search?"+v.Encode()) // the web search opens in a new tab from the browser
			return
		}
		if v.Get("type") == "local" {
			// your library: shown straight away, without the words in the address
			v.Del("type")
			r.URL.RawQuery = v.Encode()
			r.URL.Path = "/library/all"
			r.SetPathValue("type", "all")
			s.libraryPage(w, r)
			return
		}
		r.URL.RawQuery = v.Encode()
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if r.URL.Query().Get("type") == "local" {
		http.Redirect(w, r, "/library/all?q="+url.QueryEscape(q), http.StatusSeeOther)
		return
	}
	t := s.searchType(r)
	adult := u.Settings.ShowAdult
	if v := r.URL.Query().Get("adult"); v != "" {
		adult = v == "1"
	}
	all := r.URL.Query().Get("all") == "1"
	provs := s.Reg.ForType(r.Context(), t)
	if all {
		provs = s.Reg.AllEnabled(r.Context())
	}
	// the sites a search here is sent to (sources on this computer aren't)
	var online []string
	for _, p := range provs {
		if x, ok := p.(interface{ Local() string }); ok && x.Local() != "" {
			continue
		}
		online = append(online, p.Name())
	}
	data := map[string]any{"Query": q, "Adult": adult, "Provider": r.URL.Query().Get("provider"), "Providers": provs, "Online": online, "All": all}
	if q != "" {
		local, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Query: q, Limit: 12, Sort: "title"})
		data["Local"] = local
	}
	p := s.page(r, "Search "+t.Info().Name, string(t), data)
	p.Type, p.Q = t, q
	s.render(w, "search", p)
}

type searchCacheEntry struct {
	at  time.Time
	res []meta.Result
	err string
}

var (
	searchCacheMu sync.Mutex
	searchCache   = map[string]searchCacheEntry{}
)

// searchGroup is one provider's results for the "group" template.
type searchGroup struct {
	Provider meta.Provider
	Results  []meta.Result
	Err      string
	Cached   bool
}

// searchResults returns one provider's results as an HTML fragment.
func (s *Server) searchResults(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	t := s.searchType(r)
	adult := r.URL.Query().Get("adult") == "1"
	prov := s.Reg.Get(r.URL.Query().Get("provider"))
	if prov == nil || q == "" {
		http.NotFound(w, r)
		return
	}
	key := strings.Join([]string{prov.Key(), string(t), strings.ToLower(q), fmt.Sprint(adult)}, "|")
	g := searchGroup{Provider: prov}
	searchCacheMu.Lock()
	ce, ok := searchCache[key]
	searchCacheMu.Unlock()
	if ok && time.Since(ce.at) < 10*time.Minute && ce.err == "" {
		g.Results, g.Cached = append([]meta.Result(nil), ce.res...), true
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		groups := s.Reg.SearchAll(ctx, q, t, adult, prov.Key())
		cancel()
		if len(groups) > 0 {
			g.Results, g.Err = groups[0].Results, groups[0].Err
		}
		if !incognito(r) { // incognito searches aren't remembered
			searchCacheMu.Lock()
			if len(searchCache) > 500 {
				searchCache = map[string]searchCacheEntry{}
			}
			searchCache[key] = searchCacheEntry{time.Now(), g.Results, g.Err}
			searchCacheMu.Unlock()
		}
		g.Results = append([]meta.Result(nil), g.Results...)
	}
	for i := range g.Results {
		res := &g.Results[i]
		if m, err := s.Store.FindMediaByExternal(providerIDKey(res.Provider), res.ID); err == nil {
			if e, err := s.Store.GetEntryByMedia(u.ID, m.ID); err == nil {
				res.LocalEntryID = e.ID
			}
		}
	}
	p := s.page(r, "", string(t), g)
	p.Type = t
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.pages["search"].ExecuteTemplate(w, "group", p); err != nil {
		log.Printf("search fragment: %v", err)
	}
}

// providerIDKey maps a metadata provider key to the external-id key stored on media.
func providerIDKey(provider string) string {
	switch provider {
	case "jikan":
		return "mal"
	case "cinemeta":
		return "imdb"
	case "podcasts":
		return "podcast"
	}
	return provider
}

// AddFromProvider fetches metadata (or reuses existing media) and creates the user's entry.
func (s *Server) AddFromProvider(ctx context.Context, u *core.User, provider, id string, t core.MediaType, status core.Status) (*core.Entry, error) {
	localPath := ""
	media, err := s.Store.FindMediaByExternal(providerIDKey(provider), id)
	if err != nil && provider == "imdb" {
		media, err = s.Store.FindMediaByExternal("imdb", id)
	}
	if err != nil {
		m := previewGet(provider, id) // looked at on the preview page just now
		if m == nil {
			fm, ferr := s.Reg.Fetch(ctx, provider, id, t)
			if ferr != nil {
				return nil, ferr
			}
			m = fm
		}
		localPath = takeLocalPath(m)
		if found, err2 := s.Store.FindMediaAny(m); err2 == nil {
			media = found
		} else {
			s.keepLocalCover(ctx, m)
			meta.CacheImages(ctx, m, s.Store.ImagesDir())
			if err := s.Store.SaveMedia(m); err != nil {
				return nil, err
			}
			media = m
		}
	}
	if e, err := s.Store.GetEntryByMedia(u.ID, media.ID); err == nil {
		return e, nil
	}
	if status == "" {
		status = core.Planned
	}
	e := &core.Entry{UserID: u.ID, MediaID: media.ID, Status: status, Media: media}
	if localPath != "" && s.pathAllowed(u, localPath) {
		e.LocalPath = localPath // from a local provider (Calibre, an .nfo, an installed game…): its files
	}
	if err := s.Store.UpdateEntry(e); err != nil {
		return nil, err
	}
	s.afterUpdate(u, e)
	s.prefetchPeople(ctx, media)
	return e, nil
}

func (s *Server) addPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.FormValue("type"))
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	st, custom := splitStatus(r.FormValue("status"))
	e, err := s.AddFromProvider(ctx, u, r.FormValue("provider"), r.FormValue("id"), t, st)
	if err == nil && custom != "" && e.CustomStatus != custom {
		e.CustomStatus = custom
		err = s.Store.SaveEntry(e)
	}
	// from Scan a barcode (Blu-rays, games…): added as owned, in that format
	if own := strings.TrimSpace(r.FormValue("owned_format")); err == nil && own != "" && len(own) <= 60 {
		e.Owned, e.OwnedFormat = true, own
		err = s.Store.SaveEntry(e)
	}
	if r.Header.Get("Accept") == "application/json" {
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"id": e.ID, "url": fmt.Sprintf("/entry/%d", e.ID)})
		return
	}
	if err != nil {
		redirectMsg(w, r, r.Referer(), "", "Could not add: "+err.Error())
		return
	}
	redirect(w, r, fmt.Sprintf("/entry/%d", e.ID))
}

// ---------- manual add ----------

func (s *Server) manualPage(w http.ResponseWriter, r *http.Request) {
	t := core.MediaType(r.URL.Query().Get("type"))
	if !t.Valid() {
		t = core.Mod
	}
	m := &core.Media{Type: t, Title: r.URL.Query().Get("title")}
	p := s.page(r, "Add manually", string(t), map[string]any{"Media": m, "New": true})
	p.Type = t
	s.render(w, "metaedit", p)
}

func mediaFromForm(r *http.Request, m *core.Media) {
	m.Type = core.MediaType(r.FormValue("type"))
	m.Title = strings.TrimSpace(r.FormValue("title"))
	m.OriginalTitle = strings.TrimSpace(r.FormValue("original_title"))
	m.AltTitles = splitComma(r.FormValue("alt_titles"))
	m.ReleaseDate = core.NormDate(r.FormValue("release_date"))
	m.EndDate = core.NormDate(r.FormValue("end_date"))
	// the year comes from the release date when there is one; the Year box is
	// for titles where only the year is known
	m.Year = formInt(r, "year")
	if y := core.YearOf(m.ReleaseDate); y > 0 {
		m.Year = y
	}
	m.Description = strings.TrimSpace(r.FormValue("description"))
	if v := strings.TrimSpace(r.FormValue("cover_url")); v != m.CoverURL {
		m.CoverURL, m.CoverLocal = v, ""
		m.SetSource("cover", "Manual", v)
	}
	if v := strings.TrimSpace(r.FormValue("backdrop_url")); v != m.BackdropURL {
		m.BackdropURL, m.BackdropLocal = v, ""
		m.SetSource("backdrop", "Manual", v)
	}
	m.Runtime = formInt(r, "runtime")
	m.TotalUnits = formInt(r, "total_units")
	m.TotalSeasons = formInt(r, "total_seasons")
	if _, ok := r.Form["seasons"]; ok || r.FormValue("seasons") != "" {
		m.Seasons = parseSeasons(r.FormValue("seasons"))
		if len(m.Seasons) > 0 {
			m.TotalSeasons = len(m.Seasons)
			if t := core.TotalFromSeasons(m.Seasons); t > m.TotalUnits {
				m.TotalUnits = t
			}
		}
	}
	ageIn := strings.TrimSpace(r.FormValue("age_rating"))
	if ageIn == "__custom" {
		ageIn = strings.TrimSpace(r.FormValue("age_rating_custom"))
	}
	wasAdult, ageChanged := m.AgeMin >= 18 || m.AgeRating == "18+", false
	if v := ageIn; v != m.AgeRating {
		ageChanged = true
		if v == "" {
			m.AgeRating, m.AgeMin = "", -1
			m.SetSource("age", "Manual", "")
		} else {
			lbl, mn := core.NormalizeAge(v)
			if lbl == "" {
				lbl = v
			}
			m.AgeRating, m.AgeMin = lbl, mn
			m.SetSource("age", "Manual", "")
		}
	}
	m.Format = strings.TrimSpace(r.FormValue("format"))
	m.AirStatus = strings.TrimSpace(r.FormValue("air_status"))
	m.Genres = splitComma(r.FormValue("genres"))
	if _, ok := r.Form["media_tags"]; ok {
		m.Tags = splitComma(r.FormValue("media_tags"))
	}
	if r.Form.Has("cast_sent") { // the cast & characters rows
		names, chars, roles := r.Form["cast_name"], r.Form["cast_char"], r.Form["cast_role"]
		imgs, actImgs := r.Form["cast_img"], r.Form["cast_actimg"]
		idxs := r.Form["cast_idx"] // the row's place in the cast before (keeps links and native names)
		at := func(list []string, i int) string {
			if i < len(list) {
				return strings.TrimSpace(list[i])
			}
			return ""
		}
		var cast []core.Person
		for i := range names {
			var p core.Person
			if k, err := strconv.Atoi(at(idxs, i)); err == nil && k >= 0 && k < len(m.Cast) {
				p = m.Cast[k]
			}
			p.Name, p.Character, p.Role, p.Image, p.ActorImage = at(names, i), at(chars, i), at(roles, i), at(imgs, i), at(actImgs, i)
			if p.Name == "" && p.Character == "" {
				continue
			}
			if p.Name == "" { // a character with nobody named yet
				p.Name = p.Character
			}
			cast = append(cast, p)
		}
		if !sameCast(cast, m.Cast) {
			m.Cast = cast
			m.SetSource("cast", "Manual", "")
		}
	}
	m.Studios = splitCompanies(r.FormValue("studios"))
	m.Platforms = splitComma(r.FormValue("platforms"))
	m.Country = strings.TrimSpace(r.FormValue("country"))
	m.Language = strings.TrimSpace(r.FormValue("language"))
	m.IsAdult = r.FormValue("is_adult") == "on"
	// lowering the age rating from 18+ also clears the 18+ flag, which would
	// otherwise put "18+" straight back when the title is saved
	if ageChanged && wasAdult && m.AgeMin < 18 {
		m.IsAdult = false
	}
	var creators []core.Person
	for _, c := range splitComma(r.FormValue("creators")) {
		p := core.Person{Name: c}
		if i := strings.Index(c, "("); i > 0 && strings.HasSuffix(c, ")") {
			p.Name, p.Role = strings.TrimSpace(c[:i]), strings.TrimSuffix(c[i+1:], ")")
		}
		creators = append(creators, p)
	}
	// games: developers and publishers have their own fields (a developer is a
	// creator with that role, a publisher one of the staff)
	if _, ok := r.Form["developers"]; ok {
		kept := creators[:0]
		for _, c := range creators {
			if !strings.EqualFold(c.Role, "Developer") {
				kept = append(kept, c)
			}
		}
		creators = kept
		for _, n := range splitCompanies(r.FormValue("developers")) {
			creators = append(creators, core.Person{Name: n, Role: "Developer"})
		}
	}
	if _, ok := r.Form["publishers"]; ok {
		var staff []core.Person
		for _, p := range m.Staff {
			if !strings.EqualFold(p.Role, "Publisher") {
				staff = append(staff, p)
			}
		}
		for _, n := range splitCompanies(r.FormValue("publishers")) {
			staff = append(staff, core.Person{Name: n, Role: "Publisher"})
		}
		m.Staff = staff
	}
	for _, k := range []string{"dlc", "modes", "engine", "achievements", "series", "prequel", "sequel"} {
		if _, ok := r.Form[k]; !ok {
			continue
		}
		v := strings.TrimSpace(r.FormValue(k))
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		if v == "" {
			delete(m.Extra, k)
		} else {
			m.Extra[k] = v
		}
	}
	m.Creators = creators
	if v := strings.TrimSpace(r.FormValue("homepage")); v != "" {
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		m.Extra["homepage"] = v
	}
	if v := strings.TrimSpace(r.FormValue("game")); v != "" {
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		m.Extra["game"] = v
	}
	if v := strings.TrimSpace(r.FormValue("rating")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			m.AvgRating = f
			m.SetSource("rating", "Manual", "")
		}
	}
	for _, f := range []string{"title", "description"} {
		if _, ok := m.Sources[f]; !ok {
			m.SetSource(f, "Manual", "")
		}
	}
}

func splitComma(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) saveUploadedImage(r *http.Request, field string, m *core.Media, isCover bool) {
	f, hdr, err := r.FormFile(field)
	if err != nil {
		return
	}
	defer f.Close()
	name, err := saveUpload(s.Store.ImagesDir(), s.currentUser(r).ID, f, hdr.Filename)
	if err != nil {
		return
	}
	if isCover {
		m.CoverLocal, m.CoverURL = name, ""
		m.SetSource("cover", "Uploaded", "")
	} else {
		m.BackdropLocal, m.BackdropURL = name, ""
		m.SetSource("backdrop", "Uploaded", "")
	}
}

func (s *Server) manualPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	m := &core.Media{Manual: true}
	mediaFromForm(r, m)
	if !m.Type.Valid() || m.Title == "" {
		redirectMsg(w, r, "/manual?type="+string(m.Type), "", "Type and title are required")
		return
	}
	if v := strings.TrimSpace(r.FormValue("source_url")); v != "" {
		m.AddID("link", core.RandomToken(6), v)
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		m.Extra["homepage"] = v
	}
	// ids of the title it was filled from (Fetch metadata), provider:id per line
	for _, line := range strings.Split(r.FormValue("ids"), "\n") {
		if p, id, ok := strings.Cut(strings.TrimSpace(line), ":"); ok && strings.TrimSpace(p) != "" && strings.TrimSpace(id) != "" {
			m.AddID(strings.TrimSpace(p), strings.TrimSpace(id), "")
		}
	}
	s.saveUploadedImage(r, "cover_file", m, true)
	s.saveUploadedImage(r, "backdrop_file", m, false)
	meta.CacheImages(r.Context(), m, s.Store.ImagesDir())
	if err := s.Store.SaveMedia(m); err != nil {
		redirectMsg(w, r, "/manual", "", err.Error())
		return
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Status(r.FormValue("status")), Media: m}
	if e.Status == "" {
		e.Status = core.Planned
	}
	if err := s.Store.UpdateEntry(e); err != nil {
		redirectMsg(w, r, "/manual", "", err.Error())
		return
	}
	redirect(w, r, fmt.Sprintf("/entry/%d", e.ID))
}

// ---------- entry ----------

func (s *Server) loadEntry(w http.ResponseWriter, r *http.Request) (*core.User, *core.Entry, bool) {
	u := s.currentUser(r)
	e, err := s.Store.GetEntry(u.ID, pathID(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return u, nil, false
	}
	return u, e, true
}

func (s *Server) entryPage(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	acts := s.Store.ListActivity(u.ID, e.ID, 100)
	inLists := s.Store.EntryListIDs(e.ID)
	type srcLink struct{ Field, Provider, URL string }
	var srcs []srcLink
	order := []string{"title", "original_title", "description", "cover", "backdrop", "rating", "age", "cast", "staff", "creators", "studios", "genres",
		"year", "total", "runtime", "status", "platforms", "links", "recs", "score_dist", "themes"}
	labels := map[string]string{"title": "Title", "original_title": "Original title", "description": "Description", "cover": "Cover", "backdrop": "Background",
		"rating": "Average rating", "age": "Age rating", "cast": "Cast", "staff": "Staff", "creators": "Creators", "studios": "Studios / publishers",
		"genres": "Genres", "year": "Release date", "total": "Episodes/chapters", "runtime": "Runtime", "status": "Airing status", "platforms": "Platforms",
		"links": "Streaming & links", "recs": "Recommendations", "score_dist": "Score distribution", "themes": "Theme songs"}
	seen := map[string]bool{}
	add := func(k string) {
		if ref, ok := e.Media.Sources[k]; ok && !seen[k] && ref.Provider != "" {
			seen[k] = true
			l := labels[k]
			if l == "" {
				l = strings.ToUpper(k[:1]) + strings.ReplaceAll(k[1:], "_", " ")
			}
			srcs = append(srcs, srcLink{l, ref.Provider, ref.URL})
		}
	}
	for _, k := range order {
		add(k)
	}
	var rest []string
	for k := range e.Media.Sources {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		add(k)
	}
	// each community rating links to the site it came from
	for name, rt := range e.Media.Ratings {
		srcs = append(srcs, srcLink{"Rating on " + name, name, rt.URL})
	}
	sort.SliceStable(srcs[len(seen):], func(i, j int) bool { return srcs[len(seen)+i].Provider < srcs[len(seen)+j].Provider })
	type rating struct {
		Provider string
		core.Rating
	}
	var ratings []rating
	for k, v := range e.Media.Ratings {
		ratings = append(ratings, rating{k, v})
	}
	sort.Slice(ratings, func(i, j int) bool {
		return ratings[i].Count > ratings[j].Count || ratings[i].Provider < ratings[j].Provider && ratings[i].Count == ratings[j].Count
	})
	metaHave, metaTotal := e.Media.MetaCounts()
	allActs := s.Store.ListActivity(u.ID, e.ID, 2000)
	comments := s.Store.Comments(e.MediaID)
	data := map[string]any{"Plays": s.Store.Plays(core.PlayFilter{UserID: u.ID, EntryID: e.ID, Limit: 30}), "PlayCount": s.Store.PlayCount(u.ID, e.ID),
		"Rewatches": s.Store.Rewatches(u.ID, e.ID), "Comments": s.commentThreads(u, comments), "CommentCount": len(comments), "Reminders": s.Store.Reminders(u.ID, e.ID, false), "ReminderPresets": reminderPresets, "E": e, "M": e.Media, "Acts": acts, "FavPeople": s.Store.FavPeopleKeys(u.ID), "Calendar": buildEntryCalendar(allActs, e.Media, u.Settings.WeekStart), "Lists": s.Store.Lists(u.ID), "InLists": inLists, "Sources": srcs, "Ratings": ratings,
		"Missing": e.Media.MissingFields(), "Watched": e.WatchedMinutes(),
		"MetaHave": metaHave, "MetaTotal": metaTotal,
		"Inventory": s.Store.Inventory(u.ID, e.ID), "InvKit": s.invKit(u), "Prices": priceLinks(e.Media, ""), "Photos": s.Store.Attachments(u.ID, e.ID, 0), "Tab": r.URL.Query().Get("tab"),
		"Seasons": e.Media.SeasonsProgress(e.Progress), "Providers": s.Reg.ForType(r.Context(), e.Media.Type), "EditMode": r.URL.Query().Get("edit") == "1"}
	data["WatchOrder"] = s.watchOrderView(u, e)
	if data["WatchOrder"] == (*watchOrderView)(nil) {
		data["WOSuggest"] = s.watchOrderSuggest(u, e)
		data["Fran"] = s.franchiseMapFor(u, e)
		data["Where"] = s.whereAmIFor(u, e, time.Now())
	}
	data["FinishBy"] = finishByFor(e, allActs, time.Now())
	data["Story"] = s.entryHistory(u, e, allActs, core.GetRatingSystem(u.Settings.RatingSystem))
	if e.Media.Type.Info().Unit != "" && u.Settings.EpisodeRatings {
		total := e.Media.TotalUnits
		if total == 0 || total > 2000 {
			total = max(e.Progress, 12)
			if total > 2000 {
				total = 2000
			}
		}
		data["EpRatings"] = s.Store.EpisodeRatings(u.ID, e.ID)
		data["EpCount"] = total
	}
	if t := e.Media.Type; t == core.TV || t == core.Anime {
		eps := s.Store.MediaEpisodes(e.Media.ID)
		if len(eps) > 0 {
			data["Episodes"] = true
			data["EpList"] = s.episodeListData(u, e, eps, "")
			data["EpTotal"] = len(eps)
		}
		data["SeasonInfo"] = s.withSeasonScores(u, e, buildSeasons(u, e, eps, s.Store.EpisodeRatings(u.ID, e.ID)))
		// TV shows always get the tab; it loads the episode list when opened
		data["SeasonTab"] = t == core.TV || len(data["SeasonInfo"].([]seasonCard)) > 0
		rated := 0
		for _, c := range data["SeasonInfo"].([]seasonCard) {
			if c.MyScore != "" {
				rated++
			}
		}
		data["SeasonRated"] = rated
	}
	if pn := s.playNow(u, e); pn != nil {
		data["PlayNow"] = pn
	}
	if l := gameLaunchURL(e); l != "" {
		data["Launch"] = l
		// "Play now" starts the game through its launcher, except a launcher
		// that can only show the game's page (see gamePlay)
		if _, run := s.gamePlay(u, e); !run {
			data["PlayNow"] = &playNowInfo{Label: "Play now", URL: l, Icon: "play"}
		}
	}
	sn, ep := e.Media.SeasonOf(e.Progress)
	data["CurSeason"], data["CurEp"] = sn, ep
	data["X"] = s.buildExtras(u, e)
	inv, _ := data["Inventory"].([]*core.InventoryItem)
	s.gameExtras(r.Context(), u, e, inv, data)
	data["Link"] = s.watchLinkFor(e)
	data["LinkVerb"] = linkVerb(e.Media.Type)
	logos := map[string]string{}
	for _, n := range e.Media.Studios {
		s.wantLogo(r, n, e.Media.Type)
		logos[n] = s.studioLogo(n)
	}
	data["Logos"] = logos
	people := s.peopleFor(r.Context(), e.Media)
	cast := castViewFor(u, e, people, r.URL.Query().Get("cast"), 0, u.Settings.CastFirst())
	staff := staffViewFor(e, people, 0, u.Settings.StaffFirst())
	data["Cast"], data["Staff"], data["SeenIn"] = cast, staff, s.seenInFor(u, e, cast.List, staff.List)
	data["Local"] = isLocalRequest(r)
	if shots, err := s.Store.ListShots(core.ShotFilter{UserID: u.ID, EntryID: e.ID, Sort: "time", Limit: 1000}); err == nil {
		data["Shots"] = s.shotViews(u, shots)
		data["MarkerCount"], data["ShotCount"] = s.Store.ShotCounts(u.ID, e.ID)
	}
	if e.LocalPath != "" {
		if !s.pathAllowed(u, e.LocalPath) {
			data["FilesErr"] = "This path is outside the media folders an admin allowed (Admin → Media)."
		} else if files, groups, err := s.entryMediaFiles(e); err != nil {
			data["FilesErr"] = "Cannot read it right now: " + err.Error()
		} else {
			data["FileCount"] = len(files)
			if len(files) > 300 {
				files = files[:300]
			}
			data["Files"] = files
			data["VariantGroups"] = groups
			undecided := 0
			for _, g := range groups {
				if !g.Decided {
					undecided++
				}
			}
			data["VariantUndecided"] = undecided
			for i := range files {
				if files[i].Episode == e.Progress+1 && !files[i].Hidden {
					data["NextFile"] = &files[i]
					break
				}
			}
		}
	}
	if acc, err := s.Store.GetSyncAccount(u.ID, "anilist"); err == nil && acc.Token != "" && acc.Push && e.Media.ExtID("anilist") != "" {
		data["AniListPush"] = true
	}
	p := s.page(r, e.Media.Title+" · "+e.Media.Type.Info().Name, string(e.Media.Type), data) // "Title · Anime · GoTracker"
	p.Type = e.Media.Type
	p.Desc = metaDesc(e.Media.Description)
	s.render(w, "entry", p)
}

func (s *Server) entryPost(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	if v := r.FormValue("status"); v != "" {
		st, custom := splitStatus(v)
		e.Status, e.CustomStatus = st, custom
	}
	if v := r.FormValue("priority"); v != "" {
		e.Priority = formInt(r, "priority")
	}
	if v := strings.TrimSpace(r.FormValue("score")); v == "" || v == "0" {
		e.Score = nil
	} else if f, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err == nil {
		sc := rs.FromUser(f)
		e.Score = &sc
	}
	e.Progress = formInt(r, "progress")
	e.Repeats = formInt(r, "repeats")
	e.Owned = r.FormValue("owned") == "on"
	e.OwnedFormat = strings.TrimSpace(r.FormValue("owned_format"))
	e.Favorite = r.FormValue("favorite") == "on"
	e.Private = r.FormValue("private") == "on"
	e.StartDate = core.NormDate(r.FormValue("start_date"))
	e.EndDate = core.NormDate(r.FormValue("end_date"))
	if v := strings.TrimSpace(r.FormValue("playtime_hours")); v != "" {
		if f, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err == nil {
			e.PlaytimeMin = int(f*60 + 0.5)
		}
	} else {
		e.PlaytimeMin = 0
	}
	if _, ok := r.Form["notes"]; ok || r.FormValue("notes") != "" {
		if !core.IsEncrypted(e.Notes) || r.FormValue("notes") != "" {
			e.Notes = r.FormValue("notes")
		}
	}
	if _, ok := r.Form["tags"]; ok {
		e.Tags = splitComma(r.FormValue("tags"))
	}
	if u.Settings.AdvancedScoring {
		subs := map[string]float64{}
		var sum float64
		for i, c := range u.Settings.Categories() {
			v := strings.TrimSpace(r.FormValue("sub_" + strconv.Itoa(i)))
			if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
				x := rs.FromUser(f)
				subs[c] = x
				sum += x
			}
		}
		if _, sent := r.Form["sub_0"]; sent {
			e.SubScores = subs
			if u.Settings.AutoOverall && len(subs) > 0 {
				avg := sum / float64(len(subs))
				e.Score = &avg
			}
		}
	}
	if _, ok := r.Form["review"]; ok {
		if !core.IsEncrypted(e.Review) || r.FormValue("review") != "" {
			e.Review = strings.TrimSpace(r.FormValue("review"))
		}
	}
	asJSON := r.Header.Get("Accept") == "application/json"
	if err := s.Store.UpdateEntry(e); err != nil {
		if asJSON {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "", err.Error())
		return
	}
	s.afterUpdate(u, e)
	// "Add a copy" next to Owned: a copy in Owned & inventory, from a template
	msg := "Saved"
	if tpl := r.FormValue("owned_tpl"); e.Owned && tpl != "" {
		if _, err := s.bulkAddCopies(u, []int64{e.ID}, tpl); err != nil {
			if asJSON {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "", err.Error())
			return
		}
		msg = "Saved, and a copy added to Owned & inventory"
		if ne, err := s.Store.GetEntry(u.ID, e.ID); err == nil {
			e = ne
		}
	}
	if asJSON {
		writeJSON(w, 200, entrySummary(e, rs))
		return
	}
	redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), msg, "")
}

// entryQuick handles AJAX actions from cards and the detail page.
func (s *Server) entryQuick(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	switch r.FormValue("action") {
	case "inc":
		n := formInt(r, "n")
		if n == 0 {
			n = 1
		}
		e.Progress += n
	case "dec":
		if e.Progress > 0 {
			e.Progress--
		}
	case "progress":
		e.Progress = formInt(r, "value")
	case "status":
		old := e.Status
		e.Status, e.CustomStatus = splitStatus(r.FormValue("value"))
		// moving to watching or completed when a start / finish date is already
		// there: keep it, use today, or ask (Settings → Preferences)
		if field, date := datesKept(old, e); field != "" {
			mode := r.FormValue("dates")
			if mode == "" {
				mode = u.Settings.DateOnStatus
			}
			switch mode {
			case "today":
				if field == "start" {
					e.StartDate = core.Today()
				} else {
					e.EndDate = core.Today()
				}
			case "keep":
			default:
				writeJSON(w, 200, map[string]any{"ask_dates": field, "date": date, "date_text": fmtDate(date), "status": e.Status})
				return
			}
		}
	case "score":
		v := strings.TrimSpace(r.FormValue("value"))
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			sc := rs.FromUser(f)
			e.Score = &sc
		} else {
			e.Score = nil
		}
	case "owned":
		e.Owned = !e.Owned
	case "favorite":
		e.Favorite = !e.Favorite
	case "clear_end":
		e.EndDate = ""
	case "priority":
		e.Priority = formInt(r, "value")
	case "repeats_step":
		e.Repeats += formInt(r, "value")
		if e.Repeats < 0 {
			e.Repeats = 0
		}
	case "score_step":
		cur := 0.0
		if e.Score != nil {
			cur = rs.ToUser(*e.Score)
		}
		v := cur + parseFloat(r.FormValue("value"))
		if v > rs.Max {
			v = rs.Max
		}
		if v <= 0 {
			e.Score = nil
		} else {
			sc := rs.FromUser(v)
			e.Score = &sc
		}
	case "playtime":
		e.PlaytimeMin += int(parseFloat(r.FormValue("hours"))*60 + 0.5)
	case "complete":
		e.Status = core.Completed
	case "plays":
		e.Progress++
		if e.Status == core.Planned {
			e.Status = core.Current
		}
	default:
		writeJSON(w, 400, map[string]string{"error": "unknown action"})
		return
	}
	if !validStatus(e.Status) {
		writeJSON(w, 400, map[string]string{"error": "invalid status"})
		return
	}
	if err := s.Store.UpdateEntry(e); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	s.afterUpdate(u, e)
	out := entrySummary(e, rs)
	out["status_text"] = u.Settings.StatusLabelFor(e.Status, e.Media.Type, e.CustomStatus)
	out["status_color"] = u.Settings.StatusColorFor(e.Status, e.CustomStatus)
	out["status_value"] = string(e.Status)
	if e.CustomStatus != "" {
		out["status_value"] = string(e.Status) + ":" + e.CustomStatus
	}
	if e.StartDate != "" {
		out["start_text"] = fmtDate(e.StartDate)
	}
	if e.EndDate != "" {
		out["took_text"] = tookText(e.StartDate, e.EndDate, e.Media.Type.Info().ConsumeWord)
		out["end_text"] = fmtDate(e.EndDate)
	}
	writeJSON(w, 200, out)
}

func validStatus(st core.Status) bool {
	for _, x := range core.Statuses {
		if x == st {
			return true
		}
	}
	return false
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
	return f
}

func entrySummary(e *core.Entry, rs core.RatingSystem) map[string]any {
	out := map[string]any{"id": e.ID, "status": e.Status, "status_label": e.Status.Label(e.Media.Type), "progress": e.Progress, "total": e.Media.TotalUnits,
		"pct": e.ProgressPct(), "owned": e.Owned, "favorite": e.Favorite, "repeats": e.Repeats, "playtime_minutes": e.PlaytimeMin,
		"start_date": e.StartDate, "end_date": e.EndDate, "watched": core.FormatMinutes(e.WatchedMinutes())}
	if e.Score != nil {
		out["score"] = *e.Score
		out["score_display"] = rs.Format(*e.Score)
		out["score_user"] = rs.ToUser(*e.Score) // in the user's rating system, for inputs
	}
	return out
}

// afterUpdate pushes changes to linked services (AniList) in the background.
func (s *Server) afterUpdate(u *core.User, e *core.Entry) {
	if e.Media == nil || e.Media.ExtID("anilist") == "" {
		return
	}
	acc, err := s.Store.GetSyncAccount(u.ID, "anilist")
	if err != nil || acc.Token == "" || !acc.Push || core.IsEncrypted(acc.Token) {
		return
	}
	cp := *e
	go func() {
		pushMu.Lock() // one at a time, so quick +1s don't overtake each other
		defer pushMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := apis.AniListPush(ctx, acc.Token, &cp); err != nil {
			log.Printf("AniList push %s: %v", core.LogSafe(cp.Media.Title), err) // #nosec G706 -- LogSafe strips control characters
			s.Store.MarkSynced(u.ID, "anilist", "push failed: "+err.Error())
		}
	}()
}

func (s *Server) entryDelete(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if r.FormValue("remote") == "on" {
		if acc, err := s.Store.GetSyncAccount(u.ID, "anilist"); err == nil && acc.Token != "" && !core.IsEncrypted(acc.Token) {
			ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
			_ = apis.AniListDelete(ctx, acc.Token, e.Media)
			cancel()
		}
	}
	_ = s.Store.DeleteEntryBy(u.ID, e.ID, "web")
	redirectMsg(w, r, "/library/"+string(e.Media.Type), "Removed “"+e.Media.Title+"”", "")
}

func (s *Server) entryRefresh(w http.ResponseWriter, r *http.Request) {
	core.Logf("Refreshing entry %s…", r.PathValue("id"))
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	back := fmt.Sprintf("/entry/%d", e.ID)
	if r.FormValue("to") == "recs" { // the Refresh button beside the recommendations
		back += "#recs"
	}
	s.Store.ExpireMediaLookups(e.MediaID) // its theme songs and people are asked for again too
	err := s.refreshMedia(ctx, e.Media)
	if wantsJSON(r) { // one part of the page asked: it puts in only that part, so nothing being typed is lost
		if err != nil {
			msg := "Refresh failed: " + err.Error()
			if u := s.currentUser(r); looksInternal(msg) && (u == nil || !u.IsAdmin) {
				core.RecordError(msg) // the details are for admins (error log)
				msg = genericErr
			}
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": msg})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if err != nil {
		redirectMsg(w, r, back, "", "Refresh failed: "+err.Error()+" — try “Find metadata” to pick a source.")
		return
	}
	if r.FormValue("to") == "recs" && e.Media.Extra["recs"] == "" {
		redirectMsg(w, r, back, "Asked again, but there are no recommendations for this title yet", "")
		return
	}
	redirectMsg(w, r, back, "Metadata refreshed", "")
}

// refreshMedia re-fetches metadata by external ids and applies non-destructive updates.
func (s *Server) refreshMedia(ctx context.Context, m *core.Media) error {
	if len(m.IDs) == 0 {
		return errors.New("no linked source")
	}
	src, err := s.Reg.FetchByIDs(ctx, m)
	if err != nil {
		return err
	}
	if core.ApplyFields(m, src, core.RefreshFields(m, src)) {
		meta.CacheImages(ctx, m, s.Store.ImagesDir())
	}
	m.MetaUpdatedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
	s.prefetchPeople(ctx, m)
	return s.Store.SaveMedia(m)
}

func (s *Server) entryLists(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if name := strings.TrimSpace(r.FormValue("new_list")); name != "" {
		l := &core.List{UserID: u.ID, Name: name}
		if s.Store.SaveList(l) == nil {
			_ = s.Store.SetListMembership(u.ID, l.ID, e.ID, true)
		}
	}
	_ = r.ParseForm()
	chosen := map[string]bool{}
	for _, v := range r.Form["list"] {
		chosen[v] = true
	}
	for _, l := range s.Store.Lists(u.ID) {
		if r.FormValue("new_list") != "" && l.Name == strings.TrimSpace(r.FormValue("new_list")) {
			continue
		}
		_ = s.Store.SetListMembership(u.ID, l.ID, e.ID, chosen[strconv.FormatInt(l.ID, 10)])
	}
	redirectMsg(w, r, fmt.Sprintf("/entry/%d#lists", e.ID), "Lists updated", "")
}

// activityEdit: POST /activity/{id}/edit — day (YYYY-MM-DD) and amount, to
// put a wrong date or count right.
func (s *Server) activityEdit(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	day := strings.TrimSpace(r.FormValue("day"))
	if _, err := time.Parse("2006-01-02", day); err != nil || day > time.Now().AddDate(0, 0, 1).Format("2006-01-02") {
		redirectMsg(w, r, r.Referer(), "", "Pick a date that isn't in the future")
		return
	}
	n := formInt(r, "amount")
	if n < 0 || n > 100000 {
		n = 0
	}
	if err := s.Store.EditActivity(u.ID, pathID(r, "id"), day, n); err != nil {
		redirectMsg(w, r, r.Referer(), "", err.Error())
		return
	}
	redirectMsg(w, r, r.Referer(), "Activity changed", "")
}

func (s *Server) activityDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.Store.DeleteActivity(u.ID, pathID(r, "id"))
	redirect(w, r, r.Referer())
}

// ---------- lists ----------

func (s *Server) listsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.render(w, "lists", s.page(r, "Lists", "lists", map[string]any{"Lists": s.Store.Lists(u.ID), "Shared": s.Store.PublicLists(u.ID), "Smart": s.smartCards(r, u)}))
}

func (s *Server) listsPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	l := &core.List{UserID: u.ID, Name: strings.TrimSpace(r.FormValue("name")), Description: r.FormValue("description")}
	if err := s.Store.SaveList(l); err != nil {
		redirectMsg(w, r, "/lists", "", err.Error())
		return
	}
	redirect(w, r, fmt.Sprintf("/lists/%d", l.ID))
}

func (s *Server) listPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	l, err := s.Store.GetList(u.ID, pathID(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	f, d := s.libraryFilter(r, u)
	f.ListID = l.ID
	s.finishLib(d, f)
	d.BaseURL, d.Heading, d.ShowType, d.List = fmt.Sprintf("/lists/%d", l.ID), l.Name, true, l
	s.render(w, "library", s.page(r, l.Name, "lists", d))
}

func (s *Server) listUpdate(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	l, err := s.Store.GetList(u.ID, pathID(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	l.Name, l.Description = strings.TrimSpace(r.FormValue("name")), r.FormValue("description")
	_ = s.Store.SaveList(l)
	redirect(w, r, fmt.Sprintf("/lists/%d", l.ID))
}

// listDelete deletes a list. Its entries stay in the library unless the form
// asks for them to go too (entries=delete), and then a backup is made first.
func (s *Server) listDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	l, err := s.Store.GetList(u.ID, pathID(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if r.FormValue("entries") != "delete" {
		s.Store.DeleteList(u.ID, l.ID)
		redirectMsg(w, r, "/lists", "List “"+l.Name+"” deleted — its entries stay in your library", "")
		return
	}
	ids := s.Store.ListEntryIDs(u.ID, l.ID)
	if len(ids) > 0 {
		if _, err := s.Store.Backup("before-delete-list"); err != nil {
			redirectMsg(w, r, fmt.Sprintf("/lists/%d", l.ID), "", "Could not make a backup first, so nothing was deleted: "+err.Error())
			return
		}
	}
	n := 0
	for _, id := range ids {
		if s.Store.DeleteEntryBy(u.ID, id, "list") == nil {
			n++
		}
	}
	s.Store.DeleteList(u.ID, l.ID)
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "delete", Source: "list", Detail: fmt.Sprintf("Deleted the list %s and its %d entries", l.Name, n)})
	redirectMsg(w, r, "/lists", fmt.Sprintf("List “%s” and its %d entries deleted. A backup was saved first (Admin → Database).", l.Name, n), "")
}

// listsManage handles the Manage lists table: merge, copy into, empty.
func (s *Server) listsManage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	l, err := s.Store.GetList(u.ID, id)
	if err != nil {
		redirectMsg(w, r, "/lists#manage", "", "That list is gone")
		return
	}
	into, _ := strconv.ParseInt(r.FormValue("into"), 10, 64)
	switch r.FormValue("op") {
	case "rename":
		l.Name, l.Description = strings.TrimSpace(r.FormValue("name")), r.FormValue("description")
		if err := s.Store.SaveList(l); err != nil {
			redirectMsg(w, r, "/lists#manage", "", err.Error())
			return
		}
		redirectMsg(w, r, "/lists#manage", "Saved “"+l.Name+"”", "")
	case "copy", "merge":
		if into == l.ID {
			redirectMsg(w, r, "/lists#manage", "", "Choose another list")
			return
		}
		n, err := s.Store.CopyListItems(u.ID, l.ID, into)
		if err != nil {
			redirectMsg(w, r, "/lists#manage", "", "Choose another list")
			return
		}
		msg := fmt.Sprintf("Copied: %d new entries", n)
		if r.FormValue("op") == "merge" {
			s.Store.DeleteList(u.ID, l.ID)
			msg = fmt.Sprintf("Merged “%s” into the other list (%d new entries); “%s” is gone, its entries stay in your library", l.Name, n, l.Name)
		}
		redirectMsg(w, r, "/lists#manage", msg, "")
	case "clear":
		_ = s.Store.ClearList(u.ID, l.ID)
		redirectMsg(w, r, "/lists#manage", "Emptied “"+l.Name+"” — the entries stay in your library", "")
	default:
		redirectMsg(w, r, "/lists#manage", "", "Unknown action")
	}
}

// splitStatus turns "paused:might-continue" into (paused, "might-continue").
func splitStatus(v string) (core.Status, string) {
	if i := strings.Index(v, ":"); i > 0 {
		return core.Status(v[:i]), v[i+1:]
	}
	return core.Status(v), ""
}

// playNowInfo is the "Play now / Read now / Open now" button on an entry.
type playNowInfo struct {
	URL   string // the built-in player/reader (empty = open externally)
	Label string
	Icon  string
}

// playNow picks what to open for an entry with local files: the next episode
// after your progress, otherwise the first file. Games and other folders open
// in their own app.
func (s *Server) playNow(u *core.User, e *core.Entry) *playNowInfo {
	if e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		return nil
	}
	if t := e.Media.Type; t == core.Game || t == core.VN || t == core.Mod {
		// a game starts its own program (Open folder location opens the folder)
		return &playNowInfo{Label: "Play now", Icon: "play"}
	}
	files, _, err := s.entryMediaFiles(e)
	if err != nil {
		return nil
	}
	if len(files) == 0 {
		if fi, err := os.Stat(e.LocalPath); err == nil && fi.IsDir() {
			return &playNowInfo{Label: "Open now", Icon: "external"}
		}
		return nil
	}
	pick := files[0]
	for _, f := range files {
		if f.Episode > 0 && f.Episode == e.Progress+1 && !f.Hidden {
			pick = f
			break
		}
	}
	pick = preferVariant(files, pick, s.Store.FilePrefs(e.ID)[""].Label)
	pn := &playNowInfo{URL: fmt.Sprintf("/play/%d?f=%d", e.ID, pick.Index), Icon: "play"}
	switch pick.Kind {
	case "video", "audio":
		pn.Label = "Play now"
		if pick.Episode > 0 && len(files) > 1 {
			pn.Label = fmt.Sprintf("Play episode %d", pick.Episode)
		}
	case "epub", "pdf", "comic":
		pn.Label, pn.Icon = "Read now", "book"
	default:
		pn.Label, pn.URL, pn.Icon = "Open now", "", "external"
	}
	return pn
}

// clearStrayEndDates removes the finish date from every entry in a library
// that isn't completed (POST /library/{type}/clear-stray-ends).
func (s *Server) clearStrayEndDates(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.PathValue("type"))
	if !t.Valid() {
		http.NotFound(w, r)
		return
	}
	n := s.Store.ClearStrayEndDates(u.ID, t)
	redirectMsg(w, r, "/library/"+string(t), fmt.Sprintf("Cleared the finish date of %d %s that %s not completed", n, plural(n, "entry", "entries"), plural(n, "is", "are")), "")
}

// datesKept says which existing date a status change would keep: "start" when
// moving to watching / rewatching with a start date already set, "end" when
// moving to completed with a finish date already set.
func datesKept(old core.Status, e *core.Entry) (string, string) {
	if old == e.Status {
		return "", ""
	}
	if (e.Status == core.Current || e.Status == core.Repeating) && e.StartDate != "" && e.StartDate != core.Today() {
		return "start", e.StartDate
	}
	if e.Status == core.Completed && e.EndDate != "" && e.EndDate != core.Today() {
		return "end", e.EndDate
	}
	return "", ""
}

// favGroup is one heading on the grouped favourites page.
type favGroup struct {
	Label, Icon string
	Entries     []*core.Entry
	People      []core.FavPerson
}

// favGroups sorts favourites into Movies, Anime, … and Characters, Actors &
// voice actors, Musicians and Staff.
func favGroups(es []*core.Entry, people []core.FavPerson) []favGroup {
	var out []favGroup
	byType := map[core.MediaType]int{}
	for _, t := range core.AllTypes() {
		byType[t.Key] = -1
	}
	for _, e := range es {
		t := e.Media.Type
		i, ok := byType[t]
		if !ok || i < 0 {
			info := t.Info()
			out = append(out, favGroup{Label: info.Name, Icon: info.Icon})
			i = len(out) - 1
			byType[t] = i
		}
		out[i].Entries = append(out[i].Entries, e)
	}
	order := map[string]int{}
	for i, t := range core.AllTypes() {
		order[t.Name] = i
	}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Label] < order[out[j].Label] })
	kinds := []favGroup{{Label: "Characters", Icon: "user"}, {Label: "Actors & voice actors", Icon: "mic"}, {Label: "Musicians", Icon: "music"}, {Label: "Staff members", Icon: "users"}}
	for _, p := range people {
		role := strings.ToLower(p.Role)
		k := 3
		switch {
		case p.Kind == "character":
			k = 0
		case strings.Contains(role, "actor") || strings.Contains(role, "actress") || strings.Contains(role, "voice") || strings.Contains(role, "cast") || strings.Contains(role, "seiyuu"):
			k = 1
		case strings.Contains(role, "music") || strings.Contains(role, "compos") || strings.Contains(role, "singer") || strings.Contains(role, "vocal") ||
			strings.Contains(role, "band") || strings.Contains(role, "artist") || strings.Contains(role, "theme song") || strings.Contains(role, "performer"):
			k = 2
		}
		kinds[k].People = append(kinds[k].People, p)
	}
	for _, g := range kinds {
		if len(g.People) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// splitCompanies splits a comma-separated list of companies, keeping
// "Extremely OK Games, Ltd." in one piece.
func splitCompanies(s string) []string {
	var out []string
	for _, p := range splitComma(s) {
		k := strings.ToLower(strings.TrimRight(p, "."))
		if len(out) > 0 && companySuffix[k] {
			out[len(out)-1] += ", " + p
			continue
		}
		out = append(out, p)
	}
	return out
}

var companySuffix = map[string]bool{"ltd": true, "inc": true, "llc": true, "co": true, "corp": true, "gmbh": true, "s.a": true, "sa": true, "ag": true, "plc": true, "llp": true, "pty": true, "kk": true, "bv": true, "ab": true, "oy": true, "srl": true, "s.r.l": true}

// favTabs: the tabs of Favourites — everything, characters, staff, the
// studios / tags / genres your favourite titles share, and each library.
func (s *Server) favTabs(u *core.User, d *libData, tab string) {
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Favorite: true, NoAdult: !u.Settings.ShowAdult, Limit: 100000})
	var chars, staff []core.FavPerson
	for _, p := range d.People {
		if p.Kind == "character" {
			chars = append(chars, p)
		} else {
			staff = append(staff, p)
		}
	}
	count := func(get func(e *core.Entry) []string, href func(n string, e *core.Entry) string) []favCount {
		m := map[string]*favCount{}
		var order []string
		for _, e := range all {
			for _, n := range get(e) {
				if n == "" || core.IsEncrypted(n) {
					continue
				}
				k := strings.ToLower(n)
				if m[k] == nil {
					m[k] = &favCount{Name: n, Href: href(n, e)}
					order = append(order, k)
				}
				m[k].N++
			}
		}
		out := make([]favCount, 0, len(order))
		for _, k := range order {
			out = append(out, *m[k])
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].N > out[j].N })
		return out
	}
	studios := count(func(e *core.Entry) []string { return e.Media.Studios }, func(n string, _ *core.Entry) string {
		return "/library/all?fav=1&studio=" + url.QueryEscape(n)
	})
	tags := count(func(e *core.Entry) []string { return append(append([]string{}, e.Tags...), e.Media.Tags...) }, func(n string, _ *core.Entry) string { return "/library/all?fav=1&tag=" + url.QueryEscape(n) })
	genres := count(func(e *core.Entry) []string { return e.Media.Genres }, func(n string, _ *core.Entry) string { return "/library/all?fav=1&genre=" + url.QueryEscape(n) })
	byType := map[core.MediaType]int{}
	for _, e := range all {
		byType[e.Media.Type]++
	}
	add := func(key, label, icon string, n int) {
		href := "/favorites"
		if key != "" {
			href += "?tab=" + url.QueryEscape(key)
		}
		d.FavTabs = append(d.FavTabs, favTab{Key: key, Label: label, Icon: icon, Href: href, N: n, On: key == tab})
	}
	add("", "Everything", "layers", len(all))
	add("characters", "Characters", "user", len(chars))
	add("staff", "Staff & cast", "users", len(staff))
	add("studios", "Studios", "building", len(studios))
	add("tags", "Tags", "tag", len(tags))
	add("genres", "Genres", "tag", len(genres))
	for _, ti := range core.AllTypes() {
		if n := byType[ti.Key]; (n > 0 && !u.Settings.TypeHidden(ti.Key)) || string(ti.Key) == tab {
			add(string(ti.Key), ti.Name, ti.Icon, n)
		}
	}
	switch tab { // the people belong to "Everything" and to their own two tabs only
	case "characters":
		d.FavPane, d.People = tab, chars
	case "staff":
		d.FavPane, d.People = tab, staff
	case "studios":
		d.FavPane, d.FavCount, d.People = tab, studios, nil
	case "tags":
		d.FavPane, d.FavCount, d.People = tab, tags, nil
	case "genres":
		d.FavPane, d.FavCount, d.People = tab, genres, nil
	default:
		if core.MediaType(tab).Valid() {
			d.People = nil // a library's tab: its titles only
		}
	}
}

// onThisComputer keeps the titles you can carry on with from files on this
// computer; when there are none it keeps them all (so the section isn't empty).
func onThisComputer(list []*core.Entry) []*core.Entry {
	var local []*core.Entry
	for _, e := range list {
		if e.LocalPath != "" {
			local = append(local, e)
		}
	}
	if len(local) == 0 {
		return list
	}
	return local
}

// sameCast: the same people, characters, roles and pictures in the same order.
func sameCast(a, b []core.Person) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Character != b[i].Character || a[i].Role != b[i].Role || a[i].Image != b[i].Image || a[i].ActorImage != b[i].ActorImage {
			return false
		}
	}
	return true
}

// pickedFilters names the season, country, store… the page is filtered
// by; each one's URL is this page without it.
func pickedFilters(at *url.URL, adv map[string]string) []filterChip {
	var out []filterChip
	for _, k := range []string{"season", "country", "age_only", "store", "platform", "installed"} {
		v := adv[k]
		if v == "" {
			continue
		}
		q := at.Query()
		q.Del(k)
		q.Del("page")
		link := at.Path
		if s := q.Encode(); s != "" {
			link += "?" + s
		}
		switch k {
		case "store":
			if g := core.GameStoreByKey(v); g != nil {
				v = g.Name
			} else if v == core.ManyStores {
				v = "In two or more stores"
			}
		case "installed":
			if v == "1" {
				v = "Installed"
			} else {
				v = "Not installed"
			}
		case "country":
			v = core.CountryName(v)
		case "age_only":
			if v == "0" {
				v = "All ages"
			} else {
				v = "Ages " + v + "+"
			}
		}
		out = append(out, filterChip{Name: v, URL: link})
	}
	return out
}

// filterChip is a smart list shown as a quick filter on its library page.
type filterChip struct {
	ID     int64
	Name   string
	URL    string
	Active bool
}

func (s *Server) filterChips(u *core.User, base, here string) []filterChip {
	var out []filterChip
	for _, sl := range s.Store.SmartLists(u.ID) {
		path, _, _ := strings.Cut(sl.URL, "?")
		if path != base {
			continue
		}
		out = append(out, filterChip{ID: sl.ID, Name: sl.Name, URL: sl.URL, Active: sl.URL == here})
	}
	return out
}
