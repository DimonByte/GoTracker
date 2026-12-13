package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Smart lists: a library search saved with a name ("Unwatched anime under 13
// episodes rated above 8"). It isn't a list of titles but the search itself,
// so it updates as the library changes; pinned ones show on the home page.

// smartURL keeps only a library address with its filters (no paging, no view).
func smartURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host != "" || u.Scheme != "" || !strings.HasPrefix(u.Path, "/library/") {
		return "", false
	}
	t := strings.TrimPrefix(u.Path, "/library/")
	if t != "all" && !core.MediaType(t).Valid() {
		return "", false
	}
	q := u.Query()
	for _, k := range []string{"page", "view", "per", "csrf"} {
		q.Del(k)
	}
	for k, v := range q {
		if len(v) == 0 || (len(v) == 1 && v[0] == "") {
			q.Del(k)
		}
	}
	out := u.Path
	if enc := q.Encode(); enc != "" {
		out += "?" + enc
	}
	return out, len(out) <= 2000
}

// smartEntries runs a smart list's search (the first n titles).
func (s *Server) smartEntries(r *http.Request, u *core.User, l core.SmartList, n int) ([]*core.Entry, int) {
	pu, err := url.Parse(l.URL)
	if err != nil {
		return nil, 0
	}
	q := pu.Query()
	q.Del("view") // reading a smart list never changes the library's remembered view
	pu.RawQuery = q.Encode()
	r2 := r.Clone(r.Context())
	r2.URL = pu
	f, _ := s.libraryFilter(r2, u)
	if t := core.MediaType(strings.TrimPrefix(pu.Path, "/library/")); t != "all" {
		f.Type = t
	}
	f.Limit, f.Offset, f.LocalFirst = n, 0, false
	f.NoHidden = true
	if !u.Settings.ShowAdult {
		f.NoAdult = true
	}
	es, total, err := s.Store.ListEntries(f)
	if err != nil {
		return nil, 0
	}
	return es, total
}

// smartSave: POST /smart — name, url, pin; or id to rename / re-pin.
func (s *Server) smartSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	name := strings.TrimSpace(r.FormValue("name"))
	if len(name) > 120 {
		name = name[:120]
	}
	back := r.FormValue("back")
	if !strings.HasPrefix(back, "/") || strings.HasPrefix(back, "//") {
		back = "/"
	}
	if id > 0 {
		for _, l := range s.Store.SmartLists(u.ID) {
			if l.ID == id {
				if name != "" {
					l.Name = name
				}
				if r.Form.Has("pin") {
					l.Pinned = r.FormValue("pin") == "1"
				}
				_, _ = s.Store.SaveSmartList(u.ID, l)
				msg := "Smart list saved"
				if r.Form.Has("pin") {
					msg = map[bool]string{true: "Pinned to the home page", false: "Taken off the home page"}[l.Pinned]
				}
				redirectMsg(w, r, back, msg, "")
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	to, ok := smartURL(r.FormValue("url"))
	if !ok || name == "" {
		redirectMsg(w, r, back, "", "Give the smart list a name, from a library page")
		return
	}
	if _, err := s.Store.SaveSmartList(u.ID, core.SmartList{Name: name, URL: to, Pinned: r.FormValue("pin") == "1"}); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	msg := "Saved “" + name + "” to your smart lists (Lists page)"
	if r.FormValue("pin") == "1" {
		msg = "Saved “" + name + "”: it's on your home page now"
	}
	redirectMsg(w, r, back, msg, "")
}

// smartDelete: POST /smart/{id}/delete
func (s *Server) smartDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.Store.DeleteSmartList(u.ID, id)
	redirectMsg(w, r, "/lists#smart", "Smart list deleted (no titles were changed)", "")
}

// smartCard is a smart list with its first covers and how many titles match.
type smartCard struct {
	core.SmartList
	Covers []string
	Count  int
}

func (s *Server) smartCards(r *http.Request, u *core.User) []smartCard {
	var out []smartCard
	for _, l := range s.Store.SmartLists(u.ID) {
		es, n := s.smartEntries(r, u, l, 4)
		c := smartCard{SmartList: l, Count: n}
		for _, e := range es {
			c.Covers = append(c.Covers, e.Cover())
		}
		out = append(out, c)
	}
	return out
}
