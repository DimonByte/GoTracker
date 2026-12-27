package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// secondUser signs in another person on the same server.
func secondUser(t *testing.T, c *tclient, st *core.Store, name string, admin bool) (*tclient, *core.User) {
	t.Helper()
	u, err := st.CreateUser(name, "password123", admin)
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := st.CreateSession(u.ID, "test")
	o := &tclient{t: t, srv: c.srv, tok: tok}
	m := regexp.MustCompile(`data-csrf="([^"]+)"`).FindStringSubmatch(o.do("GET", "/", nil).Body.String())
	if m == nil {
		t.Fatal("no CSRF token")
	}
	o.csrf = m[1]
	return o, u
}

// People with the same title answer each other; others can't read or answer.
func TestCommentReplies(t *testing.T) {
	c, st, u := newClient(t)
	e := addTitle(t, st, u, "Shared Show", nil, core.Current, 0)
	mine := addTitle(t, st, u, "Mine Alone", nil, core.Current, 0)
	o, ou := secondUser(t, c, st, "mika", false)
	if err := st.SaveEntry(&core.Entry{UserID: ou.ID, MediaID: e.MediaID, Status: core.Current}); err != nil {
		t.Fatal(err)
	}
	c.do("POST", "/entry/"+itoa(e.ID)+"/comments", url.Values{"body": {"This episode was great"}, "episode": {"3"}})
	c.do("POST", "/entry/"+itoa(mine.ID)+"/comments", url.Values{"body": {"Nobody else has this"}})
	first, private := st.Comments(e.MediaID)[0], st.Comments(mine.MediaID)[0]

	o.do("POST", "/comments/"+itoa(first.ID)+"/reply", url.Values{"body": {"IKR!"}})
	cs := st.Comments(e.MediaID)
	if len(cs) != 2 || cs[1].ParentID != first.ID || cs[1].UserID != ou.ID || cs[1].Episode != 3 {
		t.Fatalf("reply not kept as one: %+v", cs)
	}
	if ns := st.Notifications(u.ID, 0, 10); len(ns) == 0 || ns[0].Kind != "reply" {
		t.Fatalf("no notice of the reply: %+v", ns)
	}
	// an answer to an answer stays in the thread
	c.do("POST", "/comments/"+itoa(cs[1].ID)+"/reply", url.Values{"body": {"<b>Right</b>"}, "spoiler": {"on"}})
	if cs = st.Comments(e.MediaID); len(cs) != 3 || cs[2].ParentID != first.ID || !cs[2].Spoiler {
		t.Fatalf("answer to an answer: %+v", cs)
	}
	for _, p := range []string{"/comments", "/entry/" + itoa(e.ID)} {
		if b := c.do("GET", p, nil).Body.String(); !strings.Contains(b, "IKR!") || strings.Contains(b, "<b>Right</b>") {
			t.Errorf("%s: the reply is missing, or its text isn't escaped", p)
		}
	}
	// a title that isn't in your library: neither seen nor answered
	if b := o.do("GET", "/comments", nil).Body.String(); strings.Contains(b, "Nobody else has this") || !strings.Contains(b, "This episode was great") {
		t.Error("the page should hold the comments of your own titles only")
	}
	if w := o.do("POST", "/comments/"+itoa(private.ID)+"/reply", url.Values{"body": {"hi"}}); w.Code != 404 || len(st.Comments(mine.MediaID)) != 1 {
		t.Errorf("answered a title they don't have: %d", w.Code)
	}
	// deleting: not someone else's; your own goes with its answers
	o.do("POST", "/comments/"+itoa(first.ID)+"/delete", url.Values{})
	if len(st.Comments(e.MediaID)) != 3 {
		t.Fatal("deleted someone else's comment")
	}
	c.do("POST", "/comments/"+itoa(first.ID)+"/delete", url.Values{})
	if n := len(st.Comments(e.MediaID)); n != 0 {
		t.Fatalf("%d comments left behind", n)
	}
}

func TestCommentsPageFilters(t *testing.T) {
	c, st, u := newClient(t)
	a := addTitle(t, st, u, "Alpha", nil, core.Current, 0)
	b := addTitle(t, st, u, "Beta", nil, core.Current, 0)
	addTitle(t, st, u, "Quiet One", nil, core.Current, 0)
	c.do("POST", "/entry/"+itoa(a.ID)+"/comments", url.Values{"body": {"first words"}})
	c.do("POST", "/entry/"+itoa(b.ID)+"/comments", url.Values{"body": {"second words"}})
	for path, want := range map[string][3]bool{
		"/comments":              {true, true, false},
		"/comments?q=first":      {true, false, false},
		"/comments?q=beta":       {false, true, false},
		"/comments?show=markers": {false, false, false},
		"/comments?who=others":   {false, false, false},
		"/comments?type=movie":   {false, false, false},
		"/comments?page=99":      {true, true, false},
	} {
		body := c.do("GET", path, nil).Body.String()
		for i, title := range []string{">Alpha</a>", ">Beta</a>", ">Quiet One</a>"} {
			if strings.Contains(body, title) != want[i] {
				t.Errorf("%s: %s shown = %v", path, title, !want[i])
			}
		}
	}
}

