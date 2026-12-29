package web

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Characters & people: everyone in the cast and crew of the titles in your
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
	AgeMin           int // the title's minimum age (-1 unknown)
	Adult            bool
	Done             bool // you finished it
	Status           core.Status
	Custom           string // your own status, inside Status
	Progress, Total  int
	Score            *float64 // yours
	Minutes          int      // time you spent on it
	Genres, TagNames []string
	Parts            []titlePart // who they play there (a character: who plays them)
}

// titlePart is a character someone plays in a title, or who plays a character.
type titlePart struct{ Name, Image string }

type personAgg struct {
	Kind                     string // "person" or "character"
	Name, Native, Image, URL string
	Titles                   []personTitle
	Roles                    []string // distinct roles (Director, Voice actor…)
	Others                   []string // characters they play / who plays them
	About                    string   // a description someone wrote (Edit)
	// the languages a voice actor is heard in; for a character, who voices them in each
	Langs map[string][]string
	// Variant tells apart characters with the same name but another picture
	// ("Yamada" in two different shows): "" for the first one found
	Variant string
}

func (p *personAgg) Key() string {
	k := p.Kind + "|" + strings.ToLower(p.Name)
	if p.Variant != "" {
		k += "|" + p.Variant
	}
	return k
}

// picVariant is a short, stable name for a picture's address.
func picVariant(img string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(img))
	return fmt.Sprintf("%08x", h.Sum32())
}

type tagCount struct {
	Name string
	N    int
}

type peopleIndex struct {
	at   time.Time
	list []*personAgg
	by   map[string]*personAgg
}

// resetPeople forgets the cached people lists (after an edit or a clean-up).
func (s *Server) resetPeople() {
	s.peopleMu.Lock()
	s.peopleCache = nil
	s.peopleMu.Unlock()
}

