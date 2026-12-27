package web

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"gotracker/internal/core"
)

// Comments are a conversation between the people on this server: anyone who
// has a title in their library sees what was said about it and can answer.
// Markers and screenshots stay their owner's own.

// commentView is a comment with its author and answers.
type commentView struct {
	core.Comment
	Name    string // the author's display name
	Avatar  string
	Mine    bool
	Delete  bool // may be deleted by whoever is looking
	Replies []*commentView
}

// commentThreads turns a title's comments into threads, oldest first.
func (s *Server) commentThreads(u *core.User, cs []core.Comment) []*commentView {
	type who struct{ name, avatar string }
	people := map[int64]who{}
	byID := map[int64]*commentView{}
	var out []*commentView
	for _, c := range cs { // in the order they were written: a parent comes before its answers
		p, ok := people[c.UserID]
		if !ok {
			p = who{c.User, ""}
			if x, err := s.Store.GetUser(c.UserID); err == nil {
				p = who{x.DisplayName(), x.Profile.Avatar}
			}
			people[c.UserID] = p
		}
		v := &commentView{Comment: c, Name: p.name, Avatar: p.avatar, Mine: c.UserID == u.ID, Delete: c.UserID == u.ID || u.IsAdmin}
		byID[c.ID] = v
		if parent := byID[c.ParentID]; c.ParentID != 0 && parent != nil {
			parent.Replies = append(parent.Replies, v)
		} else {
			out = append(out, v)
		}
	}
	return out
}

// commentText checks a comment's text ("" = not usable).
func commentText(r *http.Request) string {
	body := strings.TrimSpace(r.FormValue("body"))
	if utf8.RuneCountInString(body) > 4000 {
		return ""
	}
	return body
}

// commentReply: POST /comments/{cid}/reply
func (s *Server) commentReply(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	back := localBack(r.FormValue("back"), "/comments")
	c, err := s.Store.GetComment(pathID(r, "cid"))
	if err != nil {
		redirectMsg(w, r, back, "", "That comment was deleted")
		return
	}
	// only on titles in your own library, as for reading them
	if e, err := s.Store.GetEntryByMedia(u.ID, c.MediaID); err != nil || e == nil {
		http.NotFound(w, r)
		return
	}
	body := commentText(r)
	if body == "" {
		redirectMsg(w, r, back, "", "Write a reply (up to 4000 characters)")
		return
	}
	root := c.ID // answers to an answer stay in the same thread
	if c.ParentID != 0 {
		root = c.ParentID
	}
	spoiler := r.FormValue("spoiler") == "on"
	if err := s.Store.AddReply(u.ID, c.MediaID, root, c.Season, c.Episode, body, spoiler); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	if c.UserID != u.ID && c.UserID != 0 { // 0: whoever wrote it is gone
		link, title := "/comments", "a title"
		if e, err := s.Store.GetEntryByMedia(c.UserID, c.MediaID); err == nil && e != nil {
			link = fmt.Sprintf("/entry/%d#comments", e.ID)
			if e.Media != nil {
				title = e.Media.Title
			} else if m, err := s.Store.GetMedia(c.MediaID); err == nil {
				title = m.Title
			}
		}
		text := body
		if spoiler {
			text = "Marked as a spoiler"
		} else if x := []rune(text); len(x) > 200 {
			text = string(x[:200]) + "…"
		}
		s.notify(c.UserID, core.Notification{Kind: "reply", Title: u.DisplayName() + " replied to you on " + title, Body: text, Link: link}, "")
	}
	redirectMsg(w, r, back, "Reply posted", "")
}

// talkGroup is one title on the Comments page.
type talkGroup struct {
	E                       *core.Entry
	Threads                 []*commentView
	Shots                   []shotView
	Comments, Markers, Pics int
	last                    string
}

const talkPer = 20 // titles on a page

// stamp makes times written with and without a T comparable.
func stamp(t string) string { return strings.TrimSuffix(strings.Replace(t, "T", " ", 1), "Z") }

