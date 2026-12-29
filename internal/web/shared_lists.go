package web

import (
	"fmt"
	"net/http"
	"strconv"

	"gotracker/internal/core"
)

// Lists you share with the other users on this GoTracker: they can look at
// them, and add titles from them to their own library (as Planned).

func (s *Server) listPublic(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id := pathID(r, "id")
	on := r.FormValue("public") == "1"
	s.Store.SetListPublic(u.ID, id, on)
	msg := "Only you can see this list now"
	if on {
		msg = "Everyone on this GoTracker can see this list now (Lists → Shared by others)"
	}
	redirectMsg(w, r, fmt.Sprintf("/lists/%d", id), msg, "")
}

func (s *Server) sharedListPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	l, items, err := s.Store.SharedList(u.ID, pathID(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p := s.pageNamed(r, l.Name, "lists", map[string]any{"List": l, "Items": items, "Mine": l.UserID == u.ID})
	p.OG = true
	if p.Desc = l.Description; p.Desc == "" {
		p.Desc = fmt.Sprintf("A list of %d titles on GoTracker.", len(items))
	}
	s.render(w, "sharedlist", p)
}

// sharedListAdd: POST /shared/lists/{id}/add — a title (media_id) from the
// list, or every title (all=1), into your library as Planned.
func (s *Server) sharedListAdd(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id := pathID(r, "id")
	l, items, err := s.Store.SharedList(u.ID, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	want, _ := strconv.ParseInt(r.FormValue("media_id"), 10, 64)
	all := r.FormValue("all") == "1"
	added := 0
	for _, it := range items {
		if it.MyEntry != 0 || (!all && it.MediaID != want) {
			continue
		}
		e := &core.Entry{UserID: u.ID, MediaID: it.MediaID, Status: core.Planned}
		if s.Store.UpdateEntry(e) == nil {
			added++
		}
	}
	back := fmt.Sprintf("/shared/lists/%d", l.ID)
	if added == 0 {
		redirectMsg(w, r, back, "", "Already in your library")
		return
	}
	redirectMsg(w, r, back, fmt.Sprintf("Added %d to your library as Planned", added), "")
}
