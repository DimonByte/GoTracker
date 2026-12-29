package web

// The online services GoTracker reads metadata, pictures and videos from:
// whose data it is, under what licence, and the notices their terms ask
// apps to show. Shown on About → "Data from online services".
//
// Only what each service's own terms page says is written here; where a
// page doesn't name a licence, the data stays the service's and is used
// under its API terms (linked).

type dataService struct {
	Name, Used, Licence, Notice, Terms string
	Links                              []serviceLink // extra links a service asks for
	SiteOnly                           bool          // Terms is the service's home page: its terms page couldn't be checked
}

type serviceLink struct{ Name, URL string }

// i18n: text
var dataServices = []dataService{
	{Name: "TMDB", Used: "Movies, TV and anime details, pictures, cast", Licence: "TMDB's own data, used under the TMDB API Terms of Use (non-commercial)",
		Notice: "This product uses the TMDB API but is not endorsed or certified by TMDB.", Terms: "https://www.themoviedb.org/api-terms-of-use"},
	{Name: "TheTVDB", Used: "TV, movie and anime details and episode lists", Licence: "Used under TheTVDB's API terms",
		Notice: "Metadata provided by TheTVDB. Please consider adding missing information or subscribing.", Terms: "https://thetvdb.com/api-information",
		Links: []serviceLink{{"TheTVDB.com", "https://thetvdb.com"}}},
	{Name: "TVmaze", Used: "TV details, episodes and air times", Licence: "CC BY-SA 4.0",
		Notice: "TV data from TVmaze.com, licensed CC BY-SA 4.0.", Terms: "https://www.tvmaze.com/api",
		Links: []serviceLink{{"TVmaze.com", "https://www.tvmaze.com"}, {"CC BY-SA 4.0", "https://creativecommons.org/licenses/by-sa/4.0/"}}},
	{Name: "Wikidata", Used: "Movie and TV details, IMDb ids, age ratings", Licence: "CC0 (public domain)", Terms: "https://www.wikidata.org/wiki/Wikidata:Licensing"},
	{Name: "Wikipedia", Used: "Descriptions from Wikidata titles", Licence: "CC BY-SA 4.0",
		Notice: "Descriptions taken from Wikipedia are credited on each title with a link to the article.", Terms: "https://foundation.wikimedia.org/wiki/Policy:Terms_of_Use",
		Links: []serviceLink{{"CC BY-SA 4.0", "https://creativecommons.org/licenses/by-sa/4.0/"}}},
	{Name: "Wikimedia Commons", Used: "Posters and logos for Wikidata titles", Licence: "Each file's own licence",
		Notice: "Each picture shows its author and licence on the title's page, linking to its Commons page.", Terms: "https://commons.wikimedia.org/wiki/Commons:Reusing_content_outside_Wikimedia"},
	{Name: "MusicBrainz", Used: "Music details", Licence: "Core data CC0; supplementary data CC BY-NC-SA 3.0",
		Notice: "Music data from MusicBrainz.", Terms: "https://musicbrainz.org/doc/About/Data_License"},
	{Name: "Cover Art Archive", Used: "Album covers", Licence: "Not stated by the service; covers belong to their owners", Terms: "https://musicbrainz.org/doc/Cover_Art_Archive/API"},
	{Name: "IGDB", Used: "Game and visual novel details", Licence: "Free for non-commercial use under the Twitch Developer Services Agreement", Terms: "https://api-docs.igdb.com/",
		Links: []serviceLink{{"Twitch Developer Services Agreement", "https://www.twitch.tv/p/legal/developer-agreement/"}}},
	{Name: "AniList", Used: "Anime and manga details, characters", Licence: "Used under AniList's API terms", Terms: "https://docs.anilist.co/guide/terms-of-use"},
	{Name: "MyAnimeList", Used: "Anime and manga details, list sync", Licence: "Used under the MyAnimeList API License and Developer Agreement (non-commercial)", Terms: "https://myanimelist.net/static/apiagreement.html"},
	{Name: "Kitsu", Used: "Anime and manga details", Licence: "Used under Kitsu's API terms", Terms: "https://kitsu.docs.apiary.io/"},
	{Name: "MangaDex", Used: "Manga and comics details", Licence: "Used under MangaDex's Acceptable Usage Policy", Notice: "Manga data from MangaDex.", Terms: "https://api.mangadex.org/docs/",
		Links: []serviceLink{{"MangaDex", "https://mangadex.org"}}},
	{Name: "VNDB", Used: "Visual novel details", Licence: "Database ODbL 1.0, contents DbCL 1.0 (some parts have their own terms); API free for non-commercial use", Terms: "https://vndb.org/d17",
		Links: []serviceLink{{"ODbL 1.0", "https://opendatacommons.org/licenses/odbl/1-0/"}}},
	{Name: "Open Library", Used: "Book details and covers", Licence: "The Internet Archive claims no new rights over the data", Terms: "https://openlibrary.org/developers/licensing"},
	{Name: "Google Books", Used: "Book, comic and manga details", Licence: "Used under the Google Books API terms", Notice: "Powered by Google — each Google Books result links to its Google Books page.", Terms: "https://developers.google.com/books/branding"},
	{Name: "Comic Vine", Used: "Comics details", Licence: "Used under Comic Vine's API terms (non-commercial)", Notice: "Comics data from Comic Vine; titles link back to it.", Terms: "https://comicvine.gamespot.com/api/"},
	{Name: "PCGamingWiki", Used: "PC game details: engine, modes, where saves and settings are kept", Licence: "CC BY-NC-SA 3.0 (used non-commercially, with links back)", Notice: "PC game details from PCGamingWiki; each links back to its page.", Terms: "https://www.pcgamingwiki.com/wiki/PCGamingWiki:Copyrights"},
	{Name: "SteamGridDB", Used: "Game covers, backgrounds and logos (your free API key)", Licence: "Pictures by SteamGridDB's community, used under its API terms", Terms: "https://www.steamgriddb.com/api/v2"},
	{Name: "Giant Bomb", Used: "Game details", Licence: "Used under Giant Bomb's API terms (non-commercial)", Terms: "https://www.giantbomb.com/api/"},
	{Name: "RAWG", Used: "Game details (with your free key)", Licence: "Used under the RAWG API terms, with a link back to RAWG on each title", Notice: "Game data from RAWG.", Terms: "https://rawg.io/apidocs",
		Links: []serviceLink{{"RAWG", "https://rawg.io"}}},
	{Name: "OMDb", Used: "Film and show details, with IMDb, Rotten Tomatoes and Metacritic scores (your free API key)", Licence: "CC BY-NC 4.0; personal, non-commercial use only",
		Notice: "Data from OMDb, licensed CC BY-NC 4.0.", Terms: "https://www.omdbapi.com/legal.htm", Links: []serviceLink{{"OMDb", "https://www.omdbapi.com"}, {"CC BY-NC 4.0", "https://creativecommons.org/licenses/by-nc/4.0/"}}},
	{Name: "Bangumi", Used: "Anime, manga, book and game details and scores, mostly in Chinese", Licence: "Title details CC BY-SA, used through its API under the Bangumi developer agreement", Notice: "Title details from Bangumi (bgm.tv), licensed CC BY-SA.", Terms: "https://bgm.tv/about/copyright"},
	{Name: "Jikan", Used: "MyAnimeList anime and manga details without a MyAnimeList key", Licence: "An unofficial, free API for MyAnimeList's public data; MyAnimeList's terms apply to the data", Terms: "https://jikan.moe",
		Links: []serviceLink{{"MyAnimeList", "https://myanimelist.net"}}},
	{Name: "Tenrai", Used: "Jikan's fallback: the same MyAnimeList anime and manga details when Jikan is down", Licence: "A free, unofficial API (in beta) serving MyAnimeList's public catalogue from its own copy; used under its terms, which allow metadata plugins. MyAnimeList's terms apply to the data", Terms: "https://tenrai.org/terms",
		Notice: "Data from MyAnimeList, provided by Tenrai.", Links: []serviceLink{{"MyAnimeList", "https://myanimelist.net"}}},
	{Name: "Spotify", Used: "Music details (with your key)", Licence: "Used under the Spotify Developer Terms: no keeping Spotify's data for good, pictures only cached for a while", Terms: "https://developer.spotify.com/terms"},
	{Name: "Steam", Used: "Game details and your owned games (with a Steam key)", Licence: "Used under the Steam Web API Terms of Use (keep the key private, up to 100,000 calls a day)", Terms: "https://steamcommunity.com/dev/apiterms"},
	{Name: "MangaUpdates", Used: "Manga details", Licence: "Used under MangaUpdates' Acceptable Use Policy, with a link back on each title", Notice: "Manga data from MangaUpdates.", Terms: "https://api.mangaupdates.com/"},
	{Name: "Listen Notes", Used: "Podcast details (with your key)", Licence: "Used under the Listen API Terms of Use", Notice: "Powered by Listen Notes.", Terms: "https://www.listennotes.com/api/terms/"},
	{Name: "Modrinth", Used: "Game mod details", Licence: "Used under Modrinth's Terms of Use (personal, non-commercial)", Terms: "https://modrinth.com/legal/terms"},
	{Name: "Audible", Used: "Audiobook details", Licence: "Audible's own data; its Conditions of Use apply (personal use)", Terms: "https://www.audible.com/legal/conditions-of-use"},
	{Name: "Cinemeta (Stremio)", Used: "IMDb ids and episode lists for films and shows", Licence: "Stremio's public metadata add-on; Stremio's terms apply (personal, non-commercial use)", Terms: "https://www.stremio.com/tos"},
	{Name: "AniDB", Used: "Anime details", Licence: "AniDB's own data; its API rules are on its site", Terms: "https://anidb.net", SiteOnly: true},
	{Name: "Trakt", Used: "Film and TV details, list sync", Licence: "Trakt's own data; its terms are on its site", Terms: "https://trakt.tv", SiteOnly: true},
	{Name: "BoardGameGeek", Used: "Board game details", Licence: "BoardGameGeek's own data; its XML API terms are on its site", Terms: "https://boardgamegeek.com", SiteOnly: true},
	{Name: "Apple Music", Used: "Music details from the iTunes Search API", Licence: "Apple's own data; its terms are on its site", Terms: "https://www.apple.com/legal/", SiteOnly: true},
	{Name: "Apple Podcasts", Used: "Podcast details from the iTunes Search API", Licence: "Apple's own data; its terms are on its site", Terms: "https://www.apple.com/legal/", SiteOnly: true},
	{Name: "Hardcover", Used: "Book details (with your key)", Licence: "Hardcover's own data; its API terms are on its site", Terms: "https://hardcover.app", SiteOnly: true},
	{Name: "Metron", Used: "Comics details (with your account)", Licence: "Metron's own data; its terms are on its site", Terms: "https://metron.cloud", SiteOnly: true},
	{Name: "MangaBaka", Used: "Manga details", Licence: "MangaBaka's own data; its terms are on its site", Terms: "https://mangabaka.org", SiteOnly: true},
	{Name: "Archive of Our Own", Used: "Fanfiction details", Licence: "The works belong to their authors; AO3's Terms of Service apply", Terms: "https://archiveofourown.org", SiteOnly: true},
	{Name: "YouTube", Used: "Trailers played in YouTube's own player when you click play; trailer look-ups with an admin's YouTube Data API key", Licence: "YouTube's Terms of Service and the YouTube API Services Terms apply; YouTube's player collects data as described in Google's Privacy Policy", Terms: "https://www.youtube.com/t/terms",
		Links: []serviceLink{{"YouTube API Services Terms", "https://developers.google.com/youtube/terms/api-services-terms-of-service"}, {"Google Privacy Policy", "https://policies.google.com/privacy"}}},
	{Name: "Niconico", Used: "Videos played in Niconico's own player when you click play; video look-ups through its public search API", Licence: "Niconico's own videos; its terms are on its site", Terms: "https://www.nicovideo.jp", SiteOnly: true},
	{Name: "Shikimori", Used: "Anime and manga ratings and age ratings, list import", Licence: "Shikimori's own data; its terms are on its site", Terms: "https://shikimori.io", SiteOnly: true},
	{Name: "ARM", Used: "Matches an anime's ids between sites, so each can add its rating", Licence: "A free, open-source id-matching service; its terms are on its site", Terms: "https://arm.haglund.dev", SiteOnly: true},
	{Name: "AnimeThemes", Used: "Anime opening and ending videos", Licence: "Videos and data from AnimeThemes.moe, linked and credited where shown", Notice: "Theme videos from AnimeThemes.moe.", Terms: "https://animethemes.moe/about/terms-of-service",
		Links: []serviceLink{{"AnimeThemes", "https://animethemes.moe"}}},
	{Name: "JustWatch (via TMDB)", Used: "Where to watch a film or show in your country", Licence: "TMDB's where-to-watch data is provided by JustWatch, credited where it's shown", Notice: "Where-to-watch data by JustWatch.", Terms: "https://www.themoviedb.org/api-terms-of-use",
		Links: []serviceLink{{"JustWatch", "https://www.justwatch.com"}}},
	{Name: "Steam", Used: "Game details, installed and owned games", Licence: "Valve's data, shown for your personal use under the Steam Web API Terms of Use", Notice: "Steam data from Valve; GoTracker isn't endorsed by Valve.", Terms: "https://steamcommunity.com/dev/apiterms",
		Links: []serviceLink{{"Steam", "https://store.steampowered.com"}}},
	{Name: "BoardGameGeek", Used: "Board game details", Licence: "Used under BoardGameGeek's XML API terms", Terms: "https://boardgamegeek.com/using_the_xml_api"},
	{Name: "Spotify", Used: "Music details (with your key)", Licence: "Spotify's content, used under the Spotify Developer Terms", Terms: "https://developer.spotify.com/terms"},
	{Name: "Listen Notes", Used: "Podcast details (with your key)", Licence: "Used under the Listen Notes API terms", Notice: "Powered by Listen Notes.", Terms: "https://www.listennotes.com/api/terms/"},
	{Name: "Trakt", Used: "Movie and TV details, list sync", Licence: "Used under Trakt's API terms", Terms: "https://trakt.docs.apiary.io/"},
	{Name: "YouTube", Used: "Trailers (embedded player) and trailer search (with your key)", Licence: "Videos belong to their owners; played in YouTube's own player",
		Notice: "By watching trailers or using trailer search here you agree to the YouTube Terms of Service; Google's Privacy Policy applies.", Terms: "https://www.youtube.com/t/terms",
		Links: []serviceLink{{"YouTube Terms of Service", "https://www.youtube.com/t/terms"}, {"Google Privacy Policy", "https://policies.google.com/privacy"}}},
	{Name: "Niconico", Used: "Trailers (embedded player)", Licence: "Videos belong to their owners; played in Niconico's own embedded player, under Niconico's terms", Terms: "https://www.nicovideo.jp/"},
}
