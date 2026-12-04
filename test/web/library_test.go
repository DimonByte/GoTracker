package web_test

import (
	"fmt"
	"gotracker/internal/core"
	. "gotracker/internal/web"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// Every status has a tab (even when empty), and a library can open on the
// tab the user pinned.
func TestLibraryTabsAndDefaultTab(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Only One"}
	_ = st.SaveMedia(m)
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Completed})
	body := c.do("GET", "/library/anime", nil).Body.String()
	for _, s := range []string{"?status=paused", "?status=dropped", "?status=planned", "?status=current"} {
		if !strings.Contains(body, s) {
			t.Errorf("no tab for %s", s)
		}
	}
	if w := c.do("POST", "/library/default-tab", url.Values{"path": {"/library/anime"}, "status": {"completed"}}); w.Code != 200 {
		t.Fatalf("default tab: %d %s", w.Code, w.Body.String())
	}
	body = c.do("GET", "/library/anime", nil).Body.String()
	if !regexp.MustCompile(`class="active"[^>]*>[^<]*<span class="st-tab"`).MatchString(body) && !strings.Contains(body, `href="?status=completed" data-drop="completed" class="active`) {
		t.Fatalf("library didn't open on the Completed tab")
	}
	if !strings.Contains(body, `href="?status=all`) {
		t.Fatalf("the All tab must say status=all once another tab is the default")
	}
	if w := c.do("POST", "/library/default-tab", url.Values{"path": {"/admin"}, "status": {"completed"}}); w.Code != 400 {
		t.Fatalf("a non-library path was accepted: %d", w.Code)
	}
}

// TestLibraryPaging checks that page 2 shows different entries than page 1 and
// that the per-page choice (25, 50, 100, all) is honoured.
func TestLibraryPaging(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("pager", "password123", true)
	for i := 1; i <= 130; i++ {
		m := &core.Media{Type: core.Anime, Title: fmt.Sprintf("Show %03d", i), TotalUnits: 12}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}); err != nil {
			t.Fatal(err)
		}
	}
	tok, _ := st.CreateSession(u.ID, "test")
	titles := regexp.MustCompile(`Show \d{3}`)
	get := func(path string) map[string]bool {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s: status %d", path, w.Code)
		}
		out := map[string]bool{}
		for _, m := range titles.FindAllString(w.Body.String(), -1) {
			out[m] = true
		}
		return out
	}
	// the classic list groups by status, so it always shows everything
	if n := len(get("/library/anime?view=mal&per=25&page=2")); n != 130 {
		t.Fatalf("classic list showed %d of 130", n)
	}
	for _, view := range []string{"grid", "list", "detail"} {
		p1 := get("/library/anime?sort=title&view=" + view + "&per=25")
		p2 := get("/library/anime?sort=title&view=" + view + "&per=25&page=2")
		if len(p1) != 25 || len(p2) != 25 {
			t.Fatalf("view %s: per=25 gave %d and %d titles", view, len(p1), len(p2))
		}
		for k := range p2 {
			if p1[k] {
				t.Fatalf("view %s: page 2 repeats %q from page 1", view, k)
			}
		}
	}
	if n := len(get("/library/anime?per=all")); n != 130 {
		t.Fatalf("per=all showed %d of 130", n)
	}
	// the choice sticks without the parameter
	if n := len(get("/library/anime")); n != 130 {
		t.Fatalf("remembered per-page: %d of 130", n)
	}
	if n := len(get("/library/anime?per=50&page=3")); n != 30 {
		t.Fatalf("per=50 page 3: %d, want 30", n)
	}
	// the Next link must carry a real "page=2" (it used to be escaped to "page%3d2")
	req := httptest.NewRequest("GET", "/library/anime?per=25&sort=title", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	next := regexp.MustCompile(`<a class="btn" href="\?([^"]*)"[^>]*>Next`).FindStringSubmatch(w.Body.String())
	if next == nil || !regexp.MustCompile(`(^|&amp;)page=2(&amp;|$)`).MatchString(next[1]) {
		t.Fatalf("Next link = %v, want a query with page=2", next)
	}
}