// peopleOf gathers everyone in the user's titles (kept for a minute).
func (s *Server) peopleOf(u *core.User) *peopleIndex {
	s.peopleMu.Lock()
	if x := s.peopleCache[u.ID]; x != nil && time.Since(x.at) < time.Minute {
		s.peopleMu.Unlock()
		return x
	}
	s.peopleMu.Unlock()
	x := &peopleIndex{at: time.Now(), by: map[string]*personAgg{}}
	q := `SELECT e.score, e.repeats, e.playtime_minutes, m.runtime, e.status, e.custom_status, e.progress, m.total_units, e.id, m.id, m.title, CASE WHEN e.custom_cover<>'' THEN '/img/'||e.custom_cover WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END,
		m.type, m.year, m.age_min, m.is_adult, m.cast_json, m.staff, m.genres, m.tags
		FROM entries e JOIN media m ON m.id=e.media_id AND` + core.AgeOK + `
		WHERE e.user_id=? AND e.visibility<>'hidden' AND ((m.cast_json<>'' AND m.cast_json<>'[]') OR (m.staff<>'' AND m.staff<>'[]'))`
	if !u.Settings.ShowAdult {
		q += ` AND m.is_adult=0`
	}
	allVoices := s.Store.UserVoices(u.ID)
	rows, err := s.Store.DB.Query(q, u.ID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var t personTitle
			var castJ, staffJ, genresJ, tagsJ string
			var typ string
			var repeats, played, runtime int
			if rows.Scan(&t.Score, &repeats, &played, &runtime, &t.Status, &t.Custom, &t.Progress, &t.Total, &t.EntryID, &t.MediaID, &t.Title, &t.Cover, &typ, &t.Year, &t.AgeMin, &t.Adult, &castJ, &staffJ, &genresJ, &tagsJ) != nil {
				continue
			}
			t.Type = core.MediaType(typ)
			t.Done = t.Status == core.Completed
			t.Minutes = (&core.Entry{Status: t.Status, Progress: t.Progress, Repeats: repeats, PlaytimeMin: played,
				Media: &core.Media{Type: t.Type, Runtime: runtime, TotalUnits: t.Total}}).WatchedMinutes()
			_ = json.Unmarshal([]byte(genresJ), &t.Genres)
			_ = json.Unmarshal([]byte(tagsJ), &t.TagNames)
			var cast, staff []core.Person
			_ = json.Unmarshal([]byte(castJ), &cast)
			_ = json.Unmarshal([]byte(staffJ), &staff)
			voice := t.Type == core.Anime || t.Type == core.VN || t.Type == core.Manga
			byChar, charOf := voicesByChar(allVoices[t.MediaID])
			for _, p := range cast {
				if strings.TrimSpace(p.Name) == "" {
					continue
				}
				// whose picture is Image? With a separate actor photo, or for
				// anime / manga / visual novels (drawn characters), it's the
				// character's: then the person only gets the actor photo
				vs := voicesOf(p, byChar, charOf)
				if p.Character == "" && len(vs) > 0 { // a character only voiced in other languages
					p.Character, p.Name = p.Name, vs[0].Name
					p.Native, p.ActorImage, p.URL = vs[0].Native, vs[0].Image, vs[0].URL
				}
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
				x.add("person", p.Name, p.Native, img, p.URL, t, role, titlePart{p.Character, charImg})
				if c := strings.TrimSpace(p.Character); c != "" {
					cimg := charImg
					crole := "Character"
					if p.Role != "" {
						crole = p.Role + " character"
					}
					ch := x.add("character", c, "", cimg, "", t, crole, titlePart{p.Name, img})
					for _, v := range vs {
						x.add("person", v.Name, v.Native, v.Image, v.URL, t, role, titlePart{c, cimg}).speaks(v.Lang, "")
						ch.speaks(v.Lang, v.Name)
					}
				}
			}
			for _, p := range staff {
				if strings.TrimSpace(p.Name) == "" {
					continue
				}
				x.add("person", p.Name, p.Native, p.Image, p.URL, t, p.Role, titlePart{})
			}
		}
	}
	s.facePictures(x)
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
	s.peopleMu.Lock()
	if s.peopleCache == nil {
		s.peopleCache = map[int64]*peopleIndex{}
	}
	s.peopleCache[u.ID] = x
	s.peopleMu.Unlock()
	return x
}

func (x *peopleIndex) add(kind, name, native, img, link string, t personTitle, role string, part titlePart) *personAgg {
	name = strings.TrimSpace(name)
	k := kind + "|" + strings.ToLower(name)
	p := x.by[k]
	// characters: the same name with the same picture is the same character;
	// the same name with another picture is someone else (two "Yamada"s in
	// two shows). Without a picture they join the first one with that name.
	if kind == "character" && p != nil && img != "" && p.Image != "" && p.Image != img {
		v := picVariant(img)
		k += "|" + v
		if p = x.by[k]; p == nil {
			p = &personAgg{Kind: kind, Name: name, Variant: v}
			x.by[k] = p
		}
	}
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
	other := strings.TrimSpace(part.Name)
	if other != "" && !containsFold(p.Others, other) {
		p.Others = append(p.Others, other)
	}
	t.Role, t.Other = role, other
	if other != "" {
		t.Parts = []titlePart{part}
	}
	// one line per title (a person can have several roles in one)
	for i := range p.Titles {
		if p.Titles[i].EntryID == t.EntryID {
			if role != "" && !strings.Contains(p.Titles[i].Role, role) {
				p.Titles[i].Role += ", " + role
			}
			if other != "" && !slices.ContainsFunc(p.Titles[i].Parts, func(o titlePart) bool { return strings.EqualFold(o.Name, other) }) {
				p.Titles[i].Parts = append(p.Titles[i].Parts, part)
				if p.Titles[i].Other == "" {
					p.Titles[i].Other = other
				}
			}
			return p
		}
	}
	p.Titles = append(p.Titles, t)
	if role != "" && !containsFold(p.Roles, role) {
		p.Roles = append(p.Roles, role)
	}
	return p
}

