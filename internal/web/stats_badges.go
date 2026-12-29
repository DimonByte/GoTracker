package web

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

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
	Shares         []statusShare
	Higher, Lower  []disagree
	Gap            float64 // the least difference listed, out of 10
	Compared       int     // scored titles that have an average to compare with
	Badges         []badge // the best badge earned in each group
	NextBadges     []badge // the closest ones still locked
	AllBadges      []badgeGroup
	EarnedCount    int
	TotalCount     int
}

// statusShare is the part of the library in one status ("Completed 62%").
type statusShare struct {
	Label  string
	Status core.Status
	N, Pct int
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
	Kind             core.MediaType // for "finish N <type>" badges
	Day              string         // when it was earned (YYYY-MM-DD)
	Approx           bool           // Day is "by then" (earned before dates were kept)
	Rarity           int            // 0 common … 4 legendary (see badgeRarity)
}

// RarityName and RarityKey name how hard a badge is to get, for people and for CSS.
// i18n: text
func (b badge) RarityName() string {
	return [...]string{"Common", "Uncommon", "Rare", "Epic", "Legendary"}[clamp(b.Rarity, 0, 4)]
}

func (b badge) RarityKey() string { return strings.ToLower(b.RarityName()) }

// rarityTop is the rarity of the last level of each group; its earlier levels
// lead up to it. Groups that take years end at legendary, the ones a few
// clicks can finish (lists, tags, plans…) stay lower. The rest end at epic.
// i18n: text
var rarityTop = map[string]int{
	"Progress": 4, "Time": 4, "Active days": 4, "Streaks": 4, "Scores": 4, "Collection": 4, "Best year": 4, "Marathons": 4,
	"Lists": 1, "Tags": 2, "Plans": 1, "Dropped": 1, "Notes": 2, "Local files": 2, "Multitasking": 1, "Favourites": 2,
}

// badgeRarity is the rarity of level i of n in a group.
func badgeRarity(group string, kind core.MediaType, i, n int) int {
	top, ok := rarityTop[group]
	if !ok {
		top = 3
	}
	if kind != "" { // "1000 anime watched"
		top = 4
	}
	if n < 2 {
		return 0
	}
	return i * top / (n - 1)
}

// badgeGroup is every level of one kind of badge, earned or not.
type badgeGroup struct {
	Name   string
	Badges []badge
}

// badgeCounts are the totals badges are earned from.
type badgeCounts struct {
	completedBy                                        map[core.MediaType]int
	units, hours, rewatches, scored, owned, streak     int
	activeDays, favorites, reviews, planned, dropped   int
	perfect, genres, decades, classics, fresh, longOne int
	typesDone, lists, current                          int
	// more badges
	binge, vintage, epic, countries, bestYear, notes int
	tagged, local, sequels, shorts, languages        int
}

// tasteGaps are the choices for how far a score must be from the average
// (out of 10) before a title is listed under "You liked these more than most"
// or "Everyone loved these; you didn't".
var tasteGaps = []float64{0.5, 1, 1.5, 2, 2.5, 3, 4, 5}

func tasteGap(u *core.User) float64 {
	if u.Settings.TasteGap > 0 {
		return u.Settings.TasteGap
	}
	return 2
}

// settingsTasteGap: POST /settings/taste-gap (the select on Statistics).
func (s *Server) settingsTasteGap(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	v := parseFloat(r.FormValue("gap"))
	for _, g := range tasteGaps {
		if g == v {
			st.TasteGap = v
			_ = s.Store.SaveUserSettings(u.ID, st)
		}
	}
	back := "/stats"
	if t := core.MediaType(r.FormValue("type")); t.Valid() {
		back += "?type=" + string(t)
	}
	redirect(w, r, back+"#taste")
}

