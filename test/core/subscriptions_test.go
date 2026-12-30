package core_test

import (
	"testing"
	"time"

	"gotracker/internal/core"
)

func TestSubscriptionNext(t *testing.T) {
	now := time.Date(2026, 3, 1, 23, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		renews string
		every  int
		unit   string
		ends   bool
		want   string
	}{
		{"2026-03-01", 1, "month", false, "2026-03-01"}, // today counts
		{"2026-01-31", 1, "month", false, "2026-03-31"}, // not the 28th after February
		{"2025-12-15", 3, "month", false, "2026-03-15"},
		{"2024-02-29", 1, "year", false, "2027-02-28"},
		{"2026-02-20", 2, "week", false, "2026-03-06"},
		{"2026-05-01", 1, "year", false, "2026-05-01"},
		{"2026-02-27", 1, "month", true, ""}, // cancelled and over
		{"2026-03-09", 1, "month", true, "2026-03-09"},
		{"", 1, "month", false, ""},
	} {
		s := core.Subscription{Renews: c.renews, Every: c.every, Unit: c.unit, Ends: c.ends}
		got := ""
		if d := s.Next(now); !d.IsZero() {
			got = d.Format("2006-01-02")
		}
		if got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	p := 120.0
	if m := (&core.Subscription{Price: &p, Every: 1, Unit: "year"}).Monthly(); m != 10 {
		t.Error(m)
	}
}
