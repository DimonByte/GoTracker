package web_test

import (
	"fmt"
	"gotracker/internal/core"
	"net/url"
	"strings"
	"testing"
)

// Characters & People lists the cast and crew of your titles, and their
// pages stay inside GoTracker.
func TestPeoplePages(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "People Show", Genres: []string{"Drama"},
		Cast:  []core.Person{{Name: "Voice Person", Character: "Hero Kun", Image: "https://example.com/char.jpg", ActorImage: "https://example.com/va.jpg"}},
		Staff: []core.Person{{Name: "Direct Or", Role: "Director"}}}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	list := c.do("GET", "/people?kind=all", nil).Body.String()
	for _, want := range []string{"Voice Person", "Hero Kun", "Direct Or"} {
		if !strings.Contains(list, want) {
			t.Fatalf("%q missing from /people", want)
		}
	}
	if body := c.do("GET", "/people?kind=character&q=hero", nil).Body.String(); !strings.Contains(body, "Hero Kun") || strings.Contains(body, "Direct Or") {
		t.Fatal("character filter")
	}
	page := c.do("GET", "/people/view?kind=character&name=Hero+Kun", nil).Body.String()
	for _, want := range []string{"People Show", "Voice Person", "/search?q=Hero%20Kun", "duckduckgo.com", "Drama"} {
		if !strings.Contains(page, want) {
			t.Fatalf("%q missing from the character page", want)
		}
	}
	entry := c.do("GET", "/entry/"+itoa(e.ID), nil).Body.String()
	if !strings.Contains(entry, "/people/view?kind=character&amp;name=Hero%20Kun") {
		i := strings.Index(entry, "people/view")
		t.Fatalf("the entry page doesn't link the character to its page: %q", entry[max(0, i-20):min(len(entry), i+120)])
	}
}

// Studio links on the Studios page and entry pages keep spaces as spaces
// (a "+" was escaped again, so "Kyoto Animation" found nothing).
func TestStudioLinksWithSpaces(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Studio Show", Studios: []string{"Kyoto Animation"}}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	page := c.do("GET", "/studios", nil).Body.String()
	if !strings.Contains(page, "/library/all?studio=Kyoto%20Animation") {
		t.Fatal("studio link")
	}
	if body := c.do("GET", "/library/all?studio=Kyoto%20Animation", nil).Body.String(); !strings.Contains(body, "Studio Show") {
		t.Fatal("the studio's titles aren't listed")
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

// Characters & People starts on characters, pages, and filters by library.
func TestPeoplePaging(t *testing.T) {
	c, st, u := newClient(t)
	var cast []core.Person
	for i := 0; i < 30; i++ {
		cast = append(cast, core.Person{Name: "Actor " + itoa(int64(i)), Character: "Char " + itoa(int64(i))})
	}
	m := &core.Media{Type: core.Anime, Title: "Big Cast", Cast: cast}
	_ = st.SaveMedia(m)
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current})
	body := c.do("GET", "/people?per=24", nil).Body.String()
	if !strings.Contains(body, "Char 1") || strings.Contains(body, `class="people-tile k-person"`) {
		t.Fatal("the default view isn't characters")
	}
	if !strings.Contains(body, "Page 1 of 2") {
		t.Fatal("no pager")
	}
	if b := c.do("GET", "/people?per=24&page=2", nil).Body.String(); !strings.Contains(b, "Page 2 of 2") {
		t.Fatal("page 2")
	}
	if b := c.do("GET", "/people?kind=character&type=movie", nil).Body.String(); strings.Contains(b, "Char 1") {
		t.Fatal("the library filter let an anime character through")
	}
	// the entry page sends cast names to their page, not to a search
	_ = st.SaveMedia(m)
	e, _, _ := st.ListEntries(core.EntryFilter{UserID: u.ID})
	if b := c.do("GET", "/entry/"+itoa(e[0].ID)+"?tab=cast", nil).Body.String(); !strings.Contains(b, "/people/view?kind=character&amp;name=Char") {
		t.Fatal("cast links don't go to the character page")
	}
}

// Characters & People and Studios can be narrowed to titles with a tag or
// genre, from Filters or by typing "#tag" in the search box.
func TestPeopleAndStudiosTagSearch(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title, genre, studio, char string, own []string) {
		m := &core.Media{Type: core.Anime, Title: title, Genres: []string{genre}, Studios: []string{studio}, Cast: []core.Person{{Name: char + " VA", Character: char}}}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, Tags: own}); err != nil {
			t.Fatal(err)
		}
	}
	add("Cosy Show", "Slice of Life", "Kyoto Ani", "Yui", []string{"Comfort"})
	add("Battle Show", "Action", "Trigger Inc", "Ryuko", nil)
	for _, tc := range []struct{ url, want, not string }{
		{"/people?kind=character&tag=Slice", "Yui", "Ryuko"},
		{"/people?kind=character&q=%23comfort", "Yui", "Ryuko"},
		{"/people?kind=character&tag=Action", "Ryuko", "Yui"},
		{"/studios?tag=Slice", "Kyoto Ani", "Trigger Inc"},
		{"/studios?q=%23Action", "Trigger Inc", "Kyoto Ani"},
	} {
		w := c.do("GET", tc.url, nil)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, tc.want) || strings.Contains(body, tc.not) {
			t.Errorf("%s: code %d, has %q=%v, has %q=%v", tc.url, w.Code, tc.want, strings.Contains(body, tc.want), tc.not, strings.Contains(body, tc.not))
		}
	}
}

// Starring a character also stars the same character in your other titles
// of the series, and not a namesake in an unrelated show.
func TestFavouriteCharacterAcrossSeries(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title, char, va string) int64 {
		m := &core.Media{Type: core.Anime, Title: title, Cast: []core.Person{{Name: va, Character: char}}}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Completed}); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	show := add("Violet Evergarden", "Violet Evergarden", "Yui Ishikawa")
	film := add("Violet Evergarden: Eternity and the Auto Memory Doll", "Violet Evergarden", "Someone Else")
	other := add("Unrelated Show", "Violet Evergarden", "Different Person")
	c.do("POST", "/people/favorite", url.Values{"kind": {"character"}, "name": {"Violet Evergarden"}, "media": {fmt.Sprint(show)}})
	keys := st.FavPeopleKeys(u.ID)
	if !keys[core.FavKey("character", "Violet Evergarden", film)] {
		t.Error("the film's Violet should be starred too")
	}
	if keys[core.FavKey("character", "Violet Evergarden", other)] {
		t.Error("a namesake in an unrelated show shouldn't be starred")
	}
	// un-starring takes both away
	c.do("POST", "/people/favorite", url.Values{"kind": {"character"}, "name": {"Violet Evergarden"}, "media": {fmt.Sprint(show)}})
	if len(st.FavPeopleKeys(u.ID)) != 0 {
		t.Error("un-starring should remove the series' copies too")
	}
}
