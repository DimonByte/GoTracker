// Package providers loads every data provider. Each one lives in its own
// folder and registers itself with meta.Register in an init function;
// importing this package (the web server does) is all it takes.
//
// The order they're listed and tried in is meta's providerOrder, so moving
// or adding a folder doesn't change which site is asked first.
//
// To add a provider, copy one of the folders (mangabaka is the smallest),
// change the Key/Name/Types and the two calls, and add its import below.
// Helpers several providers share (GetJSON, Q, Setting, CachedToken…) and
// lookups the rating and episode code also needs (AniListGQL, TMDBURL,
// TVDBHeaders, TvmShow…) stay in internal/meta.
package providers

import (
	_ "gotracker/internal/providers/anidb"        // anime (ratings, age ratings)
	_ "gotracker/internal/providers/anilist"      // anime, manga
	_ "gotracker/internal/providers/ao3"          // fanfiction
	_ "gotracker/internal/providers/audible"      // audiobooks
	_ "gotracker/internal/providers/bangumi"      // anime, manga, books, games (Chinese community; keyless)
	_ "gotracker/internal/providers/bgg"          // board games
	_ "gotracker/internal/providers/comicvine"    // comics
	_ "gotracker/internal/providers/giantbomb"    // games
	_ "gotracker/internal/providers/googlebooks"  // books, comics, manga
	_ "gotracker/internal/providers/hardcover"    // books
	_ "gotracker/internal/providers/igdb"         // games, visual novels
	_ "gotracker/internal/providers/itunes"       // music, podcasts
	_ "gotracker/internal/providers/jikan"        // anime, manga (MyAnimeList data, keyless)
	_ "gotracker/internal/providers/kitsu"        // anime, manga
	_ "gotracker/internal/providers/listennotes"  // podcasts
	_ "gotracker/internal/providers/local"        // this computer: Calibre, Playnite, installed games, .nfo, ComicInfo, EPUB
	_ "gotracker/internal/providers/mal"          // anime, manga
	_ "gotracker/internal/providers/mangabaka"    // manga
	_ "gotracker/internal/providers/mangadex"     // manga, comics
	_ "gotracker/internal/providers/mangaupdates" // manga, comics
	_ "gotracker/internal/providers/metron"       // comics
	_ "gotracker/internal/providers/modrinth"     // game mods
	_ "gotracker/internal/providers/musicbrainz"  // music
	_ "gotracker/internal/providers/omdb"         // movies, TV (IMDb, Rotten Tomatoes and Metacritic scores; free key)
	_ "gotracker/internal/providers/openlibrary"  // books
	_ "gotracker/internal/providers/pcgamingwiki" // games (engine, modes, save locations; keyless)
	_ "gotracker/internal/providers/rawg"         // games (free key)
	_ "gotracker/internal/providers/spotify"      // music
	_ "gotracker/internal/providers/steam"        // games, visual novels
	_ "gotracker/internal/providers/steamgriddb"  // game covers, backgrounds, logos (free key)
	_ "gotracker/internal/providers/tmdb"         // movies, TV, anime
	_ "gotracker/internal/providers/trakt"        // movies, TV
	_ "gotracker/internal/providers/tvdb"         // TV, movies, anime
	_ "gotracker/internal/providers/tvmaze"       // TV
	_ "gotracker/internal/providers/vndb"         // visual novels, games
	_ "gotracker/internal/providers/wikidata"     // movies, TV (keyless; IMDb ids)
)
