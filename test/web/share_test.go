package web_test

import (
	"encoding/json"
	"regexp"
	"testing"

	"gotracker/internal/core"
)

// Share a list: the page holds what the chosen list shows and nothing private,
// and a title can't break out of the data it is in.
func TestShareList(t *testing.T) {
	c, st, u := newClient(t)
	add := func(user int64, title string, s core.Status, adult bool) {
		t.Helper()
		m := &core.Media{Type: core.Anime, Title: title, Year: 2024, TotalUnits: 12, IsAdult: adult}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		score := 85.0
		if err := st.SaveEntry(&core.Entry{UserID: user, MediaID: m.ID, Status: s, Score: &score, Notes: "my private note", Tags: []string{"private-tag"}}); err != nil {
			t.Fatal(err)
		}
	}
	evil := `</script><script>alert(1)</script>`
	add(u.ID, "Harbour Lights", core.Completed, false)
	add(u.ID, evil, core.Completed, false)
	add(u.ID, "Paper Moons", core.Dropped, false)
	add(u.ID, "Late Night", core.Completed, true)
	bob, _ := st.CreateUser("bob", "bob-pass-12", false)
	add(bob.ID, "Private Reel", core.Completed, false)
	set := u.Settings
	set.ShowAdult = true
	if err := st.SaveUserSettings(u.ID, set); err != nil {
		t.Fatal(err)
	}
	type item struct {
		T string
		A bool
	}
	re := regexp.MustCompile(`(?s)id="shareData">(.*?)</script>`)
	get := func(path string) map[string]item {
		t.Helper()
		w := c.do("GET", path, nil)
		m := re.FindStringSubmatch(w.Body.String())
		if w.Code != 200 || m == nil {
			t.Fatalf("%s: status %d, or no data", path, w.Code)
		}
		if regexp.MustCompile(`private note|private-tag|Private Reel`).MatchString(w.Body.String()) {
			t.Errorf("%s shows something private", path)
		}
		var list []item
		if err := json.Unmarshal([]byte(m[1]), &list); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		out := map[string]item{}
		for _, x := range list {
			out[x.T] = x
		}
		return out
	}
	for _, p := range []string{"/library/anime/share?status=completed", "/library/all/share?status=completed&page=9&per=25"} {
		got := get(p)
		if len(got) != 3 || got["Harbour Lights"].T == "" || got[evil].T == "" || !got["Late Night"].A || got["Harbour Lights"].A {
			t.Errorf("%s: %+v", p, got)
		}
	}
	if got := get("/library/anime/share?status=dropped"); len(got) != 1 || got["Paper Moons"].T == "" {
		t.Errorf("dropped: %+v", got)
	}
	if got := get("/library/anime/share?status=all&q=harbour"); len(got) != 1 {
		t.Errorf("the search should come along: %+v", got)
	}
	if code := c.do("GET", "/library/nonsense/share", nil).Code; code != 404 {
		t.Errorf("a library that doesn't exist: %d", code)
	}
	if x, _ := st.GetUser(u.ID); x.Settings.PerPage == "25" {
		t.Error("opening the share page changed the library's settings")
	}
}
