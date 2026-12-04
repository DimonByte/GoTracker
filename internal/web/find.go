package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// Live search under the top bar: titles in your library, people (cast,
// staff, creators), characters, and genres / tags, as you type.

type findHit struct {
	Label string `json:"label"`
	Sub   string `json:"sub,omitempty"`
	URL   string `json:"url"`
	Img   string `json:"img,omitempty"`
}

// findAll: GET /find?q= — JSON groups of matches.
func (s *Server) findAll(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := map[string][]findHit{"titles": {}, "people": {}, "characters": {}, "studios": {}, "tags": {}}
	if len([]rune(q)) < 2 {
		writeJSON(w, 200, out)
		return
	}
	lq := strings.ToLower(q)
	// titles
	if es, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Query: q, Limit: 6, Sort: "title", NoAdult: !u.Settings.ShowAdult, NoHidden: true}); err == nil {
		for _, e := range es {
			sub := e.Media.Type.Info().Name
			if e.Media.Year > 0 {
				sub += fmt.Sprintf(" · %d", e.Media.Year)
			}
			out["titles"] = append(out["titles"], findHit{e.Media.Title, sub, fmt.Sprintf("/entry/%d", e.ID), cacheImageURL(e.Media.CoverURL)})
		}
	}
	// people and characters, from the titles you track
	like := "%" + strings.NewReplacer("%", "", "_", "").Replace(q) + "%"
	rows, err := s.Store.DB.Query(`SELECT m.cast_json, m.staff, m.creators FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND (m.cast_json LIKE ? OR m.staff LIKE ? OR m.creators LIKE ?) LIMIT 300`, u.ID, like, like, like)
	if err == nil {
		type pc struct {
			name, sub, img string
			n              int
		}
		people, chars := map[string]*pc{}, map[string]*pc{}
		bump := func(m map[string]*pc, name, sub, img string) {
			k := strings.ToLower(name)
			if x := m[k]; x != nil {
				x.n++
				if x.img == "" {
					x.img = img
				}
				return
			}
			m[k] = &pc{name, sub, img, 1}
		}
		for rows.Next() {
			var c, st, cr string
			if rows.Scan(&c, &st, &cr) != nil {
				continue
			}
			for i, raw := range []string{c, st, cr} {
				var ps []core.Person
				if json.Unmarshal([]byte(raw), &ps) != nil {
					continue
				}
				for _, p := range ps {
					if strings.Contains(strings.ToLower(p.Name), lq) || strings.Contains(strings.ToLower(p.Native), lq) {
						img := p.Image
						if i == 0 && p.ActorImage != "" {
							img = p.ActorImage
						}
						role := p.Role
						if i == 0 && role == "" {
							role = "Cast"
						}
						bump(people, p.Name, role, img)
					}
					if i == 0 && p.Character != "" && strings.Contains(strings.ToLower(p.Character), lq) {
						img := ""
						if p.ActorImage != "" {
							img = p.Image // the picture is the character when an actor photo is separate
						}
						bump(chars, p.Character, "Played by "+p.Name, img)
					}
				}
			}
		}
		_ = rows.Close()
		list := func(m map[string]*pc, param string) []findHit {
			var xs []*pc
			for _, v := range m {
				xs = append(xs, v)
			}
			sort.Slice(xs, func(i, j int) bool {
				if xs[i].n != xs[j].n {
					return xs[i].n > xs[j].n
				}
				return xs[i].name < xs[j].name
			})
			var hs []findHit
			for i, x := range xs {
				if i == 6 {
					break
				}
				sub := x.sub
				if x.n > 1 {
					sub = fmt.Sprintf("%s · %d titles", sub, x.n)
				}
				hs = append(hs, findHit{x.name, sub, "/library/all?" + param + "=" + url.QueryEscape(x.name), cacheImageURL(x.img)})
			}
			return hs
		}
		if hs := list(people, "person"); hs != nil {
			out["people"] = hs
		}
		if hs := list(chars, "person"); hs != nil {
			out["characters"] = hs
		}
	}
	// studios, networks, publishers
	for _, st := range s.Store.StudioCounts(u.ID, u.Settings.ShowAdult) {
		if len(out["studios"]) == 6 {
			break
		}
		if strings.Contains(strings.ToLower(st.Name), lq) {
			out["studios"] = append(out["studios"], findHit{st.Name, fmt.Sprintf("Studio · %d %s", st.Count, plural(st.Count, "title", "titles")), "/library/all?studio=" + url.QueryEscape(st.Name), ""})
		}
	}
	// genres and tags
	kinds := map[string]string{"genre": "Genre", "tag": "Tag", "mine": "Your tag"}
	for _, t := range s.Store.TagCounts(u.ID, "") {
		if len(out["tags"]) == 6 {
			break
		}
		if strings.Contains(strings.ToLower(t.Name), lq) {
			out["tags"] = append(out["tags"], findHit{t.Name, fmt.Sprintf("%s · %d", kinds[t.Kind], t.Count), "/tags?name=" + url.QueryEscape(t.Name) + "&kind=" + t.Kind, ""})
		}
	}
	writeJSON(w, 200, out)
}

// studiosPage: GET /studios — the studios, networks and publishers of your titles.
func (s *Server) studiosPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := s.Store.StudioCounts(u.ID, u.Settings.ShowAdult)
	s.render(w, "studios", s.page(r, "Studios", "studios", map[string]any{"Studios": st}))
}
