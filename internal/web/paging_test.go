package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"gotracker/internal/core"
)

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
		req.AddCookie(&http.Cookie{Name: cookieName, Value: tok})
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
	for _, view := range []string{"grid", "list", "mal"} {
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
	req.AddCookie(&http.Cookie{Name: cookieName, Value: tok})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	next := regexp.MustCompile(`<a class="btn" href="\?([^"]*)">Next`).FindStringSubmatch(w.Body.String())
	if next == nil || !regexp.MustCompile(`(^|&amp;)page=2(&amp;|$)`).MatchString(next[1]) {
		t.Fatalf("Next link = %v, want a query with page=2", next)
	}
}
