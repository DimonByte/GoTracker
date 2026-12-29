package web_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

type cmpTitle struct {
	kind  core.MediaType
	title string
	alt   string
	year  int
	ids   string // "mal:5 anilist:7"
	score float64
	adult bool
}

func addScored(t *testing.T, st *core.Store, userID int64, x cmpTitle) *core.Entry {
	t.Helper()
	m := &core.Media{Type: x.kind, Title: x.title, OriginalTitle: x.alt, Year: x.year, IsAdult: x.adult}
	for _, id := range strings.Fields(x.ids) {
		p, v, _ := strings.Cut(id, ":")
		m.IDs = append(m.IDs, core.ExternalID{Provider: p, ID: v})
	}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: userID, MediaID: m.ID, Status: core.Completed}
	if x.score > 0 {
		e.Score = &x.score
	}
	if err := st.SaveEntry(e); err != nil {
		t.Fatal(err)
	}
	return e
}

func setPublic(t *testing.T, st *core.Store, id int64, on bool) {
	t.Helper()
	u, err := st.GetUser(id)
	if err != nil {
		t.Fatal(err)
	}
	u.Settings.AllowCompare = on
	if err := st.SaveUserSettings(id, u.Settings); err != nil {
		t.Fatal(err)
	}
}

// Two accounts: only when both profiles are public, only titles both have
// scored, and never one that is hidden or blurred.
func TestCompareAccounts(t *testing.T) {
	c, st, u := newClient(t)
	bob, _ := st.CreateUser("bob", "bob-pass-12", false)
	add := func(id int64, x cmpTitle) *core.Entry { return addScored(t, st, id, x) }
	shared := add(u.ID, cmpTitle{kind: core.Anime, title: "Harbour Lights", year: 2024, ids: "anilist:501", score: 90})
	seven := 70.0
	if err := st.SaveEntry(&core.Entry{UserID: bob.ID, MediaID: shared.MediaID, Status: core.Completed, Score: &seven}); err != nil {
		t.Fatal(err)
	}
	add(u.ID, cmpTitle{kind: core.Movie, title: "Paper Moons", year: 2019, score: 80})
	add(bob.ID, cmpTitle{kind: core.Movie, title: "Paper Moons!", year: 2019, ids: "imdb:tt77", score: 80}) // another copy of it
	add(bob.ID, cmpTitle{kind: core.Movie, title: "Only Bob Has This", year: 2020, score: 100})
	for i, vis := range []string{"hidden", "blur"} {
		m := add(u.ID, cmpTitle{kind: core.Movie, title: "Bob's Secret " + vis, year: 2001 + i, score: 50})
		e := &core.Entry{UserID: bob.ID, MediaID: m.MediaID, Status: core.Completed, Score: &seven}
		if err := st.SaveEntry(e); err != nil {
			t.Fatal(err)
		}
		if err := st.SetEntryVisibility(bob.ID, e.ID, vis); err != nil {
			t.Fatal(err)
		}
	}
	get := func(p string) string { return c.do("GET", p, nil).Body.String() }
	with := "/compare?with=bob"

	for _, on := range [][2]bool{{false, false}, {true, false}, {false, true}} {
		setPublic(t, st, u.ID, on[0])
		setPublic(t, st, bob.ID, on[1])
		if b := get(with); strings.Contains(b, "cmp-table") || strings.Contains(b, `<a href="/compare?with=bob"`) {
			t.Errorf("public %v: bob can be compared with", on)
		}
	}
	setPublic(t, st, u.ID, true)
	if b := get("/compare"); !strings.Contains(b, `/compare?with=bob"`) {
		t.Error("bob isn't offered")
	}
	b := get(with)
	for _, s := range []string{"Harbour Lights", "Paper Moons", "&#43;2", "90%"} {
		if !strings.Contains(b, s) {
			t.Errorf("the comparison has no %q", s)
		}
	}
	for _, s := range []string{"Only Bob Has This", "Secret", "ZgotmplZ", "%!"} {
		if strings.Contains(b, s) {
			t.Errorf("the comparison has %q", s)
		}
	}
	if b := get(with + "&show=same"); strings.Contains(b, "<b>Harbour Lights") || !strings.Contains(b, "<b>Paper Moons") {
		t.Error("Same score shows the wrong titles")
	}
	if b := get(with + "&type=anime&sort=title&dir=asc&q=harb"); !strings.Contains(b, "<b>Harbour Lights") || strings.Contains(b, "<b>Paper Moons") {
		t.Error("the filters don't work")
	}
	// an admin turned sharing off for bob
	if err := st.SetLimits(bob.ID, core.Limits{MaxAge: -1, Off: map[string]bool{core.FeatShare: true}}); err != nil {
		t.Fatal(err)
	}
	if b := get(with); strings.Contains(b, "cmp-table") {
		t.Error("an account that may not share can still be compared with")
	}
}

