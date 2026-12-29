package web

import (
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// libType reads ?type= (a library, or "" for all).
func libType(r *http.Request) core.MediaType {
	t := core.MediaType(r.FormValue("type"))
	if !t.Valid() {
		return ""
	}
	return t
}

// ---------- tier list ----------

type tierRow struct {
	Name    string
	Entries []*core.Entry
}

// tiersPage: GET /tiers — drag covers into S, A, B, C and D rows.
func (s *Server) tiersPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := libType(r)
	es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Sort: "score", Desc: true, NoAdult: !u.Settings.ShowAdult, NoHidden: true, Limit: 2000})
	ranks := s.Store.Tiers(u.ID)
	rows := make([]tierRow, len(core.TierNames))
	at := map[string]int{}
	for i, n := range core.TierNames {
		rows[i].Name = n
		at[n] = i
	}
	var pool []*core.Entry
	for _, e := range es {
		if rk, ok := ranks[e.ID]; ok {
			if i, ok := at[rk.Tier]; ok {
				rows[i].Entries = append(rows[i].Entries, e)
				continue
			}
		}
		// waiting to be placed: what you've finished or scored, best first
		if (e.Status == core.Completed || e.Score != nil) && len(pool) < 300 {
			pool = append(pool, e)
		}
	}
	for i := range rows {
		es := rows[i].Entries
		sort.SliceStable(es, func(a, b int) bool { return ranks[es[a].ID].Pos < ranks[es[b].ID].Pos })
	}
	heading := "Tier list"
	if t != "" {
		heading += " · " + t.Info().Name
	}
	p := s.page(r, heading, "tiers", map[string]any{"Rows": rows, "Pool": pool, "T": t})
	p.Type = t
	s.render(w, "tiers", p)
}

// tiersSave: POST /tiers — tier (S…D, or "" for off the list) and ids, the
// row's titles in order.
func (s *Server) tiersSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var ids []int64
	for _, p := range strings.Split(r.FormValue("ids"), ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && n > 0 {
			ids = append(ids, n)
		}
		if len(ids) >= 2000 {
			break
		}
	}
	if err := s.Store.SetTierRow(u.ID, r.FormValue("tier"), ids); err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---------- backlog cleanup ----------

// backlogAge: planned this long without starting is a candidate.
const backlogAge = 365 * 24 * time.Hour

// backlogPage: GET /backlog — planned for over a year and never started:
// keep it, drop it, or be reminded later.
func (s *Server) backlogPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := libType(r)
	es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Status: core.Planned, Sort: "added", NoAdult: !u.Settings.ShowAdult, NoHidden: true, Limit: 5000})
	kept := s.Store.BacklogKept(u.ID)
	today := core.Today()
	cut := time.Now().Add(-backlogAge).Format(time.RFC3339)
	type item struct {
		E   *core.Entry
		Age string
	}
	var out []item
	for _, e := range es {
		if e.Progress > 0 || e.CreatedAt == "" || e.CreatedAt > cut {
			continue
		}
		if until, ok := kept[e.ID]; ok && until >= today {
			continue
		}
		since := ""
		if c, err := time.Parse(time.RFC3339, e.CreatedAt); err == nil {
			since = sinceWords(time.Since(c))
		}
		out = append(out, item{e, since})
	}
	// oldest first
	sort.SliceStable(out, func(i, j int) bool { return out[i].E.CreatedAt < out[j].E.CreatedAt })
	total := len(out)
	if len(out) > 200 {
		out = out[:200]
	}
	p := s.page(r, "Clean up your backlog", "backlog", map[string]any{"Items": out, "Total": total, "T": t})
	p.Type = t
	s.render(w, "backlog", p)
}

