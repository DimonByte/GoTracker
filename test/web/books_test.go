package web_test

import (
	"archive/zip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

func writeEpub(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for _, x := range [][2]string{
		{"META-INF/container.xml", `<container><rootfiles><rootfile full-path="OPS/b.opf"/></rootfiles></container>`},
		{"OPS/b.opf", `<package><manifest><item id="n" href="nav.xhtml" properties="nav" media-type="application/xhtml+xml"/><item id="a" href="a.xhtml" media-type="application/xhtml+xml"/><item id="b" href="b.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/><itemref idref="b"/></spine></package>`},
		{"OPS/nav.xhtml", `<html><body><nav><ol><li><a href="a.xhtml">One</a><ol><li><a href="a.xhtml#mid">Halfway</a></li></ol></li><li><a href="b.xhtml">Two</a></li></ol></nav></body></html>`},
		{"OPS/a.xhtml", `<html><head><title>whale</title><style>whale{}</style></head><body><p>The White  <b>Whale</b> swam.</p><p id="mid">A whale &amp; a ship</p></body></html>`},
		{"OPS/b.xhtml", `<html><body><p>No fish here. ` + strings.Repeat("Words. ", 200) + `</p></body></html>`},
	} {
		w, _ := z.Create(x[0])
		_, _ = w.Write([]byte(x[1]))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

// bookShelf is a client with one book of 200 pages linked to a file.
func bookShelf(t *testing.T) (*tclient, *core.Store, *core.User, *core.Entry, string) {
	c, st, u := newClient(t)
	was := ReadingDelay
	ReadingDelay = 0
	t.Cleanup(func() { ReadingDelay = was })
	file := filepath.Join(t.TempDir(), "Moby Dick.epub")
	writeEpub(t, file)
	m := &core.Media{Type: core.Book, Title: "Moby Dick", TotalUnits: 200}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, LocalPath: file}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	return c, st, u, e, file
}

func jsonOf(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	out := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%d, not JSON: %s", w.Code, w.Body.String())
	}
	return out
}

func TestBookPlaceMarksAndSearch(t *testing.T) {
	c, st, u, e, _ := bookShelf(t)
	base := "/media/" + itoa(e.ID) + "/0/"

	if b := c.do("GET", "/play/"+itoa(e.ID), nil).Body.String(); !strings.Contains(b, "Halfway") || !strings.Contains(b, "/static/reader.js") {
		t.Error("the reader has no table of contents, or no script")
	}
	if w := c.do("POST", base+"book", url.Values{"pct": {"0.5"}, "loc": {"/body/DocFragment[2]/body/p/text().12"}, "device": {"here"}}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	got, _ := st.GetEntry(u.ID, e.ID)
	if got.Progress != 100 || got.Status != core.Current {
		t.Errorf("half read: progress %d, status %s", got.Progress, got.Status)
	}
	// back to the start: the place moves, the progress doesn't
	c.do("POST", base+"book", url.Values{"pct": {"0.1"}, "loc": {"/body/DocFragment[1]/body/p/text().0"}})
	if got, _ = st.GetEntry(u.ID, e.ID); got.Progress != 100 {
		t.Errorf("progress went back to %d", got.Progress)
	}
	for _, bad := range []url.Values{{"pct": {"2"}}, {"pct": {"NaN"}}, {"pct": {"0.1"}, "loc": {"<script>"}}} {
		if w := c.do("POST", base+"book", bad); w.Code != 400 {
			t.Errorf("%v accepted: %d", bad, w.Code)
		}
	}
	mk := jsonOf(t, c.do("POST", base+"book/marks", url.Values{"chapter": {"0"}, "loc": {"/body/DocFragment[1]/body/p/text().4"}, "end": {"/body/DocFragment[1]/body/p/text().9"}, "body": {"White"}, "note": {"big"}, "colour": {"yellow"}}))
	state := jsonOf(t, c.do("GET", base+"book", nil))
	if n := len(state["marks"].([]any)); n != 1 {
		t.Fatalf("%d marks", n)
	}
	id := itoa(int64(mk["id"].(float64)))

	// another account can't touch it
	u2, _ := st.CreateUser("other", "password123", false)
	tok, _ := st.CreateSession(u2.ID, "x")
	if st.DeleteBookMark(u2.ID, int64(mk["id"].(float64))) == nil {
		t.Error("someone else deleted the mark")
	}
	o := &tclient{t: t, srv: c.srv, tok: tok}
	if w := o.do("GET", base+"book", nil); w.Code == 200 {
		t.Error("someone else reads the book's state")
	}
	if w := c.do("POST", "/book/marks/"+id, url.Values{"delete": {"1"}}); w.Code != 200 {
		t.Error(w.Code)
	}

	hits := jsonOf(t, c.do("GET", base+"search?q=whale", nil))["hits"].([]any)
	if len(hits) != 2 {
		t.Fatalf("%d hits, want 2 (not the title or the styles): %v", len(hits), hits)
	}
	if h := hits[0].(map[string]any); h["m"] != "Whale" || h["b"] != "The White " {
		t.Errorf("%v", h)
	}
	if h := jsonOf(t, c.do("GET", base+"search?q=whale+%26+a", nil))["hits"].([]any); len(h) != 1 {
		t.Errorf("entities aren't read: %v", h)
	}

	// read to the end: finished
	c.do("POST", base+"book", url.Values{"pct": {"0.99"}})
	if got, _ = st.GetEntry(u.ID, e.ID); got.Status != core.Completed {
		t.Errorf("read to the end, but %s", got.Status)
	}
}

func TestReadingProgressCanBeOff(t *testing.T) {
	c, st, u, e, _ := bookShelf(t)
	set := u.Settings
	set.NoReadProgress = true
	_ = st.SaveUserSettings(u.ID, set)
	c.do("POST", "/media/"+itoa(e.ID)+"/0/book", url.Values{"pct": {"0.5"}})
	if got, _ := st.GetEntry(u.ID, e.ID); got.Progress != 0 || got.Status != core.Planned {
		t.Errorf("moved anyway: %d %s", got.Progress, got.Status)
	}
}

func koDo(c *tclient, method, path, user, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if user != "" {
		r.Header.Set("x-auth-user", user)
		r.Header.Set("x-auth-key", core.MD5Key(key))
	}
	w := httptest.NewRecorder()
	c.srv.ServeHTTP(w, r)
	return w
}

func TestKOReaderSync(t *testing.T) {
	c, st, u, e, file := bookShelf(t)
	c.do("POST", "/settings/reader-key", url.Values{})
	b := c.do("GET", "/settings", nil).Body.String()
	_, key, ok := strings.Cut(b, `class="token reader-key" data-copy>`)
	if !ok {
		t.Fatal("the key isn't shown")
	}
	key, _, _ = strings.Cut(key, "<")
	if strings.Contains(c.do("GET", "/settings", nil).Body.String(), key) {
		t.Error("the key is shown twice")
	}
	if w := koDo(c, "GET", "/koreader/users/auth", u.Username, key, ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := koDo(c, "GET", "/koreader/users/auth", u.Username, "wrong", ""); w.Code != 401 {
		t.Error("a wrong key got", w.Code)
	}
	if w := koDo(c, "POST", "/koreader/users/create", "", "", `{"username":"x","password":"y"}`); w.Code != 402 {
		t.Error("register:", w.Code)
	}
	doc, err := st.BookDoc(file)
	if err != nil {
		t.Fatal(err)
	}
	put := func(d, loc, pct string) int {
		return koDo(c, "PUT", "/koreader/syncs/progress", u.Username, key, `{"document":"`+d+`","progress":`+loc+`,"percentage":`+pct+`,"device":"Kobo","device_id":"K1"}`).Code
	}
	if code := put(doc, `"/body/DocFragment[1]/body/p[2]/text().3"`, "0.25"); code != 200 {
		t.Fatal(code)
	}
	if got, _ := st.GetEntry(u.ID, e.ID); got.Progress != 50 || got.Status != core.Current {
		t.Errorf("the title didn't follow: %d %s", got.Progress, got.Status)
	}
	// the browser opens it there, and what the browser saves reaches the e-reader
	if p := jsonOf(t, c.do("GET", "/media/"+itoa(e.ID)+"/0/book", nil))["pos"].(map[string]any); p["device"] != "Kobo" {
		t.Errorf("%v", p)
	}
	c.do("POST", "/media/"+itoa(e.ID)+"/0/book", url.Values{"pct": {"0.4"}, "loc": {"/body/DocFragment[2]/body/p/text().0"}, "device": {"pc"}})
	got := jsonOf(t, koDo(c, "GET", "/koreader/syncs/progress/"+doc, u.Username, key, ""))
	if got["percentage"].(float64) != 0.4 || got["progress"] != "/body/DocFragment[2]/body/p/text().0" || got["device_id"] != "pc" {
		t.Errorf("%v", got)
	}
	// named by its file name: the same book
	if put(core.NameMD5(file), `"/body/DocFragment[2]/body/p/text().1"`, "0.5") != 200 {
		t.Error("by name")
	}
	if n := len(st.BookPositions(u.ID, 10)); n != 1 {
		t.Errorf("%d books, want 1", n)
	}
	// a page number, and nonsense
	if put(strings.Repeat("ab", 16), "12", "0.5") != 200 {
		t.Error("a page number was refused")
	}
	if put("../../x", `"1"`, "0.5") == 200 || put(doc, `"<b>"`, "0.5") == 200 || put(doc, `"1"`, "7") == 200 {
		t.Error("nonsense was accepted")
	}
	// an account not allowed to use apps
	u2, _ := st.CreateUser("kid", "password123", false)
	k2, _ := st.NewReaderKey(u2.ID)
	_ = st.SetLimits(u2.ID, core.Limits{MaxAge: -1, Off: map[string]bool{core.FeatApps: true}})
	if w := koDo(c, "GET", "/koreader/users/auth", "kid", k2, ""); w.Code != 403 {
		t.Error("apps are off, got", w.Code)
	}
}

func TestBookCatalogueAndSending(t *testing.T) {
	c, st, u, e, file := bookShelf(t)
	key, _ := st.NewReaderKey(u.ID)
	get := func(path, k string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if k != "" {
			r.SetBasicAuth(u.Username, k)
		}
		w := httptest.NewRecorder()
		c.srv.ServeHTTP(w, r)
		return w
	}
	if w := get("/opds", ""); w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" {
		t.Error("open to anyone:", w.Code)
	}
	if w := get("/opds", key); w.Code != 200 || !strings.Contains(w.Body.String(), "type=book") {
		t.Error(w.Code, w.Body.String())
	}
	b := get("/opds/books?q=moby", key).Body.String()
	_, href, ok := strings.Cut(b, `rel="http://opds-spec.org/acquisition" href="`)
	if !ok {
		t.Fatal(b)
	}
	href, _, _ = strings.Cut(href, `"`)
	want, _ := os.ReadFile(file)
	if w := get(href, key); w.Code != 200 || w.Body.String() != string(want) || !strings.Contains(w.Header().Get("Content-Disposition"), "Moby Dick.epub") {
		t.Error("download:", w.Code, w.Header())
	}

	s := jsonOf(t, c.do("POST", "/book/send", url.Values{"entry": {itoa(e.ID)}, "f": {"0"}}))
	code := s["code"].(string)
	if w := get("/get/"+strings.ToUpper(code), ""); w.Code != 200 || w.Body.String() != string(want) {
		t.Error("by code:", w.Code)
	}
	if w := get("/get?code="+code, ""); w.Code != http.StatusSeeOther {
		t.Error(w.Code)
	}
	if w := get("/get", ""); w.Code != 200 {
		t.Error(w.Code)
	}
	for i := 0; i < 10; i++ {
		get("/get/nothere", "")
	}
	if w := get("/get/"+code, ""); w.Code != 429 {
		t.Error("guessing isn't slowed down:", w.Code)
	}
}
