package web_test

import (
	"bytes"
	"fmt"
	. "gotracker/internal/web"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// TestEveryPageRenders boots the full server with rich sample data and renders
// every page. Template errors only surface at render time, so this guards against
// regressions like a page that only breaks for titles with a trailer.
func TestEveryPageRenders(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("tester", "password123", true)
	set := u.Settings
	set.EpisodeRatings = true
	set.CustomStatuses = []core.CustomStatus{{Key: "might-continue", Label: "Might Continue", Base: core.Paused, Color: "#ff8800"}}
	set.StatusLabels = map[string]string{"planned": "Planning"}
	st.SaveUserSettings(u.ID, set)

	score := 85.0
	m := &core.Media{Type: core.TV, Title: "Test Show", Description: "A show.", Year: 2020, TotalUnits: 24, Runtime: 24, TotalSeasons: 2,
		Seasons: []core.Season{{Number: 1, Episodes: 12}, {Number: 2, Episodes: 12}}, Genres: []string{"Drama"},
		Cast:  []core.Person{{Name: "Jane Actor", Character: "Hero", Image: "https://example.com/a.jpg", ActorImage: "https://example.com/va.jpg", First: "Jane", Last: "Actor", Native: "ジェーン"}},
		Staff: []core.Person{{Name: "Dir Ector", Role: "Director"}}, Extra: map[string]string{"trailer": "https://www.youtube.com/embed/x", "homepage": "https://example.com",
			"score_dist": `[{"s":10,"n":3},{"s":80,"n":40},{"s":100,"n":12}]`, "links": `[{"site":"Netflix","url":"https://www.netflix.com/title/1","type":"streaming"},{"site":"Twitter","url":"https://x.com/a","type":"social"}]`,
			"recs": `[{"t":"Another Show","c":"https://example.com/c.jpg","p":"anilist","id":"9","y":2020,"type":"tv"}]`, "op": "1: \"Opening\" by Band", "ed": "1: \"Ending\" by Singer"},
		AgeRating: "13+", AgeMin: 13, AvgRating: 80}
	m.SetRating("TVmaze", 80, 100, "https://tvmaze.com")
	m.AddID("imdb", "tt123", "https://www.imdb.com/title/tt123/")
	st.SaveMedia(m)
	subPrice := 12.5
	_ = st.SaveSubscription(&core.Subscription{UserID: u.ID, Name: "Netflix", Plan: "Standard", Price: &subPrice, Currency: "EUR", Every: 1, Unit: "month", Renews: core.Today(), Remind: 3, For: []core.MediaType{core.TV}})
	_ = st.SaveSubscription(&core.Subscription{UserID: u.ID, Name: "Spotify", Every: 2, Unit: "year", Renews: "2020-01-01", Ends: true, Remind: -1})
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current, Progress: 13, Score: &score, Priority: 3, Notes: "note", Tags: []string{"comfort"},
		Review: "Great show.\n\nSecond paragraph."}
	e.SubScores = map[string]float64{"Story": 90, "Visuals": 70}
	st.UpdateEntry(e)
	st.SaveMediaEpisodes(m.ID, []core.Episode{{Abs: 1, Season: 1, Number: 1, Title: "Pilot", Synopsis: "It begins.", Thumb: "https://example.com/t.jpg", Aired: "2020-01-01", Runtime: 24, Source: "TVmaze"},
		{Abs: 13, Season: 2, Number: 1, Title: "Back"}})
	st.ToggleFavPerson(core.FavPerson{UserID: u.ID, Name: "Jane Actor", Kind: "person", Role: "Actor", MediaID: m.ID})
	st.ToggleFavPerson(core.FavPerson{UserID: u.ID, Name: "Hero", Kind: "character", MediaID: m.ID})
	set.ScoreGuide = map[string]string{"8.5": "Great", "8": "Very good"}
	set.AdvancedScoring, set.AutoOverall = true, true
	set.InvTemplates = []core.InvTemplate{{Name: "Game · Bedroom", Format: "Steam", Location: "Bedroom"}}
	set.Theme = "y2k"
	st.SaveUserSettings(u.ID, set)
	st.AddActivity(core.Activity{UserID: u.ID, EntryID: e.ID, MediaID: m.ID, Day: core.Today(), Kind: "progress", Amount: 1, Detail: "12 → 13"})
	st.AddActivity(core.Activity{UserID: u.ID, EntryID: e.ID, MediaID: m.ID, Day: "2026-01-02", Kind: "status", Detail: "current"})
	st.SetEpisodeRating(u.ID, e.ID, 1, &score, "")
	price := 19.99
	inv := &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: "Blu-ray", Location: "Shelf", Price: &price, Currency: "USD"}
	st.SaveInventory(inv)
	st.AddAttachment(&core.Attachment{UserID: u.ID, EntryID: e.ID, File: "uploads/1/u-x.jpg", Kind: "photo"})
	m2 := &core.Media{Type: core.Anime, Title: "Paused Anime", TotalUnits: 12, IsAdult: true, AgeRating: "18+", AgeMin: 18}
	st.SaveMedia(m2)
	st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m2.ID, Status: core.Paused, CustomStatus: "might-continue"})
	m3 := &core.Media{Type: core.Movie, Title: "A Movie", Runtime: 120, TotalUnits: 1}
	st.SaveMedia(m3)
	st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m3.ID, Status: core.Completed, Score: &score})
	st.SaveList(&core.List{UserID: u.ID, Name: "Favs"})

	tok, _ := st.CreateSession(u.ID, "test")
	get := func(path string) (int, string) {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	pages := []string{"/", "/?customize=1", "/library/tv", "/library/tv?view=list", "/library/tv?view=mal", "/library/tv?view=detail", "/library/tv?view=wall", "/library/tv?view=large", "/library/movie?status=noscore", "/metadata?tab=scan", "/library/anime?status=paused:might-continue",
		"/library/tv?tag=comfort&score_min=5&age_max=17&priority=3&local=1", "/owned", "/local", "/favorites", "/lists", "/upcoming", "/stats", "/stats?year=2025",
		"/stats?type=tv", "/reminders", "/subscriptions", "/calendar", "/calendar?spans=0", "/library/tv?format=TV&age_only=13&person=Jane+Actor&sort=format", "/find?q=jane", "/history", fmt.Sprintf("/history?day=%s", core.Today()), "/wrapped", "/tiers", "/tiers?type=tv", "/backlog", "/backlog?type=tv", "/compare", "/compare?file=1", "/compare?with=nobody", "/search?type=tv&q=test", "/manual?type=mod",
		fmt.Sprintf("/entry/%d", e.ID), fmt.Sprintf("/entry/%d?tab=owned", e.ID), fmt.Sprintf("/entry/%d/quickedit", e.ID), fmt.Sprintf("/entry/%d/peek", e.ID),
		"/library/tv/share", "/library/all/share?status=completed", "/owned?group=place&sort=price&dir=desc", "/owned?state=overdue",
		fmt.Sprintf("/entry/%d/quickedit?status=completed", e.ID), fmt.Sprintf("/entry/%d/edit", e.ID), fmt.Sprintf("/entry/%d/enrich", e.ID),
		"/metadata", "/metadata?issue=missing-backdrop", "/errors", "/import/games", "/import/games?scan=1", "/duplicates", "/data", "/settings", "/about", "/about/licenses.txt", "/library/fanfic", "/library/theatre", "/library/course", "/library/tv?per=scroll", "/local?type=anime", "/favorites?group=1", "/favorites?group=0", "/stats?type=tv", "/calendar", "/calendar?m=2026-01&type=tv", "/music", "/upcoming?days=60", "/owned?type=tv", "/library/tv/storage", "/export/yamtrack?type=tv", "/export/csv?type=tv", "/tags", "/tags?name=Drama&kind=genre", "/tags?q=a&kind=mine", "/settings/find?q=trailer", "/admin", "/api-docs", "/profile", "/profile/edit", "/comments",
		fmt.Sprintf("/entry/%d/preview", e.ID), "/library/tv?sort=age", "/search?type=mod&q=test&all=1", fmt.Sprintf("/entry/%d/enrich?all=1", e.ID),
		fmt.Sprintf("/entry/%d?tab=episodes", e.ID), fmt.Sprintf("/entry/%d/episodes", e.ID), fmt.Sprintf("/entry/%d/seasons", e.ID), fmt.Sprintf("/entry/%d/lists.json", e.ID), "/library/all", "/library/all?q=test",
		fmt.Sprintf("/entry/%d", 999999)}
	for _, p := range pages {
		code, body := get(p)
		want := 200
		if strings.Contains(p, "999999") {
			want = 404
		}
		if code != want {
			t.Errorf("%s: status %d", p, code)
		}
		if strings.Contains(body, "template:") || strings.Contains(body, "%!") {
			t.Errorf("%s: template problem in output", p)
		}
		if strings.Contains(body, "ZgotmplZ") {
			t.Errorf("%s: a value was rejected by the template escaper (ZgotmplZ)", p)
		}
	}
	// the same pages in the language that marks what was looked up
	set.Language = pseudoLang
	st.SaveUserSettings(u.ID, set)
	skipped := map[string]string{}
	more := []string{"/disc", "/goals", "/grid", "/library/health", "/limits", "/lists/1", "/party", "/people", "/people?kind=character", "/people/view?kind=person&name=Jane+Actor", "/people/view?kind=character&name=Hero",
		"/people/peek?kind=person&name=Jane+Actor", "/playnow", "/plays", "/radar", "/rank", "/rank?type=tv", "/scan", "/schedule", "/local/added", "/local/added?show=ignored", "/screenshots", "/seasons", "/seasons?view=list", "/studios",
		"/tv", "/tv/library/tv", fmt.Sprintf("/tv/entry/%d", e.ID), "/tv/playnow", "/tv/search?q=test", "/tv/recommendations", "/watch-orders", "/welcome", "/welcome?step=2", "/favorites/tiers", "/admin/errlog",
		fmt.Sprintf("/entry/%d/cast", e.ID), fmt.Sprintf("/entry/%d/staff", e.ID), fmt.Sprintf("/entry/%d/history", e.ID), "/tags/peek?name=Drama&kind=genre", "/cache", "/library/all?hidden=1", "/library/tv?tab=stats", "/library/tv?similar=1"}
	for _, design := range [][4]string{{}, {"a", "b", "a", "b"}, {"b", "b", "classic", "c"}} {
		set.TVShowAll = true
		set.EntryDesign, set.LibraryDesign, set.TagDesign, set.PeopleDesign = design[0], design[1], design[2], design[3]
		st.SaveUserSettings(u.ID, set)
		for _, p := range append(more, pages...) {
			if strings.Contains(p, "scan=1") {
				continue // lists the games installed on this computer
			}
			_, body := get(p)
			if strings.Contains(body, "%!") {
				t.Errorf("%s: a value is missing from a text", p)
			}
			if strings.HasPrefix(strings.TrimSpace(body), "<") {
				for _, w := range notLooked(body) {
					if skipped[w] == "" && !isData(w) {
						skipped[w] = p
					}
				}
			}
		}
	}
	for w, p := range skipped {
		t.Errorf("%s: not from the language files: %s", p, w)
	}
	if strings.Contains(logs.String(), "render") || strings.Contains(logs.String(), "template") {
		t.Errorf("render errors:\n%s", logs.String())
	}
}

// The new pages open.
func TestFeaturePagesRender(t *testing.T) {
	c, _, _ := newClient(t)
	for _, p := range []string{"/screenshots", "/screenshots?view=film&only=markers", "/studios", "/library/all?hidden=1", "/calendar", "/library/anime/art.json", "/stats", "/settings", "/admin"} {
		if code := c.do("GET", p, nil).Code; code != 200 {
			t.Errorf("%s: %d", p, code)
		}
	}
}
