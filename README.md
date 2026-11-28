# GoTracker

A self-hosted media tracker in a **single executable**: no Docker, no Python, no database server.
Download/build one file, run it, and your browser opens. It works on Windows, macOS and Linux (x64 and ARM).

It tracks **Movies, TV, Anime, Books, Comics, Manga, Games, Visual Novels, Game Mods, Board Games, Music and Podcasts**.

## Quick start

```powershell
go build -o gotracker.exe .
.\gotracker.exe
```

On first run, GoTracker opens `http://127.0.0.1:8085` and asks you to create the admin account.

| Flag | Meaning |
|---|---|
| `-addr 0.0.0.0:8085` | listen on your network too (phone, other PCs). Default is `127.0.0.1:8085`, this machine only |
| `-data <dir>` | where the database, images and backups live (default: your OS config folder, e.g. `%AppData%\GoTracker`. A `data` folder next to the executable wins, which gives you **portable mode**) |
| `-no-browser` | don't open a browser tab on start |
| `-backup` | write a database backup and exit |
| `-repair` | back up, migrate, check and repair the database, then exit |
| `-reset-password <user>` | reset a forgotten password from the terminal |

You can also set these with environment variables: `GOTRACKER_ADDR`, `GOTRACKER_DATA`, `GOTRACKER_NO_BROWSER`.

Build every platform with `.\build.ps1` (or `./build.sh`); binaries land in `dist/`.

## Features

- **Library per type** in a grid or list, with status tabs, filters, genres and sort options, plus one-click **+1 progress** on cards.
- **Statuses**: Planned, Watching/Reading/Playing/Listening, Completed, Paused, Dropped and Rewatching. An **Owned** flag (with format: Blu-ray, Steam, Hardcover…) is separate, and the **Owned** page and the "Owned but not started" home section use it.
- **Rating systems**: 5 stars (half or whole), 5-point decimal, 10-point (whole or decimal), 100-point, or 3 smileys. Scores are stored at 0–100 precision, so switching systems loses nothing.
- **Search per tab**: the search bar searches the right sources for the category you're in, and you can toggle 18+ results.
- **Rich metadata**: covers and backgrounds (cached locally), descriptions, average ratings from several sites, cast/characters and voice actors, staff, studios, genres, runtime, episode counts, trailers and next-episode air dates. **Every field links to the source it came from.**
- **Manual entries** for anything no database has (game mods, rare shows…), with image upload.
- **Metadata scanner**: finds entries with missing data and proposes replacements in a list where you tick exactly which titles and fields to change. Per-entry "Find / replace metadata" uses the same consent screen.
- **Duplicate detection** with merge (it combines progress, scores, dates, notes, history, lists and IDs) or "not duplicates".
- **Statistics**: GitHub/AniList-style activity heatmap, time spent per month and per type (runtime × episodes), score distribution, top genres/creators/studios, streaks and completions per year.
- **Customisable home page**: reorder or hide sections (continue, upcoming episodes, heatmap, stats, recent, planned, favorites, owned, activity…).
- **Custom lists**, favorites, tags, notes, rewatch counts and history you can edit.
- **Upcoming calendar** for airing anime and TV, refreshed automatically.
- **Multiple users**, each with their own library and settings. Passwords are hashed with bcrypt. Sessions use HttpOnly cookies, forms have CSRF protection, logins are rate-limited, and admins can turn self-registration on or off.

## Metadata sources (no API keys needed)

| Type | Sources |
|---|---|
| Anime / Manga | AniList, MyAnimeList (via Jikan), Kitsu, MangaDex |
| TV / Movies | TVmaze, Cinemeta (IMDb data), IMDb search, *TMDB (optional free key)* |
| Books / Comics | Open Library, Google Books, *Comic Vine (optional key)* |
| Games / VNs | Steam store, VNDB |
| Game mods | Modrinth (or manual entry) |
| Board games | BoardGameGeek (*BGG now requires an application token*) |
| Music / Podcasts | Apple Music/iTunes, MusicBrainz + Cover Art Archive, Apple Podcasts + RSS |

Optional keys go in **Admin → Providers**, where you can also turn sources on or off.

## Import, export, sync

**Files:** GoTracker backup (zip/CSV), **Yamtrack CSV**, MyAnimeList XML (also Kitsu's and AniList's MAL-format exports), Trakt export (JSON), TV Time GDPR export, Simkl (CSV/JSON), IMDb ratings/watchlist CSV, Letterboxd zip, Goodreads CSV, StoryGraph CSV, and **any CSV** with a title column.

**Online:** AniList, MyAnimeList and VNDB by username. Steam by profile (a Web API key adds playtime). PlayStation by NPSSO token (played games with playtime). Xbox with an OpenXBL key. Trakt with a client ID.

Accounts you link can **sync** on demand or on a timer. **AniList sync is two-way** when you add an access token: your changes get pushed.

Imports **merge**: re-importing never creates duplicates, existing entries keep the furthest progress, and dated history fills the heatmap.

**Export:** a full backup zip (entries with all metadata, history and lists) or plain CSVs, at any time from Import & Sync. You can re-import any of these.

## Database & maintenance (Admin → Database)

- SQLite is compiled into the binary (pure Go, so no CGO). Updating GoTracker updates SQLite.
- Schema upgrades run automatically on start, and **a backup is written first**.
- One-click backup, database download, restore (from the backup list or an uploaded `.db`), integrity check, and **Update & repair** (backup, migrate, remove orphans, reindex, analyze, vacuum, re-check).
- Optional automatic backups every N hours. The newest 30 backups are kept.

## API & automation

Create a token in **Settings → API tokens**, then see **/api-docs** in the app. In short:

```sh
curl -X POST http://127.0.0.1:8085/api/v1/entries \
  -H "Authorization: Bearer gt_..." -H "Content-Type: application/json" \
  -d '{"type":"anime","provider":"anilist","provider_id":"154587","status":"current"}'
```

There are endpoints for entries (list/get/add/patch/delete), search, stats and scrobbling, plus **Plex, Jellyfin and Emby webhooks** that mark things watched automatically.

## Development

```powershell
go test ./...                                   # unit tests
$env:GOTRACKER_LIVE=1; go test ./internal/meta -run Live -v   # hits the real provider APIs
```

Layout: `internal/core` (models, SQLite, rules, stats, backups), `internal/meta` (providers),
`internal/imports` (file formats, online pulls, AniList push), `internal/web` (HTTP, templates, static assets embedded in the binary).
