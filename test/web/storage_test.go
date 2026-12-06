package web_test

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"gotracker/internal/core"
	. "gotracker/internal/web"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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

// Admin → Storage: a part opens to its biggest items, which can be cleared one by one.
func TestStorageDetailAndClear(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Movie, Title: "Big Cast", Description: strings.Repeat("words ", 200),
		Cast: []core.Person{{Name: "A"}, {Name: "B"}}}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, LocalPath: `C:\Games\Among`}
	_ = st.UpdateEntry(e)
	var j struct {
		Items []struct {
			ID, Label, Clear string
		}
	}
	_ = json.Unmarshal(c.do("GET", "/admin/storage/detail?key=meta", nil).Body.Bytes(), &j)
	if len(j.Items) == 0 || j.Items[0].Label != "Big Cast" {
		t.Fatalf("meta detail: %+v", j.Items)
	}
	c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"meta"}, "id": {itoa(m.ID)}})
	if got, _ := st.GetMedia(m.ID); got.Description != "" || got.Title != "Big Cast" {
		t.Fatal("trim didn't clear only the description")
	}
	c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"people"}, "id": {itoa(m.ID)}})
	if got, _ := st.GetMedia(m.ID); len(got.Cast) != 0 {
		t.Fatal("cast not cleared")
	}
	c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"local"}, "id": {`C:\Games\Among`}})
	if got, _ := st.GetEntry(u.ID, e.ID); got.LocalPath != "" {
		t.Fatal("local file not unlinked")
	}
	if code := c.do("POST", "/admin/storage/clear-item", url.Values{"key": {"cache"}, "id": {`..\x`}}).Code; code != 400 {
		t.Fatalf("path in a file name: %d", code)
	}
}

// Clearing history by range keeps older lines.
func TestClearHistoryRange(t *testing.T) {
	c, st, u := newClient(t)
	old := time.Now().AddDate(0, 0, -20).UTC().Format(time.RFC3339)
	_, _ = st.DB.Exec(`INSERT INTO history(user_id,ts,action,source,entry_id,media_id,title,media_type,field,old_value,new_value,detail) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, old, "update", "web", 0, 0, "Old", "movie", "status", "", "", "")
	_, _ = st.DB.Exec(`INSERT INTO history(user_id,ts,action,source,entry_id,media_id,title,media_type,field,old_value,new_value,detail) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, core.Now(), "update", "web", 0, 0, "New", "movie", "status", "", "", "")
	c.do("POST", "/history/clear", url.Values{"range": {"week"}})
	var titles []string
	rows, _ := st.DB.Query(`SELECT title FROM history WHERE user_id=?`, u.ID)
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		titles = append(titles, s)
	}
	rows.Close()
	if strings.Join(titles, ",") != "Old" {
		t.Fatalf("after clearing a week: %v", titles)
	}
	c.do("POST", "/history/clear", url.Values{"range": {"all"}})
	var n int
	_ = st.DB.QueryRow(`SELECT count(*) FROM history WHERE user_id=?`, u.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("clear all left %d", n)
	}
}

func TestConsoleKeepsLines(t *testing.T) {
	core.Console.Clear()
	_, _ = core.Console.Write([]byte("one\ntwo\npart"))
	_, _ = core.Console.Write([]byte("ial\n"))
	if got := strings.Join(core.Console.Lines(), "|"); got != "one|two|partial" {
		t.Fatalf("console lines: %q", got)
	}
	c, _, _ := newClient(t)
	if w := c.do("GET", "/admin/console?download=1", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "partial") {
		t.Fatalf("download: %d", w.Code)
	}
}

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

// The daily cleanup keeps every cached picture of a title in a library, also
// links the reference scan can't read whole (an apostrophe ends a link there).
func TestCleanupKeepsLibraryPictures(t *testing.T) {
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
	odd := "https://img.example/wiki/O'Brien_(character).png"
	m := &core.Media{Type: core.Anime, Title: "Tracked", Cast: []core.Person{{Name: "VA", Character: "O'Brien", Image: odd}}}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-72 * time.Hour)
	p := cacheFile(dir, odd)
	_ = os.MkdirAll(filepath.Dir(p), 0o750)
	if err := os.WriteFile(p, []byte("img"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(p, old, old)
	if _, err := srv.Cleanup(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal("the cleanup removed a cast picture of a title in the library")
	}
}
