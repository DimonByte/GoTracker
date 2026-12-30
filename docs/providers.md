[← Back to the README](../README.md)

# Metadata sources & their terms

## Search sources — most need no API key
| Tab | Sources |
|---|---|
| Anime / Manga | AniList, Kitsu, MangaDex, MangaUpdates, MangaBaka, Google Books (manga volumes), *MyAnimeList (free client ID)*, Jikan (off by default, see below), Bangumi (off by default, mostly Chinese), *AniDB (your registered client; ratings, 18+ flag and details by id — no search)* |
| TV / Movies | TVmaze, Wikidata, *TMDB, TheTVDB, Trakt and OMDb with a free key* — Wikidata works for movies without a key; TMDB gives the fullest details |
| Books / Audiobooks / Comics | Open Library, Google Books, Audible, *Hardcover, Comic Vine and Metron (optional key)* |
| Games / VNs / Mods | Steam, VNDB, Modrinth, *IGDB (optional free Twitch key)*, *Giant Bomb (optional key)*, *RAWG (free key)* |
| Board games | BoardGameGeek (*BGG now requires an application token*) |
| Music / Podcasts | Apple Music, MusicBrainz + Cover Art Archive, Apple Podcasts + RSS, *Spotify and Listen Notes (optional key)* |
| Fanfiction | Archive of Our Own; ebooks and PDFs from your media folders and Calibre |
| Theatre Plays / Courses & Lectures | No online source: add them by hand, or from your media folders (videos; Courses also ebooks, PDFs and audio) |
| Every library | **Local media:** Calibre, Playnite, installed Steam / Epic / GOG games, `.nfo` files, ComicInfo and EPUB details, read from disk (nothing is sent anywhere). Data Providers → Media folders |

## Metadata sources and their terms

