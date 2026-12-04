package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Characters & People: everyone in the cast and crew of the titles in your
// libraries, from the metadata GoTracker already keeps with each title (names,
// pictures, roles, characters). Nothing is looked up online to show these
// pages; a person's page links to the metadata site they came from, or offers
// a web search when there's none.

type personTitle struct {
	EntryID, MediaID int64
	Title, Cover     string
	Type             core.MediaType
	Role, Other      string // their role there; the character they play / who plays them
	Year             int
	Adult            bool
	Genres, TagNames []string
}

type personAgg struct {
	Kind                     string // "person" or "character"
	Name, Native, Image, URL string
	Titles                   []personTitle
	Roles                    []string // distinct roles (Director, Voice actor…)
	Others                   []string // characters they play / who plays them
	About                    string   // a description someone wrote (Edit)
}

func (p *personAgg) Key() string { return p.Kind + "|" + strings.ToLower(p.Name) }

type tagCount struct {
	Name string
	N    int
}

type peopleIndex struct {
	at   time.Time
	list []*personAgg
	by   map[string]*personAgg
}

var (
	peopleMu    sync.Mutex
	peopleCache = map[int64]*peopleIndex{}
)

// peopleOf gathers everyone in the user's titles (kept for a minute).
func (s *Server) peopleOf(u *core.User) *peopleIndex {
	peopleMu.Lock()
	if x := peopleCache[u.ID]; x != nil && time.Since(x.at) < time.Minute {
		peopleMu.Unlock()
		return x
	}
	peopleMu.Unlock()
	x := &peopleIndex{at: time.Now(), by: map[string]*personAgg{}}
	q := `SELECT e.id, m.id, m.title, CASE WHEN e.custom_cover<>'' THEN '/img/'||e.custom_cover WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END,
		m.type, m.year, m.is_adult, m.cast_json, m.staff, m.genres, m.tags
		FROM entries e JOIN media m ON m.id=e.media_id
		WHERE e.user_id=? AND e.visibility<>'hidden' AND ((m.cast_json<>'' AND m.cast_json<>'[]') OR (m.staff<>'' AND m.staff<>'[]'))`
	if !u.Settings.ShowAdult {
		q += ` AND m.is_adult=0`
	}
	rows, err := s.Store.DB.Query(q, u.ID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var t personTitle
			var castJ, staffJ, genresJ, tagsJ string
			var typ string
			if rows.Scan(&t.EntryID, &t.MediaID, &t.Title, &t.Cover, &typ, &t.Year, &t.Adult, &castJ, &staffJ, &genresJ, &tagsJ) != nil {
				continue
			}
			t.Type = core.MediaType(typ)
			_ = json.Unmarshal([]byte(genresJ), &t.Genres)
			_ = json.Unmarshal([]byte(tagsJ), &t.TagNames)
			var cast, staff []core.Person
			_ = json.Unmarshal([]byte(castJ), &cast)
			_ = json.Unmarshal([]byte(staffJ), &staff)
			voice := t.Type == core.Anime || t.Type == core.VN || t.Type == core.Manga
			for _, p := range cast {
				if strings.TrimSpace(p.Name) == "" {
					continue
				}
				// whose picture is Image? With a separate actor photo, or for
				// anime / manga / visual novels (drawn characters), it's the
				// character's: then the person only gets the actor photo
				img := p.Image
				charImg := ""
				if p.ActorImage != "" {
					img, charImg = p.ActorImage, p.Image
				} else if voice && p.Character != "" {
					img, charImg = "", p.Image
				}
				// with a character, Role is the character's part (Main,
				// Supporting…); the person is their actor / voice actor
				role := p.Role
				if role == "" || p.Character != "" {
					role = "Actor"
					if voice {
						role = "Voice actor"
					}
				}
				x.add("person", p.Name, p.Native, img, p.URL, t, role, p.Character)
				if c := strings.TrimSpace(p.Character); c != "" {
					cimg := charImg
					crole := "Character"
					if p.Role != "" {
						crole = p.Role + " character"
					}
					x.add("character", c, "", cimg, "", t, crole, p.Name)
				}
			}
			for _, p := range staff {
				if strings.TrimSpace(p.Name) == "" {
					continue
				}
				x.add("person", p.Name, p.Native, p.Image, p.URL, t, p.Role, "")
			}
		}
	}
	// what's been changed by hand (Edit on a person's page)
	for k, pe := range s.personEdits() {
		if p := x.by[k]; p != nil {
			if pic := pe.picture(); pic != "" {
				p.Image = pic
			}
			if pe.Native != "" {
				p.Native = pe.Native
			}
			p.About = pe.About
		}
	}
	for _, p := range x.by {
		x.list = append(x.list, p)
	}
	sort.Slice(x.list, func(i, j int) bool {
		if len(x.list[i].Titles) != len(x.list[j].Titles) {
			return len(x.list[i].Titles) > len(x.list[j].Titles)
		}
		return strings.ToLower(x.list[i].Name) < strings.ToLower(x.list[j].Name)
	})
	peopleMu.Lock()
	peopleCache[u.ID] = x
	peopleMu.Unlock()
	return x
}

func (x *peopleIndex) add(kind, name, native, img, link string, t personTitle, role, other string) {
	name = strings.TrimSpace(name)
	k := kind + "|" + strings.ToLower(name)
	p := x.by[k]
	if p == nil {
		p = &personAgg{Kind: kind, Name: name}
		x.by[k] = p
	}
	if p.Native == "" {
		p.Native = native
	}
	if p.Image == "" {
		p.Image = img
	}
	if p.URL == "" && strings.HasPrefix(link, "https://") {
		p.URL = link
	}
	t.Role, t.Other = role, other
	// one line per title (a person can have several roles in one)
	for i := range p.Titles {
		if p.Titles[i].EntryID == t.EntryID {
			if role != "" && !strings.Contains(p.Titles[i].Role, role) {
				p.Titles[i].Role += ", " + role
			}
			return
		}
	}
	p.Titles = append(p.Titles, t)
	if role != "" && !containsFold(p.Roles, role) {
		p.Roles = append(p.Roles, role)
	}
	if other != "" && !containsFold(p.Others, other) {
		p.Others = append(p.Others, other)
	}
}

