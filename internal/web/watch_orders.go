package web

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Collections → Watch order: your watch orders, ones GoTracker finds in your
// library (titles of one franchise, in the order they came out), and making
// new ones. Which libraries a found order may mix (anime with films, say,
// but not anime with manga) is the user's choice.

// woCard is one title on the Watch order page.
type woCard struct {
	ID         int64
	Title      string
	Sub        string // "Anime · 2019"
	Cover      string
	Done, Next bool
	date       string
	typ        core.MediaType
}

// woOrder is a watch order (yours, or a suggestion) as the page shows it.
type woOrder struct {
	ID    int64
	Key   string // suggestions: what dismissing it remembers
	Name  string
	Word  string // "Watch order", "Read order"…
	Items []woCard
	Done  int
	JSON  string // for the editor: {"id","name","items":[{"ID","Title"}]}
}

// defaultWOMix: the libraries a found order may mix unless the user says
// otherwise (each pair sorted, joined with "+").
var defaultWOMix = []string{"anime+movie", "movie+tv"}

func woPair(a, b core.MediaType) string {
	x, y := string(a), string(b)
	if y < x {
		x, y = y, x
	}
	return x + "+" + y
}

func woMix(st core.UserSettings) map[string]bool {
	list := defaultWOMix
	if st.WOMixSet {
		list = st.WOMix
	}
	out := map[string]bool{}
	for _, p := range list {
		out[p] = true
	}
	return out
}

// orderWord names an order by what you do with its titles: Read order for
// books, Listen order for music and podcasts, Play order for games.
func orderWord(types []core.MediaType) string {
	words := map[string]bool{}
	for _, t := range types {
		w := t.Info().ConsumeWord
		if w == "" {
			w = "watch"
		}
		words[w] = true
	}
	if len(words) == 1 {
		for w := range words {
			switch w {
			case "read":
				return "Read order"
			case "listen":
				return "Listen order"
			case "play":
				return "Play order"
			}
		}
	}
	if len(words) == 2 && words["watch"] && words["read"] {
		return "Watch & read order"
	}
	return "Watch order"
}

var (
	reWOTail = regexp.MustCompile(`(?i)\s*(\b(season|part|cour|vol\.?|volume|book|chapter|arc)\s*\d+|\b\d+(st|nd|rd|th)\s+(season|part|cour)|\b(final|last)\s+season|\bthe\s+movie\b|\bmovie\b|\bfilm\b|\bova\b|\bona\b|\bspecials?\b|\b(ii|iii|iv|v|vi|vii)\b|\b\d+\b|[!?.]+)\s*$`)
	reWOName = regexp.MustCompile(`(?i)\s*(\b(season|part|vol\.?|volume|book)\s*\d+|\b\d+(st|nd|rd|th)\s+season|\b\d+)\s*$`)
	reWOCut  = regexp.MustCompile(`\s*(:| - | – | — |\(|\[)`)
)

// franchiseKey is a title with its subtitle and "Season 2" / "The Movie" /
// numbers taken off, to find the titles of one franchise.
func franchiseKey(m *core.Media) string {
	if s := strings.TrimSpace(m.Extra["series"]); s != "" {
		return "s:" + core.NormTitle(s)
	}
	t := strings.ToLower(strings.TrimSpace(m.Title))
	if loc := reWOCut.FindStringIndex(t); loc != nil && loc[0] >= 3 {
		t = t[:loc[0]]
	}
	for range 4 {
		n := reWOTail.ReplaceAllString(t, "")
		if n == t {
			break
		}
		t = n
	}
	k := core.NormTitle(t)
	if len([]rune(k)) < 3 {
		return ""
	}
	return k
}

func (s *Server) woCardOf(u *core.User, e *core.Entry) woCard {
	ti := e.Media.Type.Info()
	sub := ti.Singular
	if e.Media.Year > 0 {
		sub += " · " + strconv.Itoa(e.Media.Year)
	}
	d := e.Media.ReleaseDate
	if d == "" && e.Media.Year > 0 {
		d = strconv.Itoa(e.Media.Year)
	}
	if d == "" {
		d = "9999"
	}
	return woCard{ID: e.ID, Title: u.Settings.DisplayTitle(e.Media), Sub: sub, Cover: e.Cover(), Done: e.Status == core.Completed, date: d, typ: e.Media.Type}
}

