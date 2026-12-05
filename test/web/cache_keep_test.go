package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"gotracker/internal/core"
)

// Clearing the picture cache keeps the pictures of titles in a library (when
// that's on) and removes the rest (searches, browsing).
func TestClearCacheKeepsLibraryPictures(t *testing.T) {
	c, st, u := newClient(t)
	castURL := "https://img.example/cast.jpg"
	m := &core.Media{Type: core.Anime, Title: "In My Library", Cast: []core.Person{{Name: "VA", Character: "Hero", Image: castURL}}}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}); err != nil {
		t.Fatal(err)
	}
	write := func(p string) string {
		_ = os.MkdirAll(filepath.Dir(p), 0o750)
		if err := os.WriteFile(p, []byte("img"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	lib := write(cacheFile(st.DataDir, castURL))
	search := write(cacheFile(st.DataDir, "https://img.example/search-result.jpg"))
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }

	if w := c.do("POST", "/admin/storage/clear", url.Values{"clear": {"cache"}}); w.Code >= 400 {
		t.Fatalf("clear failed: %d", w.Code)
	}
	if !exists(lib) || exists(search) {
		t.Fatalf("with keep on (the default): library picture kept=%v, search picture kept=%v", exists(lib), exists(search))
	}

	// turned off: everything goes
	c.do("POST", "/admin/cache", url.Values{"image_cache": {"on"}})
	c.do("POST", "/admin/storage/clear", url.Values{"clear": {"cache"}})
	if exists(lib) {
		t.Fatal("with keep off the library picture should be cleared too")
	}
}
