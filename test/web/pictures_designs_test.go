package web_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// A picture found by name shows wherever that person or character has none, and
// a character's stays with the title it was found for.
func TestPicturesOfPeople(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title string) *core.Media {
		m := &core.Media{Type: core.Anime, Title: title, Cast: []core.Person{{Name: "Voice " + title, Character: "Yamada"}}}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := add("First")
	const pic, va = "https://s4.anilist.co/file/yamada.png", "https://s4.anilist.co/file/va.png"
	for k, p := range map[string]string{core.PersonPictureKey("character", "Yamada", m.ID): pic, core.PersonPictureKey("person", " voice first", 0): va,
		core.PersonPictureKey("character", "Yamada", m.ID+500): "https://s4.anilist.co/file/other.png"} {
		if err := st.SetPersonPicture(k, core.PersonPicture{URL: p, Source: "AniList", CheckedAt: core.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	list := c.do("GET", "/people?kind=all", nil).Body.String()
	for _, w := range []string{"yamada.png", "va.png"} {
		if !strings.Contains(list, w) {
			t.Errorf("%s isn't on the page", w)
		}
	}
	if strings.Contains(list, "other.png") {
		t.Error("another title's Yamada")
	}
	// with online services off nothing is queued, and strangers are never looked up
	old := meta.Offline()
	meta.SetOffline(true)
	defer meta.SetOffline(old)
	var got struct {
		Pics map[string]string
		Wait bool
	}
	b := c.do("GET", "/people/pictures?p="+url.QueryEscape("character|Yamada")+"&p="+url.QueryEscape("person|My Neighbour"), nil).Body.Bytes()
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	if len(got.Pics) != 1 || !strings.Contains(got.Pics["character|Yamada"], "yamada.png") || got.Wait {
		t.Errorf("pictures: %s", b)
	}
}

// A site that is off for the whole server shows as off, and saving the page
// keeps the person's own choice for when it is back.
func TestLockedSwitchShowsOff(t *testing.T) {
	c, st, u := newClient(t)
	_ = st.SetSetting("provider_disabled_anilist", "1")
	body := c.do("GET", "/data", nil).Body.String()
	_, box, ok := strings.Cut(body, `name="on_anilist" `)
	box, _, _ = strings.Cut(box, ">")
	if !ok || strings.HasPrefix(box, "checked") || !strings.Contains(box, "disabled") {
		t.Errorf("AniList's switch: %q", box)
	}
	c.do("POST", "/settings/providers", url.Values{})
	if us, _ := st.GetUser(u.ID); us.Settings.ProviderOff["anilist"] {
		t.Error("saving the page turned AniList off for the person too")
	}
}

// Workbench: an entry opens on its overview; a library without progress still
// says so at the top; a picked tag has one of its titles' pictures behind it.
func TestWorkbenchPages(t *testing.T) {
	c, st, u := newClient(t)
	u.Settings.EntryDesign, u.Settings.LibraryDesign, u.Settings.TagDesign = "b", "b", ""
	if err := st.SaveUserSettings(u.ID, u.Settings); err != nil {
		t.Fatal(err)
	}
	add := func(m *core.Media) *core.Entry {
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
		if err := st.UpdateEntry(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := add(&core.Media{Type: core.Book, Title: "Quiet Book", Genres: []string{"Calm"}, BackdropURL: "https://example.com/calm.jpg"})
	add(&core.Media{Type: core.Book, Title: "Loud Book", Genres: []string{"Loud"}, BackdropURL: "https://example.com/loud.jpg", IsAdult: true})
	if b := c.do("GET", "/entry/"+itoa(e.ID), nil).Body.String(); strings.Contains(b, "data-first") {
		t.Error("the entry page opens on another tab than the overview")
	}
	head := c.do("GET", "/library/book", nil).Body.String()
	_, head, _ = strings.Cut(head, `data-lib-part="count"`)
	head, _, _ = strings.Cut(head, "</p>")
	for _, w := range []string{"<b>0</b> pages", "<b>0.0</b> days", "<b>0</b> reread"} {
		if !strings.Contains(head, w) {
			t.Errorf("the top of Books should have %q: %s", w, head)
		}
	}
	art := func(tag string) string {
		_, b, _ := strings.Cut(c.do("GET", "/tags?kind=genre&name="+tag, nil).Body.String(), `class="td-art"`)
		b, _, _ = strings.Cut(b, "</div>")
		return b
	}
	if a := art("Calm"); !strings.Contains(a, "calm.jpg") {
		t.Errorf("nothing behind the picked tag: %q", a)
	}
	if a := art("Loud"); a != "" {
		t.Errorf("an 18+ title's picture is behind the page: %q", a)
	}
}
