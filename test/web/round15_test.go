package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

type tclient struct {
	t    *testing.T
	srv  http.Handler
	tok  string
	csrf string
}

func (c *tclient) do(method, path string, form url.Values) *httptest.ResponseRecorder {
	var req *http.Request
	if form != nil {
		form.Set("csrf", c.csrf)
		req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
	w := httptest.NewRecorder()
	c.srv.ServeHTTP(w, req)
	return w
}

func newClient(t *testing.T) (*tclient, *core.Store, *core.User) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("rounder", "password123", true)
	tok, _ := st.CreateSession(u.ID, "test")
	c := &tclient{t: t, srv: srv, tok: tok}
	m := regexp.MustCompile(`data-csrf="([^"]+)"`).FindStringSubmatch(c.do("GET", "/", nil).Body.String())
	if m == nil {
		t.Fatal("no CSRF token")
	}
	c.csrf = m[1]
	return c, st, u
}

// Moving something that already has a start / finish date to Watching or
// Completed asks first; "today" replaces the date, "keep" keeps it.
func TestStatusChangeAsksAboutDates(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.TV, Title: "Dated", TotalUnits: 10}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Paused, StartDate: "2020-01-02", EndDate: "2020-02-03"}
	_ = st.UpdateEntry(e)
	id := itoa(e.ID)
	var j map[string]any
	_ = json.Unmarshal(c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"current"}}).Body.Bytes(), &j)
	if j["ask_dates"] != "start" || j["date"] != "2020-01-02" {
		t.Fatalf("expected a question about the start date, got %v", j)
	}
	if got, _ := st.GetEntry(u.ID, e.ID); got.Status != core.Paused {
		t.Fatalf("status changed before the answer: %s", got.Status)
	}
	c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"current"}, "dates": {"today"}})
	if got, _ := st.GetEntry(u.ID, e.ID); got.Status != core.Current || got.StartDate != core.Today() {
		t.Fatalf("today: status %s start %s", got.Status, got.StartDate)
	}
	c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"completed"}, "dates": {"keep"}})
	if got, _ := st.GetEntry(u.ID, e.ID); got.Status != core.Completed || got.EndDate != "2020-02-03" {
		t.Fatalf("keep: status %s end %s", got.Status, got.EndDate)
	}
	// the saved choice answers without asking
	c.do("POST", "/settings/date-mode", url.Values{"mode": {"keep"}})
	c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"paused"}})
	j = nil
	_ = json.Unmarshal(c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"repeating"}}).Body.Bytes(), &j)
	if j["ask_dates"] != nil {
		t.Fatalf("asked although the choice is saved: %v", j)
	}
}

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

// Purge leaves no history line, and removes the title's metadata when nobody
// else tracks it.
func TestPurgeEntry(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Movie, Title: "Never Was", TotalUnits: 1}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	e.Status = core.Completed
	_ = st.UpdateEntry(e)
	before := 0
	_ = st.DB.QueryRow(`SELECT count(*) FROM history WHERE user_id=?`, u.ID).Scan(&before)
	if w := c.do("POST", "/entry/"+itoa(e.ID)+"/purge", url.Values{}); w.Code != 200 {
		t.Fatalf("purge: %d %s", w.Code, w.Body.String())
	}
	var n int
	for q, want := range map[string]int{
		`SELECT count(*) FROM entries WHERE id=?`:        0,
		`SELECT count(*) FROM media WHERE id=?`:          0,
		`SELECT count(*) FROM activity WHERE entry_id=?`: 0,
	} {
		arg := e.ID
		if strings.Contains(q, "media WHERE") {
			arg = m.ID
		}
		_ = st.DB.QueryRow(q, arg).Scan(&n)
		if n != want {
			t.Errorf("%s = %d, want %d", q, n, want)
		}
	}
	_ = st.DB.QueryRow(`SELECT count(*) FROM history WHERE user_id=? AND (media_id=? OR action='delete')`, u.ID, m.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("purge left %d history lines", n)
	}
	// admins can turn it off
	c.do("POST", "/admin/features", url.Values{})
	m2 := &core.Media{Type: core.Movie, Title: "Stays"}
	_ = st.SaveMedia(m2)
	e2 := &core.Entry{UserID: u.ID, MediaID: m2.ID}
	_ = st.UpdateEntry(e2)
	c.do("POST", "/entry/"+itoa(e2.ID)+"/purge", url.Values{})
	if _, err := st.GetEntry(u.ID, e2.ID); err != nil {
		t.Fatal("purged although purging is turned off")
	}
}

func TestConsoleKeepsLines(t *testing.T) {
	core.Console.Clear()
	_, _ = core.Console.Write([]byte("one\ntwo\npart"))
	_, _ = core.Console.Write([]byte("ial\n"))
	if got := strings.Join(core.Console.Lines(), "|"); got != "one|two|partial" {
		t.Fatalf("console lines: %q", got)
	}
	c, _, _ := newClient(t)
	if w := c.do("GET", "/admin/console?download=1", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "partial") {
		t.Fatalf("download: %d", w.Code)
	}
}
