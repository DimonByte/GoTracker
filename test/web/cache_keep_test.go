package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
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

// Admin → Storage → Images: automatic and scheduled compression are switched separately.
func TestImageCompressionSettings(t *testing.T) {
	c, st, _ := newClient(t)
	c.do("POST", "/admin/images", url.Values{"image_compress_sched": {"on"}, "image_compress_days": {"3"}, "image_quality": {"80"}})
	if st.GetSetting("image_compress") != "0" || st.GetSetting("image_compress_sched") != "1" || st.GetSetting("image_compress_days") != "3" {
		t.Fatalf("auto=%q sched=%q days=%q", st.GetSetting("image_compress"), st.GetSetting("image_compress_sched"), st.GetSetting("image_compress_days"))
	}
	c.do("POST", "/admin/images", url.Values{"image_compress": {"on"}, "image_compress_days": {"99"}})
	if st.GetSetting("image_compress") != "1" || st.GetSetting("image_compress_sched") != "0" || st.GetSetting("image_compress_days") != "30" {
		t.Fatalf("auto=%q sched=%q days=%q", st.GetSetting("image_compress"), st.GetSetting("image_compress_sched"), st.GetSetting("image_compress_days"))
	}
	// the schedule itself is set on Scheduled jobs; Admin links there
	if w := c.do("GET", "/admin", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Compressing existing images on a schedule") {
		t.Fatalf("admin page: %d", w.Code)
	}
	if w := c.do("GET", "/schedule", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Compress images") {
		t.Fatalf("schedule page: %d", w.Code)
	}
}
