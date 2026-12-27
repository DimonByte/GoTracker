package web_test

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// asked records the sites GoTracker contacts; none of them is really reached.
type asked struct {
	mu    sync.Mutex
	hosts []string
}

func (a *asked) RoundTrip(r *http.Request) (*http.Response, error) {
	a.mu.Lock()
	a.hosts = append(a.hosts, r.URL.Host)
	a.mu.Unlock()
	return &http.Response{StatusCode: 404, Status: "404 Not Found", Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
}

func (a *asked) take() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.hosts
	a.hosts = nil
	return out
}

func recordRequests(t *testing.T) *asked {
	a, was := &asked{}, meta.HTTP.Transport
	meta.HTTP.Transport = a
	t.Cleanup(func() { meta.HTTP.Transport = was })
	return a
}

func lookupTitle(t *testing.T, st *core.Store, u *core.User, m *core.Media) string {
	t.Helper()
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	return "/entry/" + itoa(e.ID)
}

func siteKeys(t *testing.T, st *core.Store) []string {
	t.Helper()
	var keys []string
	for _, p := range meta.NewRegistry(st.GetSetting).All() {
		keys = append(keys, p.Key())
	}
	for _, x := range meta.ExtraSources() {
		keys = append(keys, x.Key)
	}
	return keys
}

// Every page and action that looks something up by itself asks nobody while
// the sites are off, whether an admin or the person turned them off.
func TestSitesThatAreOffAreNeverAsked(t *testing.T) {
	c, st, u := newClient(t)
	keys := siteKeys(t, st)
	_ = st.SetSetting("tmdb_api_key", "k")
	set := u.Settings
	set.TrailerSearch = "sites"
	_ = st.SaveUserSettings(u.ID, set)
	ids := func(s string) []core.ExternalID {
		return []core.ExternalID{{Provider: "anilist", ID: s}, {Provider: "mal", ID: s}, {Provider: "kitsu", ID: s}, {Provider: "tmdb", ID: s}, {Provider: "imdb", ID: "tt" + s}}
	}
	anime := lookupTitle(t, st, u, &core.Media{Type: core.Anime, Title: "Off anime", Studios: []string{"Studio Off"}, IDs: ids("901"), Cast: []core.Person{{Name: "A", Character: "B"}}})
	film := lookupTitle(t, st, u, &core.Media{Type: core.Movie, Title: "Off film", IDs: ids("902")})
	show := lookupTitle(t, st, u, &core.Media{Type: core.TV, Title: "Off show", IDs: ids("903")})
	run := func(why string) {
		t.Helper()
		rec := recordRequests(t)
		for _, p := range []string{anime, anime + "/cast", anime + "/sources/themes", film, film + "/sources/watch", film + "/sources/collection",
			show, show + "/sources/watch", anime + "/seasons", show + "/seasons", "/seasonal", "/radar", "/tv" + anime} {
			c.do("GET", p, nil)
		}
		for _, p := range []string{anime, film, show} {
			c.do("POST", p+"/refresh", url.Values{})
		}
		c.do("POST", "/follow", url.Values{"kind": {"person"}, "name": {"Someone " + why}})
		c.do("POST", "/scan", url.Values{"code": {"9780441172719"}})
		time.Sleep(400 * time.Millisecond) // the ones made in the background
		if h := rec.take(); len(h) > 0 {
			t.Errorf("%s, but these were asked: %v", why, h)
		}
	}
	for _, k := range keys {
		_ = st.SetSetting("provider_disabled_"+k, "1")
	}
	run("off for the server")
	off := map[string]bool{}
	for _, k := range keys {
		_ = st.SetSetting("provider_disabled_"+k, "0")
		off[k] = true
	}
	set.ProviderOff = off
	_ = st.SaveUserSettings(u.ID, set)
	run("off for the person")
}

