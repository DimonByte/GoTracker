package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// kid is a second account, signed in.
func kid(t *testing.T, c *tclient, st *core.Store) (*tclient, *core.User) {
	u, err := st.CreateUser("kid", "password123", false)
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := st.CreateSession(u.ID, "test")
	k := &tclient{t: t, srv: c.srv, tok: tok}
	k.csrf = regexp.MustCompile(`data-csrf="([^"]+)"`).FindStringSubmatch(k.do("GET", "/settings", nil).Body.String())[1]
	return k, u
}

func rated(t *testing.T, st *core.Store, uid int64, title string, age int, label string) *core.Entry {
	m := &core.Media{Type: core.Movie, Title: title, AgeMin: age, AgeRating: label, Year: 2020, Genres: []string{"Drama"}, Tags: []string{"harbour"}, Studios: []string{"Tide Films"}}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: uid, MediaID: m.ID, Media: m, Status: core.Current}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAgeLimitHidesTitles(t *testing.T) {
	c, st, admin := newClient(t)
	k, u := kid(t, c, st)
	old := rated(t, st, u.ID, "Grownup Harbour", 18, "18+")
	ok := rated(t, st, u.ID, "Little Harbour", 7, "7+")
	none := rated(t, st, u.ID, "Unknown Harbour", -1, "")
	if err := st.AddComment(admin.ID, old.MediaID, 0, 0, "said about the hidden one", false); err != nil {
		t.Fatal(err)
	}

	set := func(form url.Values) *httptest.ResponseRecorder {
		form.Set("action", "limits")
		for _, f := range core.Features {
			form.Add("can", f.Key)
		}
		return c.do("POST", "/admin/users/"+itoa(u.ID), form)
	}
	if set(url.Values{"max_age": {"12"}}); mustUser(t, st, u.ID).Limits.Any() {
		t.Fatal("limits were set without saying the person is told")
	}
	set(url.Values{"max_age": {"12"}, "told": {"on"}, "limit_note": {"Ask me at 13"}})
	if l := mustUser(t, st, u.ID).Limits; l.MaxAge != 12 || !l.New() {
		t.Fatalf("not saved: %+v", l)
	}

	// told on the next page, until it is read
	if b := k.do("GET", "/", nil).Body.String(); !strings.Contains(b, "Ask me at 13") {
		t.Error("the account isn't told")
	}
	k.do("POST", "/limits", url.Values{})
	if b := k.do("GET", "/", nil).Body.String(); strings.Contains(b, "Ask me at 13") {
		t.Error("the notice comes back after it was read")
	}
	if b := k.do("GET", "/limits", nil).Body.String(); !strings.Contains(b, "Ask me at 13") {
		t.Error("the limits can't be read again")
	}

	pages := []string{"/", "/library/movie", "/library/all", "/tags?name=Drama&kind=genre", "/tags?name=harbour&kind=mine", "/stats", "/calendar", "/upcoming", "/owned", "/history", "/comments", "/favorites",
		"/duplicates", "/metadata", "/search?q=harbour&type=local", "/library/suggest?q=harbour", "/suggest?q=harbour", "/export/json", "/export/csv", "/export/markdown", "/tv", "/tv/library/movie", "/profile", "/playnow"}
	for _, p := range pages {
		if b := k.do("GET", p, nil).Body.String(); strings.Contains(b, "Grownup Harbour") || strings.Contains(b, "said about the hidden one") {
			t.Errorf("%s shows the hidden title", p)
		}
	}
	for _, p := range []string{"", "/history", "/edit", "/enrich", "/preview", "/cast", "/quickedit", "/video.json"} {
		if w := k.do("GET", "/entry/"+itoa(old.ID)+p, nil); w.Code == 200 && strings.Contains(w.Body.String(), "Grownup Harbour") {
			t.Errorf("/entry/…%s opens the hidden title", p)
		}
	}
	for _, e := range []*core.Entry{ok, none} {
		if w := k.do("GET", "/entry/"+itoa(e.ID), nil); w.Code != 200 {
			t.Errorf("%s: %d", e.Media.Title, w.Code)
		}
	}
	if b := k.do("GET", "/library/movie", nil).Body.String(); !strings.Contains(b, "Little Harbour") || !strings.Contains(b, "Unknown Harbour") {
		t.Error("allowed titles are gone too")
	}
	set(url.Values{"max_age": {"12"}, "hide_unrated": {"on"}, "told": {"on"}})
	if b := k.do("GET", "/library/movie", nil).Body.String(); strings.Contains(b, "Unknown Harbour") {
		t.Error("an unrated title is shown")
	}

	// nothing was deleted: it all comes back without the limit
	set(url.Values{"max_age": {""}})
	if b := k.do("GET", "/library/movie", nil).Body.String(); !strings.Contains(b, "Grownup Harbour") {
		t.Error("the title didn't come back")
	}
}

