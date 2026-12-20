package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// Factory reset: refused without RESET or with a wrong password; with both,
// every account is gone and a backup of the database was kept.
func TestFactoryReset(t *testing.T) {
	c, st, _ := newClient(t)
	count := func() (n int) { _ = st.DB.QueryRow(`SELECT count(*) FROM users`).Scan(&n); return }
	c.do("POST", "/admin/factory-reset", url.Values{"password": {"password123"}, "confirm": {"reset"}})
	c.do("POST", "/admin/factory-reset", url.Values{"password": {"not-it"}, "confirm": {"RESET"}})
	if count() != 1 {
		t.Fatal("reset went ahead without RESET and the right password")
	}
	c.do("POST", "/admin/factory-reset", url.Values{"password": {"password123"}, "confirm": {"RESET"}})
	if n := count(); n != 0 {
		t.Fatalf("%d accounts left after the reset", n)
	}
	bs, _ := os.ReadDir(filepath.Join(st.DataDir, "backups"))
	found := false
	for _, b := range bs {
		found = found || strings.Contains(b.Name(), "before-factory-reset")
	}
	if !found {
		t.Fatal("no backup was made before the reset")
	}
}

// Scan results: a folder can be linked to an entry you name; a folder next
// to the one the entry has ("Season 1" and "Season 1 (Dubbed)") links the
// folder holding both.
func TestScanLinkToEntry(t *testing.T) {
	c, st, u := newClient(t)
	root := t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {root}})
	show := filepath.Join(root, "Bloom Into You (2018)", "Season 1", "Dubbed")
	a, b := filepath.Join(show, "Season 1"), filepath.Join(show, "Season 1 (Dubbed)")
	for _, d := range []string{a, b} {
		_ = os.MkdirAll(d, 0o750)
		_ = os.WriteFile(filepath.Join(d, "ep 01.mkv"), []byte("x"), 0o600)
	}
	m := &core.Media{Type: core.Anime, Title: "Bloom Into You"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current, LocalPath: a}
	_ = st.UpdateEntry(e)
	c.do("POST", "/local/add", url.Values{"type": {"anime"}, "add": {b}, "to:" + b: {"Bloom Into You (2018) #" + itoa(e.ID)}})
	got, _ := st.GetEntry(u.ID, e.ID)
	if filepath.Clean(got.LocalPath) != filepath.Clean(show) {
		t.Fatalf("linked to %q, want the folder holding both: %q", got.LocalPath, show)
	}
	if n := func() (n int) { _ = st.DB.QueryRow(`SELECT count(*) FROM entries WHERE user_id=?`, u.ID).Scan(&n); return }(); n != 1 {
		t.Fatalf("%d entries: a new one was added instead of linking", n)
	}
}
