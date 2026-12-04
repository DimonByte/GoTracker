package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// "Took 3 weeks to watch" from the start and finish dates.
func TestTookText(t *testing.T) {
	cases := []struct{ a, b, w, want string }{
		{"2025-12-01", "2025-12-01", "watch", "Finished in a single day"},
		{"2025-12-01", "2025-12-05", "read", "Took 5 days to read"},
		{"2025-12-01", "2025-12-21", "watch", "Took 3 weeks to watch"},
		{"2025-01-01", "2025-05-01", "play", "Took 4 months to play"},
		{"2025-01-01", "2025-02-01", "listen", "Took 5 weeks to listen to"},
		{"2025-02-01", "2025-01-01", "watch", ""},
		{"", "2025-01-01", "watch", ""},
	}
	for _, c := range cases {
		if got := TookText(c.a, c.b, c.w); got != c.want {
			t.Errorf("TookText(%s, %s) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

// A linked folder that moved to a new media folder is found there.
func TestFindMoved(t *testing.T) {
	root := t.TempDir()
	show := filepath.Join(root, "Anime", "Bloom Into You (2018)")
	if err := os.MkdirAll(show, 0o750); err != nil {
		t.Fatal(err)
	}
	if got := FindMoved(`Z:\Old\Anime\Bloom Into You (2018)`, []string{root}); got != show {
		t.Fatalf("not found under the new folder: %q", got)
	}
	if got := FindMoved(`Z:\Old\Nothing Here`, []string{root}); got != "" {
		t.Fatalf("found something that isn't there: %q", got)
	}
}

// Two files of one episode become types (Subbed / Dubbed); hiding one leaves
// the other alone; different seasons are not mixed up.
func TestEpisodeVariants(t *testing.T) {
	mk := func(rel string, ep int) MediaFile {
		return MediaFile{Name: filepath.Base(rel), Rel: rel, Kind: "video", Episode: ep}
	}
	files := []MediaFile{
		mk("Bloom Into You (2018) S01E01 Subbed.mp4", 1),
		mk("Bloom Into You (2018) S01E01 Dubbed.mp4", 1),
		mk("Bloom Into You (2018) S01E02 Subbed.mp4", 2),
		mk(filepath.Join("Season 2", "Show 01.mp4"), 1),
	}
	for i := range files {
		files[i].Index = i
	}
	if n := AnnotateVariants(files, nil); n != 1 {
		t.Fatalf("episodes with more than one file = %d, want 1", n)
	}
	if files[0].Variant != "Subbed" || files[1].Variant != "Dubbed" {
		t.Fatalf("type names: %q, %q", files[0].Variant, files[1].Variant)
	}
	if len(files[0].Variants) != 1 || files[0].Variants[0].Index != 1 {
		t.Fatalf("the other type of episode 1: %+v", files[0].Variants)
	}
	if files[3].Variant != "" {
		t.Fatalf("season 2 episode 1 was mixed up with season 1: %q", files[3].Variant)
	}
	// keep only the dubbed file
	for i := range files {
		files[i].Variant, files[i].Variants = "", nil
	}
	AnnotateVariants(files, map[string]core.FilePref{files[0].Rel: {Rel: files[0].Rel, Hidden: true}, files[1].Rel: {Rel: files[1].Rel}})
	if !files[0].Hidden || files[1].Hidden || len(files[1].Variants) != 0 {
		t.Fatalf("hiding one file: %+v / %+v", files[0], files[1])
	}
}

func TestRememberAndArgs(t *testing.T) {
	if d, persist := RememberTTL("browser"); persist || d > 24*time.Hour {
		t.Fatal("'ask every time' must be a browser-session cookie")
	}
	if d, persist := RememberTTL("7d"); !persist || d != 7*24*time.Hour {
		t.Fatal("a week")
	}
	if d, _ := RememberTTL("junk"); d != core.SessionTTL {
		t.Fatal("unknown choices fall back to 30 days")
	}
	got := SplitArgs(`--fullscreen --sub-file "C:\My Subs\a.srt"`)
	if len(got) != 3 || got[2] != `C:\My Subs\a.srt` {
		t.Fatalf("SplitArgs: %q", got)
	}
}

// A new folder whose title and year match an entry goes to that entry's library.
func TestSuggestLibraries(t *testing.T) {
	anime := &core.Entry{ID: 1, Media: &core.Media{Type: core.Anime, Title: "Bloom Into You", Year: 2018}}
	other := &core.Entry{ID: 2, Media: &core.Media{Type: core.Book, Title: "Bloom Into You", Year: 2015}}
	c := []ScanCandidate{{Title: "Bloom Into You", Year: 2018, Kind: "video", Files: 13}, {Title: "Unknown Film", Kind: "video", Files: 1}}
	SuggestLibraries(c, []*core.Entry{other, anime}, "")
	if c[0].AddType != core.Anime || c[0].SameAs == nil || c[0].SameAs.ID != 1 {
		t.Fatalf("title + year should pick the anime: %+v", c[0])
	}
	if c[1].AddType != core.Movie {
		t.Fatalf("a single video with no match is a film: %s", c[1].AddType)
	}
}

// Reminders: set one, it rings once in the bell when due, then mark it done.
func TestReminders(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.TV, Title: "Remind Show"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
	_ = st.UpdateEntry(e)
	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if w := c.do("POST", "/reminders", url.Values{"action": {"add"}, "entry": {itoa(e.ID)}, "text": {"Rate this"}, "in": {""}, "due_iso": {past}}); w.Code >= 400 {
		t.Fatalf("add: %d %s", w.Code, w.Body.String())
	}
	if rs := st.Reminders(u.ID, e.ID, false); len(rs) != 1 || rs[0].Text != "Rate this" {
		t.Fatalf("saved: %+v", rs)
	}
	var j struct {
		Items []core.Notification `json:"items"`
	}
	for i := 0; i < 2; i++ { // asking twice must not ring twice
		_ = json.Unmarshal(c.do("GET", "/notifications.json", nil).Body.Bytes(), &j)
	}
	n := 0
	for _, it := range j.Items {
		if it.Kind == "reminder" {
			n++
			if !strings.Contains(it.Title, "Rate this") || it.Body != "Remind Show" {
				t.Fatalf("notification: %+v", it)
			}
		}
	}
	if n != 1 {
		t.Fatalf("reminder rang %d times, want once", n)
	}
	id := st.Reminders(u.ID, 0, false)[0].ID
	c.do("POST", "/reminders", url.Values{"action": {"done"}, "id": {itoa(id)}})
	if len(st.Reminders(u.ID, 0, false)) != 0 {
		t.Fatal("done reminder still open")
	}
	// someone else's entry can't get a reminder
	if w := c.do("POST", "/reminders", url.Values{"action": {"add"}, "entry": {"99999"}, "in": {"1h"}}); w.Code != http.StatusNotFound {
		t.Fatalf("reminder on a missing entry: %d", w.Code)
	}
}

// New accounts start with the built-in defaults (week starts on Monday).
func TestDefaultSettingsFile(t *testing.T) {
	_, _, u := newClient(t)
	if u.Settings.WeekStart != 1 {
		t.Fatalf("week starts on %d, want Monday (1)", u.Settings.WeekStart)
	}
}

// Private search: a POSTed search works and incognito pages aren't stored.
func TestPrivateSearchAndIncognito(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.TV, Title: "Secret Show"}
	_ = st.SaveMedia(m)
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned})
	w := c.do("POST", "/search", url.Values{"type": {"local"}, "q": {"Secret"}})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Secret Show") {
		t.Fatalf("private library search: %d", w.Code)
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
	req.AddCookie(&http.Cookie{Name: "gt_incognito", Value: "1"})
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), `method="post"`) {
		t.Fatalf("incognito page: cache %q", rec.Header().Get("Cache-Control"))
	}
}