func (s *Server) moreStats(u *core.User, t core.MediaType, longestStreak int) moreStats {
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t})
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	x := moreStats{Gap: tasteGap(u)}
	var finished, ended, mins int
	c := badgeCounts{completedBy: map[core.MediaType]int{}, streak: longestStreak}
	genres, decades := map[string]bool{}, map[int]bool{}
	countries, languages, perYear := map[string]bool{}, map[string]bool{}, map[int]int{}
	byStatus := map[core.Status]int{}
	for _, e := range entries {
		m := e.Media
		if m == nil {
			continue
		}
		byStatus[e.Status]++
		w := e.WatchedMinutes()
		mins += w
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
			x.CompletedMins += w
			finished++
			ended++
			c.completedBy[m.Type]++
			for _, g := range m.Genres {
				genres[strings.ToLower(g)] = true
			}
			if m.Year > 0 {
				decades[m.Year/10] = true
				if m.Year < 1990 {
					c.classics++
				}
				if y := yearOf(e.EndDate); y > 0 && y == m.Year {
					c.fresh++
				}
			}
			if m.TotalUnits >= 100 && m.Type.Info().Unit != "" {
				c.longOne++
			}
			if m.TotalUnits > 1 && e.StartDate != "" && len(e.StartDate) >= 10 && len(e.EndDate) >= 10 && e.StartDate[:10] == e.EndDate[:10] {
				c.binge++ // a whole series in one day
			}
			if m.Year > 0 && m.Year < 1960 {
				c.vintage++
			}
			if m.Runtime > 0 && max(m.TotalUnits, 1)*m.Runtime >= 50*60 {
				c.epic++
			}
			if m.Runtime > 0 && m.Runtime <= 15 && m.TotalUnits <= 1 {
				c.shorts++
			}
			if v := strings.ToUpper(strings.TrimSpace(m.Country)); v != "" {
				countries[v] = true
			}
			if v := strings.ToLower(strings.TrimSpace(m.Language)); v != "" {
				languages[v] = true
			}
			if y := yearOf(e.EndDate); y > 0 {
				perYear[y]++
			}
			if strings.Contains(strings.ToLower(m.Title), "season 2") || strings.Contains(strings.ToLower(m.Title), " 2nd season") || strings.HasSuffix(strings.TrimSpace(m.Title), " 2") || strings.Contains(m.Title, " II") {
				c.sequels++
			}
		case core.Dropped:
			x.Dropped++
			ended++
		case core.Current, core.Repeating:
			c.current++
			x.InProgressMins += w
			if m.TotalUnits > e.Progress && m.Runtime > 0 && m.Type.Info().Unit != "" {
				x.LeftMins += (m.TotalUnits - e.Progress) * m.Runtime
			}
		case core.Planned:
			c.planned++
			if m.Runtime > 0 {
				x.BacklogMins += max(m.TotalUnits, 1) * m.Runtime
			}
		}
		if e.Owned {
			c.owned++
		}
		if strings.TrimSpace(e.Notes) != "" && !core.IsEncrypted(e.Notes) {
			c.notes++
		}
		if len(e.Tags) > 0 {
			c.tagged++
		}
		if e.LocalPath != "" {
			c.local++
		}
		if e.Favorite {
			c.favorites++
		}
		if strings.TrimSpace(e.Review) != "" && !core.IsEncrypted(e.Review) {
			c.reviews++
		}
		if e.Score != nil {
			x.Scored++
			if *e.Score >= 95 {
				c.perfect++
			}
			if avg, _ := m.SiteAverage(); avg > 0 {
				x.Compared++
				d := disagree{E: e, You: rs.Format(*e.Score), Avg: rs.Format(avg), Diff: math.Round(*e.Score - avg)}
				if d.Diff >= x.Gap*10 {
					x.Higher = append(x.Higher, d)
				} else if d.Diff <= -x.Gap*10 {
					x.Lower = append(x.Lower, d)
				}
			}
		}
	}
	if ended > 0 {
		x.CompletionRate = finished * 100 / ended
	}
	if n := len(entries); n > 0 {
		for _, st := range core.Statuses {
			if byStatus[st] > 0 || st == core.Completed || st == core.Planned {
				x.Shares = append(x.Shares, statusShare{Label: u.Settings.StatusLabelFor(st, t, ""), Status: st, N: byStatus[st], Pct: byStatus[st] * 100 / n})
			}
		}
	}
	sort.Slice(x.Higher, func(i, j int) bool { return x.Higher[i].Diff > x.Higher[j].Diff })
	sort.Slice(x.Lower, func(i, j int) bool { return x.Lower[i].Diff < x.Lower[j].Diff })
	// all of them are kept: the page shows 5 and a "Show all" button
	if len(x.Higher) > 200 {
		x.Higher = x.Higher[:200]
	}
	if len(x.Lower) > 200 {
		x.Lower = x.Lower[:200]
	}
	if !u.Settings.NoBadges {
		c.units, c.hours, c.rewatches, c.scored, c.dropped = x.UnitsDone, mins/60, x.Rewatches, x.Scored, x.Dropped
		c.genres, c.decades = len(genres), len(decades)
		c.countries, c.languages = len(countries), len(languages)
		for _, n := range perYear {
			c.bestYear = max(c.bestYear, n)
		}
		for _, n := range c.completedBy {
			if n > 0 {
				c.typesDone++
			}
		}
		c.activeDays = s.Store.ComputeStats(u.ID, t).ActiveDays
		if t == "" {
			c.lists = len(s.Store.Lists(u.ID))
		}
		x.Badges, x.NextBadges, x.AllBadges = buildBadges(t, c)
		days := s.badgeDays(u, x.AllBadges, t == "")
		stamp := func(b *badge) {
			if d, ok := days[b.Name]; ok && b.Earned {
				b.Day, b.Approx = strings.TrimPrefix(d, "~"), strings.HasPrefix(d, "~")
			}
		}
		for i := range x.Badges {
			stamp(&x.Badges[i])
		}
		for gi := range x.AllBadges {
			for bi := range x.AllBadges[gi].Badges {
				stamp(&x.AllBadges[gi].Badges[bi])
			}
		}
		for _, g := range x.AllBadges {
			for _, b := range g.Badges {
				x.TotalCount++
				if b.Earned {
					x.EarnedCount++
				}
			}
		}
	}
	return x
}

