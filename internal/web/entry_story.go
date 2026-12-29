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

// i18n: text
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
			if rw.Score != nil && *rw.Score > 0 && len(rw.Finished) >= 10 {
				h.Points = append(h.Points, scorePoint{rw.Finished[:10], *rw.Score, rs.FormatShort(*rw.Score)})
			}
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
	sort.SliceStable(h.Points, func(i, j int) bool { return h.Points[i].Day < h.Points[j].Day }) // rewatch scores in their place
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

// ---------- franchise map ----------

// franNode is one title on the franchise map.
type franNode struct {
	Title, Cover, Rel, Kind string // Rel: "Sequel", "Side story"…; Kind: "Anime"…
	Year                    int
	EntryID                 int64  // in your library (0 = not)
	Status                  string // your status
	Done                    bool
	Provider, ExtID         string // to add it
	Type                    string
	Key                     string // how an edit names it: "e:12" or "x:anilist:34"
	Place, Auto             string // before, after, beside or hide; Auto is where it goes without an edit ("" = added by hand)
	Why                     string // how it got its place
}

// franchiseMap: the titles before and after this one and the ones beside it.
type franchiseMap struct {
	Before, After, Beside []franNode
	All                   []franNode // everything, with what was taken out, for the edit window
	How                   string     // one sentence on where it all came from
	Edited                bool
}

// i18n: text
var relWords = map[string]string{"PREQUEL": "Prequel", "SEQUEL": "Sequel", "PARENT": "Main story", "SIDE_STORY": "Side story",
	"SPIN_OFF": "Spin-off", "ALTERNATIVE": "Alternative version", "ADAPTATION": "Adaptation", "SOURCE": "Original", "SUMMARY": "Summary",
	"COMPILATION": "Compilation", "CONTAINS": "Contains"}

