package meta

import (
	"context"
	"net/url"
	"strings"
)

// pictureSites says whose pictures a server holds. A picture is only
// downloaded while its site is on, even for a title saved while it still was.
// Where two sites share a server (MyAnimeList and Jikan), one being on is
// enough. A new provider adds its picture servers here.
var pictureSites = map[string][]string{
	"anidb.net":                   {"anidb"},
	"anilist.co":                  {"anilist"},
	"anili.st":                    {"anilist"},
	"crunchyroll.com":             {"anilist"}, // episode pictures AniList links to
	"media-amazon.com":            {"audible"},
	"ssl-images-amazon.com":       {"audible"},
	"images-amazon.com":           {"audible"},
	"bgm.tv":                      {"bangumi"},
	"geekdo-images.com":           {"bgg"},
	"boardgamegeek.com":           {"bgg"},
	"gamespot.com":                {"comicvine", "giantbomb"},
	"giantbomb.com":               {"giantbomb"},
	"books.google.com":            {"googlebooks"},
	"books.googleusercontent.com": {"googlebooks"},
	"hardcover.app":               {"hardcover"},
	"storage.googleapis.com":      {"hardcover"},
	"igdb.com":                    {"igdb"},
	"mzstatic.com":                {"itunes", "podcasts"},
	"myanimelist.net":             {"mal", "jikan"},
	"kitsu.app":                   {"kitsu"},
	"kitsu.io":                    {"kitsu"},
	"listennotes.com":             {"listennotes"},
	"mangabaka.org":               {"mangabaka"},
	"mangabaka.dev":               {"mangabaka"},
	"mangadex.org":                {"mangadex"},
	"mangaupdates.com":            {"mangaupdates"},
	"metron.cloud":                {"metron"},
	"modrinth.com":                {"modrinth"},
	"coverartarchive.org":         {"musicbrainz"},
	"archive.org":                 {"musicbrainz", "openlibrary"}, // where both keep the files
	"openlibrary.org":             {"openlibrary"},
	"pcgamingwiki.com":            {"pcgamingwiki"},
	"rawg.io":                     {"rawg"},
	"scdn.co":                     {"spotify"},
	"spotifycdn.com":              {"spotify"},
	"steamstatic.com":             {"steam"},
	"steampowered.com":            {"steam"},
	"steamcdn-a.akamaihd.net":     {"steam"},
	"steamgriddb.com":             {"steamgriddb"},
	"tmdb.org":                    {"tmdb"},
	"themoviedb.org":              {"tmdb"},
	"trakt.tv":                    {"trakt"},
	"thetvdb.com":                 {"tvdb"},
	"tvmaze.com":                  {"tvmaze"},
	"vndb.org":                    {"vndb"},
	"wikimedia.org":               {"wikidata"},
	"wikipedia.org":               {"wikidata"},
	"wikidata.org":                {"wikidata"},
	"shikimori.io":                {"shikimori"},
	"shikimori.one":               {"shikimori"},
	"animethemes.moe":             {"animethemes"},
}

// PictureSites lists the sites a picture's address belongs to; none for an
// address of the person's own choosing.
func PictureSites(raw string) []string {
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	h := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	for h != "" {
		if k, ok := pictureSites[h]; ok {
			return k
		}
		_, h, _ = strings.Cut(h, ".")
	}
	return nil
}

// PictureOn reports whether a picture may be fetched for this request: its
// site is on, for the server and for the user. (Unlike On, the sources a scan
// was limited to don't matter: they say where details come from.)
func PictureOn(ctx context.Context, raw string) bool {
	keys := PictureSites(raw)
	p, r := prefs(ctx), reg.Load()
	for _, k := range keys {
		if (p == nil || !p.Off[k]) && (r == nil || r.SiteOn(k)) {
			return true
		}
	}
	return len(keys) == 0
}

type pictureKey struct{}

// isPicture: the request is for a picture, so where it is sent on to counts too.
func isPicture(ctx context.Context) bool { return ctx.Value(pictureKey{}) != nil }
