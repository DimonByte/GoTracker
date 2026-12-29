package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// What a scan added is listed with a link; what is hidden or removed there
// isn't added again until it is allowed again, and no file is touched.
func TestScansLeaveRemovedAlone(t *testing.T) {
	c, st, u := newClient(t)
	root := t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {root}})
	for _, n := range []string{"Paper Moons (2020)", "Harbour Lights (2021)", "Salt and Ember (2022)"} {
		_ = os.MkdirAll(filepath.Join(root, n), 0o750)
		_ = os.WriteFile(filepath.Join(root, n, "film.mkv"), []byte("x"), 0o600)
	}
	srv := c.srv.(*Server)
	scan := func() *core.Job {
		t.Helper()
		loc := c.do("POST", "/data/autoscan", url.Values{"part": {"scan"}, "roots_form": {"1"}, "auto_scan_roots": {root}, "run": {"1"}}).Header().Get("Location")
		id := strings.TrimPrefix(loc, "/jobs/")
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if j := srv.Jobs.Get(u.ID, id); j != nil && j.Snapshot().Status != "running" {
				return j
			}
		}
		t.Fatalf("the scan %q didn't finish", loc)
		return nil
	}
	titles := func() map[string]*core.Entry {
		es, _, _ := st.ListEntries(core.EntryFilter{UserID: u.ID})
		m := map[string]*core.Entry{}
		for _, e := range es {
			m[e.Media.Title] = e
		}
		return m
	}
	next := scan().Snapshot().Next
	have := titles()
	if len(have) != 3 || !strings.HasPrefix(next, "/local/added") {
		t.Fatalf("added %d, then %q", len(have), next)
	}
	page := c.do("GET", next, nil).Body.String()
	for n, e := range have {
		if !strings.Contains(page, n) || !strings.Contains(page, `href="/entry/`+itoa(e.ID)+`"`) {
			t.Errorf("%s isn't listed with a link", n)
		}
	}

	// somebody else can neither see nor remove them
	other, _ := st.CreateUser("other", "password123", true)
	tok, _ := st.CreateSession(other.ID, "test")
	oc := &tclient{t: t, srv: c.srv, tok: tok}
	oc.csrf = csrfOf(t, oc)
	if strings.Contains(oc.do("GET", "/local/added", nil).Body.String(), "Paper Moons") {
		t.Error("another account sees the list")
	}
	oc.do("POST", "/local/added", url.Values{"do": {"remove"}, "ids": {itoa(have["Paper Moons"].ID)}})
	if len(titles()) != 3 {
		t.Fatal("another account removed an entry")
	}

	if w := c.do("POST", "/local/added", url.Values{"do": {"remove"}, "ids": {itoa(have["Paper Moons"].ID)}}); w.Code != 200 || !strings.Contains(w.Body.String(), "Removed 1 title") {
		t.Fatalf("remove: %d %s", w.Code, w.Body)
	}
	c.do("POST", "/local/added", url.Values{"do": {"hide"}, "ids": {itoa(have["Harbour Lights"].ID)}})
	c.do("POST", "/entry/"+itoa(have["Salt and Ember"].ID)+"/delete", url.Values{"ignore": {"on"}})
	scan()
	have = titles()
	if len(have) != 1 || have["Harbour Lights"] == nil || have["Harbour Lights"].Visibility != "hidden" {
		t.Fatalf("after another scan: %v", have)
	}
	if _, err := os.Stat(filepath.Join(root, "Paper Moons (2020)", "film.mkv")); err != nil {
		t.Fatal("a file is gone")
	}
	left := st.ScanItems(u.ID, true)
	if len(left) != 3 || !strings.Contains(c.do("GET", "/local/added?show=ignored", nil).Body.String(), "Paper Moons") {
		t.Fatalf("left alone: %+v", left)
	}
	for _, it := range left {
		if it.Title == "Paper Moons" {
			if oc.do("POST", "/local/allow", url.Values{"items": {itoa(it.ID)}}); len(st.ScanItems(u.ID, true)) != 3 {
				t.Fatal("another account allowed it again")
			}
			c.do("POST", "/local/allow", url.Values{"items": {itoa(it.ID)}})
		}
	}
	scan()
	if have = titles(); len(have) != 2 || have["Paper Moons"] == nil {
		t.Fatalf("allowed again, but not found: %v", have)
	}
	// the right-click menu on a card asks for the same, and gets an answer it can show
	if b := c.do("GET", "/library/movie", nil).Body.String() + c.do("GET", "/library/all", nil).Body.String(); !strings.Contains(b, `data-scan="1"`) {
		t.Error("the card doesn't say that a scan can find it")
	}
	if w := c.do("POST", "/local/added", url.Values{"do": {"keep"}, "ids": {"999999"}}); w.Code != 404 {
		t.Errorf("a title that isn't there: %d", w.Code)
	}
	// "Keep" only takes it off the list
	c.do("POST", "/local/added", url.Values{"do": {"keep"}, "ids": {itoa(have["Paper Moons"].ID)}})
	if len(titles()) != 2 || len(st.ScanItems(u.ID, false)) != 0 {
		t.Fatal("Keep changed more than the list")
	}
}

// From the scan's results: "Never add selected". A media folder itself can't
// be left alone that way, or nothing in it would be found.
func TestScanNeverAdd(t *testing.T) {
	c, st, u := newClient(t)
	root := t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {root}})
	c.do("POST", "/local/ignore", url.Values{"add": {root, filepath.Join(root, "Extras"), filepath.Dir(root), "relative"}})
	if got := st.ScanItems(u.ID, true); len(got) != 1 || got[0].Title != "Extras" {
		t.Fatalf("left alone: %+v", got)
	}
}

// Tags & genres and Studios are two pages with one design.
func TestTagsAndStudiosApart(t *testing.T) {
	c, st, u := newClient(t)
	e := addShow(t, st, u.ID, "Harbour Lights", 12)
	m, _ := st.GetMedia(e.MediaID)
	m.Genres, m.Studios = []string{"Drama"}, []string{"Tide Works"}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	tags, studios := c.do("GET", "/tags", nil).Body.String(), c.do("GET", "/studios", nil).Body.String()
	if !strings.Contains(tags, "td-row k-genre") || strings.Contains(tags, "k-studio") || !strings.Contains(tags, "New tag") {
		t.Error("Tags & genres should list tags only")
	}
	if !strings.Contains(studios, "td-row k-studio") || strings.Contains(studios, "td-row k-genre") || strings.Contains(studios, "New tag") {
		t.Error("Studios should list studios only")
	}
}

func csrfOf(t *testing.T, c *tclient) string {
	t.Helper()
	m := regexp.MustCompile(`data-csrf="([^"]+)"`).FindStringSubmatch(c.do("GET", "/", nil).Body.String())
	if m == nil {
		t.Fatal("no CSRF token")
	}
	return m[1]
}
