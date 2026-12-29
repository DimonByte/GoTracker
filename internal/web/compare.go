package web

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
)

// Compare: your scores next to somebody else's, for the titles you both have.
// They are either another account on this server with a public profile, or a
// list exported from MyAnimeList, AniList and the like. With two files, neither
// person needs an account of their own.
//
// A file is read, kept in memory for a while so the page can be sorted and
// filtered, and never written to disk. No site is asked about it.

// cmpItem is a title on one of the two lists.
type cmpItem struct {
	Entry *core.Entry // nil for a file
	Type  core.MediaType
	Title string
	Names []string // normalised: its title, original title and other titles
	Year  int
	IDs   []core.ExternalID
	Score *float64
}

// cmpList is one side.
type cmpList struct {
	Name  string
	Items []cmpItem
}

// cmpFiles is what somebody chose last.
type cmpFiles struct {
	Theirs cmpList
	Mine   *cmpList // nil: their own library
	until  time.Time
}

const (
	cmpKeep    = 2 * time.Hour
	cmpPerPage = 100
	cmpFar     = 20 // points out of 100 that count as disagreeing
	cmpLove    = 75
)

func entryItem(e *core.Entry, title string) cmpItem {
	it := cmpItem{Entry: e, Type: e.Media.Type, Title: title, Year: e.Media.Year, IDs: e.Media.IDs, Score: e.Score}
	for _, n := range append([]string{e.Media.Title, e.Media.OriginalTitle}, e.Media.AltTitles...) {
		it.addName(n)
	}
	return it
}

func (it *cmpItem) addName(s string) {
	if n := core.NormTitle(s); n != "" && !slices.Contains(it.Names, n) {
		it.Names = append(it.Names, n)
	}
}

// sameKind: could these two be one title? The same film may be filed under
// anime on one side and movies on the other; a manga and its anime never match.
func sameKind(a, b core.MediaType) bool {
	if a == b || a == "" || b == "" {
		return true
	}
	screen := func(t core.MediaType) bool { return t == core.Anime || t == core.Movie || t == core.TV }
	page := func(t core.MediaType) bool { return t == core.Manga || t == core.Comic || t == core.Book }
	return (a == core.Anime || b == core.Anime) && screen(a) && screen(b) || (a == core.Manga || b == core.Manga) && page(a) && page(b)
}

// idClash: the same site knows them as two different titles (a remake, a second
// season). "media" is GoTracker's own number, and it can hold a title twice.
func idClash(a, b *cmpItem) bool {
	for _, x := range a.IDs {
		for _, y := range b.IDs {
			if x.Provider == y.Provider && x.Provider != "media" && core.ProviderID(x.Provider, x.ID, a.Type) != core.ProviderID(y.Provider, y.ID, b.Type) {
				return true
			}
		}
	}
	return false
}

// matchLists finds the titles on both lists: by a site's id, else by name,
// kind and year. Each title is used once.
func matchLists(mine, theirs []cmpItem) [][2]*cmpItem {
	byID, byName := map[string][]int{}, map[string][]int{}
	id := func(x core.ExternalID, t core.MediaType) string {
		return x.Provider + ":" + core.ProviderID(x.Provider, x.ID, t)
	}
	for i := range mine {
		m := &mine[i]
		for _, x := range m.IDs {
			byID[id(x, m.Type)] = append(byID[id(x, m.Type)], i)
		}
		for _, n := range m.Names {
			byName[n] = append(byName[n], i)
		}
	}
	used := make([]bool, len(mine))
	pair := make([]int, len(theirs))
	// ids first for the whole list, so a name never takes a title away from its own id
	for k := range theirs {
		pair[k] = -1
		for _, x := range theirs[k].IDs {
			for _, i := range byID[id(x, theirs[k].Type)] {
				if pair[k] < 0 && !used[i] && sameKind(mine[i].Type, theirs[k].Type) {
					pair[k], used[i] = i, true
				}
			}
		}
	}
	for k := range theirs {
		t := &theirs[k]
		if pair[k] >= 0 {
			continue
		}
		best, tie := -1, false
		for _, n := range t.Names {
			for _, i := range byName[n] {
				m := &mine[i]
				if used[i] || i == best || !sameKind(m.Type, t.Type) || idClash(m, t) || m.Year > 0 && t.Year > 0 && max(m.Year-t.Year, t.Year-m.Year) > 1 {
					continue
				}
				switch {
				case best < 0 || m.Year == t.Year && mine[best].Year != t.Year:
					best, tie = i, false
				case m.Year == t.Year || mine[best].Year != t.Year:
					tie = true // two of the same name and nothing to tell them apart
				}
			}
			if best >= 0 {
				break
			}
		}
		if best >= 0 && !tie {
			pair[k], used[best] = best, true
		}
	}
	var out [][2]*cmpItem
	for k, i := range pair {
		if i >= 0 {
			out = append(out, [2]*cmpItem{&mine[i], &theirs[k]})
		}
	}
	return out
}

