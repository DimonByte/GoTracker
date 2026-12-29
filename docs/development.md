[← Back to the README](../README.md)

# Development & releases

How the parts fit together, and the rules to keep, are in [CLAUDE.md](../CLAUDE.md). It's written for coding assistants, but reads just as well for people. What is stored and sent is in [data-map.md](data-map.md).

## Build & test

```powershell
go build -o gotracker.exe .       # this machine
.\build.ps1                        # every platform → dist\   (or ./build.sh)
go test ./...                      # tests (most live in test/<package>/)
```
No C compiler is needed, because the SQLite engine is pure Go.

## Third-party licences

`THIRD_PARTY_LICENSES.txt` lists the licence of every module compiled into GoTracker (and Go's own). It is embedded in the binary (Settings menu → **About & licences**) and shipped with every release. After adding, removing or updating a dependency, regenerate it and commit the result; CI fails while it is out of date:

```powershell
go run ./tools/genlicenses            # writes THIRD_PARTY_LICENSES.txt
go run ./tools/genlicenses -check     # what CI runs
go run ./tools/genlocales             # after adding or changing text: writes internal/web/locales/en.json
go run ./tools/genlocales -check      # what CI runs
```

If Windows' Controlled Folder Access blocks the write (`go run` builds a new temporary program each time), use `go run ./tools/genlicenses -stdout > THIRD_PARTY_LICENSES.txt`.

## Project layout

```
main.go                         start-up, flags, data folder, restart
internal/core/                  domain model + SQLite
  database.go                   open, migrations, backups, restore, check & repair
  models.go                     media, entries, users, people
  media_types.go status_rating.go  libraries (built-in and custom), statuses, rating systems
  user_settings.go              user settings, the home page layout, defaults (default_settings.json, embedded)
  text_dates.go                 date and title helpers
  entry_manager.go              entries, status rules (auto dates), advanced filters, lists, sync accounts
  inventory_manager.go          inventory, photos, episode ratings, bulk edit, category moves, metadata issues
  image_store.go                image folder layout, reorganising, clean-up
  db_encryption.go              whole-database encryption (in-memory, encrypted on disk)
  totp.go                       two-factor login (TOTP + recovery codes)
  people_favorites.go episodes.go  favourite people, episode lists
  metadata_store.go             media rows & external ids
  voices.go                     voice actors in every language
  media_lookups.go              answers of sites kept per title (people, theme songs)
  metadata_merge.go             field-by-field metadata replacement
  history_log.go                audit log
  vault_encryption.go           per-user encryption
  statistics.go / wrapped.go    stats, heatmap, duplicates, year in review
  watch_tiers.go                watch orders, tier list, backlog keeps, on this day
internal/meta/                  metadata providers
  metadata_manager.go           provider registry, search, fetch by id, images, terms-of-use notices
  keyed_providers.go            IGDB, TheTVDB, Hardcover (optional keys)
  episodes.go                   episode lists (TVmaze, TMDB, TheTVDB, Kitsu, AniList)
  mal_official.go               MyAnimeList official API v2
  netguard.go imgcompress.go    SSRF-safe HTTP client + offline mode, image compression
  ratings.go                    multi-site ratings & age ratings, MangaUpdates
  anime.go video.go books.go audio.go  search helpers by kind (sites themselves are in internal/providers)
internal/providers/<site>/       one folder per metadata site (Audible, Giant Bomb, TMDB…), plus local/ (Calibre, Playnite, NFO…)
internal/apis/                  online sync
  online.go                     dispatcher (which service to pull from)
  anilist_sync.go myanimelist_sync.go vndb_sync.go steam_sync.go
  playstation_sync.go xbox_sync.go trakt_sync.go kitsu_sync.go shikimori_sync.go openlibrary_sync.go
internal/imports/               files & local libraries
  apply.go                      merge engine (parallel metadata prefetch)
  file_formats.go               Yamtrack, MAL, Trakt, TV Time, Simkl, IMDb, Letterboxd, Goodreads, StoryGraph, CSV
  local_libraries.go            Yamtrack database, Calibre
  playnite.go                   Playnite JSON / CSV
  launchers.go game_folders.go  installed games: Steam, Epic, GOG, Ubisoft, Amazon, itch.io, Xbox
  discs.go                      what a DVD, Blu-ray or CD is
  backup_export.go export_formats.go  GoTracker CSV/zip export, files for other trackers
tools/recover_vault.py          decrypt a vault without GoTracker (emergency recovery)
tools/decrypt_db.py             decrypt an encrypted database / backup without GoTracker
tools/playnite-export.ps1       export a Playnite library for import
tray_windows.go                 Windows system tray icon (console hide/show, stop)
.github/workflows/security.yml  CodeQL, govulncheck, gosec, tests, dependency review
internal/web/                   HTTP server, templates, static assets (embedded)
  unlock.go twofactor.go        encrypted-database unlock page, two-factor login
  https.go                      HTTPS on the same port, GoTracker's own certificate
  offline_images.go i18n.go     online services switch / image settings, translations (locales/*.json)
  entry_actions.go              entry page actions: inventory, uploads, moves, bulk edit, episode ratings
  handlers_settings.go          Settings (each tab saves only its own part)
  data_providers.go handlers_data.go  Data Providers: sources, keys, sync accounts, import / export
  database_admin.go             Admin → Database (backups, migration) and Admin → Encryption
  anilist_oauth.go plex_signin.go  "Sign in with AniList / Plex"
  history.go stats_badges.go    history, Wrapped, quick edit; statistics and badges
  library_tools.go              tier list, backlog cleanup
  compare.go                    scores next to another account's or a list file's
  entry_story.go taste_drift.go  watch orders, finish-by, your history with a title; taste by year
  previously_on.go              the player's "Previously on" card
  local_scan.go subtitles.go    media-folder scan, subtitle discovery
  entry_people.go              everyone in a title, and its kept theme songs
  episode_view.go              the Episodes tab and the episode window
  cast_voices.go people.go      the cast by language, Characters & People
  schedule.go quick_job.go      Scheduled jobs; work that runs as a job when it takes long
  strips.go streaming.go        seek bar previews made ahead of time, limits on playing videos
  game_launch.go discs.go       starting games, the disc drive
  discord.go container.go       Discord activity, what a container can't do
  page_rev.go                   tells an open page that its library changed
  cache_keep.go                 keep / refresh cached pictures of library titles (Admin → Storage)
  safe_path.go                  the guard every local file path goes through before it is opened
tools/genlicenses/              writes THIRD_PARTY_LICENSES.txt
tools/genlocales/               collects the interface text into locales/en.json
test/                           tests, one folder per package; files are named by feature
                                (test/web: settings, data_providers, entry, library, people…)
```

## Workflows
| File | When | What |
|---|---|---|
| `security.yml` | every push to develop and pull request, weekly, before a release | CodeQL, gosec, govulncheck, tests, workflow checks |
| `docker.yml` | when the image or the code changes; after a release | builds, starts and scans the image; publishes it to ghcr.io only after a release |
| `release.yml` | push to main | builds every platform, signs a record of each file, publishes |
| `scorecard.yml` | push to main, weekly | OpenSSF Scorecard |

Actions are pinned to a commit, with the version in a comment; Dependabot updates both. The first time the image is published, GitHub makes the package private: open it under the profile's Packages and set it to public.

## Releases

Every push to `main` builds all six platforms and publishes a release through GitHub Actions (`.github/workflows/release.yml`):
- The version comes from **`version.txt`**. If you raise it, that exact version is released. If you leave it alone, the patch number goes up by one (1.1.0 → 1.1.1).
- Each release is created as a draft, all binaries and `SHA256SUMS.txt` are attached, and only then is it published.