// The profile's own switch, and forms that don't have it.
func TestPublicProfile(t *testing.T) {
	c, st, u := newClient(t)
	public := func() bool { x, _ := st.GetUser(u.ID); return x.Settings.AllowCompare }
	if public() {
		t.Fatal("a new profile should be private")
	}
	c.do("POST", "/profile", url.Values{"display_name": {"Ada"}, "public_set": {"1"}, "public": {"on"}})
	if !public() {
		t.Error("the switch didn't turn it on")
	}
	c.do("POST", "/profile", url.Values{"display_name": {"Ada"}})
	if !public() {
		t.Error("a form without the switch turned it off")
	}
	c.do("POST", "/profile", url.Values{"display_name": {"Ada"}, "public_set": {"1"}})
	if public() {
		t.Error("the switch didn't turn it off")
	}
}

const malList = `<?xml version="1.0" encoding="UTF-8" ?><myanimelist><myinfo><user_name>Robin</user_name></myinfo>
<anime><series_animedb_id>41</series_animedb_id><series_title><![CDATA[Minato no Hikari]]></series_title><my_score>7</my_score><my_status>Completed</my_status><my_comments>PRIVATE NOTE</my_comments></anime>
<anime><series_animedb_id>42</series_animedb_id><series_title><![CDATA[Harbour Lights]]></series_title><my_score>3</my_score><my_status>Completed</my_status></anime>
<anime><series_animedb_id>43</series_animedb_id><series_title><![CDATA[Paper Moons]]></series_title><my_score>0</my_score><my_status>Completed</my_status></anime>
<anime><series_animedb_id>44</series_animedb_id><series_title><![CDATA[Nobody Here Has It]]></series_title><my_score>9</my_score><my_status>Completed</my_status></anime></myanimelist>`

func compareUpload(t *testing.T, c *tclient, files map[string][2]string, form map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("csrf", c.csrf)
	for k, v := range form {
		_ = mw.WriteField(k, v)
	}
	for field, f := range files {
		w, _ := mw.CreateFormFile(field, f[0])
		_, _ = w.Write([]byte(f[1]))
	}
	_ = mw.Close()
	r := httptest.NewRequest("POST", "/compare/file", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
	w := httptest.NewRecorder()
	c.srv.ServeHTTP(w, r)
	return w
}

// A MyAnimeList export against your own library: ids first, a remake with the
// same name isn't taken for the original, and nothing is added or kept.
func TestCompareFile(t *testing.T) {
	c, st, u := newClient(t)
	addScored(t, st, u.ID, cmpTitle{kind: core.Anime, title: "Lights of the Harbour", alt: "Minato no Hikari", year: 2024, ids: "mal:41", score: 90})
	addScored(t, st, u.ID, cmpTitle{kind: core.Anime, title: "Harbour Lights", year: 1998, ids: "mal:7", score: 60}) // not 42
	addScored(t, st, u.ID, cmpTitle{kind: core.Movie, title: "Paper Moons", year: 2019, score: 80})
	count := func() int { _, n, _ := st.ListEntries(core.EntryFilter{UserID: u.ID}); return n }
	before := count()

	w := compareUpload(t, c, map[string][2]string{"theirs": {"animelist.xml", malList}}, nil)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/compare?file=1" {
		t.Fatalf("upload: %d %s", w.Code, w.Header().Get("Location"))
	}
	b := c.do("GET", "/compare?file=1", nil).Body.String()
	for _, s := range []string{"Compare with Robin", "Lights of the Harbour", "of 2 on both lists", "&#43;2"} {
		if !strings.Contains(b, s) {
			t.Errorf("no %q", s)
		}
	}
	for _, s := range []string{"PRIVATE NOTE", "Nobody Here Has It", "<b>Harbour Lights", "ZgotmplZ", "%!"} {
		if strings.Contains(b, s) {
			t.Errorf("it shows %q", s)
		}
	}
	if n := count(); n != before {
		t.Errorf("comparing changed the library: %d entries, had %d", n, before)
	}
	// nobody else can open it
	other, _ := st.CreateUser("bob", "bob-pass-12", false)
	tok, _ := st.CreateSession(other.ID, "test")
	bob := &tclient{t: t, srv: c.srv, tok: tok}
	if b := bob.do("GET", "/compare?file=1", nil).Body.String(); strings.Contains(b, "Robin") {
		t.Error("another account sees the file")
	}
	compareUpload(t, c, nil, map[string]string{"forget": "1"})
	if b := c.do("GET", "/compare?file=1", nil).Body.String(); strings.Contains(b, "Robin") {
		t.Error("the list wasn't forgotten")
	}
}

