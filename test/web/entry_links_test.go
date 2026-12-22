package web_test

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
)

// The Play button takes a link; anything that isn't a web page is refused.
func TestWatchLink(t *testing.T) {
	c, st, u := newClient(t)
	e := addTitle(t, st, u, "Linked", nil, core.Planned, 0)
	at := fmt.Sprintf("/entry/%d", e.ID)
	if b := c.do("GET", at, nil).Body.String(); !strings.Contains(b, "Add a link") {
		t.Fatal("no Add a link button without files")
	}
	for _, bad := range []string{"javascript:alert(1)", "javascript://x.com/%0aalert(1)", "file:///c:/x", "https://me:pw@site.com/", "nonsense"} {
		c.do("POST", at+"/watch-link", url.Values{"url": {bad}})
		if st.WatchLinkOf(e.ID) != nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
	for in, site := range map[string]string{"www.netflix.com/title/80182123": "Netflix", "https://play.max.com/show/1": "Max", "https://example.org/a": "example.org", "https://www.amazon.co.uk/dp/1": "Prime Video"} {
		c.do("POST", at+"/watch-link", url.Values{"url": {in}})
		if l := st.WatchLinkOf(e.ID); l == nil || l.Site != site || !strings.HasPrefix(l.URL, "https://") {
			t.Fatalf("%s: %+v", in, l)
		}
	}
	c.do("POST", at+"/watch-link", url.Values{"url": {"https://www.netflix.com/title/1"}})
	if b := c.do("GET", at, nil).Body.String(); !strings.Contains(b, "Watch on Netflix") {
		t.Fatal("the link isn't on the button")
	}
	c.do("POST", at+"/watch-link", url.Values{"remove": {"1"}})
	if st.WatchLinkOf(e.ID) != nil {
		t.Fatal("not removed")
	}
}

// A change to the franchise shows on both titles' pages and can be undone.
func TestFranchiseEdits(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title string, year int) *core.Entry {
		m := &core.Media{Type: core.Anime, Title: title, Year: year}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
		if err := st.SaveEntry(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	a, b, other := add("Harbour: First", 2010), add("Harbour: Second", 2015), add("Unrelated Name", 2012)
	section := func(e *core.Entry) string {
		s := c.do("GET", fmt.Sprintf("/entry/%d", e.ID), nil).Body.String()
		i := strings.Index(s, `id="franchise"`)
		if i < 0 {
			return ""
		}
		s = s[i:]
		return s[:strings.Index(s, "<dialog")]
	}
	save := func(e *core.Entry, key, place string) {
		c.do("POST", fmt.Sprintf("/entry/%d/franchise", e.ID), url.Values{"key": {key}, "place": {place}})
	}
	key := func(e *core.Entry) string { return fmt.Sprintf("e:%d", e.ID) }
	if s := section(a); !strings.Contains(s, ">After<") || !strings.Contains(s, "names start the same way") {
		t.Fatal("the later title should come after, with how it was worked out")
	}
	save(a, key(b), "before")
	if !strings.Contains(section(a), ">Before<") || !strings.Contains(section(b), ">After<") {
		t.Fatal("the move should show on both pages, the other way round")
	}
	save(a, key(b), "hide")
	if strings.Contains(section(a), "Harbour: Second") || strings.Contains(section(b), "Harbour: First</b>") && strings.Contains(section(b), ">Before<") {
		t.Fatal("taken out, but still there")
	}
	if section(a) == "" {
		t.Fatal("the section must stay, so the change can be undone")
	}
	save(a, key(b), "auto")
	save(a, key(other), "beside")
	if s := section(a); !strings.Contains(s, ">After<") || !strings.Contains(s, "Unrelated Name") {
		t.Fatal("going back to automatic or adding a title failed")
	}
	save(a, "e:99999", "before")
	if _, ok := st.FranchiseEdits(a.ID)["e:99999"]; ok {
		t.Fatal("a title that isn't yours was accepted")
	}
}

// The header shows three tags even when only one is your own.
func TestThreeTopTags(t *testing.T) {
	c, st, u := newClient(t)
	e := addTitle(t, st, u, "Tagged", []string{"Drama", "Fantasy", "Slice of Life"}, core.Planned, 0)
	e.Tags = []string{"Comfort"}
	if err := st.SaveEntry(e); err != nil {
		t.Fatal(err)
	}
	s := c.do("GET", fmt.Sprintf("/entry/%d", e.ID), nil).Body.String()
	s = s[strings.Index(s, `class="top-tags"`):]
	s = s[:strings.Index(s, "tag-more")]
	for _, w := range []string{"Comfort", "Drama", "Fantasy"} {
		if !strings.Contains(s, w) {
			t.Fatalf("%s isn't in the header", w)
		}
	}
}

// Cached files go once they outlive the time chosen; "forever" keeps them.
func TestCacheLife(t *testing.T) {
	c, st, _ := newClient(t)
	frames, strip := filepath.Join(st.CacheDir(), "frames"), filepath.Join(st.CacheDir(), "strips", "abc")
	for _, d := range []string{frames, strip} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-40 * 24 * time.Hour)
	put := func(p string, at time.Time) string {
		if err := os.WriteFile(p, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, at, at)
		return p
	}
	oldFrame, newFrame := put(filepath.Join(frames, "a.jpg"), old), put(filepath.Join(frames, "b.jpg"), time.Now())
	put(filepath.Join(strip, "strips.json"), old)
	there := func(p string) bool { _, err := os.Stat(p); return err == nil }
	c.do("POST", "/admin/cache/life", url.Values{"life_frames": {"0"}, "life_strips": {"60"}})
	if !there(oldFrame) || !there(strip) {
		t.Fatal("removed too early")
	}
	c.do("POST", "/admin/cache/life", url.Values{"life_frames": {"30"}, "life_strips": {"30"}})
	if there(oldFrame) || there(strip) || !there(newFrame) {
		t.Fatal("the old ones should be gone and the new one kept")
	}
}
