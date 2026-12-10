package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"gotracker/internal/core"
)

// Plays, rewatch cycles, season scores and comments (see core/plays.go).

func (s *Server) playAdd(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	unit, _ := strconv.Atoi(r.FormValue("unit"))
	cycle, _ := strconv.Atoi(r.FormValue("cycle"))
	at := strings.TrimSpace(r.FormValue("at"))
	if err := s.Store.AddPlay(u.ID, e.ID, at, max(0, unit), cycle); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d#plays", e.ID), "", "Couldn't log it: "+err.Error())
		return
	}
	redirectMsg(w, r, fmt.Sprintf("/entry/%d#plays", e.ID), "Play logged", "")
}

func (s *Server) playDelete(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	s.Store.DeletePlay(u.ID, pathID(r, "pid"))
	redirectMsg(w, r, localBack(r.FormValue("back"), fmt.Sprintf("/entry/%d#plays", e.ID)), "Play removed", "")
}

func (s *Server) rewatchSave(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	rw := core.Rewatch{Started: core.NormDate(r.FormValue("started")), Finished: core.NormDate(r.FormValue("finished")), Note: strings.TrimSpace(r.FormValue("note"))}
	if r.FormValue("finished") == "stopped" {
		rw.Finished = "stopped"
	}
	rw.ID, _ = strconv.ParseInt(r.FormValue("id"), 10, 64)
	if v := strings.TrimSpace(r.FormValue("score")); v != "" {
		f := core.GetRatingSystem(u.Settings.RatingSystem).FromUser(parseFloat(v))
		rw.Score = &f
	}
	if utf8.RuneCountInString(rw.Note) > 500 {
		rw.Note = string([]rune(rw.Note)[:500])
	}
	if err := s.Store.SaveRewatch(u.ID, e.ID, rw); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d#rewatches", e.ID), "", err.Error())
		return
	}
	redirectMsg(w, r, fmt.Sprintf("/entry/%d#rewatches", e.ID), "Saved", "")
}

func (s *Server) rewatchDelete(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	s.Store.DeleteRewatch(u.ID, pathID(r, "rid"))
	redirectMsg(w, r, fmt.Sprintf("/entry/%d#rewatches", e.ID), "Removed", "")
}

// seasonScore: POST /entry/{id}/season-score (season, score in your scale;
// blank clears it). JSON.
func (s *Server) seasonScore(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.FormValue("season"))
	if err != nil || n < 0 || n > 1000 {
		writeJSON(w, 400, map[string]string{"error": "which season?"})
		return
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	v := strings.TrimSpace(r.FormValue("score"))
	score := -1.0
	if v != "" {
		score = rs.FromUser(parseFloat(v))
	}
	if err := s.Store.SetSeasonScore(u.ID, e.ID, n, score); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	out := map[string]any{"ok": true}
	if score >= 0 {
		out["display"] = rs.Format(score)
	}
	writeJSON(w, 200, out)
}

func (s *Server) commentAdd(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	body := strings.TrimSpace(r.FormValue("body"))
	back := fmt.Sprintf("/entry/%d#comments", e.ID)
	if body == "" || utf8.RuneCountInString(body) > 4000 {
		redirectMsg(w, r, back, "", "Write a comment (up to 4000 characters)")
		return
	}
	season, ep := -1, -1
	if on := r.FormValue("on"); strings.HasPrefix(on, "s") {
		if n, err := strconv.Atoi(on[1:]); err == nil {
			season = n
		}
	}
	if v := strings.TrimSpace(r.FormValue("episode")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			ep = n
		}
	}
	if err := s.Store.AddComment(u.ID, e.MediaID, season, ep, body, r.FormValue("spoiler") == "on"); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	redirectMsg(w, r, back, "Comment posted", "")
}

func (s *Server) commentDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.Store.DeleteComment(u.ID, pathID(r, "cid"), u.IsAdmin)
	redirectMsg(w, r, localBack(r.FormValue("back"), "/"), "Comment deleted", "")
}

// localBack returns v when it is a page of this site ("/entry/3#plays"),
// otherwise fallback. A leading "//" or "/\" would be read by browsers as
// another site, so the second character may be neither.
func localBack(v, fallback string) string {
	if len(v) == 0 || v[0] != '/' {
		return fallback
	}
	if len(v) > 1 && (v[1] == '/' || v[1] == '\\') {
		return fallback
	}
	if strings.ContainsAny(v, "\r\n\t") {
		return fallback
	}
	return v
}

// playsPage: GET /entry/{id}/history (?season=n), /lists/{id}/history and
// /plays — every play, newest first, by day.
func (s *Server) playsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	f := core.PlayFilter{UserID: u.ID, Limit: 2000}
	heading, back := "All plays", "/history"
	switch {
	case strings.HasPrefix(r.URL.Path, "/entry/"):
		e, err := s.Store.GetEntry(u.ID, pathID(r, "id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		f.EntryID = e.ID
		heading, back = "Plays of "+u.Settings.DisplayTitle(e.Media), fmt.Sprintf("/entry/%d#plays", e.ID)
		if n, err := strconv.Atoi(r.URL.Query().Get("season")); err == nil {
			from, to := seasonRange(e.Media, n)
			if to > 0 {
				f.Unit = [2]int{from, to}
				heading += fmt.Sprintf(" · season %d", n)
			}
		}
	case strings.HasPrefix(r.URL.Path, "/lists/"):
		id := pathID(r, "id")
		l, items := s.listForPlays(u, id)
		if l == "" {
			http.NotFound(w, r)
			return
		}
		f.Entries = items
		heading, back = "Plays from the list “"+l+"”", fmt.Sprintf("/lists/%d", id)
		if len(items) == 0 {
			f.Entries = []int64{-1}
		}
	}
	plays := s.Store.Plays(f)
	type day struct {
		Day   string
		Plays []core.Play
	}
	var days []day
	for _, p := range plays {
		if len(days) == 0 || days[len(days)-1].Day != p.Day() {
			days = append(days, day{Day: p.Day()})
		}
		days[len(days)-1].Plays = append(days[len(days)-1].Plays, p)
	}
	s.render(w, "plays", s.page(r, heading, "history", map[string]any{"Heading": heading, "Back": back, "Days": days, "Count": len(plays), "Single": f.EntryID > 0}))
}

// seasonRange: the absolute episode numbers of season n.
func seasonRange(m *core.Media, n int) (int, int) {
	from := 1
	for _, sn := range m.Seasons {
		if sn.Number == 0 { // specials aren't counted in the progress
			continue
		}
		if sn.Number == n {
			return from, from + sn.Episodes - 1
		}
		from += sn.Episodes
	}
	return 0, 0
}

func (s *Server) listForPlays(u *core.User, id int64) (string, []int64) {
	var name string
	if s.Store.DB.QueryRow(`SELECT name FROM lists WHERE id=? AND (user_id=? OR public=1)`, id, u.ID).Scan(&name) != nil {
		return "", nil
	}
	rows, err := s.Store.DB.Query(`SELECT li.entry_id FROM list_items li JOIN entries e ON e.id=li.entry_id WHERE li.list_id=? AND e.user_id=?`, id, u.ID)
	if err != nil {
		return name, nil
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var x int64
		if rows.Scan(&x) == nil {
			ids = append(ids, x)
		}
	}
	return name, ids
}