func TestProfilePages(t *testing.T) {
	c, st, u := newClient(t)
	addTitle(t, st, u, "Seen", []string{"Drama"}, core.Completed, 80)
	c.do("POST", "/profile", url.Values{"display_name": {"Tess"}, "bio": {"Hello there"}, "website": {"https://example.org"}})
	b := c.do("GET", "/profile", nil).Body.String()
	for _, x := range []string{"Tess", "Hello there", `href="/profile/edit"`, "Seen", "Drama"} {
		if !strings.Contains(b, x) {
			t.Errorf("profile lacks %q", x)
		}
	}
	if strings.Contains(b, `name="bio"`) {
		t.Error("the form belongs on the edit page")
	}
	if !strings.Contains(c.do("GET", "/profile/edit", nil).Body.String(), `name="bio"`) {
		t.Error("no form on the edit page")
	}
	c.do("POST", "/profile", url.Values{"website": {"javascript:alert(1)"}, "bio": {"changed"}})
	if x, _ := st.GetUser(u.ID); x.Profile.Website != "https://example.org" || x.Profile.Bio != "Hello there" {
		t.Errorf("a bad address was accepted: %+v", x.Profile)
	}
}

// Titles are only listed when the scores differ by the gap asked for.
func TestTasteGap(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title string, score, site float64) {
		e := addTitle(t, st, u, title, nil, core.Completed, score)
		m, _ := st.GetMedia(e.MediaID)
		m.Ratings = map[string]core.Rating{"AniList": {Score: site, Count: 100}}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
	}
	add("Close Call", 70, 80)
	add("Far Apart", 50, 80)
	taste := func() string {
		_, b, _ := strings.Cut(c.do("GET", "/stats", nil).Body.String(), `id="taste"`)
		b, _, _ = strings.Cut(b, "Badges")
		return b
	}
	if b := taste(); strings.Contains(b, "Close Call") || !strings.Contains(b, "Far Apart") {
		t.Error("a difference of 1 is too small by default")
	}
	c.do("POST", "/settings/taste-gap", url.Values{"gap": {"1"}})
	if !strings.Contains(taste(), "Close Call") {
		t.Error("a gap of 1 should list it")
	}
}

// Discs are only for admins and the people they allow.
func TestDiscPermission(t *testing.T) {
	c, st, _ := newClient(t)
	o, ou := secondUser(t, c, st, "mika", false)
	if w := o.do("GET", "/disc", nil); w.Code == 200 {
		t.Fatal("open to everyone")
	}
	if w := o.do("POST", "/admin/users/"+itoa(ou.ID), url.Values{"action": {"disc"}}); w.Code < 400 {
		t.Fatalf("allowed themselves: %d", w.Code)
	}
	c.do("POST", "/admin/users/"+itoa(ou.ID), url.Values{"action": {"disc"}})
	if w := o.do("GET", "/disc", nil); w.Code != 200 {
		t.Fatalf("allowed, but %d", w.Code)
	}
	c.do("POST", "/admin/users/"+itoa(ou.ID), url.Values{"action": {"disc"}})
	if w := o.do("GET", "/disc", nil); w.Code == 200 {
		t.Fatal("still allowed")
	}
}

func TestGameStoresDiskAndTimes(t *testing.T) {
	c, st, u := newClient(t)
	dir := filepath.Join(t.TempDir(), "Undertale")
	_ = os.MkdirAll(dir, 0o750)
	_ = os.WriteFile(filepath.Join(dir, "game.bin"), make([]byte, 3<<20), 0o600)
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {filepath.Dir(dir)}, "root_type": {"game"}})
	here := addGame(t, st, u, &core.Media{Title: "Undertale"}, "GOG", dir)
	away := addGame(t, st, u, &core.Media{Title: "Portal 2"}, "Steam", "")
	if b := c.do("GET", "/entry/"+itoa(here.ID)+"/disk", nil).Body.String(); !strings.Contains(b, "3 MB") && !strings.Contains(b, "3.0 MB") && !strings.Contains(b, "3145728") {
		t.Errorf("disk space: %s", b)
	}
	has := func(path, title string) bool {
		return strings.Contains(c.do("GET", path, nil).Body.String(), "/entry/"+title)
	}
	if !has("/library/game?installed=1", itoa(here.ID)) || has("/library/game?installed=1", itoa(away.ID)) {
		t.Error("the Installed filter is wrong")
	}
	if has("/library/game?store=multi", itoa(away.ID)) {
		t.Error("one store isn't two")
	}
	c.do("POST", "/entry/"+itoa(away.ID)+"/inventory", url.Values{"format": {"GOG"}, "quantity": {"1"}})
	if !has("/library/game?store=multi", itoa(away.ID)) {
		t.Error("two stores aren't found")
	}
	if b := c.do("GET", "/entry/"+itoa(away.ID), nil).Body.String(); !strings.Contains(b, "You own this on Steam and GOG") {
		t.Error("no warning on the game's page")
	}
	c.do("POST", "/entry/"+itoa(away.ID)+"/beat", url.Values{"main": {"8.5"}})
	if x := st.UserBeatTimes(u.ID, away.MediaID); x.Main != 510 {
		t.Errorf("time to beat: %+v", x)
	}
}
