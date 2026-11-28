<p align="center">
  <img src="docs/logo.svg" width="112" alt="GoTracker logo">
</p>

<h1 align="center">GoTracker</h1>

<p align="center">
  <b>A self-hosted tracker for everything you watch, read, play and listen to — in one small executable.</b><br>
  No Docker. No database server. No Python. Download, run, done.
</p>

<p align="center">
  <a href="https://github.com/DimonByte/GoTracker/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/DimonByte/GoTracker?label=release&color=7c5cff"></a>
  <a href="https://github.com/DimonByte/GoTracker/actions/workflows/release.yml"><img alt="Build" src="https://img.shields.io/github/actions/workflow/status/DimonByte/GoTracker/release.yml?label=build"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/runs%20on-Windows%20%7C%20macOS%20%7C%20Linux-2b3346">
  <img alt="Go" src="https://img.shields.io/badge/made%20with-Go-00ADD8">
</p>

<p align="center">
  <img src="docs/screenshots/library.jpg" alt="Anime library" width="49%">
  <img src="docs/screenshots/entry.jpg" alt="Entry details" width="49%">
</p>

---

## Why is this a thing?

> I wanted a tracker that I control, but I hate needing Docker containers for something this basic. Thus GoTracker was born.

GoTracker is one executable that holds its own web server, database engine and every asset. Run it, and your browser opens. Your whole library is one SQLite file you can back up, move or open with any SQLite tool.

## What it tracks

🎬 Movies · 📺 TV · 🍥 Anime · 📚 Books · 💬 Comics · 📖 Manga · 🎮 Games · 💌 Visual Novels · 🔧 Game Mods · 🎲 Board Games · 🎵 Music · 🎙️ Podcasts

## Quick start