// inTitle: is q (lower case) in the name of one of their titles?
func (p *personAgg) inTitle(q string) bool {
	for _, t := range p.Titles {
		if strings.Contains(strings.ToLower(t.Title), q) {
			return true
		}
	}
	return false
}

func containsFold(xs []string, v string) bool {
	for _, x := range xs {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

// peoplePage: GET /people — search everyone in your titles' cast and crew.
func (s *Server) peoplePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	kind := r.URL.Query().Get("kind")
	role := strings.TrimSpace(r.URL.Query().Get("role"))
	x := s.peopleOf(u)
	hidden := s.peopleHidden(u)
	showHidden := r.URL.Query().Get("hidden") == "1"
	var out []*personAgg
	nPeople, nChars := 0, 0
	roles := map[string]int{}
	for _, p := range x.list {
		if p.Kind == "person" {
			nPeople++
			for _, rl := range p.Roles {
				roles[rl]++
			}
		} else {
			nChars++
		}
		if hidden[p.Key()] != showHidden {
			continue
		}
		if kind != "" && p.Kind != kind {
			continue
		}
		if role != "" && !containsFold(p.Roles, role) {
			continue
		}
		// names, who they play / are played by, and their titles
		if q != "" && !strings.Contains(strings.ToLower(p.Name+" "+p.Native+" "+strings.Join(p.Others, " ")), q) && !p.inTitle(q) {
			continue
		}
		out = append(out, p)
	}
	total := len(out)
	if len(out) > 300 {
		out = out[:300]
	}
	var roleList []tagCount
	for k, n := range roles {
		if n >= 2 {
			roleList = append(roleList, tagCount{k, n})
		}
	}
	sort.Slice(roleList, func(i, j int) bool { return roleList[i].N > roleList[j].N })
	if len(roleList) > 20 {
		roleList = roleList[:20]
	}
	s.render(w, "people", s.page(r, "Characters & People", "people", map[string]any{
		"List": out, "Total": total, "Q": r.URL.Query().Get("q"), "Kind": kind, "Role": role, "Roles": roleList,
		"NPeople": nPeople, "NChars": nChars, "Hidden": len(hidden), "ShowHidden": showHidden,
	}))
}

// personPage: GET /people/view?kind=person|character&name=… — one person or
// character: their picture, the titles they're in, what those have in common.
func (s *Server) personPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	kind := r.URL.Query().Get("kind")
	if kind != "character" {
		kind = "person"
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	x := s.peopleOf(u)
	p := x.by[kind+"|"+strings.ToLower(name)]
	if p == nil {
		// not in your titles (any more): still offer the searches
		p = &personAgg{Kind: kind, Name: name}
	}
	// what their titles have in common
	genres, tags := map[string]int{}, map[string]int{}
	byType := map[core.MediaType]int{}
	for _, t := range p.Titles {
		byType[t.Type]++
		for _, g := range t.Genres {
			genres[g]++
		}
		for _, g := range t.TagNames {
			tags[g]++
		}
	}
	top := func(m map[string]int, n int) []tagCount {
		var out []tagCount
		for k, v := range m {
			out = append(out, tagCount{k, v})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].N != out[j].N {
				return out[i].N > out[j].N
			}
			return out[i].Name < out[j].Name
		})
		if len(out) > n {
			out = out[:n]
		}
		return out
	}
	titles := append([]personTitle(nil), p.Titles...)
	sort.SliceStable(titles, func(i, j int) bool { return titles[i].Year > titles[j].Year })
	qn := url.QueryEscape(p.Name)
	web := []struct{ Name, URL string }{
		{"Google", "https://www.google.com/search?q=" + qn},
		{"DuckDuckGo", "https://duckduckgo.com/?q=" + qn},
		{"YouTube", "https://www.youtube.com/results?search_query=" + qn},
		{"Wikipedia", "https://en.wikipedia.org/w/index.php?search=" + qn},
	}
	anime := byType[core.Anime]+byType[core.Manga]+byType[core.VN] > 0
	if anime {
		web = append(web,
			struct{ Name, URL string }{"AniList", "https://anilist.co/search/" + map[string]string{"person": "staff", "character": "characters"}[kind] + "?search=" + qn},
			struct{ Name, URL string }{"MyAnimeList", "https://myanimelist.net/" + map[string]string{"person": "people", "character": "character"}[kind] + ".php?q=" + qn})
	}
	other := "person"
	if kind == "person" {
		other = "character"
	}
	var pe personEdit
	_ = json.Unmarshal([]byte(s.Store.GetSetting(personEditKey(kind, p.Name))), &pe)
	// a character's favourite belongs to one title (the first one here)
	var favMedia int64
	if kind == "character" && len(p.Titles) > 0 {
		favMedia = p.Titles[0].MediaID
	}
	s.render(w, "person", s.page(r, p.Name, "people", map[string]any{
		"P": p, "Titles": titles, "Genres": top(genres, 12), "Tags": top(tags, 16), "Web": web, "Other": other,
		"Edit": pe, "Hidden": s.peopleHidden(u)[p.Key()], "FavMedia": favMedia,
		"Fav": s.Store.FavPeopleKeys(u.ID)[core.FavKey(kind, p.Name, favMedia)],
	}))
}