// cmpRow is one line of the table.
type cmpRow struct {
	Entry        *core.Entry
	Title, Cover string
	Type         core.MediaType
	Year         int
	Mine, Theirs *float64
	Diff         float64 // in your own rating system
	DiffText     string
}

// comparePeople lists the accounts you can compare with: a public profile, and
// allowed to share. Your own has to be public too.
func (s *Server) comparePeople(u *core.User) []*core.User {
	if !u.Settings.AllowCompare {
		return nil
	}
	var out []*core.User
	us, _ := s.Store.ListUsers()
	for _, o := range us {
		if o.ID != u.ID && o.Settings.AllowCompare && o.Can(core.FeatShare) {
			out = append(out, o)
		}
	}
	return out
}

// compareLibrary is an account's side. Somebody else's leaves out what they
// hide or blur, and what the viewer isn't allowed to see.
func (s *Server) compareLibrary(viewer, of *core.User) cmpList {
	f := core.EntryFilter{UserID: of.ID, NoAdult: !viewer.Settings.ShowAdult, NoHidden: true}
	es, _, _ := s.Store.ListEntries(f)
	ids := s.Store.LibraryIDs(of.ID)
	l := cmpList{Name: of.DisplayName()}
	for _, e := range es {
		if viewer.ID != of.ID && (e.Visibility != "" || e.Score == nil || viewer.Limits.Hides(e.Media)) {
			continue
		}
		e.Media.IDs = ids[e.MediaID]
		it := entryItem(e, viewer.Settings.DisplayTitle(e.Media))
		it.IDs = append(slices.Clip(it.IDs), core.ExternalID{Provider: "media", ID: itoa(e.MediaID)})
		l.Items = append(l.Items, it)
	}
	return l
}

// compareFile is what an account chose last, until it is forgotten.
func (s *Server) compareFile(userID int64) *cmpFiles {
	s.cmpMu.Lock()
	defer s.cmpMu.Unlock()
	for id, f := range s.cmpFiles {
		if time.Now().After(f.until) {
			delete(s.cmpFiles, id)
		}
	}
	return s.cmpFiles[userID]
}

// comparePage: GET /compare?with=name or ?with=file — the titles both have
// scored, side by side.
func (s *Server) comparePage(w http.ResponseWriter, r *http.Request) {
	u, q := s.currentUser(r), r.URL.Query()
	t := libType(r)
	people, file := s.comparePeople(u), s.compareFile(u.ID)
	data := map[string]any{"Allow": u.Settings.AllowCompare, "T": t, "People": people, "File": file}
	var mine, theirs *cmpList
	if q.Get("file") == "1" {
		if file != nil {
			mine, theirs = file.Mine, &file.Theirs
			data["IsFile"] = true
		}
	} else if with := q.Get("with"); with != "" {
		for _, o := range people {
			if strings.EqualFold(o.Username, with) {
				l := s.compareLibrary(u, o)
				theirs = &l
				data["Them"] = o
			}
		}
	}
	if theirs != nil {
		you := "You"
		if mine == nil {
			l := s.compareLibrary(u, u)
			mine = &l
		} else {
			you = mine.Name
		}
		data["You"], data["Name"] = you, theirs.Name
		s.compareTable(u, r, t, mine.Items, theirs.Items, data)
	}
	p := s.page(r, "Compare", "compare", data)
	p.Type = t
	s.render(w, "compare", p)
}

