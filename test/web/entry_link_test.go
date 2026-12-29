package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// Linking a scanned title to another one: the subbed and the dubbed folder
// become one entry with both types of each episode, what you did with the
// scanned one comes along, and the next scan doesn't add it again.
func TestLinkScannedTitles(t *testing.T) {
	c, st, u := newClient(t)
	root := t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {root}})
	for _, n := range []string{"Paper Moons", "Paper Moons Anew (Dubbed)"} {
		_ = os.MkdirAll(filepath.Join(root, n), 0o750)
		for i := 1; i <= 3; i++ {
			_ = os.WriteFile(filepath.Join(root, n, "Paper Moons S01E0"+itoa(int64(i))+".mp4"), []byte("x"), 0o600)
		}
	}
	add := func(uid int64, title string, typ core.MediaType, path string) *core.Entry {
		m := &core.Media{Type: typ, Title: title, TotalUnits: 3}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &core.Entry{UserID: uid, MediaID: m.ID, Status: core.Planned, LocalPath: path}
		if err := st.UpdateEntry(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	dub := filepath.Join(root, "Paper Moons Anew (Dubbed)")
	to := add(u.ID, "Paper Moons", core.Anime, filepath.Join(root, "Paper Moons"))
	from := add(u.ID, "Paper Moons Anew (Dubbed)", core.TV, dub) // the scan guessed another library
	if err := st.SaveScanItem(u.ID, core.ScanItem{Key: core.ScanPathKey(dub), Path: dub, Title: "Paper Moons Anew (Dubbed)", Type: core.TV, EntryID: from.ID}); err != nil {
		t.Fatal(err)
	}
	from.Progress, from.Status = 2, core.Current
	_ = st.UpdateEntry(from)
	if err := st.SaveInventory(&core.InventoryItem{UserID: u.ID, EntryID: from.ID, Format: "Blu-ray", Quantity: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO play_positions(user_id,entry_id,file,file_index,episode,pos,dur,device,device_id,updated) VALUES(?,?,?,2,3,600,1440,'','',?)`,
		u.ID, from.ID, "Paper Moons S01E03.mp4", core.Now()); err != nil {
		t.Fatal(err)
	}
	link := func(to, from int64) int {
		return c.do("POST", "/local/link-to", url.Values{"to": {itoa(to)}, "ids": {itoa(from)}}).Code
	}

	// not to itself, not to a game, and never with somebody else's
	other, _ := st.CreateUser("other", "password123", false)
	theirs, game := add(other.ID, "Theirs", core.Anime, ""), add(u.ID, "A Game", core.Game, "")
	link(from.ID, from.ID)
	link(game.ID, from.ID)
	link(theirs.ID, from.ID)
	link(to.ID, theirs.ID)
	if _, err := st.GetEntry(u.ID, from.ID); err != nil {
		t.Fatal("it was linked to something it can't be linked to")
	}
	if _, err := st.GetEntry(other.ID, theirs.ID); err != nil {
		t.Fatal("somebody else's entry is gone")
	}

	link(to.ID, from.ID)
	if _, err := st.GetEntry(u.ID, from.ID); err == nil {
		t.Fatal("the scanned entry is still there")
	}
	e, err := st.GetEntry(u.ID, to.ID)
	if err != nil || e.Progress != 2 || e.Status != core.Current || e.Media.Title != "Paper Moons" || e.Media.Type != core.Anime {
		t.Fatalf("the entry it went to: %+v, %v", e, err)
	}
	if n := len(st.Inventory(u.ID, to.ID)); n < 1 {
		t.Error("the copy you own didn't come along")
	}
	page := c.do("GET", "/entry/"+itoa(to.ID), nil).Body.String()
	for _, w := range []string{"3 episodes have", ">Dubbed</span>", "Paper Moons Anew (Dubbed)", "/links/remove"} {
		if !strings.Contains(page, w) {
			t.Errorf("the Files tab doesn't show %q", w)
		}
	}
	if b := c.do("GET", "/playnow/"+itoa(to.ID), nil).Body.String(); strings.Count(b, `"index"`) != 6 || !strings.Contains(b, "t=600") {
		t.Errorf("the player's list, or the place in the dubbed episode: %s", b)
	}
	if w := c.do("GET", "/media/"+itoa(to.ID)+"/5", nil); w.Code != 200 {
		t.Errorf("a file of the linked folder: %d", w.Code)
	}

	// scanning again adds nothing, though the entry is in another library than the guess
	scan := func() int {
		loc := c.do("POST", "/data/autoscan", url.Values{"part": {"scan"}, "roots_form": {"1"}, "auto_scan_roots": {root}, "run": {"1"}}).Header().Get("Location")
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if j := c.srv.(*Server).Jobs.Get(u.ID, strings.TrimPrefix(loc, "/jobs/")); j != nil && j.Snapshot().Status != "running" {
				break
			}
		}
		es, _, _ := st.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true})
		return len(es)
	}
	if n := scan(); n != 1 {
		t.Fatalf("%d titles with files after another scan, want 1", n)
	}
	// unlinked, it is found again
	l := st.EntryLinks(u.ID, to.ID)
	if len(l) != 1 {
		t.Fatalf("links: %+v", l)
	}
	if st.RemoveEntryLink(other.ID, to.ID, l[0].ID) == nil {
		t.Fatal("another account unlinked it")
	}
	c.do("POST", "/entry/"+itoa(to.ID)+"/links/remove", url.Values{"link": {itoa(l[0].ID)}})
	if n := scan(); n != 2 {
		t.Fatalf("%d titles with files after unlinking, want 2", n)
	}
	// "Link to" on the scan page does the same for a folder that isn't an entry yet
	more := filepath.Join(root, "Paper Moons (4K)")
	_ = os.MkdirAll(more, 0o750)
	_ = os.WriteFile(filepath.Join(more, "Paper Moons S01E01.mp4"), []byte("x"), 0o600)
	c.do("POST", "/local/add", url.Values{"type": {"anime"}, "add": {more}, "to:" + more: {"Paper Moons #" + itoa(to.ID)}})
	e, _ = st.GetEntry(u.ID, to.ID)
	if l = st.EntryLinks(u.ID, to.ID); len(l) != 1 || l[0].Path != more || e.LocalPath != filepath.Join(root, "Paper Moons") {
		t.Fatalf("linked from the scan page: %+v, files at %s", l, e.LocalPath)
	}
}

// Play now: what you are in the middle of comes first, then a row for each library.
func TestPlayNowRows(t *testing.T) {
	c, st, u := newClient(t)
	a := addShow(t, st, u.ID, "Alpha", 3)
	a.Progress = 1
	_ = st.UpdateEntry(a)
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "Film.mp4"), []byte("x"), 0o600)
	m := &core.Media{Type: core.Movie, Title: "Film", TotalUnits: 1}
	_ = st.SaveMedia(m)
	if err := st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, LocalPath: dir}); err != nil {
		t.Fatal(err)
	}
	b := c.do("GET", "/playnow", nil).Body.String()
	for _, w := range []string{`<h2>Continue</h2>`, "Season 1 · Episode 2", `href="/playnow?type=movie"`, "Next: episode 2", `href="/play/` + itoa(a.ID) + `?f=1"`} {
		if !strings.Contains(b, w) {
			t.Errorf("Play now doesn't have %q", w)
		}
	}
	if b = c.do("GET", "/playnow?q=film", nil).Body.String(); strings.Contains(b, "Alpha") || strings.Contains(b, "<h2>Continue</h2>") {
		t.Error("a filter shows only what matches")
	}
}