// i18n: text
func (s *Server) franchiseMapFor(u *core.User, e *core.Entry) *franchiseMap {
	fm := &franchiseMap{}
	edits := s.Store.FranchiseEdits(e.ID)
	site, sameName := "", false // what it was worked out from, for the note
	put := func(n franNode, place string) {
		n.Key = "x:" + n.Provider + ":" + n.ExtID
		if n.EntryID > 0 {
			n.Key = "e:" + strconv.FormatInt(n.EntryID, 10)
		}
		n.Auto, n.Place = place, place
		if p := edits[n.Key]; p != "" && p != place {
			n.Place, n.Why, fm.Edited = p, "you put it here", true
		}
		fm.All = append(fm.All, n)
	}
	seen := map[int64]bool{e.ID: true}
	seenExt := map[string]bool{}
	mine := func(n *franNode, o *core.Entry) {
		n.EntryID, n.Done = o.ID, o.Status == core.Completed
		n.Status = u.Settings.StatusLabelFor(o.Status, o.Media.Type, o.CustomStatus)
		if c := o.Cover(); c != "" {
			n.Cover = c
		}
	}
	// what the metadata site lists (AniList)
	var rels []map[string]any
	if json.Unmarshal([]byte(e.Media.Extra["rels"]), &rels) == nil {
		for _, r := range rels {
			if adult, _ := r["adult"].(bool); adult && !u.Settings.ShowAdult {
				continue
			}
			n := franNode{}
			n.Title, _ = r["t"].(string)
			n.Cover, _ = r["c"].(string)
			n.Provider, _ = r["p"].(string)
			n.ExtID, _ = r["id"].(string)
			n.Type, _ = r["type"].(string)
			rel, _ := r["rel"].(string)
			if y, ok := r["y"].(float64); ok {
				n.Year = int(y)
			}
			if n.Title == "" || !core.MediaType(n.Type).Valid() {
				continue
			}
			n.Rel, n.Kind = relWords[rel], core.MediaType(n.Type).Info().Singular
			if f, _ := r["f"].(string); f == "NOVEL" {
				n.Kind = "Light novel"
			}
			if n.Rel == "" {
				n.Rel = "Related"
			}
			seenExt[n.Provider+":"+n.ExtID] = true
			if m, err := s.Store.FindMediaByExternal(n.Provider, n.ExtID); err == nil && m != nil {
				if u.Limits.Hides(m) {
					continue
				}
				if o, err := s.entryOf(u, m.ID); err == nil && o != nil && o.Media != nil {
					if seen[o.ID] {
						continue
					}
					seen[o.ID] = true
					mine(&n, o)
				}
			}
			site = "AniList"
			if pr := s.Reg.Get(n.Provider); pr != nil {
				site = pr.Name()
			}
			n.Why = site + " lists it as: " + strings.ToLower(n.Rel)
			switch rel {
			case "PREQUEL", "PARENT", "SOURCE":
				put(n, "before")
			case "SEQUEL":
				put(n, "after")
			default:
				put(n, "beside")
			}
		}
	}
	// your own: the watch order, then titles of the same franchise, placed by date
	date := func(m *core.Media) string {
		if m.ReleaseDate != "" {
			return m.ReleaseDate
		}
		if m.Year > 0 {
			return strconv.Itoa(m.Year)
		}
		return ""
	}
	here := date(e.Media)
	var local []*core.Entry
	if w := s.Store.WatchOrderFor(u.ID, e.ID); w != nil {
		before := true
		for _, id := range w.Items {
			if id == e.ID {
				before = false
				continue
			}
			o, err := s.Store.GetEntry(u.ID, id)
			if err != nil || o.Media == nil || seen[o.ID] {
				continue
			}
			seen[o.ID] = true
			n := franNode{Title: u.Settings.DisplayTitle(o.Media), Year: o.Media.Year, Kind: o.Media.Type.Info().Singular, Rel: "In your watch order"}
			mine(&n, o)
			n.Why = "from your watch order"
			if before {
				put(n, "before")
			} else {
				put(n, "after")
			}
		}
	}
	if k := franchiseKey(e.Media); k != "" {
		for _, h := range s.watchOrderSuggest(u, e) {
			o, err := s.Store.GetEntry(u.ID, h.ID)
			if err != nil || o.Media == nil || seen[o.ID] || franchiseKey(o.Media) != k {
				continue
			}
			skip := false
			for _, x := range o.Media.IDs {
				skip = skip || seenExt[x.Provider+":"+x.ID]
			}
			if skip {
				continue
			}
			seen[o.ID] = true
			local = append(local, o)
		}
	}
	for _, o := range local {
		n := franNode{Title: u.Settings.DisplayTitle(o.Media), Year: o.Media.Year, Kind: o.Media.Type.Info().Singular, Rel: "Same series"}
		mine(&n, o)
		d := date(o.Media)
		sameName = true
		n.Why = "its name starts the same way"
		switch {
		case o.Media.Type != e.Media.Type:
			n.Why += ", but it's another kind of title"
			put(n, "beside")
		case d != "" && here != "" && d < here:
			n.Why += ", and it came out earlier"
			put(n, "before")
		case d != "" && here != "" && d > here:
			n.Why += ", and it came out later"
			put(n, "after")
		default:
			n.Why += "; there's no date to go by"
			put(n, "beside")
		}
	}
	// titles you added yourself
	have := map[string]bool{}
	for _, n := range fm.All {
		have[n.Key] = true
	}
	for k, place := range edits {
		id, err := strconv.ParseInt(strings.TrimPrefix(k, "e:"), 10, 64)
		if have[k] || !strings.HasPrefix(k, "e:") || err != nil || place == "hide" {
			continue
		}
		o, err := s.Store.GetEntry(u.ID, id)
		if err != nil || o.Media == nil || o.ID == e.ID {
			continue
		}
		n := franNode{Title: u.Settings.DisplayTitle(o.Media), Year: o.Media.Year, Kind: o.Media.Type.Info().Singular, Rel: "Added by you", Why: "you added it", Key: k, Place: place}
		mine(&n, o)
		fm.All, fm.Edited = append(fm.All, n), true
	}
	for _, n := range fm.All {
		switch n.Place {
		case "before":
			fm.Before = append(fm.Before, n)
		case "after":
			fm.After = append(fm.After, n)
		case "beside":
			fm.Beside = append(fm.Beside, n)
		}
	}
	var how []string
	if site != "" {
		how = append(how, site+"'s list of related titles")
	}
	if sameName {
		how = append(how, "titles in your library whose names start the same way, placed by release date")
	}
	if fm.Edited {
		how = append(how, "your own changes")
	}
	if len(how) > 1 {
		how = []string{strings.Join(how[:len(how)-1], ", ") + " and " + how[len(how)-1]}
	}
	if len(how) == 1 {
		fm.How = "Worked out from " + how[0] + "."
	}
	byYear := func(l []franNode) {
		sort.SliceStable(l, func(i, j int) bool {
			if l[i].Year == 0 || l[j].Year == 0 {
				return l[j].Year == 0 && l[i].Year != 0
			}
			return l[i].Year < l[j].Year
		})
	}
	byYear(fm.Before)
	byYear(fm.After)
	byYear(fm.Beside)
	byYear(fm.All)
	if len(fm.Beside) > 16 {
		fm.Beside = fm.Beside[:16]
	}
	if len(fm.All) == 0 { // with everything taken out it stays, so that can be undone
		return nil
	}
	return fm
}