// compareTable works out the rows, the figures above them and the tabs.
// i18n: text
func (s *Server) compareTable(u *core.User, r *http.Request, t core.MediaType, mine, theirs []cmpItem, data map[string]any) {
	q, rs := r.URL.Query(), core.GetRatingSystem(u.Settings.RatingSystem)
	pairs := matchLists(mine, theirs)
	data["Shared"] = len(pairs)
	libs := map[core.MediaType]int{}
	var all []cmpRow
	var apart, sumMine, sumTheirs float64
	for _, p := range pairs {
		m, o := p[0], p[1]
		if m.Score == nil || o.Score == nil {
			continue
		}
		row := cmpRow{Entry: m.Entry, Title: m.Title, Type: m.Type, Year: m.Year, Mine: m.Score, Theirs: o.Score, Diff: rs.ToUser(*m.Score) - rs.ToUser(*o.Score)}
		if row.Title == "" {
			row.Title = o.Title
		}
		if row.Title == "" && len(o.IDs) > 0 { // two files with nothing but ids
			row.Title = "AniList " + o.IDs[0].ID
		}
		if row.Type == "" {
			row.Type = o.Type
		}
		if m.Entry != nil {
			row.Cover = m.Entry.Cover()
		}
		if row.DiffText = cmpDiff(rs, row.Diff); row.DiffText == "0" {
			row.Diff = 0
		}
		libs[row.Type]++
		if t != "" && row.Type != t {
			continue
		}
		apart += math.Abs(*m.Score - *o.Score)
		sumMine += *m.Score
		sumTheirs += *o.Score
		all = append(all, row)
	}
	data["Both"] = len(all)
	if n := float64(len(all)); n > 0 {
		// 100 when every score matches, 0 when they're a whole scale apart on average
		data["Agree"] = fmt.Sprintf("%.0f%%", 100-apart/n)
		data["AvgMine"], data["AvgTheirs"] = rs.FormatShort(sumMine/n), rs.FormatShort(sumTheirs/n)
	}
	var libList []core.TypeInfo
	for _, ti := range core.AllTypes() {
		if libs[ti.Key] > 0 {
			libList = append(libList, ti)
		}
	}
	data["Libs"] = libList

	// the tabs
	is := map[string]func(cmpRow) bool{
		"":      func(cmpRow) bool { return true },
		"love":  func(x cmpRow) bool { return *x.Mine >= cmpLove && *x.Theirs >= cmpLove },
		"apart": func(x cmpRow) bool { return math.Abs(*x.Mine-*x.Theirs) >= cmpFar },
		"same":  func(x cmpRow) bool { return x.Diff == 0 },
		"mine":  func(x cmpRow) bool { return x.Diff > 0 },
		"their": func(x cmpRow) bool { return x.Diff < 0 },
	}
	show := q.Get("show")
	if is[show] == nil {
		show = ""
	}
	name, you := data["Name"].(string), data["You"].(string)
	if you == "You" {
		you = "you"
	}
	link := queryLink(r)
	var tabs []deskFacet
	for _, k := range [][2]string{{"", "All"}, {"love", "Both love"}, {"apart", "Disagree most"}, {"same", "Same score"}, {"mine", "Higher from " + you}, {"their", "Higher from " + name}} {
		n := 0
		for _, x := range all {
			if is[k[0]](x) {
				n++
			}
		}
		tabs = append(tabs, deskFacet{Name: k[1], N: n, On: show == k[0], Href: link("show", k[0])})
	}
	data["Tabs"], data["Show"] = tabs, show

	find := strings.ToLower(strings.TrimSpace(q.Get("q")))
	rows := slices.DeleteFunc(slices.Clone(all), func(x cmpRow) bool {
		return !is[show](x) || find != "" && !strings.Contains(strings.ToLower(x.Title), find)
	})
	by, desc := q.Get("sort"), q.Get("dir") != "asc"
	switch by {
	case "title", "mine", "their", "diff":
	default:
		by = map[string]string{"apart": "diff"}[show]
		if by == "" {
			by = "mine"
		}
	}
	if by == "title" && q.Get("dir") == "" {
		desc = false
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if !desc {
			a, b = b, a
		}
		switch by {
		case "title":
			return strings.ToLower(a.Title) > strings.ToLower(b.Title)
		case "their":
			if *a.Theirs != *b.Theirs {
				return *a.Theirs > *b.Theirs
			}
			return *a.Mine > *b.Mine
		case "diff":
			return math.Abs(a.Diff) > math.Abs(b.Diff)
		}
		if *a.Mine != *b.Mine {
			return *a.Mine > *b.Mine
		}
		return *a.Theirs > *b.Theirs
	})
	sorts := map[string]any{}
	for _, k := range []string{"title", "mine", "their", "diff"} {
		dir := "desc"
		if k == "title" && by != k || k == by && desc {
			dir = "asc"
		}
		sorts[k] = link("sort", k, "dir", dir)
	}
	data["Sort"], data["Desc"], data["SortURL"] = by, desc, sorts

	pages := max((len(rows)+cmpPerPage-1)/cmpPerPage, 1)
	page := clamp(formInt(r, "page"), 1, pages)
	data["Q"], data["Found"], data["Page"], data["Pages"] = q.Get("q"), len(rows), page, pages
	data["Rows"] = rows[(page-1)*cmpPerPage : min(page*cmpPerPage, len(rows))]
}

