package web_test

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// Dragging a cover onto the Watching or Completed tab opens the quick editor
// with that status; saving it must fill in the start / finish dates.
func TestDragToStatusFillsDates(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("dragger", "password123", true)
	tok, _ := st.CreateSession(u.ID, "test")
	do := func(method, path string, form url.Values) *httptest.ResponseRecorder {
		var req *http.Request
		if form != nil {
			req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Accept", "application/json")
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		req.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}
	csrf := regexp.MustCompile(`data-csrf="([^"]+)"`).FindStringSubmatch(do("GET", "/", nil).Body.String())
	if csrf == nil {
		t.Fatal("no CSRF token on the page")
	}
	field := regexp.MustCompile(`<(?:input|textarea)[^>]*name="([^"]+)"[^>]*?(?:value="([^"]*)")?[^>]*>`)
	selected := regexp.MustCompile(`(?s)<select[^>]*name="([^"]+)"[^>]*>.*?<option[^>]*value="([^"]*)"[^>]*selected`)

	for _, to := range []core.Status{core.Current, core.Completed} {
		m := &core.Media{Type: core.TV, Title: "Drag " + string(to), TotalUnits: 10}
		_ = st.SaveMedia(m)
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
		if err := st.UpdateEntry(e); err != nil {
			t.Fatal(err)
		}
		// what the drop opens
		body := do("GET", "/entry/"+itoa(e.ID)+"/quickedit?status="+string(to), nil).Body.String()
		form := url.Values{}
		for _, m := range field.FindAllStringSubmatch(body, -1) {
			if strings.Contains(m[0], `type="checkbox"`) && !strings.Contains(m[0], "checked") {
				continue
			}
			form.Set(m[1], html.UnescapeString(m[2]))
		}
		for _, m := range selected.FindAllStringSubmatch(body, -1) {
			form.Set(m[1], m[2])
		}
		if form.Get("status") != string(to) {
			t.Fatalf("quick editor shows status %q, want %q", form.Get("status"), to)
		}
		form.Set("csrf", csrf[1])
		// what pressing Save sends
		if w := do("POST", "/entry/"+itoa(e.ID), form); w.Code >= 400 {
			t.Fatalf("save: %d %s", w.Code, w.Body.String())
		}
		got, _ := st.GetEntry(u.ID, e.ID)
		if got.Status != to || got.StartDate == "" || (to == core.Completed && got.EndDate == "") {
			t.Errorf("dragged to %s: status %s, started %q, finished %q", to, got.Status, got.StartDate, got.EndDate)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
