package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// A folder inside the folder an entry is linked to ("Season 1/Dubbed/Season
// 1 (Dubbed)" under the show) isn't offered again by the next scan.
func TestScanSkipsFoldersInsideLinked(t *testing.T) {
	c, st, u := newClient(t)
	root := t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {root}})
	show := filepath.Join(root, "Bloom Into You (2018)")
	inner := filepath.Join(show, "Season 1", "Dubbed", "Season 1 (Dubbed)")
	_ = os.MkdirAll(inner, 0o750)
	_ = os.WriteFile(filepath.Join(inner, "ep 01.mkv"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(show, "Season 1", "ep 01.mkv"), []byte("x"), 0o600)
	other := filepath.Join(root, "Another Show (2020)")
	_ = os.MkdirAll(other, 0o750)
	_ = os.WriteFile(filepath.Join(other, "ep 01.mkv"), []byte("x"), 0o600)
	m := &core.Media{Type: core.Anime, Title: "Bloom Into You"}
	_ = st.SaveMedia(m)
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current, LocalPath: show})
	b := c.do("POST", "/local/scan", url.Values{"type": {"anime"}}).Body.String()
	if strings.Contains(b, inner) {
		t.Fatal("a folder inside the linked show was offered again")
	}
	if !strings.Contains(b, "Another Show") {
		t.Fatal("the scan didn't list the folder that isn't linked (is the test scanning?)")
	}
}

// Metadata Quality: an issue ignored for the entries that have it is left
// out of the list, shows under "Show ignored", and can be shown again.
func TestIgnoreIssue(t *testing.T) {
	c, st, u := newClient(t)
	for _, title := range []string{"Old Film", "Older Film"} {
		m := &core.Media{Type: core.Movie, Title: title}
		_ = st.SaveMedia(m)
		_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned})
	}
	count := func(path string) int {
		return strings.Count(c.do("GET", path, nil).Body.String(), `name="id" value=`)
	}
	if n := count("/metadata?issue=missing-backdrop"); n != 2 {
		t.Fatalf("%d rows with no background, want 2", n)
	}
	c.do("POST", "/metadata/ignore", url.Values{"issue": {"missing-backdrop"}, "scope": {"filter"}})
	if n := count("/metadata?issue=missing-backdrop"); n != 0 {
		t.Fatalf("%d rows still listed after ignoring", n)
	}
	if n := count("/metadata?ignored=1&issue=missing-backdrop"); n != 2 {
		t.Fatalf("%d rows under Show ignored, want 2", n)
	}
	if n := count("/metadata?issue=missing-description"); n != 2 {
		t.Fatalf("ignoring one issue hid another: %d rows with no description", n)
	}
	c.do("POST", "/metadata/ignore", url.Values{"issue": {"missing-backdrop"}, "scope": {"filter"}, "undo": {"1"}})
	if n := count("/metadata?issue=missing-backdrop"); n != 2 {
		t.Fatalf("%d rows after showing them again, want 2", n)
	}
}

// Theatre view: a library shows rows ("Continue", a genre row) instead of
// the grid, and Play now remembers the view picked.
func TestTheatreView(t *testing.T) {
	c, st, u := newClient(t)
	for i, title := range []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon"} {
		m := &core.Media{Type: core.TV, Title: title, Genres: []string{"Sci-Fi & Fantasy", "Drama"}}
		_ = st.SaveMedia(m)
		status := core.Planned
		if i == 0 {
			status = core.Current
		}
		// linked to a folder: the TV view lists what plays from this computer
		_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: status, LocalPath: t.TempDir()})
	}
	b := c.do("GET", "/library/tv?view=theatre&status=all", nil).Body.String()
	for _, want := range []string{`class="theatre"`, ">Continue<", ">Sci-Fi &amp; Fantasy<", ">Waiting for you<"} {
		if !strings.Contains(b, want) {
			t.Fatalf("the theatre view has no %s", want)
		}
	}
	tv := c.do("GET", "/tv/recommendations", nil)
	if tv.Code != 200 || !strings.Contains(tv.Body.String(), "Sci-Fi") || strings.Contains(tv.Body.String(), "Nothing to recommend") {
		t.Fatalf("TV recommendations: %d", tv.Code)
	}
}

// Renaming a linked file: in its own folder, keeping its type; a name with
// a path in it is refused.
func TestRenameLocalFile(t *testing.T) {
	c, st, u := newClient(t)
	root := t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {root}})
	dir := filepath.Join(root, "Show")
	_ = os.MkdirAll(dir, 0o750)
	_ = os.WriteFile(filepath.Join(dir, "ep 01.mkv"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "ep 01.en.srt"), []byte("1"), 0o600)
	m := &core.Media{Type: core.TV, Title: "Show"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current, LocalPath: dir}
	_ = st.UpdateEntry(e)
	if r := c.do("POST", "/entry/"+itoa(e.ID)+"/files/rename?f=0", url.Values{"name": {`..\escape`}}); r.Code != 400 {
		t.Fatalf("a name with a path in it: %d, want 400", r.Code)
	}
	if r := c.do("POST", "/entry/"+itoa(e.ID)+"/files/rename?f=0", url.Values{"name": {"Show S01E01"}}); r.Code != 200 {
		t.Fatalf("rename: %d %s", r.Code, r.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "Show S01E01.mkv")); err != nil {
		t.Fatal("the file wasn't renamed (keeping .mkv)")
	}
	if _, err := os.Stat(filepath.Join(dir, "Show S01E01.en.srt")); err != nil {
		t.Fatal("its subtitles didn't go with it")
	}
}