// AnimeThemes has a switch, and so has each lookup.
func TestLookupSwitches(t *testing.T) {
	c, st, u := newClient(t)
	rec := recordRequests(t)
	at := lookupTitle(t, st, u, &core.Media{Type: core.Anime, Title: "Themed", IDs: []core.ExternalID{{Provider: "mal", ID: "77001"}}})
	page := c.do("GET", "/data", nil).Body.String()
	for _, w := range []string{`id="lookups"`, `name="on_animethemes" checked`, `name="enabled_animethemes" checked`, `name="on_ratings"`, `name="on_logos"`} {
		if !strings.Contains(page, w) {
			t.Errorf("Other lookups: %q is missing", w)
		}
	}
	c.do("GET", at+"/sources/themes", nil)
	if h := rec.take(); len(h) != 1 || !strings.Contains(h[0], "animethemes") {
		t.Fatalf("AnimeThemes is on: asked %v", h)
	}
	// off for me only: the server's switches stay
	all := url.Values{"server": {"1"}}
	for _, k := range []string{"ratings", "shikimori", "arm", "animethemes", "voices", "episode_pictures", "watch", "collection", "logos", "radar"} {
		all.Set("on_"+k, "on")
		all.Set("enabled_"+k, "on")
	}
	mine := url.Values{}
	for k, v := range all {
		mine[k] = v
	}
	mine.Del("on_animethemes")
	mine.Del("on_voices")
	c.do("POST", "/settings/lookups", mine)
	u2, _ := st.GetUser(u.ID)
	if !u2.Settings.ProviderOff["animethemes"] || !u2.Settings.ProviderOff["look_voices"] || u2.Settings.ProviderOff["arm"] || st.GetSetting("provider_disabled_animethemes") == "1" {
		t.Fatalf("saved %v", u2.Settings.ProviderOff)
	}
	c.do("GET", at+"/sources/themes", nil)
	if h := rec.take(); len(h) != 0 {
		t.Fatalf("AnimeThemes is off: asked %v", h)
	}
	// saving My metadata doesn't turn them back on
	c.do("POST", "/settings/providers", url.Values{"on_anilist": {"on"}})
	if u2, _ = st.GetUser(u.ID); !u2.Settings.ProviderOff["animethemes"] || !u2.Settings.ProviderOff["look_voices"] || u2.Settings.ProviderOff["anilist"] || !u2.Settings.ProviderOff["kitsu"] {
		t.Fatalf("after My metadata: %v", u2.Settings.ProviderOff)
	}
	// off for everyone, then on again only with the terms agreed to
	server := url.Values{}
	for k, v := range all {
		server[k] = v
	}
	server.Del("enabled_animethemes")
	server.Del("enabled_ratings")
	c.do("POST", "/settings/lookups", server)
	if st.GetSetting("provider_disabled_animethemes") != "1" || st.GetSetting("enrich_ratings") != "0" {
		t.Fatal("not off for the server")
	}
	c.do("POST", "/settings/lookups", all)
	if st.GetSetting("provider_disabled_animethemes") != "1" || st.GetSetting("enrich_ratings") != "1" {
		t.Fatal("AnimeThemes came on without its terms, or ratings didn't")
	}
	all.Set("agree_animethemes", "1")
	c.do("POST", "/settings/lookups", all)
	if st.GetSetting("provider_disabled_animethemes") != "0" {
		t.Fatal("still off after agreeing")
	}
	// someone who isn't an admin can't change the server's
	_, _ = st.CreateUser("plain", "password123", false)
	pu, _ := st.GetUserByName("plain")
	tok, _ := st.CreateSession(pu.ID, "test")
	p := &tclient{t: t, srv: c.srv, tok: tok}
	p.csrf = csrfIn(t, p)
	p.do("POST", "/settings/lookups", url.Values{"server": {"1"}})
	if st.GetSetting("provider_disabled_animethemes") != "0" || st.GetSetting("enrich_ratings") != "1" {
		t.Fatal("a plain account changed the server's switches")
	}
}

