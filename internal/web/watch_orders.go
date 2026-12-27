package web

import (
	"encoding/json"
	"fmt"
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
	Sure  bool   // suggestions: a plain numbered series, safe to accept unseen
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

var (
	// "ONIMAI 2", "Overlord Season 2", "Berserk Vol. 3", "K-On! 2nd Season", "Rocky II"
	reSureTail = regexp.MustCompile(`(?i)^(.*?)[\s:,-]*(?:\b(?:season|part|cour|vol\.?|volume|book)\s*(\d{1,3})|\b(\d{1,2})(?:st|nd|rd|th)\s+(?:season|part|cour)|\s(\d{1,3})|\s(ii|iii|iv|v|vi|vii|viii|ix|x))$`)
	romans     = map[string]int{"ii": 2, "iii": 3, "iv": 4, "v": 5, "vi": 6, "vii": 7, "viii": 8, "ix": 9, "x": 10}
)

// numberedTitle splits "ONIMAI 2" into its name and number; a title without
// a number is the first one.
func numberedTitle(t string) (name string, n int) {
	t = strings.TrimSpace(t)
	m := reSureTail.FindStringSubmatch(t)
	if m == nil {
		return core.NormTitle(t), 1
	}
	for _, d := range m[2:5] {
		if d != "" {
			n, _ = strconv.Atoi(d)
		}
	}
	if m[5] != "" {
		n = romans[strings.ToLower(m[5])]
	}
	return core.NormTitle(m[1]), n
}

// sureOrder: a series that can only go one way. Every title is the same name
// with a number, the numbers run 1, 2, 3… with none missing or twice, all are
// from one library, and they came out in that order too.
func sureOrder(items []woCard) bool {
	if len(items) < 2 {
		return false
	}
	base := ""
	for i, c := range items { // by release date
		name, n := numberedTitle(c.Title)
		if i == 0 {
			base = name
		}
		if name == "" || name != base || n != i+1 || c.typ != items[0].typ {
			return false
		}
	}
	return true
}

// watchOrdersAcceptSure: POST /watch-orders/accept-sure — accept every
// suggestion that is a plain numbered series.
func (s *Server) watchOrdersAcceptSure(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Limit: 100000, Sort: "title", NoAdult: !u.Settings.ShowAdult, NoHidden: true})
	inOrder := map[int64]bool{}
	for _, wo := range s.Store.WatchOrders(u.ID) {
		for _, id := range wo.Items {
			inOrder[id] = true
		}
	}
	n := 0
	for _, o := range s.foundOrders(u, all, inOrder) {
		if !o.Sure {
			continue
		}
		ids := make([]int64, 0, len(o.Items))
		for _, c := range o.Items {
			ids = append(ids, c.ID)
		}
		if _, err := s.Store.SaveWatchOrder(u.ID, core.WatchOrder{Name: o.Name, Items: ids}); err != nil {
			redirectMsg(w, r, "/watch-orders#mine", "", fmt.Sprintf("Accepted %d, then: %v", n, err))
			return
		}
		n++
	}
	if n == 0 {
		redirectMsg(w, r, "/watch-orders#found", "", "None of the suggestions is a plain numbered series. Look at them one by one.")
		return
	}
	redirectMsg(w, r, "/watch-orders#mine", fmt.Sprintf("Accepted %d watch orders", n), "")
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

// foundOrders looks through a library for franchises that aren't in a watch
// order yet; the longest come first.
func (s *Server) foundOrders(u *core.User, all []*core.Entry, inOrder map[int64]bool) []woOrder {
	st := u.Settings
	// one franchise, libraries split where they may not mix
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
			o.Sure = sureOrder(o.Items)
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
	return found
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
	found := s.foundOrders(u, all, inOrder)
	sure := 0
	for _, o := range found {
		if o.Sure {
			sure++
		}
	}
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
	mix := woMix(st)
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
		"Mine": mine, "Found": found, "Libs": libs, "Grid": grid, "Dismissed": len(st.WODismissed), "Sure": sure,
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

// woProgress is one watch order under way, for Home.
type woProgress struct {
	ID          int64
	Name, Word  string
	Done, Total int
	Pct         int
	Next        *woCard
}

// woProgressList: the orders you've started and not finished, the ones you
// touched last first.
func (s *Server) woProgressList(u *core.User) []woProgress {
	var out []woProgress
	type withTime struct {
		p woProgress
		t string
	}
	var list []withTime
	for _, wo := range s.Store.WatchOrders(u.ID) {
		p := woProgress{ID: wo.ID, Name: wo.Name}
		var types []core.MediaType
		last := ""
		started := false
		for _, id := range wo.Items {
			e, err := s.Store.GetEntry(u.ID, id)
			if err != nil || e.Media == nil {
				continue
			}
			p.Total++
			types = append(types, e.Media.Type)
			if e.UpdatedAt > last {
				last = e.UpdatedAt
			}
			if e.Status == core.Completed {
				p.Done++
				started = true
				continue
			}
			if e.Progress > 0 || e.Status == core.Current || e.Status == core.Repeating {
				started = true
			}
			if p.Next == nil {
				c := s.woCardOf(u, e)
				p.Next = &c
			}
		}
		if p.Total < 2 || !started || p.Done >= p.Total {
			continue
		}
		if p.Name == "" && p.Next != nil {
			p.Name = p.Next.Title
		}
		p.Word = orderWord(types)
		p.Pct = p.Done * 100 / p.Total
		list = append(list, withTime{p, last})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].t > list[j].t })
	for i, x := range list {
		if i == 6 {
			break
		}
		out = append(out, x.p)
	}
	return out
}

