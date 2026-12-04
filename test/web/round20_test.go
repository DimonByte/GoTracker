package web_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// The first-time setup page renders, saves preferences and the admin's
// keys (empty boxes keep what's saved), and remembers it was finished.
func TestWelcomePage(t *testing.T) {
	c, st, u := newClient(t)
	body := c.do("GET", "/welcome", nil).Body.String()
	for _, want := range []string{`id="step-prefs"`, `id="step-meta"`, `id="step-import"`, `name="media_roots"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("%q missing from /welcome", want)
		}
	}
	c.do("POST", "/welcome", url.Values{"step": {"prefs"}, "rating_system": {"10"}, "region": {"gb"}, "types": {"anime", "movie"}})
	got, _ := st.GetUser(u.ID)
	if got.Settings.Region != "GB" || !got.Settings.TypeHidden(core.Game) || got.Settings.TypeHidden(core.Anime) {
		t.Fatalf("prefs: region %q hidden %v", got.Settings.Region, got.Settings.HiddenTypes)
	}
	_ = st.SetSetting("tmdb_api_key", "keep-me")
	c.do("POST", "/welcome", url.Values{"step": {"keys"}, "tmdb_api_key": {""}, "youtube_api_key": {"yt-key"}})
	if st.GetSetting("tmdb_api_key") != "keep-me" || st.GetSetting("youtube_api_key") != "yt-key" {
		t.Fatal("keys step overwrote a saved key or missed a new one")
	}
	c.do("POST", "/welcome", url.Values{"step": {"done"}})
	if st.GetSetting("welcome_done:"+itoa(u.ID)) != "1" {
		t.Fatal("not marked done")
	}
}

// The top bar's activity icon has something to ask.
func TestActivityJSON(t *testing.T) {
	c, _, _ := newClient(t)
	var j map[string]any
	if err := json.Unmarshal(c.do("GET", "/activity.json", nil).Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	if _, ok := j["busy"]; !ok {
		t.Fatalf("activity.json: %v", j)
	}
}

// Characters can be found by the titles they're in, edited, and hidden.
func TestPeopleSearchEditHide(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Bloom Into You",
		Cast: []core.Person{{Name: "Some Actor", Character: "Yuu Koito", Image: "https://example.com/yuu.jpg"}}}
	_ = st.SaveMedia(m)
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current})
	if body := c.do("GET", "/people?kind=character&q=bloom+into", nil).Body.String(); !strings.Contains(body, "Yuu Koito") {
		t.Fatal("searching a title doesn't find its characters")
	}
	c.do("POST", "/people/edit", url.Values{"kind": {"character"}, "name": {"Yuu Koito"}, "native": {"小糸侑"}, "about": {"Edited about text"}})
	page := c.do("GET", "/people/view?kind=character&name=Yuu+Koito", nil).Body.String()
	if !strings.Contains(page, "小糸侑") || !strings.Contains(page, "Edited about text") {
		t.Fatal("edit not shown on the character page")
	}
	// a drawn character without a separate actor picture: the actor's page
	// must not show the character's face
	if va := c.do("GET", "/people/view?kind=person&name=Some+Actor", nil).Body.String(); strings.Contains(va, "example.com/yuu.jpg") {
		t.Fatal("voice actor page shows the character's picture")
	}
	c.do("POST", "/people/hide", url.Values{"kind": {"character"}, "name": {"Yuu Koito"}})
	if body := c.do("GET", "/people?kind=character", nil).Body.String(); strings.Contains(body, "Yuu Koito") {
		t.Fatal("hidden character still listed")
	}
	if body := c.do("GET", "/people?kind=character&hidden=1", nil).Body.String(); !strings.Contains(body, "Yuu Koito") {
		t.Fatal("hidden character not under Removed")
	}
	c.do("POST", "/people/hide", url.Values{"kind": {"character"}, "name": {"Yuu Koito"}, "action": {"show"}})
	if body := c.do("GET", "/people?kind=character", nil).Body.String(); !strings.Contains(body, "Yuu Koito") {
		t.Fatal("shown again but not listed")
	}
}

// Admin → Storage: a part opens to its biggest items, which can be cleared one by one.
func TestStorageDetailAndClear(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Movie, Title: "Big Cast", Description: strings.Repeat("words ", 200),
		Cast: []core.Person{{Name: "A"}, {Name: "B"}}}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, LocalPath: `C:\Games\Among`}
	_ = st.UpdateEntry(e)
	var j struct {
		Items []struct {
			ID, Label, Clear string
		}
	}
	_ = json.Unmarshal(c.do("GET", "/admin/storage/detail?key=meta", nil).Body.Bytes(), &j)
	if len(j.Items) == 0 || j.Items[0].Label != "Big Cast" {
		t.Fatalf("meta detail: %+v", j.Items)
	}
	c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"meta"}, "id": {itoa(m.ID)}})
	if got, _ := st.GetMedia(m.ID); got.Description != "" || got.Title != "Big Cast" {
		t.Fatal("trim didn't clear only the description")
	}
	c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"people"}, "id": {itoa(m.ID)}})
	if got, _ := st.GetMedia(m.ID); len(got.Cast) != 0 {
		t.Fatal("cast not cleared")
	}
	c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"local"}, "id": {`C:\Games\Among`}})
	if got, _ := st.GetEntry(u.ID, e.ID); got.LocalPath != "" {
		t.Fatal("local file not unlinked")
	}
	if code := c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"cache"}, "id": {`..\x`}}).Code; code != 400 {
		t.Fatalf("path in a file name: %d", code)
	}
}

// How the entry page video starts.
func TestEntryVideoStartMode(t *testing.T) {
	for _, tc := range []struct {
		in   core.UserSettings
		want string
	}{
		{core.UserSettings{}, ""},
		{core.UserSettings{EntryVideoStarts: "local"}, "local"},
		{core.UserSettings{EntryVideoStarts: "click"}, "click"},
		{core.UserSettings{EntryVideoClick: true}, "click"},
		{core.UserSettings{EntryVideoStarts: "auto"}, ""},
	} {
		if got := tc.in.EntryVideoStartMode(); got != tc.want {
			t.Fatalf("%q/%v: %q want %q", tc.in.EntryVideoStarts, tc.in.EntryVideoClick, got, tc.want)
		}
	}
}

// Cast cells: both names are links with their own search button.
func TestCastCellLinks(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Cast Cells",
		Cast: []core.Person{{Name: "Voice Person", Character: "Hero Kun", Image: "https://example.com/c.jpg"}}}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	body := c.do("GET", "/entry/"+itoa(e.ID), nil).Body.String()
	for _, want := range []string{"kind=character&amp;name=Hero", "kind=person&amp;name=Voice", `data-find-name="Hero Kun"`, `data-find-name="Voice Person"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("%q missing from the cast cell", want)
		}
	}
	if !strings.Contains(c.do("GET", "/", nil).Body.String(), "anim-nav-slide") {
		t.Fatal("sidebar slide not on by default")
	}
}
