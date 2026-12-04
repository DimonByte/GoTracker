package web_test

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// A trailer link pasted on the entry page is kept apart from the metadata
// sites' one, used by the entry page player, and can be set back.
func TestCustomTrailerLink(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Trailer Test"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
	_ = st.UpdateEntry(e)
	id := itoa(e.ID)
	if code := c.do("POST", "/entry/"+id+"/trailer", url.Values{"url": {"not a link"}}).Code; code >= 500 {
		t.Fatalf("bad link: %d", code)
	}
	c.do("POST", "/entry/"+id+"/trailer", url.Values{"url": {"https://youtu.be/dQw4w9WgXcQ?t=5"}})
	got, _ := st.GetMedia(m.ID)
	if got.Extra["trailer_custom"] != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" {
		t.Fatalf("saved %q", got.Extra["trailer_custom"])
	}
	var j map[string]any
	_ = json.Unmarshal(c.do("GET", "/entry/"+id+"/video.json?load=1", nil).Body.Bytes(), &j)
	if j["kind"] != "youtube" || j["src"] != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" {
		t.Fatalf("video.json: %v", j)
	}
	body := c.do("GET", "/entry/"+id, nil).Body.String()
	if !strings.Contains(body, `data-trailer-src="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"`) || !strings.Contains(body, "data-trailer-load") {
		t.Fatal("entry page doesn't offer to load the chosen trailer")
	}
	c.do("POST", "/entry/"+id+"/trailer", url.Values{"action": {"none"}})
	j = nil
	_ = json.Unmarshal(c.do("GET", "/entry/"+id+"/video.json?load=1", nil).Body.Bytes(), &j)
	if j["kind"] != nil {
		t.Fatalf("“no video” still gives one: %v", j)
	}
	c.do("POST", "/entry/"+id+"/trailer", url.Values{"action": {"auto"}})
	if got, _ := st.GetMedia(m.ID); got.Extra["trailer_custom"] != "" {
		t.Fatalf("not reset: %q", got.Extra["trailer_custom"])
	}
	c.do("POST", "/entry/"+id+"/trailer", url.Values{"url": {"https://www.nicovideo.jp/watch/sm9"}})
	if got, _ := st.GetMedia(m.ID); got.Extra["trailer_custom"] != "https://embed.nicovideo.jp/watch/sm9" {
		t.Fatalf("niconico: %q", got.Extra["trailer_custom"])
	}
}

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

// Admin → Storage measures the parts and clears only what's ticked.
func TestStorageTab(t *testing.T) {
	c, st, _ := newClient(t)
	m := &core.Media{Type: core.TV, Title: "Stored", Cast: []core.Person{{Name: "Someone", Character: "Role"}}}
	_ = st.SaveMedia(m)
	cache := filepath.Join(st.DataDir, "cache", "ab")
	_ = os.MkdirAll(cache, 0o750)
	_ = os.WriteFile(filepath.Join(cache, "x-abc.jpg"), []byte("12345"), 0o600)
	var j struct {
		Parts []struct {
			Key   string
			Bytes int64
			Clear string
		}
	}
	_ = json.Unmarshal(c.do("GET", "/admin/storage.json?fresh=1", nil).Body.Bytes(), &j)
	got := map[string]int64{}
	for _, p := range j.Parts {
		got[p.Key] = p.Bytes
	}
	if got["people"] == 0 || got["cache"] != 5 || got["meta"] == 0 {
		t.Fatalf("storage parts: %v", got)
	}
	c.do("POST", "/admin/storage/clear", url.Values{"clear": {"cache"}})
	if _, err := os.Stat(filepath.Join(cache, "x-abc.jpg")); !os.IsNotExist(err) {
		t.Fatal("cache not cleared")
	}
	if mm, _ := st.GetMedia(m.ID); len(mm.Cast) != 1 {
		t.Fatal("cast cleared without being ticked")
	}
	c.do("POST", "/admin/storage/clear", url.Values{"clear": {"people"}})
	if mm, _ := st.GetMedia(m.ID); len(mm.Cast) != 0 {
		t.Fatal("cast not cleared")
	}
	// the Database tab no longer has the image clean-up buttons
	admin := c.do("GET", "/admin", nil).Body.String()
	if !strings.Contains(admin, `id="storage"`) || strings.Contains(admin, "Clear image cache (") {
		t.Fatal("admin storage / database tabs")
	}
}

// "Clear unreachable" keeps folders that exist but hold nothing playable
// (an installed game's folder).
func TestClearUnreachableKeepsGameFolders(t *testing.T) {
	c, st, u := newClient(t)
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "game.exe"), []byte("x"), 0o600)
	m := &core.Media{Type: core.Game, Title: "Installed"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, LocalPath: dir}
	_ = st.UpdateEntry(e)
	gone := &core.Media{Type: core.Movie, Title: "Gone"}
	_ = st.SaveMedia(gone)
	e2 := &core.Entry{UserID: u.ID, MediaID: gone.ID, Status: core.Planned, LocalPath: filepath.Join(dir, "missing")}
	_ = st.UpdateEntry(e2)
	if body := c.do("GET", "/local", nil).Body.String(); !strings.Contains(body, "game folder") {
		t.Fatal("game folder not labelled")
	}
	c.do("POST", "/local/clear", url.Values{"mode": {"unreachable"}})
	if got, _ := st.GetEntry(u.ID, e.ID); got.LocalPath != dir {
		t.Fatal("the game folder was unlinked")
	}
	if got, _ := st.GetEntry(u.ID, e2.ID); got.LocalPath != "" {
		t.Fatal("the missing folder stayed linked")
	}
}

// The bell's answer counts new errors on their own.
func TestBellErrorCount(t *testing.T) {
	c, st, u := newClient(t)
	_, _ = st.AddNotification(u.ID, core.Notification{Kind: "error", Title: "Broke"}, "a")
	_, _ = st.AddNotification(u.ID, core.Notification{Kind: "sync", Title: "Synced"}, "b")
	var j map[string]any
	_ = json.Unmarshal(c.do("GET", "/notifications.json", nil).Body.Bytes(), &j)
	if j["errors"] != float64(1) || j["unseen"] != float64(2) {
		t.Fatalf("bell: %v", j)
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
