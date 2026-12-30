package core_test

import (
	"testing"

	"gotracker/internal/core"
)

func TestMediaOldFrom(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("tester", "password123", true)
	add := func(title, src, at string) int64 {
		m := &core.Media{Type: core.Movie, Title: title, MetaUpdatedAt: at}
		m.SetSource("description", src, "")
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned})
		return m.ID
	}
	old := add("Old", "TMDB", "2020-01-01 00:00:00")
	add("New", "TMDB", core.Now())
	add("Elsewhere", "TVmaze", "2020-01-01 00:00:00")
	if got := st.MediaOldFrom("TMDB", 150, 10); len(got) != 1 || got[0] != old {
		t.Error(got)
	}
}