// speaks notes a language a voice actor is heard in, or who voices a character in it.
func (p *personAgg) speaks(lang, name string) {
	if p.Langs == nil {
		p.Langs = map[string][]string{}
	}
	if l, ok := p.Langs[lang]; !ok || name != "" && !containsFold(l, name) {
		if name != "" {
			l = append(l, name)
		}
		p.Langs[lang] = l
	}
}

// langTabs turns a count per language into tabs, the most common first.
func langTabs(count map[string]int, on string) []langTab {
	var out []langTab
	for l, n := range count {
		t := newLangTab(l)
		t.N, t.On = n, l == on
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].N > out[j].N || out[i].N == out[j].N && out[i].Lang < out[j].Lang })
	return out
}

// named: is q (lower case) in their name, or in one they play or are played by?
func (p *personAgg) named(q string) bool {
	return strings.Contains(strings.ToLower(p.Name+" "+p.Native+" "+strings.Join(p.Others, " ")), q)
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
	qv := r.URL.Query()
	q := strings.ToLower(strings.TrimSpace(qv.Get("q")))
	// characters first: that's what most people look for
	kind := qv.Get("kind")
	design := u.Settings.PeopleDesign
	// the Casting board starts with a sheet for each title
	byTitle := design == "c" && qv.Get("hidden") != "1" && (qv.Get("by") == "title" || kind == "")
	switch kind {
	case "person", "character", "all":
	default:
		kind = "character"
	}
	if byTitle {
		kind = "character"
	}
	role := strings.TrimSpace(qv.Get("role"))
	lang := qv.Get("lang") // voice actors' language
	langs := map[string]int{}
	lib := core.MediaType(qv.Get("type"))
	if !lib.Valid() {
		lib = ""
	}
	pic := qv.Get("pic") // "yes" | "no" | ""
	favOnly := qv.Get("fav") == "1"
	minTitles, _ := strconv.Atoi(qv.Get("min"))
	sortBy := qv.Get("sort")
	switch sortBy {
	case "name", "recent", "titles", "score":
	default:
		sortBy = "titles"
	}
	desc := qv.Get("dir") != "asc"
	if qv.Get("dir") == "" && sortBy == "name" {
		desc = false
	}
	per, _ := strconv.Atoi(qv.Get("per"))
	switch per {
	case 24, 48, 96, 192:
	default:
		per = 48
	}
	page, _ := strconv.Atoi(qv.Get("page"))
	if page < 1 {
		page = 1
	}
	x := s.peopleOf(u)
	hidden := s.peopleHidden(u)
	showHidden := qv.Get("hidden") == "1"
	// one title (by entry), and an age rating limit (only titles rated for this age or younger)
	titleID, _ := strconv.ParseInt(qv.Get("title"), 10, 64)
	ageMax := -1
	if v, err := strconv.Atoi(qv.Get("age")); err == nil && v >= 0 && v <= 21 {
		ageMax = v
	}
	tag := strings.TrimSpace(qv.Get("tag"))
	if t, ok := hashTag(q); ok { // "#comfort" in the search box
		tag, q = t, ""
	}
	var tagged map[int64]bool // entries with the tag (your own tags, the title's tags or genres)
	if tag != "" {
		tagged = s.Store.EntryIDsWithTag(u.ID, tag)
	}
	s.syncFavDuplicates(u)
	favs := s.Store.FavPeopleKeys(u.ID)
	isFav := func(p *personAgg) bool {
		if p.Kind == "person" {
			return favs[core.FavKey("person", p.Name, 0)]
		}
		for _, t := range p.Titles {
			if favs[core.FavKey("character", p.Name, t.MediaID)] {
				return true
			}
		}
		return false
	}
	var out []*personAgg
	nPeople, nChars := 0, 0
	roles := map[string]int{}
	libs := map[core.MediaType]int{}
	counts := &peopleCounts{roles: map[string]int{}, langs: langs, libs: map[core.MediaType]int{}}
	for _, p := range x.list {
		if hidden[p.Key()] != showHidden {
			continue
		}
		if p.Kind == "person" {
			nPeople++
		} else {
			nChars++
		}
		if kind != "all" && p.Kind != kind {
			continue
		}
		for l := range p.Langs {
			langs[l]++
		}
		if design == "b" {
			counts.add(p, isFav(p))
		}
		if _, ok := p.Langs[lang]; lang != "" && !ok {
			continue
		}
		for _, t := range p.Titles {
			libs[t.Type]++
		}
		if p.Kind == "person" {
			for _, rl := range p.Roles {
				roles[rl]++
			}
		}
		if role != "" && !containsFold(p.Roles, role) {
			continue
		}
		if lib != "" && !p.inType(lib) {
			continue
		}
		if (pic == "yes" && p.Image == "") || (pic == "no" && p.Image != "") {
			continue
		}
		if minTitles > 1 && len(p.Titles) < minTitles {
			continue
		}
		if favOnly && !isFav(p) {
			continue
		}
		if tagged != nil && !p.inEntries(tagged) {
			continue
		}
		if titleID > 0 && !p.inEntries(map[int64]bool{titleID: true}) {
			continue
		}
		if ageMax >= 0 && !p.inAgeLimit(ageMax) {
			continue
		}
		// names, who they play / are played by, and their titles
		if q != "" && !p.named(q) && !p.inTitle(q) {
			continue
		}
		out = append(out, p)
	}
	latest := func(p *personAgg) int {
		y := 0
		for _, t := range p.Titles {
			if t.Year > y {
				y = t.Year
			}
		}
		return y
	}
	means := map[*personAgg]float64{}
	if sortBy == "score" {
		for _, p := range out {
			if m := p.Mean(); m != nil {
				means[p] = *m
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		var less bool
		switch sortBy {
		case "name":
			if strings.EqualFold(a.Name, b.Name) {
				return false
			}
			less = strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case "recent":
			ya, yb := latest(a), latest(b)
			if ya == yb {
				return len(a.Titles) > len(b.Titles)
			}
			less = ya < yb
		case "score":
			ma, mb := means[a], means[b]
			if ma == mb {
				return len(a.Titles) > len(b.Titles)
			}
			less = ma < mb
		default:
			if len(a.Titles) == len(b.Titles) {
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
			less = len(a.Titles) < len(b.Titles)
		}
		if desc {
			return !less
		}
		return less
	})
	var sheets []*castSheet
	total := len(out)
	if byTitle {
		sheets = x.castSheets(out, titleID > 0, sortBy == "name", func(p *personAgg, t personTitle) bool {
			return (lib == "" || t.Type == lib) && (titleID == 0 || t.EntryID == titleID) && (tagged == nil || tagged[t.EntryID]) && (ageMax < 0 || t.AgeMin <= ageMax) &&
				(q == "" || p.named(q) || strings.Contains(strings.ToLower(t.Title), q))
		})
		total, per = len(sheets), sheetsPerPage
	}
	pages := (total + per - 1) / per
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	if from := (page - 1) * per; byTitle {
		sheets = sheets[min(from, total):min(total, from+per)]
	} else if from < total {
		out = out[from:min(total, from+per)]
	} else {
		out = nil
	}
	var roleList []tagCount
	for k, n := range roles {
		if n >= 2 {
			roleList = append(roleList, tagCount{k, n})
		}
	}
	sort.Slice(roleList, func(i, j int) bool { return roleList[i].N > roleList[j].N })
	if len(roleList) > 30 {
		roleList = roleList[:30]
	}
	var libList []core.TypeInfo
	for _, t := range core.AllTypes() {
		if libs[t.Key] > 0 {
			libList = append(libList, t)
		}
	}
	adv := 0
	for _, v := range []bool{role != "", lib != "", pic != "", favOnly, minTitles > 1, qv.Get("tag") != "", ageMax >= 0} {
		if v {
			adv++
		}
	}
	data := map[string]any{
		"List": out, "Total": total, "Q": qv.Get("q"), "Kind": kind, "Role": role, "Roles": roleList, "Lib": string(lib), "Libs": libList,
		"Pic": pic, "Fav": favOnly, "Min": minTitles, "Sort": sortBy, "Desc": desc, "Per": per, "Page": page, "Pages": pages, "Adv": adv,
		"Tag": strings.TrimSpace(qv.Get("tag")), "NPeople": nPeople, "NChars": nChars, "Hidden": len(hidden), "ShowHidden": showHidden,
		"Title": titleID, "TitleName": s.entryTitle(u, titleID), "Age": ageMax,
		"Lang": lang, "Langs": langTabs(langs, lang), "Design": design, "ByTitle": byTitle,
	}
	page1 := "people"
	switch design {
	case "b":
		page1 = "peopledesk"
		data["SortURL"] = peopleSort(r, sortBy, desc)
		data["Groups"] = peopleFacets(r, kind, counts, langTabs(langs, lang), nChars, nPeople, len(hidden))
		if len(out) > 0 {
			data["Pick"] = s.personPeek(u, out[0], r.URL.RequestURI())
		}
	case "c":
		page1 = "peopledesk"
		data["Sheets"] = sheets
		if !byTitle {
			var pairs []castPair
			for _, p := range out {
				pairs = append(pairs, x.pairOf(p))
			}
			data["Pairs"] = pairs
		}
	}
	s.render(w, page1, s.page(r, "Characters & people", "people", data))
}

// inAgeLimit: is one of their titles rated for this age or younger (unknown counts as fine)?
func (p *personAgg) inAgeLimit(max int) bool {
	for _, t := range p.Titles {
		if t.AgeMin <= max {
			return true
		}
	}
	return false
}

// inEntries: is one of their titles one of these entries?
func (p *personAgg) inEntries(ids map[int64]bool) bool {
	for _, t := range p.Titles {
		if ids[t.EntryID] {
			return true
		}
	}
	return false
}

// inType: is one of their titles in this library?
func (p *personAgg) inType(t core.MediaType) bool {
	for _, x := range p.Titles {
		if x.Type == t {
			return true
		}
	}
	return false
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
	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	p := x.find(kind, name, r.URL.Query().Get("v"), from)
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
	s.freshStatus(u, titles)
	sort.SliceStable(titles, func(i, j int) bool { return titles[i].Year > titles[j].Year })
	qn := url.QueryEscape(p.Name)
	var web []struct{ Name, URL string }
	for _, e := range webEngines(u.Settings) {
		web = append(web, struct{ Name, URL string }{e.Name, e.URL + qn})
	}
	web = append(web, struct{ Name, URL string }{"YouTube", "https://www.youtube.com/results?search_query=" + qn},
		struct{ Name, URL string }{"Wikipedia", "https://en.wikipedia.org/w/index.php?search=" + qn})
	anime := byType[core.Anime]+byType[core.Manga]+byType[core.VN] > 0
	if anime {
		web = append(web,
			struct{ Name, URL string }{"AniList", "https://anilist.co/search/" + map[string]string{"person": "staff", "character": "characters"}[kind] + "?search=" + qn},
			struct{ Name, URL string }{"MyAnimeList", "https://myanimelist.net/" + map[string]string{"person": "people", "character": "character"}[kind] + ".php?q=" + qn})
	}
	count := map[string]int{}
	for l, names := range p.Langs {
		count[l] = len(names)
	}
	heard := langTabs(count, "")
	for i := range heard {
		heard[i].Names = p.Langs[heard[i].Lang]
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
	data := map[string]any{
		"P": p, "Titles": titles, "DoneN": doneCount(titles), "Common": commonTiles(titles, top(genres, 12), top(tags, 16)), "Web": web, "Other": other, "Langs": heard,
		"Edit": pe, "Hidden": s.peopleHidden(u)[p.Key()], "FavMedia": favMedia,
		"Fav":       s.Store.FavPeopleKeys(u.ID)[core.FavKey(kind, p.Name, favMedia)],
		"Following": kind != "character" && s.Store.IsFollowing(u.ID, "person", p.Name), "CanFollow": kind != "character", "Design": "",
	}
	view := "person"
	if u.Settings.PeopleDesign != "" {
		view = "persondesk"
		s.personDesk(u, x, p, titles, heard, data)
	}
	s.render(w, view, s.pageNamed(r, p.Name, "people", data))
}

// hashTag reads a search for "#tag" (the tag, and true).
func hashTag(q string) (string, bool) {
	if t := strings.TrimSpace(strings.TrimPrefix(q, "#")); strings.HasPrefix(q, "#") && t != "" {
		return t, true
	}
	return "", false
}

// entryTitle: the name of one of your entries ("" when it isn't one).
func (s *Server) entryTitle(u *core.User, id int64) string {
	if id <= 0 {
		return ""
	}
	e, err := s.Store.GetEntry(u.ID, id)
	if err != nil || e == nil || e.Media == nil {
		return ""
	}
	return u.Settings.DisplayTitle(e.Media)
}

// find picks one person or character. Another character with the same name
// (another picture) is found by its variant, or is the one in the title the
// link came from.
func (x *peopleIndex) find(kind, name, variant string, from int64) *personAgg {
	key := kind + "|" + strings.ToLower(strings.TrimSpace(name))
	p := x.by[key]
	if variant != "" && x.by[key+"|"+variant] != nil {
		return x.by[key+"|"+variant]
	}
	if here := map[int64]bool{from: true}; from > 0 && (p == nil || !p.inEntries(here)) {
		for _, o := range x.list {
			if o.Kind == kind && strings.EqualFold(o.Name, name) && o.inEntries(here) {
				return o
			}
		}
	}
	return p
}

// seenInFor counts, for everyone in the cast shown and the staff, how many
// other titles of yours they're in ("person|name", "character|name").
func (s *Server) seenInFor(u *core.User, e *core.Entry, cast, staff []core.Person) map[string]int {
	x := s.peopleOf(u)
	out := map[string]int{}
	add := func(kind, name string) {
		k := kind + "|" + strings.ToLower(name)
		if _, done := out[k]; name == "" || done {
			return
		}
		out[k] = 0
		if p := x.find(kind, name, "", e.ID); p != nil {
			for _, t := range p.Titles {
				if t.EntryID != e.ID {
					out[k]++
				}
			}
		}
	}
	for _, c := range cast {
		add("person", c.Name)
		add("character", c.Character)
	}
	for _, c := range staff {
		add("person", c.Name)
	}
	return out
}

// peopleTitles: GET /people/titles?kind=&name=&from= — the titles of yours a
// person or character is in, except the one asked from, for the Other titles
// window on an entry's page.
func (s *Server) peopleTitles(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind != "character" {
		kind = "person"
	}
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	type row struct {
		URL    string `json:"url"`
		Title  string `json:"title"`
		Cover  string `json:"cover,omitempty"`
		About  string `json:"about"`
		As     string `json:"as,omitempty"`
		Status string `json:"status"`
		Color  string `json:"color,omitempty"`
	}
	rows := []row{}
	if p := s.peopleOf(u).find(kind, q.Get("name"), "", from); p != nil {
		titles := append([]personTitle(nil), p.Titles...)
		s.freshStatus(u, titles)
		sort.SliceStable(titles, func(i, j int) bool { return titles[i].Year > titles[j].Year })
		for _, t := range titles {
			if t.EntryID == from {
				continue
			}
			rw := row{URL: "/entry/" + strconv.FormatInt(t.EntryID, 10), Title: t.Title, About: t.Type.Info().Singular,
				Status: TText(u.Settings.Language, u.Settings.StatusLabelFor(t.Status, t.Type, t.Custom)),
				Color:  string(safeColor(u.Settings.StatusColorFor(t.Status, t.Custom)))}
			if t.Cover != "" {
				rw.Cover = string(cacheImageURL(t.Cover))
			}
			if t.Year > 0 {
				rw.About += ", " + strconv.Itoa(t.Year)
			}
			switch {
			case t.Other != "" && kind == "character":
				rw.As = "Played by " + t.Other
				if t.Type == core.Anime || t.Type == core.Manga || t.Type == core.VN {
					rw.As = "Voiced by " + t.Other
				}
			case t.Other != "":
				rw.As = "As " + t.Other
			default:
				rw.As = t.Role
			}
			rows = append(rows, rw)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"titles": rows})
}

// freshStatus reads the titles' status and progress again: the people list is
// kept for a minute, and these change with every episode.
func (s *Server) freshStatus(u *core.User, ts []personTitle) {
	at := map[int64][]int{}
	for i, t := range ts {
		at[t.EntryID] = append(at[t.EntryID], i)
	}
	rows, err := s.Store.DB.Query(`SELECT id, status, custom_status, progress, score FROM entries WHERE user_id=?`, u.ID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var st core.Status
		var custom string
		var n int
		var score *float64
		if rows.Scan(&id, &st, &custom, &n, &score) != nil {
			continue
		}
		for _, i := range at[id] {
			ts[i].Status, ts[i].Custom, ts[i].Progress, ts[i].Done, ts[i].Score = st, custom, n, st == core.Completed, score
		}
	}
}

// commonTiles are the picture tiles for the genres and tags a person's titles
// share. Each tile starts at another title, so they don't all show one cover.
func commonTiles(ts []personTitle, genres, tags []tagCount) []tagTile {
	var out []tagTile
	add := func(kind, param string, list []tagCount, of func(personTitle) []string) {
		for _, c := range list {
			t := tagTile{Name: c.Name, Kind: kind, Count: c.N, URL: "/library/all?" + param + "=" + url.QueryEscape(c.Name)}
			if kind == "genre" {
				t.Icon = genreIcon(c.Name)
			}
			for i := range ts {
				o := ts[(i+len(out))%len(ts)]
				if o.Cover != "" && !o.Adult && len(t.Covers) < 3 && containsFold(of(o), c.Name) {
					t.Covers = append(t.Covers, o.Cover)
				}
			}
			out = append(out, t)
		}
	}
	add("genre", "genre", genres, func(t personTitle) []string { return t.Genres })
	add("tag", "tag", tags, func(t personTitle) []string { return t.TagNames })
	return out
}

func doneCount(ts []personTitle) int {
	n := 0
	for _, t := range ts {
		if t.Done {
			n++
		}
	}
	return n
}

// roleNames are what people do on a title, the way the sites call it. They are
// here for the language files; a role that isn't is shown as the site wrote it.
// i18n: text
var _ = []string{
	"Main", "Supporting", "Background", "Main character", "Supporting character", "Character", "Voice actor", "Actor",
	"Director", "Writer", "Author", "Artist", "Story", "Art", "Story & Art", "Original Creator", "Creator", "Producer", "Executive Producer",
	"Music", "Composer", "Animation", "Character Design", "Series Composition", "Script", "Screenplay", "Editor", "Editing", "Illustrator", "Translator",
	"Narrator", "Developer", "Publisher", "Designer", "Studio", "Host", "Host / Publisher", "Network", "Record label", "Cinematography",
}
