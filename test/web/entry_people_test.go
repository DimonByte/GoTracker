package web_test

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
)

type webFunc func(*http.Request) (*http.Response, error)

func (f webFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonReply(r *http.Request, body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

// The whole staff and the theme songs are asked for once; the page says how
// many more there are and gives them in parts.
func TestEveryoneInATitle(t *testing.T) {
	c, st, u := newClient(t)
	asked := map[string]int{}
	useWeb(t, webFunc(func(r *http.Request) (*http.Response, error) {
		asked[r.URL.Host]++
		switch r.URL.Host {
		case "graphql.anilist.co":
			var edges []string
			for i := range 25 {
				edges = append(edges, fmt.Sprintf(`{"role":"Animation","node":{"name":{"full":"Staff %02d"}}}`, i))
			}
			return jsonReply(r, `{"data":{"Media":{"type":"ANIME","countryOfOrigin":"JP",
				"s0":{"pageInfo":{"hasNextPage":true},"edges":[`+strings.Join(edges, ",")+`]},
				"s1":{"pageInfo":{"hasNextPage":false},"edges":[{"role":"Editing","node":{"name":{"full":"Last One"}}}]},
				"c0":{"pageInfo":{"hasNextPage":false},"edges":[{"role":"MAIN","node":{"name":{"full":"Hero"}},"voiceActors":[{"languageV2":"Japanese","name":{"full":"Actor"}}]},
					{"role":"BACKGROUND","node":{"name":{"full":"Passer-by"}},"voiceActors":[]}]}}}}`), nil
		case "graphql.animethemes.moe":
			return jsonReply(r, `{"data":{"findAnimeByExternalSite":[{"slug":"x","animethemes":[{"type":"OP","sequence":1,"song":{"title":{"romaji":"The Song"}},"animethemeentries":[]}]}]}}`), nil
		}
		return nil, fmt.Errorf("nothing at %s", r.URL.Host)
	}))
	m := &core.Media{Type: core.Anime, Title: "Crowded", Staff: []core.Person{{Name: "Staff 00", Role: "Animation"}}, Cast: []core.Person{{Name: "Actor", Character: "Hero", Role: "Main", ActorImage: "/img/x.jpg"}}}
	m.AddID("anilist", "5", "")
	m.SetSource("staff", "AniList", "")
	path := lookupTitle(t, st, u, m)
	page := html.UnescapeString(c.do("GET", path, nil).Body.String())
	for _, w := range []string{"+10 more staff", "Load 10 more", "Passer-by", "Staff 15"} {
		if !strings.Contains(page, w) {
			t.Errorf("%q isn't on the page", w)
		}
	}
	if strings.Contains(page, "Last One") {
		t.Error("everyone is shown at once")
	}
	part := c.do("GET", path+"/staff?from=16&n=10", nil).Body.String()
	if !strings.Contains(part, "Last One") || strings.Contains(part, "Staff 15") || strings.Contains(part, "more staff") || strings.Contains(part, "<h2>") {
		t.Errorf("the next part is wrong: %s", part)
	}
	for range 3 {
		c.do("GET", path, nil)
		if b := c.do("GET", path+"/sources/themes", nil).Body.String(); !strings.Contains(b, "The Song") {
			t.Errorf("theme songs: %s", b)
		}
	}
	if asked["graphql.anilist.co"] != 1 || asked["graphql.animethemes.moe"] != 1 {
		t.Errorf("asked more than once: %v", asked)
	}
	if _, at, ok := st.MediaLookup(m.ID, core.LookupThemes); !ok || at.IsZero() {
		t.Error("the theme songs aren't kept in the database")
	}

	// how many show at first is a setting
	set := u.Settings
	set.StaffShown = 3
	if err := st.SaveUserSettings(u.ID, set); err != nil {
		t.Fatal(err)
	}
	if p := c.do("GET", path, nil).Body.String(); !strings.Contains(html.UnescapeString(p), "+23 more staff") {
		t.Error("the limit isn't used")
	}
	for _, q := range []string{"from=-5&n=-1", "from=99999&n=99999", "from=x&n=y"} {
		if w := c.do("GET", path+"/staff?"+q, nil); w.Code != 200 {
			t.Errorf("%s: %d", q, w.Code)
		}
	}
	if w := c.do("GET", "/entry/9999/staff", nil); w.Code == 200 {
		t.Error("someone else's entry")
	}
}

// Opening a video again doesn't lose the spot it was left at.
func TestSpotIsKept(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Movie, Title: "Halfway"}
	lookupTitle(t, st, u, m)
	e, err := st.GetEntryByMedia(u.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	save := func(pos string) float64 {
		c.do("POST", "/play/pos", url.Values{"entry": {itoa(e.ID)}, "file": {"a.mp4"}, "pos": {pos}, "dur": {"600"}, "device": {"d"}})
		p, _ := st.PlayPosFor(u.ID, e.ID, "a.mp4")
		return p.Pos
	}
	for _, x := range []struct {
		pos  string
		want float64
	}{{"12", 12}, {"300", 300}, {"0", 300}, {"29", 300}, {"45", 45}, {"590", 590}, {"2", 2}} {
		if got := save(x.pos); got != x.want {
			t.Errorf("after %s: %v, want %v", x.pos, got, x.want)
		}
	}
}

// Seasons get tabs with the next episode's open, and the rest isn't drawn.
func TestEpisodeTabs(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.TV, Title: "Seasons", TotalUnits: 20}
	path := lookupTitle(t, st, u, m)
	e, err := st.GetEntryByMedia(u.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	var eps []core.Episode
	for i := range 20 {
		eps = append(eps, core.Episode{Abs: i + 1, Season: i/10 + 1, Number: i%10 + 1, Title: fmt.Sprintf("Part %d <b>", i+1), Synopsis: "What happens.", Runtime: 30, Aired: "2020-01-01"})
	}
	eps[19].Aired = "2999-01-01"
	if err := st.SaveMediaEpisodes(m.ID, eps); err != nil {
		t.Fatal(err)
	}
	e.Progress = 12
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	b := c.do("GET", path+"/episodes", nil).Body.String()
	for _, w := range []string{"12 of 20 watched", `class="on" data-ep-tab="s2"`, `data-ep-progress="13"`, `data-ep-progress="11"`, "Mark episode 12 as not watched", "Part 13 &lt;b&gt;", "What happens."} {
		if !strings.Contains(b, w) {
			t.Errorf("%q is missing", w)
		}
	}
	if n := strings.Count(b, " hidden>"); n != 11 { // season 1, and "No episodes match"
		t.Errorf("%d hidden", n)
	}
	if strings.Contains(b, "Part 13 <b>") {
		t.Error("a title isn't escaped")
	}
}