func yearOf(date string) int {
	if len(date) >= 4 {
		var y int
		if _, err := fmt.Sscanf(date[:4], "%d", &y); err == nil {
			return y
		}
	}
	return 0
}

// badgeTrack is the levels of one kind of badge, as they are written.
type badgeTrack struct {
	group, name, desc, icon string
	have                    int
	steps                   []int
	one                     string // name for a step of 1 ("First TV show watched")
	kind                    core.MediaType
}

func badgeTracks(t core.MediaType, c badgeCounts) []badgeTrack {
	var tracks []badgeTrack
	for _, ti := range core.AllTypes() {
		if t != "" && ti.Key != t {
			continue
		}
		// sentence case (design kit §4): "First TV show watched", "10 movies watched"
		name, one := midWords(ti.Name), midWords(ti.Singular)
		tracks = append(tracks, badgeTrack{upFirst(name) + " " + doneWord(ti), "%d " + name + " " + doneWord(ti), "Finish %d " + name, ti.Icon,
			c.completedBy[ti.Key], []int{1, 10, 25, 50, 100, 250, 500, 1000}, "First " + one + " " + doneWord(ti), ti.Key})
	}
	unit := "episodes & chapters"
	if t != "" && t.Info().Unit != "" {
		unit = strings.ToLower(t.Info().Unit)
	}
	tracks = append(tracks,
		badgeTrack{"Progress", "%d " + unit, "Get through %d " + unit, "layers", c.units, []int{100, 500, 1000, 5000, 10000, 25000, 50000}, "", ""},
		badgeTrack{"Time", "%d hours", "Spend %d hours on what you track", "clock", c.hours, []int{24, 100, 250, 500, 1000, 2500, 5000}, "", ""},
		badgeTrack{"Marathons", "Marathoner ×%d", "Finish %d long series (100+ episodes or chapters)", "flame", c.longOne, []int{1, 5, 10, 25}, "", ""},
		badgeTrack{"Rewatches", "Rewatcher ×%d", "Watch, read or play things again %d times", "refresh", c.rewatches, []int{1, 10, 50, 100}, "", ""},
		badgeTrack{"Scores", "Critic: %d scores", "Score %d titles", "star", c.scored, []int{10, 50, 100, 250, 500, 1000}, "", ""},
		badgeTrack{"Perfect scores", "%d perfect scores", "Give %d titles a perfect (or near-perfect) score", "heart", c.perfect, []int{1, 10, 25, 50}, "First perfect score", ""},
		badgeTrack{"Reviews", "Reviewer: %d reviews", "Write %d reviews", "message", c.reviews, []int{1, 10, 25, 50, 100}, "First review", ""},
		badgeTrack{"Favourites", "%d favourites", "Mark %d titles as favourites", "heart", c.favorites, []int{5, 25, 50, 100}, "", ""},
		badgeTrack{"Genres", "Explorer: %d genres", "Finish titles from %d different genres", "globe", c.genres, []int{10, 25, 50, 75}, "", ""},
		badgeTrack{"Decades", "Time traveller: %d decades", "Finish titles from %d different decades", "calendar", c.decades, []int{3, 5, 7, 9}, "", ""},
		badgeTrack{"Classics", "Classic fan ×%d", "Finish %d titles released before 1990", "film", c.classics, []int{1, 10, 25, 50}, "First classic", ""},
		badgeTrack{"Fresh", "Up to date ×%d", "Finish %d titles in the year they came out", "rocket", c.fresh, []int{5, 25, 50, 100}, "", ""},
		badgeTrack{"Plans", "Planner: %d planned", "Have %d titles on your plan list", "list", c.planned, []int{10, 50, 100, 250}, "", ""},
		badgeTrack{"Multitasking", "Juggler: %d at once", "Be in the middle of %d titles at once", "layers", c.current, []int{5, 10, 25}, "", ""},
		badgeTrack{"Dropped", "Knows when to quit ×%d", "Drop %d titles (life's too short)", "x", c.dropped, []int{1, 10, 25}, "First drop", ""},
		badgeTrack{"Active days", "%d active days", "Track something on %d different days", "calendar", c.activeDays, []int{30, 100, 365, 730, 1000}, "", ""},
		badgeTrack{"Binges", "Binger ×%d", "Start and finish %d series on the same day", "flame", c.binge, []int{1, 5, 15, 30}, "First binge", ""},
		badgeTrack{"Vintage", "Vintage ×%d", "Finish %d titles released before 1960", "film", c.vintage, []int{1, 5, 15, 30}, "First vintage title", ""},
		badgeTrack{"Epics", "Epic ×%d", "Finish %d titles that take 50 hours or more", "clock", c.epic, []int{1, 5, 10, 25}, "First epic", ""},
		badgeTrack{"Shorts", "Short and sweet ×%d", "Finish %d shorts (15 minutes or less)", "film", c.shorts, []int{1, 10, 25}, "First short", ""},
		badgeTrack{"Sequels", "Back for more ×%d", "Finish %d sequels or later seasons", "refresh", c.sequels, []int{1, 10, 25, 50}, "First sequel", ""},
		badgeTrack{"World", "Globetrotter: %d countries", "Finish titles from %d different countries", "globe", c.countries, []int{3, 5, 10, 20}, "", ""},
		badgeTrack{"Languages", "Polyglot: %d languages", "Finish titles in %d different languages", "globe", c.languages, []int{2, 4, 6, 10}, "", ""},
		badgeTrack{"Best year", "%d in a year", "Finish %d titles in one calendar year", "calendar", c.bestYear, []int{12, 52, 100, 200, 365}, "", ""},
		badgeTrack{"Notes", "Note taker ×%d", "Write notes on %d entries", "edit", c.notes, []int{1, 10, 50, 100}, "First note", ""},
		badgeTrack{"Tags", "Organiser ×%d", "Tag %d entries", "tag", c.tagged, []int{5, 25, 100, 250}, "", ""},
		badgeTrack{"Local files", "Archivist ×%d", "Link local files to %d entries", "folder", c.local, []int{1, 10, 50, 100}, "First local file", ""},
	)
	if t == "" {
		tracks = append(tracks,
			badgeTrack{"Variety", "Omnivore: %d kinds", "Finish something in %d different categories", "grid", c.typesDone, []int{3, 5, 8, 12}, "", ""},
			badgeTrack{"Collection", "Collector: %d owned", "Own %d titles", "owned", c.owned, []int{10, 50, 100, 250, 500}, "", ""},
			badgeTrack{"Lists", "Curator: %d lists", "Make %d custom lists", "list", c.lists, []int{1, 5, 10}, "First list", ""},
			badgeTrack{"Streaks", "%d-day streak", "Track something %d days in a row", "flame", c.streak, []int{7, 30, 100, 365}, "", ""},
		)
	}
	return tracks
}

