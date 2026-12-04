[← Back to the README](../README.md)

# Metadata sources & their terms

## Search sources — most need no API key
| Tab | Sources |
|---|---|
| Anime / Manga | AniList, Kitsu, MangaDex, MangaUpdates, MangaBaka, *MyAnimeList (free client ID)*, *AniDB (your registered client; ratings, 18+ flag and details by id — no search)* |
| TV / Movies | TVmaze, Wikidata, *TMDB, TheTVDB and Trakt with a free key* — Wikidata works for movies without a key; TMDB gives the fullest details |
| Books / Audiobooks / Comics | Open Library, Google Books, Audible, *Hardcover, Comic Vine and Metron (optional key)* |
| Games / VNs / Mods | Steam, VNDB, Modrinth, *IGDB (optional free Twitch key)*, *Giant Bomb (optional key)* |
| Board games | BoardGameGeek (*BGG now requires an application token*) |
| Music / Podcasts | Apple Music, MusicBrainz + Cover Art Archive, Apple Podcasts + RSS, *Spotify and Listen Notes (optional key)* |

## Metadata sources and their terms

GoTracker only contacts a site when you search, add, sync or refresh. It sends an honest User-Agent, stays under each site's published rate limit, and never sends personal details. Every source is either an **official API** or one that well-known trackers — Ryot, Yamtrack, MediaTracker, Playnite — use the same way; the unofficial ones show a notice under Data Providers. Removed in 1.2: the direct IMDb lookup (IMDb's terms forbid it), Cinemeta (no tracker uses it) and Jikan (a MyAnimeList scraper, replaced by MAL's official API). IMDb ids are still understood — they're looked up through TMDB and TVmaze. Where each source stands:

| Source | Status |
|---|---|
| AniList, Kitsu, Shikimori, MangaDex, MangaUpdates, VNDB, TVmaze, Open Library, MusicBrainz, Cover Art Archive, Modrinth, Google Books | ✅ Public APIs meant for apps like this, used within their limits |
| Wikidata, Wikipedia, Wikimedia Commons | ✅ Public Wikimedia APIs, used as their robot policy asks (an identifying User-Agent, one request at a time and under 5 a second across all Wikimedia sites). Wikidata's data is CC0; Wikipedia text is shown with a link to the article and its CC BY-SA 4.0 license; a Commons picture is used only when its license is stated, and shows its author and license |
| TMDB, TheTVDB, IGDB, Hardcover, Comic Vine, BoardGameGeek, Giant Bomb, Listen Notes, Metron, Spotify | ✅ Official APIs with your own free key. Every field links back to the site it came from |
| AniDB | ✅ Official HTTP API with your own registered client name (anidb.net → Settings → HTTP client). GoTracker waits 2.5 s between requests and keeps answers for a day, as AniDB asks |
| ARM (arm.haglund.dev) | ✅ Free id-mapping API used by many trackers: links an anime's MyAnimeList id to its AniDB, TMDB and IMDb ids so those sites can add ratings and age ratings |
| Audible | ⚠️ Public but undocumented catalogue API — the same one Ryot, MediaTracker and Audiobookshelf use. Read-only, slow requests |
| MyAnimeList | ✅ Search, details, ratings and sync all use the **official MAL API** with a free client ID (myanimelist.net/apiconfig), as Yamtrack and Ryot do |
| Steam | ✅ Library sync uses the **official Steam Web API** with your key. ⚠️ Search uses the store's public JSON endpoints, which Valve doesn't document but tolerates (Playnite and Lutris use them too) |
| Apple Music / Podcasts | ⚠️ iTunes Search API: public and meant for this, but limited to about 20 calls a minute, which GoTracker respects |
| PlayStation | ⚠️ Uses Sony's unofficial app API with your own NPSSO token — the same approach as Playnite's PlayStation plugin. There is no official alternative; use at your own risk |
| Xbox | ⚠️ Uses the third-party OpenXBL service with your own key |

## Your own providers

Every user can choose their own sources in **Settings → Metadata providers**: switch sites off for yourself, or enter your own API keys (they replace the admin's key for your searches, refreshes and scans). Sites an admin turned off stay off.

The **metadata scanner** (Metadata → Scan & fix in bulk) can also ask only a few sites — for example just MyAnimeList and Shikimori to fix age ratings quickly. Tick *Re-check age ratings that came only from Kitsu* to have it offer the stricter rating: Kitsu rates many teen titles PG, while MyAnimeList-based sites rate them PG-13.