// backlogAct: POST /backlog — id and act: keep (a year), drop, remind (in
// three months: a reminder, and it stays out of the cleanup until then).
func (s *Server) backlogAct(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	e, err := s.Store.GetEntry(u.ID, id)
	if err != nil {
		writeJSON(w, 404, map[string]any{"error": "not found"})
		return
	}
	switch r.FormValue("act") {
	case "keep":
		err = s.Store.KeepBacklog(u.ID, e.ID, time.Now().AddDate(1, 0, 0))
	case "remind":
		due := time.Now().AddDate(0, 3, 0)
		if _, err = s.Store.AddReminder(u.ID, e.ID, "Still want to start "+e.Media.Title+"?", due); err == nil {
			err = s.Store.KeepBacklog(u.ID, e.ID, due)
		}
	case "drop":
		e.Status, e.CustomStatus = core.Dropped, ""
		if err = s.Store.UpdateEntry(e); err == nil {
			s.afterUpdate(u, e)
		}
	default:
		writeJSON(w, 400, map[string]any{"error": "unknown action"})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---------- compare with someone on this server ----------

type comparePair struct {
	Mine, Theirs *core.Entry
	Diff         float64
}

// comparePage: GET /compare?with=name — scores side by side with someone
// else on this server. Both people have to turn it on (AllowCompare).
func (s *Server) comparePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := libType(r)
	data := map[string]any{"Allow": u.Settings.AllowCompare, "T": t}
	var people []*core.User
	if u.Settings.AllowCompare {
		us, _ := s.Store.ListUsers()
		for _, o := range us {
			if o.ID != u.ID && o.Settings.AllowCompare {
				people = append(people, o)
			}
		}
	}
	data["People"] = people
	with := r.URL.Query().Get("with")
	var them *core.User
	for _, o := range people {
		if strings.EqualFold(o.Username, with) {
			them = o
		}
	}
	if them == nil && len(people) == 1 {
		them = people[0]
	}
	if them != nil {
		data["Them"] = them
		noAdult := !u.Settings.ShowAdult
		mine, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, NoAdult: noAdult, Limit: 20000})
		theirs, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: them.ID, Type: t, NoAdult: noAdult, NoHidden: true, Limit: 20000})
		theirs = slices.DeleteFunc(theirs, func(e *core.Entry) bool { return u.Limits.Hides(e.Media) })
		// the same title: the same media row, the same id on a site, or the
		// same name, type and year
		keys := func(e *core.Entry) []string {
			k := []string{"m" + strconv.FormatInt(e.MediaID, 10), strings.ToLower(string(e.Media.Type) + "|" + e.Media.Title + "|" + strconv.Itoa(e.Media.Year))}
			for _, id := range e.Media.IDs {
				k = append(k, id.Provider+":"+id.ID)
			}
			return k
		}
		byKey := map[string]*core.Entry{}
		for _, e := range mine {
			if e.Score != nil {
				for _, k := range keys(e) {
					byKey[k] = e
				}
			}
		}
		var pairs []comparePair
		both := 0
		used := map[int64]bool{}
		for _, o := range theirs {
			if o.Score == nil {
				continue
			}
			var m *core.Entry
			for _, k := range keys(o) {
				if m = byKey[k]; m != nil {
					break
				}
			}
			if m == nil || used[m.ID] {
				continue
			}
			used[m.ID] = true
			both++
			pairs = append(pairs, comparePair{m, o, *m.Score - *o.Score})
		}
		var love, apart []comparePair
		sum := 0.0
		for _, p := range pairs {
			sum += math.Abs(p.Diff)
			if *p.Mine.Score >= 75 && *p.Theirs.Score >= 75 {
				love = append(love, p)
			}
			if math.Abs(p.Diff) >= 20 {
				apart = append(apart, p)
			}
		}
		sort.SliceStable(love, func(i, j int) bool {
			return math.Min(*love[i].Mine.Score, *love[i].Theirs.Score) > math.Min(*love[j].Mine.Score, *love[j].Theirs.Score)
		})
		sort.SliceStable(apart, func(i, j int) bool { return math.Abs(apart[i].Diff) > math.Abs(apart[j].Diff) })
		if len(love) > 24 {
			love = love[:24]
		}
		if len(apart) > 24 {
			apart = apart[:24]
		}
		data["Love"], data["Apart"], data["Both"] = love, apart, both
		if both > 0 {
			// 100 when every score matches, 0 when they're a whole scale apart on average
			data["Agree"] = int(math.Round(100 - sum/float64(both)))
		}
	}
	p := s.page(r, "Compare", "compare", data)
	p.Type = t
	s.render(w, "compare", p)
}

// compareAllow: POST /compare/allow — on=1 / 0.
func (s *Server) compareAllow(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	u.Settings.AllowCompare = r.FormValue("on") == "1"
	_ = s.Store.SaveUserSettings(u.ID, u.Settings)
	http.Redirect(w, r, "/compare", http.StatusSeeOther)
}

// ---------- favourite characters (and people) in tiers ----------

type favTierRow struct {
	Name   string
	People []core.FavPerson
}

// favTiersPage: GET /favorites/tiers?kind=character|person — your favourite
// characters (or people) dragged into S…D rows.
func (s *Server) favTiersPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	kind := r.URL.Query().Get("kind")
	if kind != "person" {
		kind = "character"
	}
	ranks := s.Store.FavTiers(u.ID)
	rows := make([]favTierRow, len(core.TierNames))
	at := map[string]int{}
	for i, n := range core.TierNames {
		rows[i].Name = n
		at[n] = i
	}
	var pool []core.FavPerson
	for _, p := range s.mergeFavCharacters(s.Store.FavPeople(u.ID)) {
		if p.Kind != kind {
			continue
		}
		// a merged character keeps the place any of its copies was given
		for _, id := range p.AlsoIDs {
			if ranks[p.ID].Tier != "" {
				break
			}
			if rk, ok := ranks[id]; ok {
				ranks[p.ID] = rk
			}
		}
		if rk, ok := ranks[p.ID]; ok {
			if i, ok := at[rk.Tier]; ok {
				rows[i].People = append(rows[i].People, p)
				continue
			}
		}
		pool = append(pool, p)
	}
	for i := range rows {
		ps := rows[i].People
		sort.SliceStable(ps, func(a, b int) bool { return ranks[ps[a].ID].Pos < ranks[ps[b].ID].Pos })
	}
	heading := "Favourite characters"
	if kind == "person" {
		heading = "Favourite people"
	}
	s.render(w, "tiers", s.page(r, heading, "favorites", map[string]any{"FavRows": rows, "FavPool": pool, "Kind": kind, "Heading": heading}))
}

// favTiersSave: POST /favorites/tiers — tier and ids, as POST /tiers.
func (s *Server) favTiersSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var ids []int64
	for _, p := range strings.Split(r.FormValue("ids"), ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && n > 0 {
			ids = append(ids, n)
		}
		if len(ids) >= 2000 {
			break
		}
	}
	if err := s.Store.SetFavTierRow(u.ID, r.FormValue("tier"), ids); err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
