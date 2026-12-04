package meta_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	_ "gotracker/internal/providers"
)

// The keyless Wikidata provider finds a film and a series and fills in the
// IMDb id, cast and a credited description.
func TestLiveWikidata(t *testing.T) {
	if os.Getenv("GOTRACKER_LIVE") == "" {
		t.Skip("set GOTRACKER_LIVE=1 to run live provider tests")
	}
	r := meta.NewRegistry(func(string) string { return "" })
	p := r.Get("wikidata")
	if p == nil {
		t.Fatal("not registered")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, tc := range []struct {
		q    string
		t    core.MediaType
		imdb string
	}{{"Inception", core.Movie, "tt1375666"}, {"Breaking Bad", core.TV, "tt0903747"}} {
		res, err := p.Search(ctx, tc.q, tc.t, false)
		if err != nil || len(res) == 0 {
			t.Fatalf("%s: %v %v", tc.q, res, err)
		}
		m, err := p.Get(ctx, res[0].ID, tc.t)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s → %s (%s) %d cast, genres %v, cover %q credit %q, desc source %+v", tc.q, m.Title, m.ReleaseDate, len(m.Cast), m.Genres, m.CoverURL, m.Extra["cover_credit"], m.Sources["description"])
		if !strings.Contains(strings.Join(idsOf(m), " "), tc.imdb) || len(m.Cast) == 0 || m.Description == "" {
			t.Fatalf("%s: incomplete: ids %v", tc.q, idsOf(m))
		}
	}
}

func idsOf(m *core.Media) []string {
	var out []string
	for _, x := range m.IDs {
		out = append(out, x.ID)
	}
	return out
}
