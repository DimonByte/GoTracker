package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "gotracker/internal/web"
)

// The folder browser only opens folders under its starting points: anywhere
// for admins, only the media folders for everyone else.
func TestFolderBrowserStaysInRoots(t *testing.T) {
	c, st, _ := newClient(t) // an admin
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Episode 01.mkv"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "Season 2"), 0o750); err != nil {
		t.Fatal(err)
	}
	browse := func(c *tclient, p string) *httptest.ResponseRecorder {
		return c.do("GET", "/fs/browse?files=.mkv&path="+url.QueryEscape(p), nil)
	}
	w := browse(c, dir)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Season 2") || !strings.Contains(w.Body.String(), "Episode 01.mkv") {
		t.Fatalf("admin can't browse a folder: %d %s", w.Code, w.Body.String())
	}
	// a file's path opens its folder
	if w := browse(c, filepath.Join(dir, "Episode 01.mkv")); w.Code != 200 || !strings.Contains(w.Body.String(), "Season 2") {
		t.Fatalf("a file's path should open its folder: %d %s", w.Code, w.Body.String())
	}

	// someone who isn't an admin, with no media folders set
	u2, _ := st.CreateUser("viewer", "password123", false)
	tok, _ := st.CreateSession(u2.ID, "test")
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	c2 := &tclient{t: t, srv: srv, tok: tok}
	if w := browse(c2, dir); w.Code != http.StatusForbidden {
		t.Fatalf("a non-admin opened a folder outside the media folders: %d", w.Code)
	}
}
