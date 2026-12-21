package web

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Tools → Rank by picking: two titles at a time, "which is better?", until
// they're in order (a binary insertion sort in the page, so 30 titles take
// about 110 picks). The order then suggests scores: the scores you already
// gave those titles, handed out again from the top, so your scale stays
// the same; you see every change before anything is saved.

type rankItem struct {
	ID    int64   `json:"id"`
	Title string  `json:"title"`
	Sub   string  `json:"sub"`
	Cover string  `json:"cover"`
	Score float64 `json:"score"` // 0-100, 0 = none
}

func (s *Server) rankPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := libType(r)
	n, _ := strconv.Atoi(r.URL.Query().Get("n"))
	if n != 10 && n != 20 && n != 50 && n != 100 {
		n = 30
	}
	es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Status: core.Completed, Sort: "score", Desc: true, NoAdult: !u.Settings.ShowAdult, NoHidden: true, Limit: 2000})
	var items []rankItem
	for _, e := range es {
		it := rankItem{ID: e.ID, Title: u.Settings.DisplayTitle(e.Media), Sub: e.Media.Type.Info().Singular}
		if e.Media.Year > 0 {
			it.Sub += " · " + strconv.Itoa(e.Media.Year)
		}
		if c := e.Cover(); c != "" {
			it.Cover = cacheImageURL(c)
		}
		if e.Score != nil {
			it.Score = *e.Score
		}
		items = append(items, it)
		if len(items) == n {
			break
		}
	}
	b, _ := json.Marshal(items)
	heading := "Rank by picking"
	if t != "" {
		heading += " · " + t.Info().Name
	}
	p := s.page(r, heading, "rank", map[string]any{"T": t, "N": n, "Items": string(b), "Count": len(items)})
	p.Type = t
	s.render(w, "rank", p)
}

// rankSuggest: POST /rank/suggest — ids, best first: answers the suggested
// scores.
func (s *Server) rankSuggest(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	var ents []*core.Entry
	for _, p := range strings.Split(r.FormValue("ids"), ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil {
			continue
		}
		if e, err := s.Store.GetEntry(u.ID, id); err == nil && e.Media != nil {
			ents = append(ents, e)
		}
		if len(ents) >= 200 {
			break
		}
	}
	if len(ents) < 2 {
		writeJSON(w, 400, map[string]string{"error": "Rank at least two titles"})
		return
	}
	// the scores you gave them, best first; with too few, a spread between
	// your best and worst (or 90 and 50)
	var have []float64
	for _, e := range ents {
		if e.Score != nil && *e.Score > 0 {
			have = append(have, *e.Score)
		}
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(have)))
	sugg := make([]float64, len(ents))
	distinct := map[float64]bool{}
	for _, v := range have {
		distinct[v] = true
	}
	// reuse your scores unless they're bunched up (all 10s tell the order
	// nothing), in which case spread them out below your best
	if len(have) == len(ents) && len(distinct)*3 >= len(ents) {
		copy(sugg, have)
	} else {
		hi, lo := 90.0, 50.0
		if len(have) > 0 {
			hi, lo = have[0], have[len(have)-1]
			if hi-lo < 20 {
				hi, lo = min(100, hi+10), max(10, lo-10)
			}
		}
		for i := range sugg {
			sugg[i] = hi - (hi-lo)*float64(i)/float64(len(sugg)-1)
		}
	}
	type row struct {
		ID       int64   `json:"id"`
		Title    string  `json:"title"`
		Old      string  `json:"old"`
		New      string  `json:"new"`
		Score    float64 `json:"score"`
		Changed  bool    `json:"changed"`
		Position int     `json:"pos"`
	}
	var out []row
	for i, e := range ents {
		v := rs.FromUser(rs.ToUser(sugg[i]))
		if v <= 0 {
			v = rs.FromUser(rs.Step)
		}
		rw := row{ID: e.ID, Title: u.Settings.DisplayTitle(e.Media), New: rs.FormatShort(v), Score: v, Position: i + 1, Old: "—"}
		if e.Score != nil && *e.Score > 0 {
			rw.Old = rs.FormatShort(*e.Score)
		}
		rw.Changed = rw.Old != rw.New
		out = append(out, rw)
	}
	writeJSON(w, 200, map[string]any{"rows": out})
}

// rankApply: POST /rank/apply — id and score (0-100) pairs: "12:85,7:80".
func (s *Server) rankApply(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	n := 0
	for _, p := range strings.Split(r.FormValue("scores"), ",") {
		a, b, ok := strings.Cut(strings.TrimSpace(p), ":")
		if !ok {
			continue
		}
		id, err1 := strconv.ParseInt(a, 10, 64)
		v, err2 := strconv.ParseFloat(b, 64)
		if err1 != nil || err2 != nil || v <= 0 || v > 100 {
			continue
		}
		e, err := s.Store.GetEntry(u.ID, id)
		if err != nil {
			continue
		}
		e.Score, e.Source = &v, "rank"
		if s.Store.UpdateEntry(e) == nil {
			n++
		}
		if n >= 200 {
			break
		}
	}
	writeJSON(w, 200, map[string]any{"ok": "Saved " + strconv.Itoa(n) + " scores"})
}

// gridPage: GET /grid — a 3×3 of covers (favourites, worst…) made in the
// page, to save as a picture, copy or share. Nothing is stored on the server.
func (s *Server) gridPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("top") == "1" { // your best scored, to fill empty squares
		u := s.currentUser(r)
		es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: libType(r), Sort: "score", Desc: true, NoAdult: !u.Settings.ShowAdult, NoHidden: true, Limit: 40})
		out := []map[string]any{}
		for _, e := range es {
			if e.Score == nil || e.Cover() == "" {
				continue
			}
			out = append(out, map[string]any{"id": e.ID, "title": u.Settings.DisplayTitle(e.Media), "img": cacheImageURL(e.Cover())})
		}
		writeJSON(w, 200, out)
		return
	}
	s.render(w, "grid", s.page(r, "3×3 grid", "grid", nil))
}
