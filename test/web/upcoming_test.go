package web_test

import (
	"net/url"
	"regexp"
	"testing"
	"time"

	"gotracker/internal/core"
)

var upBadge = regexp.MustCompile(`href="/upcoming"[^>]*>(?s:.*?)</a>`)

func upcomingBadge(c *tclient) string {
	a := upBadge.FindString(c.do("GET", "/", nil).Body.String())
	if m := regexp.MustCompile(`<em>(\d+)</em>`).FindStringSubmatch(a); m != nil {
		return m[1]
	}
	return ""
}

// The sidebar's Upcoming number counts titles coming out within the Upcoming
// window (Settings → Preferences, 30 days by default).
func TestUpcomingBadgeWindow(t *testing.T) {
	c, st, u := newClient(t)
	if got := upcomingBadge(c); got != "" {
		t.Fatalf("nothing upcoming yet, badge %q", got)
	}
	soon := &core.Media{Type: core.Movie, Title: "Out In Ten Days", ReleaseDate: time.Now().AddDate(0, 0, 10).Format("2006-01-02")}
	later := &core.Media{Type: core.Movie, Title: "Out Next Year", ReleaseDate: time.Now().AddDate(1, 0, 0).Format("2006-01-02")}
	for _, m := range []*core.Media{soon, later} {
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}); err != nil {
			t.Fatal(err)
		}
	}
	if got := upcomingBadge(c); got != "1" {
		t.Fatalf("one title within 30 days, badge %q", got)
	}
	// a shorter window from Settings → Preferences
	c.do("POST", "/settings", url.Values{"part": {"prefs"}, "date_format": {""}, "upcoming_days": {"5"}})
	if got := upcomingBadge(c); got != "" {
		t.Fatalf("nothing within 5 days, badge %q", got)
	}
}