// cmpDiff writes a difference the way scores are written: "+1.5", "−2", "0".
func cmpDiff(rs core.RatingSystem, d float64) string {
	out := fmt.Sprintf("%.1f", math.Abs(d))
	if rs.Step >= 1 {
		out = fmt.Sprintf("%.0f", math.Abs(d))
	}
	out = strings.TrimSuffix(out, ".0")
	switch {
	case out == "0":
		return out
	case d > 0:
		return "+" + out
	}
	return "−" + out
}

// compareUpload: POST /compare/file — "theirs" (a list file), and "mine" (another
// one) when neither person keeps their list here. forget=1 throws them away.
func (s *Server) compareUpload(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if r.FormValue("forget") == "1" {
		s.cmpMu.Lock()
		delete(s.cmpFiles, u.ID)
		s.cmpMu.Unlock()
		redirectMsg(w, r, "/compare", "The list is forgotten", "")
		return
	}
	read := func(field, name, fallback string) (*cmpList, error) {
		if r.MultipartForm == nil || len(r.MultipartForm.File[field]) == 0 {
			return nil, nil
		}
		var files []imports.File
		for _, fh := range r.MultipartForm.File[field][:min(len(r.MultipartForm.File[field]), 4)] { // anime and manga come apart
			f, err := fh.Open()
			if err != nil {
				return nil, err
			}
			b, err := io.ReadAll(io.LimitReader(f, bodyImages))
			_ = f.Close()
			if err != nil {
				return nil, err
			}
			files = append(files, imports.ExpandUpTo(fh.Filename, b, 256<<20)...)
		}
		sh, err := imports.ParseShared(files)
		if err != nil {
			return nil, err
		}
		l := &cmpList{Name: shortName(name)}
		if l.Name == "" {
			l.Name = shortName(sh.Owner)
		}
		if l.Name == "" {
			l.Name = fallback
		}
		for _, it := range sh.Items { // only what comparing needs: no notes, dates or tags
			c := cmpItem{Type: it.Type, Title: it.Title, Year: it.Year, IDs: it.IDs, Score: it.Score}
			c.addName(it.Title)
			c.addName(it.OriginalTitle)
			l.Items = append(l.Items, c)
		}
		return l, nil
	}
	theirs, err := read("theirs", r.FormValue("name"), "Their list")
	if err == nil && theirs == nil {
		redirectMsg(w, r, "/compare", "", "Choose the other person's list")
		return
	}
	var mine *cmpList
	if err == nil {
		mine, err = read("mine", r.FormValue("my_name"), "The other list")
	}
	if err != nil {
		redirectMsg(w, r, "/compare", "", "The list couldn't be read: "+err.Error())
		return
	}
	s.cmpMu.Lock()
	if s.cmpFiles == nil {
		s.cmpFiles = map[int64]*cmpFiles{}
	}
	s.cmpFiles[u.ID] = &cmpFiles{Theirs: *theirs, Mine: mine, until: time.Now().Add(cmpKeep)}
	s.cmpMu.Unlock()
	http.Redirect(w, r, "/compare?"+url.Values{"file": {"1"}}.Encode(), http.StatusSeeOther)
}

// compareAllow: POST /compare/allow — on=1 / 0: is your profile public?
func (s *Server) compareAllow(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	u.Settings.AllowCompare = r.FormValue("on") == "1"
	_ = s.Store.SaveUserSettings(u.ID, u.Settings)
	http.Redirect(w, r, "/compare", http.StatusSeeOther)
}

// shortName keeps a name from a file or the form to a length that fits a heading.
func shortName(s string) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > 40 {
		return string(r[:39]) + "…"
	}
	return strings.TrimSpace(s)
}
