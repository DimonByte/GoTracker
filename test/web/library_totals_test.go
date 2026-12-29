package web_test

import (
	"regexp"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// The top of a library: episodes, days and rewatches of that library, only the
// person's own.
func TestLibraryHeaderTotals(t *testing.T) {
	c, st, u := newClient(t)
	bob, _ := st.CreateUser("bob", "bob-pass-12", false)
	add := func(user int64, title string, typ core.MediaType, units, runtime, progress, repeats int) {
		t.Helper()
		m := &core.Media{Type: typ, Title: title, TotalUnits: units, Runtime: runtime}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveEntry(&core.Entry{UserID: user, MediaID: m.ID, Status: core.Completed, Progress: progress, Repeats: repeats}); err != nil {
			t.Fatal(err)
		}
	}
	add(u.ID, "Harbour Lights", core.Anime, 500, 24, 500, 2) // 1,500 episodes, 36,000 minutes
	add(u.ID, "Paper Moons", core.Anime, 12, 24, 6, 0)
	add(u.ID, "Salt and Ember", core.Movie, 0, 144, 0, 9) // ten times
	add(bob.ID, "Private Reel", core.Anime, 900, 24, 900, 5)

	if got := st.LibraryTotals(u.ID, core.Anime, ""); got != (core.LibraryTotals{Units: 1506, Minutes: 36144, Repeats: 2, Repeated: 1}) {
		t.Errorf("anime: %+v", got)
	}
	if got, stats := st.LibraryTotals(u.ID, "", ""), st.ComputeStats(u.ID, ""); got.Minutes != stats.TotalMinutes {
		t.Errorf("%d minutes, but Statistics has %d", got.Minutes, stats.TotalMinutes)
	}
	head := func(path string) string {
		b := c.do("GET", path, nil).Body.String()
		_, b, _ = strings.Cut(b, `data-lib-part="count"`)
		b, _, _ = strings.Cut(b, "</p>")
		b = regexp.MustCompile(`<svg.*?</svg>|<[^>]*>`).ReplaceAllString(b, "")
		return strings.Join(strings.Fields(b), " ")
	}
	for path, want := range map[string][]string{
		"/library/anime":                  {"1,506 episodes", "25.1 days", "2 rewatched"},
		"/library/anime?status=completed": {"1,506 episodes"},
		"/library/movie":                  {"1.0 days", "9 rewatched"},
		"/library/all":                    {"26.1 days", "11 repeated"},
	} {
		h := head(path)
		for _, w := range want {
			if !strings.Contains(h, w) {
				t.Errorf("%s: %q should have %q", path, h, w)
			}
		}
	}
	if h := head("/library/movie"); strings.Contains(h, "episode") {
		t.Errorf("films have no episodes: %q", h)
	}
	if h := head("/library/book"); strings.Contains(h, "days") {
		t.Errorf("an empty library shows totals: %q", h)
	}
}