// commentsPage: GET /comments — every title with its comments, markers and
// screenshots, the latest first.
func (s *Server) commentsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	show, who, order := q.Get("show"), q.Get("who"), q.Get("sort")
	find := strings.ToLower(strings.TrimSpace(q.Get("q")))
	f := core.EntryFilter{UserID: u.ID, Limit: 100000, NoAdult: !u.Settings.ShowAdult, NoHidden: true}
	if t := core.MediaType(q.Get("type")); t.Valid() {
		f.Type = t
	}
	entries, _, err := s.Store.ListEntries(f)
	if err != nil {
		redirectMsg(w, r, "/", "", err.Error())
		return
	}
	byMedia := map[int64][]core.Comment{}
	if show == "" || show == "comments" {
		for _, c := range s.Store.LibraryComments(u.ID) {
			byMedia[c.MediaID] = append(byMedia[c.MediaID], c)
		}
	}
	shots := map[int64][]*core.Shot{}
	if show != "comments" && who != "others" {
		all, _ := s.Store.ListShots(core.ShotFilter{UserID: u.ID, Type: f.Type, Markers: show == "markers", Screenshots: show == "shots", Limit: 100000})
		for _, sh := range all {
			shots[sh.EntryID] = append(shots[sh.EntryID], sh)
		}
	}
	var groups []*talkGroup
	for _, e := range entries {
		cs, ss := byMedia[e.MediaID], shots[e.ID]
		if len(cs)+len(ss) == 0 {
			continue
		}
		g := &talkGroup{E: e}
		inTitle := find == "" || strings.Contains(strings.ToLower(e.Media.Title+" "+u.Settings.DisplayTitle(e.Media)), find)
		// a thread stays whole when anything in it matches
		for _, t := range s.commentThreads(u, cs) {
			hit, mine := inTitle, false
			for _, c := range append([]*commentView{t}, t.Replies...) {
				hit = hit || strings.Contains(strings.ToLower(c.Body+" "+c.Name), find)
				mine = mine || c.Mine
			}
			if !hit || who == "me" && !mine || who == "others" && mine && len(t.Replies) == 0 {
				continue
			}
			g.Threads = append(g.Threads, t)
			g.Comments += 1 + len(t.Replies)
			g.last = max(g.last, stamp(t.CreatedAt))
			for _, c := range t.Replies {
				g.last = max(g.last, stamp(c.CreatedAt))
			}
		}
		var keep []*core.Shot
		for _, sh := range ss {
			if !inTitle && !strings.Contains(strings.ToLower(sh.Title+" "+sh.Description), find) {
				continue
			}
			keep = append(keep, sh)
			if sh.Marker {
				g.Markers++
			}
			if sh.Image != "" {
				g.Pics++
			}
			g.last = max(g.last, stamp(sh.CreatedAt))
		}
		if len(g.Threads)+len(keep) == 0 {
			continue
		}
		g.Shots = s.shotViews(u, keep[:min(len(keep), 6)])
		// newest thread first on this page
		sort.SliceStable(g.Threads, func(i, j int) bool { return g.Threads[i].ID > g.Threads[j].ID })
		groups = append(groups, g)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		switch order {
		case "old":
			return groups[i].last < groups[j].last
		case "title":
			return strings.ToLower(groups[i].E.Media.Title) < strings.ToLower(groups[j].E.Media.Title)
		}
		return groups[i].last > groups[j].last
	})
	total := len(groups)
	page, _ := strconv.Atoi(q.Get("page"))
	pages := max(1, (total+talkPer-1)/talkPer)
	page = min(max(page, 1), pages)
	groups = groups[(page-1)*talkPer : min(page*talkPer, total)]
	at := func(n int) string {
		v := r.URL.Query()
		v.Set("page", strconv.Itoa(n))
		return "/comments?" + v.Encode()
	}
	data := map[string]any{"Groups": groups, "Total": total, "Page": page, "Pages": pages, "Q": q.Get("q"), "Show": show, "Who": who, "Sort": order, "TypeF": string(f.Type)}
	if page > 1 {
		data["Prev"] = at(page - 1)
	}
	if page < pages {
		data["Next"] = at(page + 1)
	}
	s.render(w, "comments", s.page(r, "Comments, markers and screenshots", "comments", data))
}