// nextInOrder: after the last file of a title, the next title of its watch
// order that has files to play (nil when there's none).
func (s *Server) nextInOrder(u *core.User, e *core.Entry) *woCard {
	w := s.Store.WatchOrderFor(u.ID, e.ID)
	if w == nil {
		return nil
	}
	after := false
	for _, id := range w.Items {
		if id == e.ID {
			after = true
			continue
		}
		if !after {
			continue
		}
		o, err := s.Store.GetEntry(u.ID, id)
		if err != nil || o.Media == nil || o.Status == core.Completed || o.LocalPath == "" {
			continue
		}
		c := s.woCardOf(u, o)
		return &c
	}
	return nil
}

// ---------- sharing a watch order ----------

// woShared is a watch order as a file to share: titles with their ids on the
// metadata sites, so it can be matched in someone else's library.
type woShared struct {
	Format string         `json:"gotracker_watch_order"`
	Name   string         `json:"name"`
	Items  []woSharedItem `json:"items"`
}

type woSharedItem struct {
	Title string            `json:"title"`
	Type  string            `json:"type"`
	Year  int               `json:"year,omitempty"`
	IDs   map[string]string `json:"ids,omitempty"`
}

// watchOrderExport: GET /watch-orders/{id}/export — the order as JSON
// (?dl=1 downloads it).
func (s *Server) watchOrderExport(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id := pathID(r, "id")
	var wo *core.WatchOrder
	for _, x := range s.Store.WatchOrders(u.ID) {
		if x.ID == id {
			x := x
			wo = &x
		}
	}
	if wo == nil {
		http.NotFound(w, r)
		return
	}
	out := woShared{Format: "1", Name: wo.Name}
	for _, eid := range wo.Items {
		e, err := s.Store.GetEntry(u.ID, eid)
		if err != nil || e.Media == nil {
			continue
		}
		it := woSharedItem{Title: e.Media.Title, Type: string(e.Media.Type), Year: e.Media.Year, IDs: map[string]string{}}
		for _, x := range e.Media.IDs {
			if x.ID != "" && x.Provider != "local" {
				it.IDs[x.Provider] = x.ID
			}
		}
		out.Items = append(out.Items, it)
	}
	if out.Name == "" && len(out.Items) > 0 {
		out.Name = out.Items[0].Title
	}
	if r.URL.Query().Get("dl") == "1" {
		name := strings.Map(func(c rune) rune {
			if c < 32 || strings.ContainsRune(`\/:*?"<>|`, c) {
				return '_'
			}
			return c
		}, out.Name)
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+` (watch order).json"`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

// watchOrderImport: POST /watch-orders/import — a shared order (pasted text
// or a file), matched to your library by the sites' ids, then by title.
func (s *Server) watchOrderImport(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	raw := []byte(r.FormValue("json"))
	if f, _, err := r.FormFile("file"); err == nil {
		defer f.Close()
		b := make([]byte, 0, 64<<10)
		buf := make([]byte, 32<<10)
		for {
			n, err := f.Read(buf)
			b = append(b, buf[:n]...)
			if err != nil || len(b) > 2<<20 {
				break
			}
		}
		if len(strings.TrimSpace(string(b))) > 0 {
			raw = b
		}
	}
	var in woShared
	if err := json.Unmarshal(raw, &in); err != nil || len(in.Items) == 0 {
		redirectMsg(w, r, "/watch-orders#mine", "", "That isn't a shared watch order (a .json file from Share → Download, or its text)")
		return
	}
	if len(in.Items) > 200 {
		in.Items = in.Items[:200]
	}
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Limit: 100000})
	byID, byTitle := map[string]int64{}, map[string][]*core.Entry{}
	for _, e := range all {
		for _, x := range e.Media.IDs {
			byID[x.Provider+":"+x.ID] = e.ID
		}
		k := string(e.Media.Type) + "|" + core.NormTitle(e.Media.Title)
		byTitle[k] = append(byTitle[k], e)
	}
	var items []int64
	var missing []string
	seen := map[int64]bool{}
	for _, it := range in.Items {
		var got int64
		for p, id := range it.IDs {
			if n := byID[p+":"+id]; n > 0 {
				got = n
				break
			}
		}
		if got == 0 {
			for _, e := range byTitle[it.Type+"|"+core.NormTitle(it.Title)] {
				if it.Year == 0 || e.Media.Year == 0 || abs(e.Media.Year-it.Year) <= 1 {
					got = e.ID
					break
				}
			}
		}
		if got == 0 || seen[got] {
			if got == 0 {
				missing = append(missing, it.Title)
			}
			continue
		}
		seen[got] = true
		items = append(items, got)
	}
	if len(items) < 2 {
		redirectMsg(w, r, "/watch-orders#mine", "", fmt.Sprintf("Only %d of its %d titles are in your library; an order needs two. Add them first: %s", len(items), len(in.Items), strings.Join(firstN(missing, 8), ", ")))
		return
	}
	name := strings.TrimSpace(in.Name)
	if rr := []rune(name); len(rr) > 120 {
		name = string(rr[:120])
	}
	if _, err := s.Store.SaveWatchOrder(u.ID, core.WatchOrder{Name: name, Items: items}); err != nil {
		redirectMsg(w, r, "/watch-orders#mine", "", err.Error())
		return
	}
	msg := fmt.Sprintf("Imported “%s” with %d titles", name, len(items))
	if len(missing) > 0 {
		msg += fmt.Sprintf(". Not in your library (%d): %s", len(missing), strings.Join(firstN(missing, 8), ", "))
	}
	redirectMsg(w, r, "/watch-orders#mine", msg, "")
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return append(append([]string(nil), s[:n]...), "…")
	}
	return s
}
