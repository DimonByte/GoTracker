package web_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
	"gotracker/internal/intro"
)

// A season with one episode so far has nothing to compare with: "no intro"
// mustn't be remembered for it, or adding the other episodes later would
// never get its intro found.
func TestIntroNotRememberedForLoneEpisode(t *testing.T) {
	if intro.FFmpeg() == "" {
		t.Skip("ffmpeg isn't installed")
	}
	c, st, u := newClient(t)
	dir := filepath.Join(t.TempDir(), "Show", "Season 4")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "Show S04E13.mp4")
	if err := os.WriteFile(f, []byte(strings.Repeat("x", 4096)), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &core.Media{Type: core.TV, Title: "Show"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	c.do("POST", "/entry/"+itoa(e.ID)+"/local", url.Values{"local_path": {dir}})
	if b := strings.ReplaceAll(c.do("GET", "/play/"+itoa(e.ID)+"/intro?f=0", nil).Body.String(), " ", ""); !strings.Contains(b, `"found":false`) {
		t.Fatalf("intro: %s", b)
	}
	if _, ok := st.IntroMarkFor(f, 4096); ok {
		t.Fatal("\"no intro\" was saved for an episode with nothing to compare with")
	}
}
