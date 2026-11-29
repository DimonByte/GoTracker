package web_test

import (
	"crypto/sha1" // #nosec G505 -- mirrors GoTracker's cache file names
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

func cacheFile(dir, u string) string {
	h := sha1.Sum([]byte(u)) // #nosec G401 -- same key as the image cache
	k := hex.EncodeToString(h[:6])
	return filepath.Join(dir, "cache", k[:2], "x-"+k+".jpg")
}

// The cleanup must remove only what nothing refers to: a deleted title's
// cover and cached pictures go, everything still in use (including a cast
// picture whose URL is stored with JSON escapes) stays.
func TestCleanupKeepsWhatIsUsed(t *testing.T) {
	dir := t.TempDir()
	st, err := core.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("tester", "password123", true)

	castURL := "https://img.example/a.jpg?w=200&h=300" // stored as & in JSON
	keep := &core.Media{Type: core.Anime, Title: "Kept", CoverLocal: "covers/kept.jpg", CoverURL: "https://img.example/kept.jpg",
		Cast: []core.Person{{Name: "VA", Character: "Hero", Image: castURL}}}
	gone := &core.Media{Type: core.Anime, Title: "Deleted", CoverLocal: "covers/gone.jpg", CoverURL: "https://img.example/gone.jpg"}
	for _, m := range []*core.Media{keep, gone} {
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
	}
	e1 := &core.Entry{UserID: u.ID, MediaID: keep.ID, Status: core.Current}
	e2 := &core.Entry{UserID: u.ID, MediaID: gone.ID, Status: core.Current}
	if err := st.SaveEntry(e1); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveEntry(e2); err != nil {
		t.Fatal(err)
	}
	// the user deletes the second entry; its media row is removed with it
	if err := st.DeleteEntry(u.ID, e2.ID); err != nil {
		t.Fatal(err)
	}

	old := time.Now().Add(-72 * time.Hour)
	write := func(p string, age time.Time) string {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("img"), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, age, age)
		return p
	}
	images := filepath.Join(dir, "images")
	kept := write(filepath.Join(images, "covers", "kept.jpg"), old)
	orphan := write(filepath.Join(images, "covers", "gone.jpg"), old)
	fresh := write(filepath.Join(images, "covers", "just-downloaded.jpg"), time.Now())
	castFile := write(cacheFile(dir, castURL), old)
	keptCover := write(cacheFile(dir, "https://img.example/kept.jpg"), old)
	orphanCache := write(cacheFile(dir, "https://img.example/gone.jpg"), old)

	res, err := srv.Cleanup(false)
	if err != nil {
		t.Fatal(err)
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	for _, p := range []string{kept, fresh, castFile, keptCover} {
		if !exists(p) {
			t.Errorf("%s was removed but is still used (or new)", filepath.Base(p))
		}
	}
	for _, p := range []string{orphan, orphanCache} {
		if exists(p) {
			t.Errorf("%s should have been removed", filepath.Base(p))
		}
	}
	if res.Images != 1 || res.Cache != 1 {
		t.Errorf("removed %d images and %d cached pictures, want 1 and 1", res.Images, res.Cache)
	}
	if _, err := st.GetEntry(u.ID, e1.ID); err != nil {
		t.Fatal("the remaining entry was touched:", err)
	}
}