func woJSON(id int64, name string, items []woCard) string {
	type it struct {
		ID    int64
		Title string
	}
	list := make([]it, 0, len(items))
	for _, c := range items {
		list = append(list, it{c.ID, c.Title})
	}
	b, _ := json.Marshal(map[string]any{"id": id, "name": name, "items": list})
	return string(b)
}

func (s *Server) watchOrdersPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Limit: 100000, Sort: "title", NoAdult: !st.ShowAdult, NoHidden: true})
	byID := map[int64]*core.Entry{}
	for _, e := range all {
		byID[e.ID] = e
	}
	// yours
	inOrder := map[int64]bool{}
	var mine []woOrder
	for _, wo := range s.Store.WatchOrders(u.ID) {
		o := woOrder{ID: wo.ID, Name: wo.Name}
		var types []core.MediaType
		next := false
		for _, id := range wo.Items {
			inOrder[id] = true
			e := byID[id]
			if e == nil {
				continue
			}
			c := s.woCardOf(u, e)
			if !c.Done && !next {
				c.Next, next = true, true
			}
			if c.Done {
				o.Done++
			}
			types = append(types, e.Media.Type)
			o.Items = append(o.Items, c)
		}
		if len(o.Items) == 0 {
			continue
		}
		o.Word = orderWord(types)
		if o.Name == "" {
			o.Name = o.Items[0].Title
		}
		o.JSON = woJSON(o.ID, wo.Name, o.Items)
		mine = append(mine, o)
	}
	// found in your library: one franchise, libraries split where they may not mix
	mix := woMix(st)
	dismissed := map[string]bool{}
	for _, k := range st.WODismissed {
		dismissed[k] = true
	}
	groups := map[string][]*core.Entry{}
	var keys []string
	for _, e := range all {
		if inOrder[e.ID] {
			continue
		}
		k := franchiseKey(e.Media)
		if k == "" {
			continue
		}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], e)
	}
	var found []woOrder
	for _, k := range keys {
		g := groups[k]
		if len(g) < 2 {
			continue
		}
		// libraries that may be together, joined up (anime–film and film–TV
		// put all three in one order)
		parent := map[core.MediaType]core.MediaType{}
		var find func(t core.MediaType) core.MediaType
		find = func(t core.MediaType) core.MediaType {
			if p, ok := parent[t]; ok && p != t {
				r := find(p)
				parent[t] = r
				return r
			}
			parent[t] = t
			return t
		}
		var types []core.MediaType
		seenT := map[core.MediaType]bool{}
		for _, e := range g {
			if !seenT[e.Media.Type] {
				seenT[e.Media.Type] = true
				types = append(types, e.Media.Type)
				find(e.Media.Type)
			}
		}
		for i, a := range types {
			for _, b := range types[i+1:] {
				if mix[woPair(a, b)] {
					parent[find(a)] = find(b)
				}
			}
		}
		parts := map[core.MediaType][]*core.Entry{}
		var roots []core.MediaType
		for _, e := range g {
			rt := find(e.Media.Type)
			if _, ok := parts[rt]; !ok {
				roots = append(roots, rt)
			}
			parts[rt] = append(parts[rt], e)
		}
		for _, rt := range roots {
			es := parts[rt]
			if len(es) < 2 || len(es) > 40 {
				continue
			}
			var ts []string
			tseen := map[core.MediaType]bool{}
			var tl []core.MediaType
			for _, e := range es {
				if !tseen[e.Media.Type] {
					tseen[e.Media.Type] = true
					ts = append(ts, string(e.Media.Type))
					tl = append(tl, e.Media.Type)
				}
			}
			sort.Strings(ts)
			key := k + "|" + strings.Join(ts, "+")
			if dismissed[key] {
				continue
			}
			o := woOrder{Key: key, Word: orderWord(tl)}
			for _, e := range es {
				o.Items = append(o.Items, s.woCardOf(u, e))
			}
			sort.SliceStable(o.Items, func(i, j int) bool {
				if o.Items[i].date != o.Items[j].date {
					return o.Items[i].date < o.Items[j].date
				}
				return naturalLess(strings.ToLower(o.Items[i].Title), strings.ToLower(o.Items[j].Title)) // volume 9 before 10
			})
			// the name: the shortest title, without its subtitle
			name := ""
			for _, c := range o.Items {
				n := c.Title
				if loc := reWOCut.FindStringIndex(n); loc != nil && loc[0] >= 3 {
					n = n[:loc[0]]
				}
				for range 3 { // "Yuri Is My Job! 1" → "Yuri Is My Job!"
					if x := strings.TrimSpace(reWOName.ReplaceAllString(n, "")); x != "" && x != n {
						n = x
					}
				}
				if name == "" || len([]rune(n)) < len([]rune(name)) {
					name = strings.TrimSpace(n)
				}
			}
			o.Name = name
			for _, c := range o.Items {
				if c.Done {
					o.Done++
				}
			}
			o.JSON = woJSON(0, name, o.Items)
			found = append(found, o)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if len(found[i].Items) != len(found[j].Items) {
			return len(found[i].Items) > len(found[j].Items)
		}
		return strings.ToLower(found[i].Name) < strings.ToLower(found[j].Name)
	})
	if len(found) > 60 {
		found = found[:60]
	}
	// the mixing grid: the libraries you have titles in
	counts := s.Store.TypeCounts(u.ID)
	var libs []core.TypeInfo
	for _, ti := range core.AllTypes() {
		if counts[ti.Key] > 0 {
			libs = append(libs, ti)
		}
	}
	type mixCell struct {
		Pair string
		On   bool
		A, B string
	}
	var grid [][]mixCell
	for i, a := range libs {
		var row []mixCell
		for _, b := range libs[i+1:] {
			p := woPair(a.Key, b.Key)
			row = append(row, mixCell{Pair: p, On: mix[p], A: a.Name, B: b.Name})
		}
		grid = append(grid, row)
	}
	s.render(w, "watchorders", s.page(r, "Watch order", "watchorders", map[string]any{
		"Mine": mine, "Found": found, "Libs": libs, "Grid": grid, "Dismissed": len(st.WODismissed),
	}))
}

