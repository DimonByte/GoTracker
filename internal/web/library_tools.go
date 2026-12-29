package web

import (
	"net/http"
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
