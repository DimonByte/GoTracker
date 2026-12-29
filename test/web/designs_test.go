package web_test

import (
	"fmt"
	"html"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
)

func addEntry(t *testing.T, st *core.Store, userID int64, title string, tags ...string) *core.Entry {
	t.Helper()
	m := &core.Media{Type: core.Anime, Title: title, Genres: []string{"Drama"}, Studios: []string{"Tide Works"}, TotalUnits: 3, Description: "About " + title}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: userID, MediaID: m.ID, Status: core.Current, Tags: tags}
	if err := st.SaveEntry(e); err != nil {
		t.Fatal(err)
	}
	return e
}

// Settings → Appearance → Page designs: each choice is saved, a made-up one
// isn't, and every design of every page opens.
func TestPageDesigns(t *testing.T) {
	c, st, u := newClient(t)
	e := addEntry(t, st, u.ID, "Harbour Lights", "Seaside")
	settings := func(entry, library, tag string) core.UserSettings {
		c.do("POST", "/settings/appearance", url.Values{"entry_design": {entry}, "library_design": {library}, "tag_design": {tag}})
		x, err := st.GetUser(u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return x.Settings
	}
	if s := u.Settings; s.EntryDesign != "" || s.LibraryDesign != "" || s.TagDesign != "" {
		t.Errorf("a new account should start with the default designs: %q %q %q", s.EntryDesign, s.LibraryDesign, s.TagDesign)
	}
	entry, tag, studio := fmt.Sprintf("/entry/%d", e.ID), "/tags?kind=mine&name=Seaside", "/studios?name=Tide+Works"
	for _, d := range []struct {
		entry, library, tag string
		want                map[string]string // page -> something only that design has
		not                 map[string]string
	}{
		{"", "", "", map[string]string{"/tags": "tdesk", tag: "Harbour Lights", studio: "Harbour Lights"}, map[string]string{entry: "ent-a", "/library/anime": "lw-f"}},
		{"a", "b", "a", map[string]string{entry: "ent-a", "/library/anime": "lw-f", tag: "Harbour Lights", studio: "Harbour Lights"}, nil},
		{"b", "b", "classic", map[string]string{entry: "ent-b", "/library/anime": "lw-f"}, map[string]string{"/tags": "tdesk"}},
	} {
		if s := settings(d.entry, d.library, d.tag); s.EntryDesign != d.entry || s.LibraryDesign != d.library || s.TagDesign != d.tag {
			t.Fatalf("saved %q %q %q, want %+v", s.EntryDesign, s.LibraryDesign, s.TagDesign, d)
		}
		for _, p := range []string{entry, entry + "?tab=episodes", entry + "/peek", "/library/anime", "/library/anime?view=list", "/library/all", "/tags", "/tags?kind=genre&name=Drama", tag, "/studios"} {
			w := c.do("GET", p, nil)
			if b := w.Body.String(); w.Code != 200 || strings.Contains(b, "ZgotmplZ") || strings.Contains(b, "%!") {
				t.Errorf("%+v %s: status %d or a template problem", d, p, w.Code)
			}
		}
		for p, s := range d.want {
			if !strings.Contains(html.UnescapeString(c.do("GET", p, nil).Body.String()), s) {
				t.Errorf("design %q/%q/%q: %s should have %q", d.entry, d.library, d.tag, p, s)
			}
		}
		for p, s := range d.not {
			if strings.Contains(html.UnescapeString(c.do("GET", p, nil).Body.String()), s) {
				t.Errorf("design %q/%q/%q: %s shouldn't have %q", d.entry, d.library, d.tag, p, s)
			}
		}
	}
	if s := settings("c", "a", "c"); s.EntryDesign == "c" || s.LibraryDesign == "a" || s.TagDesign == "c" {
		t.Errorf("designs that don't exist were saved: %q %q %q", s.EntryDesign, s.LibraryDesign, s.TagDesign)
	}
}

// The peek beside the library, tags given from a tag's page and taken off with
// Select: only ever on the person's own titles.
func TestPeekAndTagActions(t *testing.T) {
	c, st, u := newClient(t)
	mine := addEntry(t, st, u.ID, "Paper Moons")
	bob, _ := st.CreateUser("bob", "bob-pass-12", false)
	theirs := addEntry(t, st, bob.ID, "Private Reel", "Secret")

	if code := c.do("GET", fmt.Sprintf("/entry/%d/peek", theirs.ID), nil).Code; code != 404 {
		t.Errorf("somebody else's entry: peek gave %d", code)
	}
	give := func(id int64) {
		c.do("POST", "/tags/manage", url.Values{"action": {"give"}, "name": {"Seaside"}, "title": {itoa(id)}})
	}
	give(mine.ID)
	give(mine.ID) // twice is still once
	give(theirs.ID)
	if got, _ := st.GetEntry(u.ID, mine.ID); len(got.Tags) != 1 || got.Tags[0] != "Seaside" {
		t.Errorf("tags after giving one: %v", got.Tags)
	}
	untag := func(tag string) {
		c.do("POST", "/entries/bulk", url.Values{"ids": {itoa(mine.ID) + "," + itoa(theirs.ID)}, "op": {"untag"}, "value": {tag}})
	}
	untag("seaside")
	untag("Secret")
	if got, _ := st.GetEntry(u.ID, mine.ID); len(got.Tags) != 0 {
		t.Errorf("tags after taking it off: %v", got.Tags)
	}
	if got, _ := st.GetEntry(bob.ID, theirs.ID); len(got.Tags) != 1 || got.Tags[0] != "Secret" {
		t.Errorf("somebody else's tags changed: %v", got.Tags)
	}
}

// Characters & people in each design: Classic unless another one is picked,
// everyone's page opens, and only your own titles count.
func TestPeopleDesigns(t *testing.T) {
	c, st, u := newClient(t)
	bob, _ := st.CreateUser("bob", "bob-pass-12", false)
	add := func(userID int64, title, actor, char, director string, score float64) {
		m := &core.Media{Type: core.Movie, Title: title, Year: 2024, Runtime: 100, Cast: []core.Person{{Name: actor, Character: char, Role: "Main"}, {Name: "Second Player", Character: char + " Junior"}},
			Staff: []core.Person{{Name: director, Role: "Director"}}}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveEntry(&core.Entry{UserID: userID, MediaID: m.ID, Status: core.Completed, Score: &score}); err != nil {
			t.Fatal(err)
		}
	}
	add(u.ID, "Harbour Lights", "Mara Ellwood", "Ines Carrow", "Tomas Brandt", 90)
	add(u.ID, "Paper Moons", "Mara Ellwood", "Wren", "Tomas Brandt", 70)
	add(bob.ID, "Private Reel", "Secret Actor", "Secret Part", "Tomas Brandt", 10)

	person, char := "/people/view?kind=person&name=Mara+Ellwood", "/people/view?kind=character&name=Ines+Carrow"
	pages := []string{"/people", "/people?kind=person", "/people?kind=person&sort=score", "/people?kind=person&sort=name&dir=asc", "/people?kind=all&fav=1", "/people?hidden=1&kind=all", "/people?q=nobody+at+all",
		"/people?kind=person&role=Director&min=2&type=movie", person, char, "/people/view?kind=person&name=Tomas+Brandt", "/people/view?kind=person&name=Not+Here"}
	for _, d := range []struct {
		design    string
		want, not map[string]string
	}{
		{"", map[string]string{"/people?kind=person": "people-grid", person: "person-head"}, map[string]string{"/people?kind=person": "pw-table", person: "pp-me"}},
		{"b", map[string]string{"/people?kind=person": "pw-table", person: "pp-b", char: "Played by"}, map[string]string{"/people": "cb-sheet", person: "person-head"}},
		{"c", map[string]string{"/people": "cb-sheet", "/people?kind=person": "cb-pairs", person: "The faces they've been", char: "You also know Mara Ellwood as"}, map[string]string{"/people": "pw-table", person: "person-head"}},
	} {
		c.do("POST", "/settings/appearance", url.Values{"people_design": {d.design}})
		if x, _ := st.GetUser(u.ID); x.Settings.PeopleDesign != d.design {
			t.Fatalf("saved %q, want %q", x.Settings.PeopleDesign, d.design)
		}
		for _, p := range pages {
			w := c.do("GET", p, nil)
			b := w.Body.String()
			if w.Code != 200 || strings.Contains(b, "ZgotmplZ") || strings.Contains(b, "%!") || !strings.Contains(b, "</html>") {
				t.Errorf("%q %s: status %d or a template problem", d.design, p, w.Code)
			}
			if strings.Contains(b, "Private Reel") || strings.Contains(b, "Secret Actor") || strings.Contains(b, "Secret Part") {
				t.Errorf("%q %s shows somebody else's title", d.design, p)
			}
		}
		for p, s := range d.want {
			if !strings.Contains(html.UnescapeString(c.do("GET", p, nil).Body.String()), s) {
				t.Errorf("%q: %s should have %q", d.design, p, s)
			}
		}
		for p, s := range d.not {
			if strings.Contains(html.UnescapeString(c.do("GET", p, nil).Body.String()), s) {
				t.Errorf("%q: %s shouldn't have %q", d.design, p, s)
			}
		}
		// nothing that could be done on the usual page is missing
		b := c.do("GET", person, nil).Body.String()
		for _, s := range []string{`action="/follow"`, "data-fav-person", `value="image"`, `name="about"`, `action="/people/hide"`, "/library/all?person="} {
			if !strings.Contains(b, s) {
				t.Errorf("%q: a person's page has no %s", d.design, s)
			}
		}
	}

	// the picked one beside the table: their numbers, and nobody you don't have
	b := c.do("GET", "/people/peek?kind=person&name=Mara+Ellwood", nil).Body.String()
	if !strings.Contains(b, "2 of 2 finished") || !strings.Contains(b, "<b>8</b>") && !strings.Contains(b, "<b>8.0</b>") {
		t.Errorf("the picked one: %s", b)
	}
	if code := c.do("GET", "/people/peek?kind=person&name=Secret+Actor", nil).Code; code != 404 {
		t.Errorf("somebody from another account's title: %d", code)
	}
	if b := c.do("GET", "/people/peek?kind=person&name=Mara+Ellwood&back=https://evil.example/", nil).Body.String(); strings.Contains(b, "evil.example") {
		t.Error("the way back can lead to another site")
	}
	c.do("POST", "/settings/appearance", url.Values{"people_design": {"a"}})
	if x, _ := st.GetUser(u.ID); x.Settings.PeopleDesign == "a" {
		t.Error("a design that doesn't exist was saved")
	}
}