// watchOrdersSettings: POST /watch-orders/settings — which libraries a found
// order may mix; reset=1 brings back the dismissed suggestions.
func (s *Server) watchOrdersSettings(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	_ = r.ParseForm()
	if r.FormValue("reset") == "1" {
		st.WODismissed = nil
		_ = s.Store.SaveUserSettings(u.ID, st)
		redirectMsg(w, r, "/watch-orders#found", "Dismissed suggestions are back", "")
		return
	}
	st.WOMix, st.WOMixSet = nil, true
	for _, p := range r.Form["mix"] {
		a, b, ok := strings.Cut(p, "+")
		if ok && core.MediaType(a).Valid() && core.MediaType(b).Valid() && a != b {
			st.WOMix = append(st.WOMix, woPair(core.MediaType(a), core.MediaType(b)))
		}
		if len(st.WOMix) > 300 {
			break
		}
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/watch-orders#found", "Saved: suggestions follow the new rules", "")
}

// watchOrdersDismiss: POST /watch-orders/dismiss — hide a suggestion.
func (s *Server) watchOrdersDismiss(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	k := strings.TrimSpace(r.FormValue("key"))
	if k != "" && len(k) < 300 && len(st.WODismissed) < 2000 {
		st.WODismissed = append(st.WODismissed, k)
		_ = s.Store.SaveUserSettings(u.ID, st)
	}
	if wantsJSON(r) {
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	redirectMsg(w, r, "/watch-orders#found", "Suggestion dismissed", "")
}