func TestSortByStatus(t *testing.T) {
	st, _ := core.Open(t.TempDir())
	defer st.Close()
	u, _ := st.CreateUser("sorter", "password123", true)
	for i, s := range []core.Status{core.Planned, core.Dropped, core.Current, core.Paused, core.Completed} {
		m := &core.Media{Type: core.Anime, Title: fmt.Sprintf("T%d", i), TotalUnits: 12}
		_ = st.SaveMedia(m)
		_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: s})
	}
	es, _, err := st.ListEntries(core.EntryFilter{UserID: u.ID, Sort: "status"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range es {
		got = append(got, string(e.Status))
	}
	if strings.Join(got, ",") != "completed,current,paused,dropped,planned" {
		t.Fatalf("status order: %v", got)
	}
}

// Popularity: the largest number of people any site reports; titles without
// any count come last.
func TestSortByPopularity(t *testing.T) {
	st, _ := core.Open(t.TempDir())
	defer st.Close()
	u, _ := st.CreateUser("popular", "password123", true)
	add := func(title string, counts map[string]int) {
		m := &core.Media{Type: core.Anime, Title: title}
		for site, n := range counts {
			m.SetRating(site, 80, n, "")
		}
		_ = st.SaveMedia(m)
		_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned})
	}
	add("Niche", map[string]int{"AniList": 900})
	add("Unknown", nil)
	add("Hit", map[string]int{"AniList": 250000, "MyAnimeList": 1200000})
	add("Mid", map[string]int{"Kitsu": 40000})
	es, _, err := st.ListEntries(core.EntryFilter{UserID: u.ID, Sort: "popular", Desc: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range es {
		got = append(got, e.Media.Title)
	}
	if strings.Join(got, ",") != "Hit,Mid,Niche,Unknown" {
		t.Fatalf("popularity order: %v", got)
	}
}

// Lists: deleting keeps the entries unless asked; merge and empty work.
func TestListManagement(t *testing.T) {
	c, st, u := newClient(t)
	var ids []int64
	for _, n := range []string{"One", "Two"} {
		m := &core.Media{Type: core.Movie, Title: n}
		_ = st.SaveMedia(m)
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
		_ = st.UpdateEntry(e)
		ids = append(ids, e.ID)
	}
	a := &core.List{UserID: u.ID, Name: "A"}
	b := &core.List{UserID: u.ID, Name: "B"}
	_ = st.SaveList(a)
	_ = st.SaveList(b)
	_ = st.SetListMembership(u.ID, a.ID, ids[0], true)
	_ = st.SetListMembership(u.ID, b.ID, ids[1], true)

	c.do("POST", "/lists/manage", url.Values{"id": {itoa(a.ID)}, "op": {"merge"}, "into": {itoa(b.ID)}})
	if _, err := st.GetList(u.ID, a.ID); err == nil {
		t.Fatal("merged list still there")
	}
	if n := len(st.ListEntryIDs(u.ID, b.ID)); n != 2 {
		t.Fatalf("merged list has %d entries", n)
	}
	c.do("POST", "/lists/manage", url.Values{"id": {itoa(b.ID)}, "op": {"rename"}, "name": {"Bee"}})
	if l, _ := st.GetList(u.ID, b.ID); l.Name != "Bee" {
		t.Fatalf("rename: %q", l.Name)
	}
	c.do("POST", "/lists/manage", url.Values{"id": {itoa(b.ID)}, "op": {"clear"}})
	if n := len(st.ListEntryIDs(u.ID, b.ID)); n != 0 {
		t.Fatalf("emptied list has %d", n)
	}
	_ = st.SetListMembership(u.ID, b.ID, ids[0], true)
	c.do("POST", "/lists/"+itoa(b.ID)+"/delete", url.Values{"entries": {"keep"}})
	if _, err := st.GetEntry(u.ID, ids[0]); err != nil {
		t.Fatal("deleting a list deleted its entry")
	}
	d := &core.List{UserID: u.ID, Name: "D"}
	_ = st.SaveList(d)
	_ = st.SetListMembership(u.ID, d.ID, ids[1], true)
	c.do("POST", "/lists/"+itoa(d.ID)+"/delete", url.Values{"entries": {"delete"}})
	if _, err := st.GetEntry(u.ID, ids[1]); err == nil {
		t.Fatal("“delete its entries too” kept the entry")
	}
	if _, err := st.GetEntry(u.ID, ids[0]); err != nil {
		t.Fatal("an entry outside the list was deleted")
	}
}

// Wrapped can be narrowed to one library.
func TestWrappedPerLibrary(t *testing.T) {
	c, _, _ := newClient(t)
	if code := c.do("GET", "/wrapped?type=anime", nil).Code; code != 200 {
		t.Fatalf("wrapped per library: %d", code)
	}
	if code := c.do("GET", "/wrapped?type=nonsense", nil).Code; code != 200 {
		t.Fatalf("wrapped bad type: %d", code)
	}
}

// "Sources (n/m downloaded · k issues)" counts what a title of its type should have.
func TestMetaCounts(t *testing.T) {
	m := &core.Media{Type: core.Book, Title: "Bare", Description: "Something", Genres: []string{"Drama"}, Year: 2001}
	have, total := m.MetaCounts()
	if total == 0 || have != total-len(m.MissingFields()) {
		t.Fatalf("have %d of %d, missing %v", have, total, m.MissingFields())
	}
}

// A custom library can use exactly the metadata sites chosen for it.
func TestCustomLibrarySources(t *testing.T) {
	core.SetCustomLibraries([]core.CustomLibrary{{Key: "c-all-books", Name: "All Books", Like: core.Book, Sources: []string{"googlebooks"}}})
	defer core.SetCustomLibraries(nil)
	if got := core.MediaType("c-all-books").Sources(); len(got) != 1 || got[0] != "googlebooks" {
		t.Fatalf("sources %v", got)
	}
	if got := core.MediaType(core.Book).Sources(); len(got) != 0 {
		t.Fatalf("built-in library got sources %v", got)
	}
}