1. Download the file for your system from **[Releases](https://github.com/DimonByte/GoTracker/releases/latest)**. Windows users get `gotracker-…-windows-amd64.exe`.
2. Run it. Your browser opens at `http://127.0.0.1:8085`.
3. Create your account. You can choose to encrypt your private data at this point.
4. Search for something, or go to **Import & Sync** and bring your lists over.

<details>
<summary><b>Build it yourself</b></summary>

```powershell
go build -o gotracker.exe .       # this machine
.\build.ps1                        # every platform → dist\   (or ./build.sh)
go test ./...                      # tests
```
No C compiler is needed, because the SQLite engine is pure Go.
</details>

<details>
<summary><b>Command-line options</b></summary>

| Flag | Meaning |
|---|---|
| `-addr 0.0.0.0:8085` | let phones and other PCs on your network connect. The default `127.0.0.1:8085` allows this computer only. |
| `-data <dir>` | use a specific data folder; this overrides the one chosen in Admin |
| `-no-browser` | don't open a browser tab |
| `-backup` / `-repair` | back up, or back up + repair the database, then exit |
| `-reset-password <user>` | reset a forgotten password from the terminal |
| `-version` | print the version |

Environment variables: `GOTRACKER_ADDR`, `GOTRACKER_DATA`, `GOTRACKER_NO_BROWSER`.
</details>

## Screenshots

| | |
|---|---|
| ![Home](docs/screenshots/home.jpg) | ![Statistics](docs/screenshots/stats.jpg) |
| **Home**: you choose which sections appear and in what order | **Statistics**: activity heatmap, time per month, scores, genres… |
| ![Wrapped](docs/screenshots/wrapped.jpg) | ![History](docs/screenshots/history.jpg) |
| **Wrapped**: your year in review | **History**: every change, old → new value, and where it came from |
| ![Quick edit](docs/screenshots/quick-edit.jpg) | ![Reader](docs/screenshots/reader.jpg) |
| **Quick edit**: drag a cover onto a status tab, or press ✎ | **Built-in reader & player** for your own files |
| ![Light theme](docs/screenshots/library-light.jpg) | ![Search](docs/screenshots/search-light.jpg) |
| **Themes**: 8 themes plus follow-system, accent colour, text size, corners | **Search** goes to the right sites for the tab you're on, and results stream in as each site answers |

## Features

### Tracking
- **Statuses**: Planned, Watching/Reading/Playing/Listening, Completed, Paused, Dropped, Rewatching. **Owned** is a separate flag with a format (Blu-ray, Steam, Hardcover…) and has its own page.
- **Dates fill themselves in**: switching to *Watching* sets the start date and *Completed* sets the finish date, both right away in the form.
- **Rating systems**: 5 stars (half or whole), 5-point decimal, 10-point (whole or decimal), 100-point, or 3 smileys. Scores are stored at 0–100 precision, so switching systems loses nothing.
- **Drag & drop** a cover onto a status tab, or press **✎** on any cover, to edit it in a pop-up.
- Progress counters, rewatches, playtime, notes, tags, favorites, custom lists, and an **upcoming episodes** calendar.

### Metadata, with a link to every source
- Covers, backgrounds, descriptions, cast with voice actors, staff, studios, genres, runtimes, episode counts and trailers. **Each field links to the site it came from.**
- **Ratings from several sites side by side**: AniList, MyAnimeList, Kitsu, Shikimori, IMDb, TVmaze, TMDB, Steam, Metacritic, Open Library, Google Books, VNDB, MangaUpdates, BoardGameGeek…
- **Age ratings** (All, PG, 13+, M, 17+, 18+…) shown on every cover; you can sort by them.
- **18+ content** is supported: toggle it per search, set your default, and optionally blur adult covers.
- **Works offline**: covers and backgrounds are stored locally, and every other image (cast, characters, search results) is cached the first time you see it.
- **Metadata scanner**: finds entries with missing data and shows proposed fixes in a list. You tick exactly which titles and fields to replace.
- **Duplicate finder** with merge, and **manual entries** (with image upload) for anything no database has.

### Search sources — no API keys needed
| Tab | Sources |
|---|---|
| Anime / Manga | AniList, MyAnimeList (Jikan), Kitsu, MangaDex, MangaUpdates |
| TV / Movies | TVmaze, Cinemeta (IMDb data), IMDb, *TMDB with an optional free key* |
| Books / Comics | Open Library, Google Books, *Comic Vine (optional key)* |
| Games / VNs / Mods | Steam, VNDB, Modrinth |
| Board games | BoardGameGeek (*BGG now requires an application token*) |
| Music / Podcasts | Apple Music, MusicBrainz + Cover Art Archive, Apple Podcasts + RSS |

### Import, export, sync
| | Sources |
|---|---|
| **Files** | GoTracker backup, **Yamtrack CSV**, **Yamtrack database (`db.sqlite3`)**, MyAnimeList XML, Trakt, TV Time, Simkl, IMDb, Letterboxd, Goodreads, StoryGraph, any CSV |
| **Accounts** | AniList (two-way with a token), MyAnimeList, Kitsu, Shikimori, VNDB, Open Library, Steam, PlayStation, Xbox, Trakt |
| **Local** | **Calibre library**: books arrive as owned entries linked to their files, with covers, ratings, tags and your *read* column |

- Imports **merge**: running one again never creates duplicates, and dated history fills your heatmap.
- Linked accounts **sync** on demand or on a timer. AniList titles are fetched **25 per request** and covers download in parallel, so large lists import quickly.
- **Verbose mode** shows what's happening right now, for example *"Downloading cover & background: Frieren"*.
- **Export** everything to CSV, or as a full backup zip, at any time, and import it back.

### Your files: watch & read
Link a file or folder to an entry (for example *D:\Anime\Darling in the FranXX*) and GoTracker lists the episodes or files in it:
- **Built-in player** (MP4/WebM/most MKV, with subtitles). An episode is marked watched once you pass 85%, and the next one plays automatically.
- **Built-in reader** for EPUB, PDF and CBZ comics.
- **Open externally** in VLC, Calibre or your default app, or show the file in its folder.
- Admins choose which folders other users may link from (**Admin → Media folders**).

### Privacy & security
- Passwords are hashed with bcrypt. Logins use HttpOnly sessions and CSRF protection, and failed logins are rate-limited.
- **Multiple users**, each with their own library, settings, history and stats.
- **Per-user encrypted vault**: turn it on and your notes, tags and linked-account tokens are encrypted with AES-256-GCM, using a key derived from *your* password. Other users are never affected. ⚠️ If the password is lost, that data **cannot be recovered**.
- Titles and scores stay readable so search and statistics keep working. If you want everything encrypted at rest, use disk encryption (BitLocker, FileVault, LUKS).

### Database & maintenance (Admin)
- Schema upgrades run automatically, **after a backup is taken**.
- Backup, download, restore, integrity check, and **Update & repair** (migrate, remove orphans, reindex, vacuum).
- **Move the data folder**: GoTracker copies everything, verifies the copy, switches over and restarts itself.
- **Update check** against GitHub releases, with download links.

### API & automation
Create a token in **Settings → API tokens**. The full reference is in the app at `/api-docs`.

```sh
curl -X POST http://127.0.0.1:8085/api/v1/entries \
  -H "Authorization: Bearer gt_..." -H "Content-Type: application/json" \
  -d '{"type":"anime","provider":"anilist","provider_id":"154587","status":"current"}'
```
Entries, search, stats and scrobbling are covered, plus **Plex / Jellyfin / Emby webhooks** that mark things watched automatically.

## Where is my data?

| OS | Default folder |
|---|---|
| Windows | `%AppData%\GoTracker` (e.g. `C:\Users\you\AppData\Roaming\GoTracker`) |
| macOS | `~/Library/Application Support/GoTracker` |
| Linux | `~/.config/GoTracker` |

Inside are `gotracker.db` (your library), `images/` (covers & backgrounds), `cache/` (offline image cache) and `backups/`.
- **Portable mode**: put a `data` folder next to the executable.
- **Move it**: Admin → Database → *Move data & restart*.

## Recovering an encrypted vault without GoTracker

If GoTracker has a serious problem and won't start, you can still get your encrypted notes, tags and account tokens back. You need the database file and the user's password. [`tools/recover_vault.py`](tools/recover_vault.py) is a small standalone script and needs nothing from GoTracker.

```powershell
pip install cryptography
python tools\recover_vault.py "%AppData%\GoTracker\gotracker.db" YourUsername --out recovered.db --csv my-library.csv
```

- It asks for the password. With a wrong password it stops, and nothing is written.
- **The original database is never changed.** The script writes `recovered.db`, a full copy with that user's data decrypted and their vault switched off. GoTracker can open it like any other database: rename it to `gotracker.db` in a data folder, or restore it from Admin → Database.
- `--csv` also writes your library (titles, statuses, scores, dates and decrypted notes and tags) to a spreadsheet-friendly file.
- It works on backups too (`backups\*.db`), so you can recover from an older copy.

<details>
<summary><b>Vault format, if you'd rather write your own tool</b></summary>

| Part | Details |
|---|---|
| Key | `scrypt(password, salt, N=32768, r=8, p=1, length=32)` |
| Salt | `users.vault` column, JSON `{"salt": …}`. Base64, standard alphabet, no padding |
| Password check | `users.vault` JSON `{"check": …}` decrypts to the text `gotracker-vault` |
| Encrypted value | `"enc:v1:"` + base64(12-byte nonce ‖ AES-256-GCM ciphertext ‖ 16-byte tag) |
| Encrypted columns | `entries.notes`, `entries.tags` (a JSON array once decrypted), `sync_accounts.token` |

Every other column (titles, statuses, scores, progress, dates, history) is stored unencrypted, so any SQLite tool can read it, e.g. [DB Browser for SQLite](https://sqlitebrowser.org/).
</details>

## Other integrations

These were considered and left out:
- **AniDB**: its API needs a registered client and bans clients that request too often, which doesn't suit a self-hosted app. GoTracker covers AniDB's role with AniList, MyAnimeList, Kitsu and Shikimori.
- **IGDB, TheTVDB, Hardcover**: they need API keys or OAuth apps, and could be added as optional providers.

## Project layout

```
main.go                         start-up, flags, data folder, restart
internal/core/                  domain model + SQLite
  sql_database_controller.go    open, migrations, backups, restore, check & repair
  entry_manager.go              entries, status rules (auto dates), lists, sync accounts
  metadata_store.go             media rows & external ids
  metadata_merge.go             field-by-field metadata replacement
  history_log.go                audit log
  vault_encryption.go           per-user encryption
  statistics.go / wrapped.go    stats, heatmap, duplicates, year in review
internal/meta/                  metadata providers
  metadata_manager.go           provider registry, search, fetch by id, images
  ratings.go                    multi-site ratings & age ratings, MangaUpdates
  anime.go video.go books.go games.go audio.go
internal/APIs/                  online sync (API sync controllers)
  api_sync_controller.go        dispatcher
  anilist_sync.go myanimelist_sync.go vndb_sync.go steam_sync.go
  playstation_sync.go xbox_sync.go trakt_sync.go more_sync.go (Kitsu, Shikimori, Open Library)
internal/imports/               files & local libraries
  data_controller.go            merge engine (parallel metadata prefetch)
  file_formats.go               Yamtrack, MAL, Trakt, TV Time, Simkl, IMDb, Letterboxd, Goodreads, StoryGraph, CSV
  local_libraries.go            Yamtrack database, Calibre
  backup_export.go              GoTracker CSV/zip export
tools/recover_vault.py          decrypt a vault without GoTracker (emergency recovery)
internal/web/                   HTTP server, templates, static assets (embedded)
```

## Releases

Every push to `main` builds all six platforms and publishes a release through GitHub Actions (`.github/workflows/release.yml`):
- The version comes from **`version.txt`**. If you raise it, that exact version is released. If you leave it alone, the patch number goes up by one (1.1.0 → 1.1.1).
- Each release is created as a draft, all binaries and `SHA256SUMS.txt` are attached, and only then is it published.