// firstDesc writes "Finish %d movies" for the first one.
func firstDesc(desc string) string {
	return strings.Replace(desc, "%d", "your first", 1)
}

// BadgeTexts are the badges' names and descriptions, for genlocales. The ones
// with %s are for libraries people make themselves.
func BadgeTexts() []string {
	out := []string{"%s watched", "%s read", "%s played", "%s listened to", "%d %s watched", "%d %s read", "%d %s played", "%d %s listened to",
		"First %s watched", "First %s read", "First %s played", "First %s listened to", "Finish %d %s", "Finish your first %s", "Get through %d %s"}
	add := func(t core.MediaType) {
		for _, tr := range badgeTracks(t, badgeCounts{}) {
			out = append(out, tr.group, tr.name, tr.desc)
			if tr.one != "" {
				out = append(out, tr.one, firstDesc(tr.desc))
			}
		}
	}
	add("")
	for _, ti := range core.AllTypes() {
		add(ti.Key)
	}
	return out
}

// buildBadges turns totals into badges: the best earned in each group, the
// next few to aim for, and every level of every group (earned or locked).
func buildBadges(t core.MediaType, c badgeCounts) (earned, next []badge, all []badgeGroup) {
	for _, tr := range badgeTracks(t, c) {
		g := badgeGroup{Name: tr.group}
		var best *badge
		nextSet := false
		for i, st := range tr.steps {
			b := badge{Rarity: badgeRarity(tr.group, tr.kind, i, len(tr.steps)), Name: fmt.Sprintf(tr.name, st), Desc: fmt.Sprintf(tr.desc, st), Icon: tr.icon, Have: tr.have, Need: st, Kind: tr.kind}
			if st == 1 && tr.one != "" {
				b.Name = tr.one
				b.Desc = firstDesc(tr.desc)
			}
			if tr.have >= st {
				b.Earned, b.Pct = true, 100
				bb := b
				best = &bb
			} else {
				b.Pct = tr.have * 100 / st
				if !nextSet {
					next = append(next, b)
					nextSet = true
				}
			}
			g.Badges = append(g.Badges, b)
		}
		if best != nil {
			earned = append(earned, *best)
		}
		all = append(all, g)
	}
	// the rarest first
	sort.SliceStable(earned, func(i, j int) bool { return earned[i].Rarity > earned[j].Rarity })
	sort.SliceStable(next, func(i, j int) bool { return next[i].Pct > next[j].Pct })
	if len(next) > 6 {
		next = next[:6]
	}
	return earned, next, all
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

// badgeDays returns when each earned badge was earned, keyed by name. With
// record it first notes the date of any badge earned since the last look:
// "finish N <type>" badges take the date the Nth one was finished; others
// take today, or "~today" (shown as "by …") for badges a user already had
// when dates started being kept.
func (s *Server) badgeDays(u *core.User, all []badgeGroup, record bool) map[string]string {
	key := "badges_earned:" + strconv.FormatInt(u.ID, 10)
	days := map[string]string{}
	raw := s.Store.GetSetting(key)
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &days)
	}
	if !record {
		return days
	}
	today := time.Now().Format("2006-01-02")
	var ends map[core.MediaType][]string
	nth := func(t core.MediaType, n int) string {
		if ends == nil {
			ends = map[core.MediaType][]string{}
			rows, err := s.Store.DB.Query(`SELECT m.type, e.end_date FROM entries e JOIN media m ON m.id=e.media_id AND`+core.AgeOK+`
				WHERE e.user_id=? AND e.status='completed' AND e.end_date<>'' ORDER BY e.end_date`, u.ID)
			if err == nil {
				for rows.Next() {
					var mt core.MediaType
					var d string
					if rows.Scan(&mt, &d) == nil && len(d) >= 10 {
						ends[mt] = append(ends[mt], d[:10])
					}
				}
				_ = rows.Close()
			}
		}
		if n >= 1 && n <= len(ends[t]) {
			return ends[t][n-1]
		}
		return ""
	}
	changed := false
	for _, g := range all {
		for _, b := range g.Badges {
			if !b.Earned || days[b.Name] != "" {
				continue
			}
			d := ""
			if b.Kind != "" {
				d = nth(b.Kind, b.Need)
			}
			if d == "" {
				d = today
				if raw == "" {
					d = "~" + today
				}
			}
			days[b.Name] = d
			changed = true
		}
	}
	if changed {
		if data, err := json.Marshal(days); err == nil {
			_ = s.Store.SetSetting(key, string(data))
		}
	}
	return days
}

// midWords writes a library name as it reads inside a sentence: "TV Shows" →
// "TV shows", "Visual Novels" → "visual novels" (words in capitals stay).
func midWords(s string) string {
	ws := strings.Fields(s)
	for i, w := range ws {
		if w != strings.ToUpper(w) {
			ws[i] = strings.ToLower(w[:1]) + w[1:]
		}
	}
	return strings.Join(ws, " ")
}

// upFirst capitalises the first letter (a heading made from midWords).
func upFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