// entryFranchise: POST /entry/{id}/franchise — the edit window: key and place
// come in pairs ("auto" goes back to the automatic place). A change is made
// on the other title's page as well, the other way round.
func (s *Server) entryFranchise(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	back := fmt.Sprintf("/entry/%d#franchise", e.ID)
	_ = r.ParseForm()
	keys, places := r.Form["key"], r.Form["place"]
	if len(keys) != len(places) || len(keys) > 300 {
		redirectMsg(w, r, back, "", "That change couldn't be read; try again")
		return
	}
	other := map[string]string{"before": "after", "after": "before", "beside": "beside", "hide": "hide"}
	for i, k := range keys {
		p := places[i]
		if p != "auto" && !core.FranchisePlaces[p] || len(k) > 200 {
			continue
		}
		id, isEntry := int64(0), strings.HasPrefix(k, "e:")
		if isEntry {
			id, _ = strconv.ParseInt(k[2:], 10, 64)
			if o, err := s.Store.GetEntry(u.ID, id); err != nil || o.ID == e.ID {
				continue // not one of yours
			}
		} else if !strings.HasPrefix(k, "x:") {
			continue
		}
		if err := s.Store.SetFranchiseEdit(e.ID, k, p); err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		if isEntry {
			_ = s.Store.SetFranchiseEdit(id, "e:"+strconv.FormatInt(e.ID, 10), other[p])
		}
	}
	redirectMsg(w, r, back, "Franchise saved", "")
}

// ---------- where am I ----------

// whereAmI is the entry page's reminder for a title you're in the middle of.
type whereAmI struct {
	Unit      string // "Episode"
	At        int    // the last one you finished
	AtTitle   string // its title, when known
	Total     int
	Since     string // "3 weeks" ("" = today)
	Recap     string // your note on it, a player note, or the start of your notes
	RecapFrom string
	NextHref  string // play the next one, when there are files
}

func (s *Server) whereAmIFor(u *core.User, e *core.Entry, now time.Time) *whereAmI {
	ti := e.Media.Type.Info()
	if e.Progress <= 0 || ti.Unit == "" || (e.Status != core.Current && e.Status != core.Repeating && e.Status != core.Paused) {
		return nil
	}
	w := &whereAmI{Unit: ti.Unit, At: e.Progress, Total: e.Media.TotalUnits}
	if eps := episodesByAbs(s.Store.MediaEpisodes(e.MediaID)); eps != nil {
		if ep, ok := eps[e.Progress]; ok {
			w.AtTitle = ep.Title
		}
	}
	if acts := s.Store.ListActivity(u.ID, e.ID, 1); len(acts) > 0 && len(acts[0].Day) >= 10 {
		if t, err := time.ParseInLocation("2006-01-02", acts[0].Day[:10], now.Location()); err == nil && now.Sub(t) >= 24*time.Hour {
			w.Since = sinceWords(now.Sub(t))
		}
	}
	if r, ok := s.Store.EpisodeRatings(u.ID, e.ID)[e.Progress]; ok && strings.TrimSpace(r.Note) != "" {
		w.Recap, w.RecapFrom = r.Note, "Your note on "+strings.ToLower(ti.Unit)+" "+strconv.Itoa(e.Progress)
	}
	if w.Recap == "" {
		if p := s.previouslyOnAny(u, e); p != "" {
			w.Recap, w.RecapFrom = p, "Your note in the player"
		}
	}
	if w.Recap == "" && !core.IsEncrypted(e.Notes) {
		for _, line := range strings.Split(e.Notes, "\n") {
			if line = strings.TrimSpace(strings.TrimLeft(line, "#-* ")); line != "" {
				w.Recap, w.RecapFrom = line, "Your notes"
				break
			}
		}
	}
	if r := []rune(w.Recap); len(r) > 220 {
		w.Recap = string(r[:217]) + "…"
	}
	if e.LocalPath != "" {
		w.NextHref = "/play/" + strconv.FormatInt(e.ID, 10)
	}
	return w
}

// previouslyOnAny: the newest note you wrote in the player for this title.
func (s *Server) previouslyOnAny(u *core.User, e *core.Entry) string {
	shots, err := s.Store.ListShots(core.ShotFilter{UserID: u.ID, EntryID: e.ID, Markers: true, Sort: "new", Limit: 20})
	if err != nil {
		return ""
	}
	for _, sh := range shots {
		if sh.Title == "Note" && strings.TrimSpace(sh.Description) != "" {
			return strings.TrimSpace(sh.Description)
		}
	}
	return ""
}
