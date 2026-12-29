package providers_test

import (
	"strings"
	"testing"

	"gotracker/internal/meta"
	_ "gotracker/internal/providers"
)

// Moving the providers into their own folders must not change the order they
// are tried in.
func TestProviderOrder(t *testing.T) {
	r := meta.NewRegistry(func(string) string { return "" })
	var keys []string
	for _, p := range r.All() {
		keys = append(keys, p.Key())
	}
	want := "anilist mal kitsu mangadex tvmaze tmdb wikidata openlibrary googlebooks comicvine steam vndb modrinth bgg itunes musicbrainz podcasts mangaupdates igdb tvdb hardcover audible giantbomb listennotes metron spotify anidb jikan rawg omdb bangumi ao3 calibrelocal playnitelocal installedgames nfo comicinfo epublocal mangabaka pcgamingwiki steamgriddb trakt"
	if got := strings.Join(keys, " "); got != want {
		t.Fatalf("order changed:\n got %s\nwant %s", got, want)
	}
}