// Two files, so neither person needs an account: AniList's shapes and scales.
func TestCompareTwoFiles(t *testing.T) {
	c, _, _ := newClient(t)
	api := `{"data":{"User":{"name":"Kim","mediaListOptions":{"scoreFormat":"POINT_5"}},"MediaListCollection":{"lists":[
	{"name":"Completed","entries":[{"mediaId":501,"status":"COMPLETED","score":4,"media":{"idMal":41,"format":"TV","title":{"romaji":"Minato no Hikari","english":"Lights of the Harbour"},"seasonYear":2024}}]},
	{"name":"My best","isCustomList":true,"entries":[{"mediaId":501,"status":"COMPLETED","score":4,"media":{"idMal":41,"format":"TV","title":{"romaji":"Minato no Hikari"}}}]}]}}}`
	for name, x := range map[string]struct {
		theirs, mine [2]string
		want         []string
	}{
		"MyAnimeList and AniList": {[2]string{"kim.json", api}, [2]string{"list.xml", malList}, []string{"Compare with Kim", "Robin", "−1", "90%"}},
		"AniList's own data": {[2]string{"gdpr_data.json", `{"user":{"display_name":"Sam"},"lists":[{"series_id":501,"series_type":0,"status":2,"score":85},{"series_id":9,"series_type":1,"status":0,"score":20}]}`},
			[2]string{"kim.json", api}, []string{"Compare with Sam", "Kim", "Lights of the Harbour", "95%"}},
	} {
		if w := compareUpload(t, c, map[string][2]string{"theirs": x.theirs, "mine": x.mine}, nil); w.Header().Get("Location") != "/compare?file=1" {
			t.Fatalf("%s: %s", name, w.Header().Get("Location"))
		}
		b := c.do("GET", "/compare?file=1", nil).Body.String()
		for _, s := range x.want {
			if !strings.Contains(b, s) {
				t.Errorf("%s: no %q", name, s)
			}
		}
	}
	// files that aren't lists are refused with a reason, and names can't carry markup
	for _, f := range [][2]string{{"x.json", `{"MediaListCollection":`}, {"x.bin", "\x00\x01"}, {"x.xml", "<myanimelist></myanimelist>"}} {
		if w := compareUpload(t, c, map[string][2]string{"theirs": f}, nil); w.Code != http.StatusSeeOther || w.Header().Get("Location") == "/compare?file=1" {
			t.Errorf("%q was taken: %d", f[0], w.Code)
		}
	}
	compareUpload(t, c, map[string][2]string{"theirs": {"l.xml", malList}, "mine": {"l.xml", malList}}, map[string]string{"name": `<script>alert(1)</script>`})
	if b := c.do("GET", "/compare?file=1", nil).Body.String(); strings.Contains(b, "<script>alert") {
		t.Error("a name is shown as markup")
	}
}
