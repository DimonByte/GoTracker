package meta_test

import (
	. "gotracker/internal/meta"
	"context"
	"os"
	"testing"
	"time"

	"gotracker/internal/core"
)

// TestLiveProviders hits the real APIs. Run with: GOTRACKER_LIVE=1 go test ./internal/meta -run Live -v
func TestLiveProviders(t *testing.T) {
	if os.Getenv("GOTRACKER_LIVE") == "" {
		t.Skip("set GOTRACKER_LIVE=1 to run live provider tests")
	}
	r := NewRegistry(func(string) string { return "" })
	cases := []struct {
		p string
		t core.MediaType
		q string
	}{
		{"anilist", core.Anime, "Frieren"}, {"jikan", core.Anime, "Frieren"}, {"kitsu", core.Anime, "Frieren"},
		{"anilist", core.Manga, "Berserk"}, {"mangadex", core.Manga, "Berserk"},
		{"tvmaze", core.TV, "Severance"}, {"cinemeta", core.TV, "Severance"}, {"imdb", core.Movie, "Dune"}, {"cinemeta", core.Movie, "Dune"},
		{"openlibrary", core.Book, "Dune"}, {"googlebooks", core.Book, "Project Hail Mary"},
		{"steam", core.Game, "Hades"}, {"vndb", core.VN, "Steins;Gate"}, {"modrinth", core.Mod, "Sodium"},
		{"itunes", core.Music, "Random Access Memories"}, {"musicbrainz", core.Music, "Random Access Memories"}, {"podcasts", core.Podcast, "Hardcore History"},
		{"bgg", core.BoardGame, "Catan"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.p+"_"+string(c.t), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			p := r.Get(c.p)
			res, err := p.Search(ctx, c.q, c.t, false)
			if err != nil {
				t.Fatalf("search: %v", err)
			}
			if len(res) == 0 {
				t.Fatalf("no results")
			}
			t.Logf("search[0]: %s (%d) id=%s cover=%v", res[0].Title, res[0].Year, res[0].ID, res[0].Cover != "")
			m, err := r.Fetch(ctx, c.p, res[0].ID, c.t)
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			t.Logf("get: %q year=%d units=%d runtime=%d rating=%.0f cover=%v backdrop=%v desc=%d cast=%d genres=%v missing=%v",
				m.Title, m.Year, m.TotalUnits, m.Runtime, m.AvgRating, m.CoverURL != "", m.BackdropURL != "", len(m.Description), len(m.Cast), m.Genres, m.MissingFields())
		})
	}
}
