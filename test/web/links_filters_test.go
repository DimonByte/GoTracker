package web_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
)

func TestSeasonAndCountryFilters(t *testing.T) {
	_, st, u := newClient(t)
	add := func(title, season, released, country string) {
		e := addTitle(t, st, u, title, nil, core.Planned, 0)
		if _, err := st.DB.Exec(`UPDATE media SET extra=json_object('season',?), release_date=?, country=? WHERE id=?`, season, released, country, e.MediaID); err != nil {
			t.Fatal(err)
		}
	}
	add("SiteSays", "Spring 2019", "2019-03-30", "JP")
	add("DateSays", "", "2019-06-01", "Japan, United States")
	add("LaterOne", "", "2019-07-01", "USA")
	add("NoFacts", "", "2019", "")
	names := func(f core.EntryFilter) string {
		f.UserID, f.Sort = u.ID, "title"
		es, _, err := st.ListEntries(f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range es {
			out = append(out, e.Media.Title)
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		f    core.EntryFilter
		want string
	}{
		{core.EntryFilter{Season: "Spring 2019"}, "DateSays SiteSays"},
		{core.EntryFilter{Season: "summer 2019"}, "LaterOne"},
		{core.EntryFilter{Season: "Autumn 2019"}, ""},
		{core.EntryFilter{Season: "nonsense"}, ""},
		{core.EntryFilter{Country: "Japan"}, "DateSays SiteSays"},
		{core.EntryFilter{Country: "jp"}, "DateSays SiteSays"},
		{core.EntryFilter{Country: "United States"}, "DateSays LaterOne"},
		{core.EntryFilter{Country: "%"}, ""},
	} {
		if got := names(c.f); got != c.want {
			t.Errorf("%+v %+v: got %q, want %q", c.f.Season, c.f.Country, got, c.want)
		}
	}
	if s := core.SeasonOf(&core.Media{Type: core.Anime, ReleaseDate: "2020-10-02"}); s != "Fall 2020" {
		t.Errorf("season from the date: %q", s)
	}
}

// Details link to the filtered library, which names the filter and drops it again.
func TestDetailsFilterTheLibrary(t *testing.T) {
	c, st, u := newClient(t)
	e := addTitle(t, st, u, "Linked", nil, core.Planned, 0)
	other := addTitle(t, st, u, "Elsewhere", nil, core.Planned, 0)
	if _, err := st.DB.Exec(`UPDATE media SET type='anime', extra='{"season":"Spring 2019"}', country='JP', age_rating='PG-13', age_min=13 WHERE id=?`, e.MediaID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`UPDATE media SET type='anime', country='FR', age_min=18 WHERE id=?`, other.MediaID); err != nil {
		t.Fatal(err)
	}
	page := c.do("GET", fmt.Sprintf("/entry/%d", e.ID), nil).Body.String()
	for _, l := range []string{"season=Spring%202019", "age_only=13", "country=Japan"} {
		if !strings.Contains(page, "/library/anime?"+l) {
			t.Errorf("no link with %s", l)
		}
		b := c.do("GET", "/library/anime?"+l, nil).Body.String()
		if !strings.Contains(b, fmt.Sprintf("/entry/%d\"", e.ID)) || strings.Contains(b, fmt.Sprintf("/entry/%d\"", other.ID)) || !strings.Contains(b, `class="picked"`) {
			t.Errorf("%s doesn't filter the library", l)
		}
	}
}

func TestSearchEngineSetting(t *testing.T) {
	c, st, u := newClient(t)
	e := addTitle(t, st, u, "Find me & more", nil, core.Planned, 0)
	at := fmt.Sprintf("/entry/%d", e.ID)
	if b := c.do("GET", at, nil).Body.String(); !strings.Contains(b, "https://www.google.com/search?q=Find&#43;me&#43;%26&#43;more") && !strings.Contains(b, "https://www.google.com/search?q=Find+me+%26+more") {
		t.Fatal("Google isn't the default, or the title isn't escaped")
	}
	u.Settings.SearchEngine = "brave"
	if err := st.SaveUserSettings(u.ID, u.Settings); err != nil {
		t.Fatal(err)
	}
	b := c.do("GET", at, nil).Body.String()
	if !strings.Contains(b, "https://search.brave.com/search?q=Find") || !strings.Contains(b, `value="web:brave"`) {
		t.Fatal("the chosen engine isn't used")
	}
}

// With files, the link is its own button with Change and Remove in it.
func TestLinkButtonBesideFiles(t *testing.T) {
	c, st, u := newClient(t)
	e := addTitle(t, st, u, "Both", nil, core.Planned, 0)
	at := fmt.Sprintf("/entry/%d", e.ID)
	c.do("POST", at+"/watch-link", url.Values{"url": {"https://www.netflix.com/title/1"}})
	if b := c.do("GET", at, nil).Body.String(); !strings.Contains(b, `form="linkRemove"`) || !strings.Contains(b, `id="linkRemove"`) {
		t.Fatal("no Remove on the link button")
	}
}