// Shows and Movies under Anime: off until chosen; anime with one episode that
// isn't a film is only under Anime.
func TestAnimeShowsAndMovies(t *testing.T) {
	c, st, u := newClient(t)
	for _, m := range []*core.Media{
		{Type: core.Anime, Title: "Long Series", Format: "TV", TotalUnits: 24},
		{Type: core.Anime, Title: "Airing Series", Format: "TV"},
		{Type: core.Anime, Title: "Big Film", Format: "MOVIE", TotalUnits: 1},
		{Type: core.Anime, Title: "Lone Special", Format: "Special", TotalUnits: 1},
		{Type: core.Movie, Title: "Live Film", Format: "Movie", TotalUnits: 1}} {
		lookupTitle(t, st, u, m)
	}
	const link = `href="/library/anime?kind=shows"`
	if strings.Contains(c.do("GET", "/", nil).Body.String(), link) {
		t.Fatal("the buttons are there before they were chosen")
	}
	set := u.Settings
	set.AnimeSplit = true
	_ = st.SaveUserSettings(u.ID, set)
	check := func(path string, want []string, not ...string) string {
		t.Helper()
		b := c.do("GET", path, nil).Body.String()
		grid := b[strings.Index(b, `data-lib-part="results"`):]
		for _, w := range want {
			if !strings.Contains(grid, w) {
				t.Errorf("%s: no %q", path, w)
			}
		}
		for _, w := range not {
			if strings.Contains(grid, w) {
				t.Errorf("%s: %q is there", path, w)
			}
		}
		return b
	}
	b := check("/library/anime?kind=shows", []string{"Long Series", "Airing Series"}, "Big Film", "Lone Special", "Live Film")
	if !strings.Contains(b, link) || !strings.Contains(b, "Anime shows") || !strings.Contains(b, `name="kind" value="shows"`) || strings.Count(b, "nav-sub active") != 1 {
		t.Error("the Shows page: button, heading, filter form or selection")
	}
	check("/library/anime?kind=movies", []string{"Big Film"}, "Long Series", "Lone Special", "Live Film")
	check("/library/anime", []string{"Long Series", "Airing Series", "Big Film", "Lone Special"}, "Live Film")
	check("/library/anime?kind=nonsense", []string{"Lone Special"})
	if n := st.StatusCounts(u.ID, core.Anime, core.AnimeShows)["all"]; n != 2 {
		t.Errorf("%d shows counted", n)
	}
}

// Folders typed by an admin are full paths without "..", and the picture
// strips are deleted by name only.
func TestFolderPathsAreChecked(t *testing.T) {
	c, st, _ := newClient(t)
	base := t.TempDir()
	for _, bad := range []string{"relative", base + `/../up`, base + `/a..b`} {
		c.do("POST", "/admin/folders", url.Values{"images_dir": {bad}, "cache_dir_default": {"on"}})
		c.do("POST", "/admin/https", url.Values{"https": {"own"}, "cert": {bad}, "key": {bad}})
		if st.GetSetting("images_dir") != "" {
			t.Fatalf("%q was accepted", bad)
		}
	}
	strips := filepath.Join(st.CacheDir(), "strips")
	outside := filepath.Join(st.CacheDir(), "keep")
	for _, d := range []string{filepath.Join(strips, "abc"), outside} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"", ".", "..", "../keep", `..\keep`, "abc"} {
		c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"strips"}, "id": {id}})
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("a folder outside the strips was deleted")
	}
	if _, err := os.Stat(strips); err != nil {
		t.Error("the whole strips folder was deleted")
	}
	if _, err := os.Stat(filepath.Join(strips, "abc")); err == nil {
		t.Error("the strip is still there")
	}
}

func csrfIn(t *testing.T, c *tclient) string {
	t.Helper()
	_, rest, ok := strings.Cut(c.do("GET", "/", nil).Body.String(), `data-csrf="`)
	if !ok {
		t.Fatal("no CSRF token")
	}
	tok, _, _ := strings.Cut(rest, `"`)
	return tok
}