func mustUser(t *testing.T, st *core.Store, id int64) *core.User {
	u, err := st.GetUser(id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestFeaturesTurnedOff(t *testing.T) {
	c, st, admin := newClient(t)
	k, u := kid(t, c, st)
	e := rated(t, st, u.ID, "Little Harbour", 7, "7+")
	off := map[string]bool{}
	for _, f := range core.Features {
		off[f.Key] = true
	}
	tok, err := st.CreateAPIToken(u.ID, "script")
	if err != nil {
		t.Fatal(err)
	}
	id := itoa(e.ID)
	try := []struct{ method, path string }{
		{"GET", "/playnow"}, {"GET", "/play/" + id}, {"GET", "/media/" + id + "/0"}, {"GET", "/media/" + id + "/0/strips"}, {"GET", "/tv/playnow"},
		{"GET", "/entry/" + id + "/launch"}, {"POST", "/entry/" + id + "/open"}, {"GET", "/entry/" + id + "/trailer.json"}, {"GET", "/party"}, {"POST", "/party"},
		{"GET", "/media/" + id + "/0/hls/720/index.m3u8"}, {"POST", "/cast/play"}, {"POST", "/party/abcdefghjk/wait"},
		{"POST", "/entry/" + id + "/comments"}, {"GET", "/compare"}, {"GET", "/seasonal"}, {"GET", "/radar"}, {"POST", "/add"}, {"GET", "/manual"},
		{"GET", "/entry/" + id + "/edit"}, {"POST", "/entry/" + id + "/edit"}, {"POST", "/entry/" + id + "/delete"}, {"POST", "/sync"}, {"POST", "/import/online"},
		{"POST", "/settings/tokens"}, {"POST", "/settings/reader-key"}}
	refused := func(w *httptest.ResponseRecorder) bool {
		return w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), "An admin has set this account so it can")
	}
	send := func(method, path string) *httptest.ResponseRecorder {
		var f url.Values
		if method == "POST" {
			f = url.Values{}
		}
		return k.do(method, path, f)
	}
	for _, x := range try {
		if refused(send(x.method, x.path)) {
			t.Fatalf("%s %s is refused without any limit", x.method, x.path)
		}
	}
	// that may have deleted it: put it back
	e = rated(t, st, u.ID, "Little Harbour Two", 7, "7+")
	if err := st.SetLimits(u.ID, core.Limits{MaxAge: -1, Off: off}); err != nil {
		t.Fatal(err)
	}
	for _, x := range try {
		if w := send(x.method, x.path); !refused(w) {
			t.Errorf("%s %s isn't refused: %d", x.method, x.path, w.Code)
		}
	}
	api := func(method, path, body string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		c.srv.ServeHTTP(w, r)
		return w.Code
	}
	for _, x := range [][3]string{{"POST", "/api/v1/entries", `{"type":"movie","title":"X"}`}, {"DELETE", "/api/v1/entries/" + itoa(e.ID), ""}, {"GET", "/api/v1/search?q=x&type=movie", ""}, {"POST", "/api/v1/scrobble", "{}"}} {
		if got := api(x[0], x[1], x[2]); got != http.StatusForbidden {
			t.Errorf("API %s %s: %d, want 403", x[0], x[1], got)
		}
	}
	// the library itself still works
	for _, p := range []string{"/", "/library/movie", "/entry/" + itoa(e.ID), "/settings", "/stats"} {
		if got := send("GET", p).Code; got != 200 {
			t.Errorf("%s: %d", p, got)
		}
	}
	// an admin can't be limited, not even by another way in
	if err := st.SetLimits(admin.ID, core.Limits{MaxAge: 0, Off: off}); err == nil && (mustUser(t, st, admin.ID).Limits.Any() && !mustUser(t, st, admin.ID).Can(core.FeatPlay)) {
		t.Error("an admin was limited")
	}
	if w := k.do("POST", "/admin/users/"+itoa(u.ID), url.Values{"action": {"limits"}, "max_age": {""}}); w.Code == 200 || mustUser(t, st, u.ID).Can(core.FeatPlay) {
		t.Error("an account could change its own limits")
	}
}