**Every site starts off.** A site is turned on only after you (or, for the whole server, an admin) read and agree to its licence and terms, in first-time setup or under Data Providers. After that, GoTracker contacts a site when you search, add, sync or refresh, and for the few things [listed here](data-map.md#sent-over-the-internet) that it looks up by itself, such as a new episode's date. It sends an honest User-Agent, stays under each site's published rate limit, and never sends personal details. Every source is either an **official API** or one that well-known trackers — Ryot, Yamtrack, MediaTracker, Playnite — use the same way; the unofficial ones show a notice under Data Providers. Each one's licence, terms and the credit it asks for are also listed on the **About** page. In 2.0, after a licensing and terms-of-service review, the providers that broke other services' terms were removed. Removed in 1.2: the direct IMDb lookup (IMDb's terms forbid it), Cinemeta (no tracker uses it) and Jikan (a MyAnimeList scraper, replaced by MAL's official API). Jikan came back in 2.2 as an optional spare that starts off (see its row). IMDb ids are still understood — they're looked up through TMDB and TVmaze. Where each source stands:

| Source | Status |
|---|---|
| AniList, Kitsu, MangaDex, MangaUpdates, MangaBaka, VNDB, TVmaze, Open Library, MusicBrainz, Cover Art Archive, Modrinth, Google Books | ✅ Public APIs meant for apps like this, used within their limits |
| Shikimori | ✅ Public API: ratings and age ratings for anime and manga, and importing your list from your own account |
| Wikidata, Wikipedia, Wikimedia Commons | ✅ Public Wikimedia APIs, used as their robot policy asks (an identifying User-Agent, one request at a time and under 5 a second across all Wikimedia sites). Wikidata's data is CC0; Wikipedia text is shown with a link to the article and its CC BY-SA 4.0 license; a Commons picture is used only when its license is stated, and shows its author and license |
| TMDB, TheTVDB, Trakt, IGDB, Hardcover, Comic Vine, BoardGameGeek, Giant Bomb, Listen Notes, Metron, Spotify | ✅ Official APIs with your own free key. Every field links back to the site it came from |
| AniDB | ✅ Official HTTP API with your own registered client name (anidb.net → Settings → HTTP client). GoTracker waits 2.5 s between requests and keeps answers for a day, as AniDB asks |
| ARM (arm.haglund.dev) | ✅ Free id-mapping API used by many trackers: links an anime's MyAnimeList id to its AniDB, TMDB and IMDb ids so those sites can add ratings and age ratings |
| Audible | ⚠️ Public but undocumented catalogue API — the same one Ryot, MediaTracker and Audiobookshelf use. Read-only, slow requests |
| MyAnimeList | ✅ Search, details, ratings and sync all use the **official MAL API** with a free client ID (myanimelist.net/apiconfig), as Yamtrack and Ryot do |
| Steam | ✅ Library sync uses the **official Steam Web API** with your key. ⚠️ Search uses the store's public JSON endpoints, which Valve doesn't document but tolerates (Playnite and Lutris use them too) |
| Apple Music / Podcasts | ⚠️ iTunes Search API: public and meant for this, but limited to about 20 calls a minute, which GoTracker respects |
| PlayStation | ⚠️ Uses Sony's unofficial app API with your own NPSSO token — the same approach as Playnite's PlayStation plugin. There is no official alternative; use at your own risk |
| Xbox | ⚠️ Uses the third-party OpenXBL service with your own key |
| Archive of Our Own | ⚠️ AO3 has no API, so GoTracker reads a work's public page (title, author, fandoms, rating, tags, chapters, words, kudos) — only when you search, add or refresh, never the story text, and at most one page every 5 seconds |
| YouTube, Niconico | ✅ Trailers play in each site's own embedded player; nothing is loaded from YouTube until you agree to Google's Privacy Policy and YouTube's terms (on an entry page or in Settings → Previews & sounds), and then only when a trailer is shown or you press Load. Trailer search on YouTube uses the official YouTube Data API with your key. Watching YouTube trailers here means agreeing to YouTube's Terms of Service |
| Jikan (api.jikan.moe) | ⚠️ **Off by default.** An unofficial API that reads MyAnimeList's public pages; it isn't run by MyAnimeList. It's there as a second keyless anime and manga source for when AniList is down; the official MyAnimeList API (free client ID) is preferred. An admin turns it on under Data Providers, after a warning. GoTracker asks it at most once a second (Jikan allows 3 a second and 60 a minute), only when you search, add or refresh, and leaves it alone for a minute if it says "too many requests". It's read-only, MyAnimeList's terms apply to the data, and titles keep their MyAnimeList id and link. Used the same way by Jellyfin's MyAnimeList metadata plugin |
| Tenrai (api.tenrai.org) | ⚠️ Jikan's fallback, so it's on and off with Jikan. When Jikan can't be reached or fails, the same request goes to Tenrai, a separate free, unofficial API (in beta) that serves MyAnimeList's catalogue in Jikan's format from its own copy, so no request reaches MyAnimeList. Its [terms](https://tenrai.org/terms) allow metadata plugins without a key, at up to 4 requests a second and 120 a minute; GoTracker asks at most once a second and backs off for a minute after "too many requests". Fields it fills say "MyAnimeList (Tenrai)". Jellyfin's MyAnimeList metadata plugin uses it too |
| AnimeThemes | ✅ Public API for anime opening and ending videos. GoTracker links to the videos on AnimeThemes and credits it on the panel. It has a switch under Data Providers → Other lookups |
| OMDb | ✅ Official API with your own free key (1,000 requests a day). [Its terms](https://www.omdbapi.com/legal.htm) allow **personal, non-commercial** use, and its content is CC BY-NC 4.0, so leave it off on a server run for a business or the public. It gives IMDb, Rotten Tomatoes and Metacritic scores in one request. No posters are taken from it: its poster service is for patrons |
| Listen Notes | ✅ Official API with your own key, to find podcasts. [Its terms](https://www.listennotes.com/api/terms/) don't allow keeping its details on the free and Pro plans, so GoTracker keeps only the id and dates; the details come from Apple Podcasts (which has to be on) and the podcast's own feed |
| Bangumi (bgm.tv) | ✅ **Off by default**, because most of its text is Chinese. [Its developer agreement](https://bgm.tv/about/copyright) invites apps built on its API. Title details are CC BY-SA, and each title credits and links to Bangumi. GoTracker only uses the API, only for what you search, add or refresh, and names itself in its User-Agent as Bangumi asks. The agreement also says to delete what came from it once an app stops using the API: clear a title's details, or refresh it from another site |
| Komga, Kavita | ✅ Open-source servers you run yourself. GoTracker reads your series and progress with your own API key and changes nothing there |
| RAWG | ✅ Official API with your own free key; RAWG asks for a link back, which every RAWG field and the entry's sources have |
| Studio logos | ✅ From sites already in this list, when they are on: Jikan and TMDB for anime, films and shows, IGDB for games. A studio is looked up once |
| Pictures of people | ✅ From AniList and TMDB, through their official APIs, when they are on: by name, only for somebody on screen who has no picture. A character is only matched when they are in one of the same titles |
| JustWatch (through TMDB) | ✅ "Where to watch" uses TMDB's watch providers with your TMDB key. TMDB gets that data from JustWatch, so the panel says "Data by JustWatch" and links to it. GoTracker never reads JustWatch itself (JustWatch has no public API, and its terms don't allow scraping) |
| HowLongToBeat | ↗ No public API, and its terms don't allow scraping: GoTracker only links to a search on its site from a game's page. Times to beat come from IGDB's official API instead, or from you |
| Epic Games, GOG | ✅ No public library APIs. GoTracker reads only files on your own computer: the launchers' install records (installed games) and the Heroic Games Launcher's library cache (games you own there). Nothing is sent anywhere |
| Open Library (ISBN) | ✅ Barcode scanning looks a book's ISBN up on Open Library's public API. Other barcodes (films, games) have no free lookup that allows this, so you type the title instead |

### Checked in December 2026

- **TMDB** allows keeping details for six months: they are fetched again at five (Other lookups → *Keeping TMDB details up to date*). It also asks for its logo; GoTracker shows the required sentence but no logo yet.
- **Google Books** and **Listen Notes** ask for a "Powered by" logo; GoTracker credits them in words.
- **TVmaze** (20 requests every 10 seconds) and **Comic Vine** (200 an hour) have limits that GoTracker keeps by itself.
- **YouTube** plays in its own player, with the page's address sent as it asks, and only after you press play.


## FFmpeg, HLS and Dolby TrueHD

GoTracker is under the MIT licence and contains no video or sound codec. FFmpeg is a separate program that you install (LGPL or GPL, depending on the build); GoTracker only starts it, so its licence doesn't reach GoTracker's code. The Docker image does include FFmpeg, with [its notice](../FFMPEG-NOTICE.txt). HLS is an open specification (RFC 8216). Some formats, H.264 and HEVC among them, are covered by patents: a business that offers GoTracker with FFmpeg should check. "Dolby" and "TrueHD" are Dolby's trademarks, used here only to name the format.

## Your own providers

Admins set up the sites and keys for the whole server in **Data Providers → Global metadata**, and the order each library asks them in under **Admin → Libraries**. Every user can then choose their own sources in **Data Providers → My metadata**: switch sites off for yourself, or enter your own API keys (they replace the admin's key for your searches, refreshes and scans). Sites an admin turned off stay off. The Overview's **Applies to** column says which sites are set up once for everyone and which are per user.

**Other lookups** (Data Providers) lists what GoTracker asks for besides searches and a title's own details: ratings from other sites, Shikimori, ARM, AnimeThemes, voice actors, the full cast and staff, episode pictures, where to watch, movie series, studio logos, pictures of people and the release radar. Each row says which sites it asks and when, and has a switch for you; admins also have one for the whole server, and *Toggle both* to turn the two on or off together. A lookup never asks a site that is off.

Turning a site off covers its **pictures** too. Covers, faces and episode pictures that are already stored stay, but none is downloaded (again) from its picture servers until it is on, also when an import or another site links to one. MyAnimeList and Jikan share theirs, so either being on is enough.

The **metadata scanner** (Metadata in the sidebar) can also ask only a few sites — for example just MyAnimeList and Shikimori to fix age ratings quickly. Tick *Re-check age ratings that came only from Kitsu* to have it offer the stricter rating: Kitsu rates many teen titles PG, while MyAnimeList-based sites rate them PG-13.
