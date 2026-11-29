package meta_test

import (
	. "gotracker/internal/meta"
	"context"
	"os"
	"testing"
	"time"

	"gotracker/internal/core"
)

func TestLiveEnrich(t *testing.T) {
	if os.Getenv("GOTRACKER_LIVE") == "" {
		t.Skip("live")
	}
	r := NewRegistry(func(string) string { return "" })
	for _, c := range []struct {
		p, id string
		t     core.MediaType
	}{{"anilist", "154587", core.Anime}, {"cinemeta", "tt0111161", core.Movie}, {"tvmaze", "44933", core.TV}, {"steam", "1145350", core.Game}, {"mangaupdates", "", core.Manga}} {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		id := c.id
		if id == "" {
			res, err := r.Get(c.p).Search(ctx, "Berserk", c.t, false)
			if err != nil || len(res) == 0 {
				t.Errorf("%s search: %v", c.p, err)
				cancel()
				continue
			}
			id = res[0].ID
		}
		t0 := time.Now()
		m, err := r.Fetch(ctx, c.p, id, c.t)
		cancel()
		if err != nil {
			t.Errorf("%s: %v", c.p, err)
			continue
		}
		names := []string{}
		for k, v := range m.Ratings {
			names = append(names, k+"="+core.FieldPreview(&core.Media{AvgRating: v.Score}, "rating"))
		}
		t.Logf("%-12s %q age=%q (%d) ratings=%v in %s", c.p, m.Title, m.AgeRating, m.AgeMin, names, time.Since(t0).Round(time.Millisecond))
	}
}
