package web_test

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// ASS styles and override tags keep their colour, bold and italics in WebVTT.
func TestStyledASS(t *testing.T) {
	ass := "[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline\n" +
		"Style: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0\n" +
		"Style: Sign,Arial,20,&H000000FF,&H000000FF,&H00000000,&H00000000,-1,0,0\n\n" +
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:02.00,Sign,,0,0,0,,Danger <here>\n" +
		"Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Plain {\\c&H00FF00&}green{\\r} again\n"
	vtt := AssToVTT(ass)
	for _, want := range []string{"<c.gt-ff0000><b>Danger &lt;here&gt;</b></c>", "Plain <c.gt-00ff00>green</c> again"} {
		if !strings.Contains(vtt, want) {
			t.Fatalf("missing %q in\n%s", want, vtt)
		}
	}
}

// SRT font colours become WebVTT classes; white and other font tags go.
func TestStyledSRT(t *testing.T) {
	got := SrtStyled("1\n00:00:01.000 --> 00:00:02.000\n<font color=\"#00ff00\">Hi</font> <font face=\"Arial\">there</font> <font color=white>x</font>{\\an8}\n")
	if !strings.Contains(got, "<c.gt-00ff00>Hi</c> there x\n") || strings.Contains(got, "font") || strings.Contains(got, "an8") {
		t.Fatalf("srt: %q", got)
	}
}

// Each user's screenshots are in their own folder, and nobody else can open
// them or see them listed.
func TestScreenshotsArePrivate(t *testing.T) {
	c, st, u := newClient(t)
	if got := core.UserFolder(u); got != "users/rounder" {
		t.Fatalf("folder %q", got)
	}
	if got := core.UserFolder(&core.User{ID: 7, Username: "Zero Two"}); got != "users/ZeroTwo-7" {
		t.Fatalf("folder for a name with a space: %q", got)
	}
	rel := core.UserFolder(u) + "/screenshots/2026-12/u-test.jpg"
	p := filepath.Join(st.DataDir, filepath.FromSlash(rel))
	_ = os.MkdirAll(filepath.Dir(p), 0o750)
	if err := os.WriteFile(p, []byte("\xff\xd8\xff\xe0 not really a jpeg but fine for serving"), 0o600); err != nil {
		t.Fatal(err)
	}
	sh := &core.Shot{UserID: u.ID, At: -1, Image: rel, Title: "Secret shot"}
	if err := st.SaveShot(sh); err != nil {
		t.Fatal(err)
	}
	img := fmt.Sprintf("/shots/%d/image", sh.ID)
	if code := c.do("GET", img, nil).Code; code != 200 {
		t.Fatalf("owner can't open their screenshot: %d", code)
	}
	if body := c.do("GET", "/screenshots", nil).Body.String(); !strings.Contains(body, "Secret shot") || !strings.Contains(body, img) {
		t.Fatal("screenshot not listed for its owner")
	}
	// someone else
	u2, _ := st.CreateUser("other", "password123", false)
	tok, _ := st.CreateSession(u2.ID, "test")
	c2 := &tclient{t: t, srv: c.srv, tok: tok}
	if code := c2.do("GET", img, nil).Code; code != 404 {
		t.Fatalf("another user opened the screenshot: %d", code)
	}
	if body := c2.do("GET", "/screenshots", nil).Body.String(); strings.Contains(body, "Secret shot") {
		t.Fatal("another user sees the screenshot listed")
	}
	// deleting removes the file too
	if err := st.DeleteShot(u.ID, sh.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("picture left behind after deleting")
	}
}

// A marker saved from the player shows in the entry's Markers tab.
func TestMarkerOnEntry(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Marked Show"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	c.do("POST", "/shots", url.Values{"entry": {itoa(e.ID)}, "at": {"75.5"}, "marker": {"1"}, "title": {"Best fight"}, "file": {"ep1.mkv"}})
	body := c.do("GET", "/entry/"+itoa(e.ID), nil).Body.String()
	if !strings.Contains(body, "Best fight") || !strings.Contains(body, "Markers <em>1</em>") || !strings.Contains(body, "1:16") {
		t.Fatal("marker missing from the entry page")
	}
}

// "Sources (n/m downloaded · k issues)" counts what a title of its type should have.
func TestMetaCounts(t *testing.T) {
	m := &core.Media{Type: core.Book, Title: "Bare", Description: "Something", Genres: []string{"Drama"}, Year: 2001}
	have, total := m.MetaCounts()
	if total == 0 || have != total-len(m.MissingFields()) {
		t.Fatalf("have %d of %d, missing %v", have, total, m.MissingFields())
	}
}

// Library and status names, and messages, follow the interface language.
func TestTranslatedLabels(t *testing.T) {
	c, st, u := newClient(t)
	LoadLocales("")
	if got := TText("de", "Movies"); got != "Filme" {
		t.Fatalf("de Movies = %q", got)
	}
	if got := TText("de", "My own name"); got != "My own name" {
		t.Fatalf("untranslated text changed: %q", got)
	}
	u.Settings.Language = "fr"
	_ = st.SaveUserSettings(u.ID, u.Settings)
	if body := c.do("GET", "/?ok=Saved", nil).Body.String(); !strings.Contains(body, "Films") || !strings.Contains(body, "Enregistré") {
		t.Fatal("sidebar / message not in French")
	}
}

// A custom library can use exactly the metadata sites chosen for it.
func TestCustomLibrarySources(t *testing.T) {
	core.SetCustomLibraries([]core.CustomLibrary{{Key: "c-all-books", Name: "All Books", Like: core.Book, Sources: []string{"googlebooks"}}})
	defer core.SetCustomLibraries(nil)
	if got := core.MediaType("c-all-books").Sources(); len(got) != 1 || got[0] != "googlebooks" {
		t.Fatalf("sources %v", got)
	}
	if got := core.MediaType(core.Book).Sources(); len(got) != 0 {
		t.Fatalf("built-in library got sources %v", got)
	}
}

// The new pages open.
func TestRound18Pages(t *testing.T) {
	c, _, _ := newClient(t)
	for _, p := range []string{"/screenshots", "/screenshots?view=film&only=markers", "/studios", "/library/all?hidden=1", "/calendar", "/library/anime/art.json", "/stats", "/settings", "/admin"} {
		if code := c.do("GET", p, nil).Code; code != 200 {
			t.Errorf("%s: %d", p, code)
		}
	}
}
