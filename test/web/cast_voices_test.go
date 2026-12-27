package web_test

import (
	"strings"
	"testing"

	"gotracker/internal/core"
)

// The cast has a tab per language, the one the title was made in first, and
// the people pages know who speaks what.
func TestCastByLanguage(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Tongues", Country: "JP", Cast: []core.Person{
		{Name: "Aiko Voice", Character: "Hero Kun", Role: "Main", Image: "https://example.com/hero.jpg", ActorImage: "https://example.com/aiko.jpg"},
		{Name: "Only Dubbed", Image: "https://example.com/od.jpg", Role: "Supporting"}},
		Voices: []core.Voice{
			{Character: "Hero Kun", Lang: "Japanese", Name: "Aiko Voice"},
			{Character: "Hero Kun", Lang: "English", Name: "Ann <b>Dub</b>", Image: "https://example.com/ann.jpg"},
			{Character: "Only Dubbed", Lang: "English", Name: "Bob Dub"}}}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	at := "/entry/" + itoa(e.ID)
	has := func(path string, want []string, not ...string) {
		t.Helper()
		body := c.do("GET", path, nil).Body.String()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: %q is missing", path, w)
			}
		}
		for _, w := range not {
			if strings.Contains(body, w) {
				t.Errorf("%s: %q shouldn't be there", path, w)
			}
		}
	}
	has(at, []string{`data-cast-lang="Japanese" class="on"`, `data-cast-lang="English" class=""`, "Aiko Voice", "Only Dubbed"}, "Bob Dub")
	has(at+"/cast?lang=English", []string{`data-cast-lang="English" class="on"`, "Ann &lt;b&gt;Dub", "Bob Dub", "Hero Kun"}, "Aiko Voice", "<b>Dub")
	has(at+"/cast?lang=Nonsense", []string{`data-cast-lang="Japanese" class="on"`})
	has("/people?kind=person&lang=English", []string{"Bob Dub"}, "Aiko Voice")
	has("/people?kind=character&lang=Japanese", []string{"Hero Kun"}, "Only Dubbed")
	// a character's picture beside each title, a link of its own
	has("/people/view?kind=person&name=Aiko+Voice", []string{"Tongues", `kind=character&amp;name=Hero%20Kun&amp;from=` + itoa(e.ID), "hero.jpg"})
	has("/people/view?kind=character&name=Only+Dubbed", []string{"English", "Bob Dub"})
	has("/library/all?person=Bob+Dub", []string{"Tongues"})

	// saving the title without asking a site keeps them
	m2, _ := st.GetMedia(m.ID)
	_ = st.SaveMedia(m2)
	if v, asked := st.MediaVoices(m.ID); !asked || len(v) != 3 {
		t.Fatalf("voice actors lost: %v %v", v, asked)
	}
}

// Someone else's entry gives no cast.
func TestCastNeedsTheEntry(t *testing.T) {
	c, _, _ := newClient(t)
	if w := c.do("GET", "/entry/9999/cast", nil); w.Code == 200 {
		t.Fatalf("status %d", w.Code)
	}
}
