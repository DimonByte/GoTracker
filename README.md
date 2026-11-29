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

I wanted a tracker that I control, but I hate needing Docker containers for something this basic. Thus GoTracker was born.

GoTracker is one executable that holds its own web server, database engine and every asset. Run it, and your browser opens. Your whole library is one SQLite file you can back up, move or open with any SQLite tool.

## What it tracks

Movies · TV · Anime · Books · Comics · Manga · Games · Visual Novels · Game Mods · Board Games · Music · Podcasts

## Quick start

1. Download the file for your system from **[Releases](https://github.com/DimonByte/GoTracker/releases/latest)**. Windows users get `gotracker-…-windows-amd64.exe`.
2. Run it. Your browser opens at `http://127.0.0.1:8085`. On Windows GoTracker sits in the **system tray** (bottom-right): its menu opens the app, shows or hides the log window, opens the data folder, or stops the server.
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
| `-reset-2fa <user>` | turn off two-factor login for someone who lost their phone and recovery codes |
| `-no-tray` | Windows: no tray icon, keep the console window visible |
| `-version` | print the version |

Environment variables: `GOTRACKER_ADDR`, `GOTRACKER_DATA`, `GOTRACKER_NO_BROWSER`, `GOTRACKER_NO_TRAY`, `GOTRACKER_SHOW_CONSOLE` (tray icon but keep the console), `GOTRACKER_ALLOW_PRIVATE_FETCH=1` (let GoTracker fetch from private/LAN addresses, e.g. when your only way out is a proxy on your network — off by default as SSRF protection), `GOTRACKER_DB_PASSPHRASE` (unlock an encrypted database without the unlock page, e.g. when running as a service; it is removed from the environment as soon as it's read).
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
| ![Episodes](docs/screenshots/episodes.jpg) | ![Classic list](docs/screenshots/mal-list.jpg) |
| **Episodes**: thumbnails, synopses, per-episode ratings and a ▶ play button when the file is on your computer | **Classic list view** in the MyAnimeList style, grouped by status, with your mean score |
| ![Import](docs/screenshots/import.jpg) | ![Hover preview](docs/screenshots/hover-preview.jpg) |
| **Import**: pick where your data comes from; files, accounts, Calibre and Playnite | **Hover preview**: rest the mouse on a cover for the background, description, ratings and progress |
| ![2000's theme](docs/screenshots/theme-2000s.jpg) | ![Classic theme](docs/screenshots/theme-classic.jpg) |
| **2000's** theme: glossy blue, bevelled buttons, Tahoma | **Classic** theme: the clean blue-and-white tracker look |

## Features

### Tracking
- **Statuses**: Planning, Watching/Reading/Playing/Listening, Completed, Paused, Dropped, Rewatching. **Rename and recolour them** (Dropped in red, say) and **add your own**, such as *Might Continue*, in Settings → Statuses. Custom statuses get their own library tab.
- **Priority** (Low / Medium / High) on any entry, shown on the cover and sortable.
- **Seasons**: GoTracker splits a show into seasons (from TVmaze, TMDB or TheTVDB) and works out *S2 · E1* from your total progress. Edit the split by hand if a source gets it wrong.
- **Per-episode ratings** (turn on in Settings) with a bar chart of every episode's score.
- **Episode list** on every show and anime: thumbnail, title, air date, synopsis, your rating and a ▶ play button when the episode is on your computer. Mark everything watched up to an episode with one click. (From TVmaze, TMDB, TheTVDB or Kitsu; anime also get AniList and TVmaze thumbnails, and a second image is kept in case the first can't be loaded.)
- **Advanced scoring** (like AniList): score categories such as Story, Characters, Visuals, Audio and Enjoyment (your own list), and optionally let the overall score be their average.
- A **Play now / Read now / Open now** button next to Refresh whenever the entry has local files — it opens the next episode after your progress.
- **Reviews**: besides general notes, write *why* you gave the score. It's shown on the entry's overview.
- **Your rating guide**: describe what each score means to you (*“10 — Masterpiece: unforgettable…”*). The description appears right under the score while you rate, so your scores stay consistent.
- **Favourite characters & people**: star any character, voice actor, actor or crew member in an entry's cast; they collect on the Favorites page.
- **Your timeline** on each entry's Statistics tab: activity squares and milestones such as *“Finished episode 1 · 12 Nov”* and *“Completed — all 12 episodes · 23 Dec”*.
- **Quick inventory entry**: places, stores and editions you've used before are suggested as you type (plus common ones like *Bedroom* or *Storage room*), the last values are remembered, *Bought on* starts at today, and you can save presets such as *Game · Bedroom* or *Blu-ray · Living room*. A copy's page links to price searches on Amazon, eBay (incl. sold listings), PriceCharting, BookFinder, Discogs or Blu-ray.com — opened by you, nothing is scraped.
- **Inventory** for what you own: format, edition, where it's kept, price, purchase date, store, condition, quantity and notes, plus **photos** (the Blu-ray box, the signed copy…). The Owned page totals what you've spent.
- **Your own images**: upload a cover or background for any entry. Click any cover, background or photo to view it full screen.
- **Dates fill themselves in**: switching to *Watching* sets the start date and *Completed* sets the finish date, both right away in the form.
- **Rating systems**: 5 stars (half or whole), 5-point decimal, 10-point (whole or decimal), 100-point, or 3 smileys. Scores are stored at 0–100 precision, so switching systems loses nothing.
- **Drag & drop** a cover onto a status tab, or onto a category in the sidebar to move it (a Game that's really a Visual Novel). Press **✎** on any cover to edit it in a pop-up.
- **Select mode**: tick many entries and change status, priority, owned/favourite, score, tags or category in one go, or remove them. Dragging one of the selected entries drags all of them.
- **+ / −** buttons for score, progress and rewatches. The entry page is split into tabs (Overview, Episodes, Owned, Files, Statistics, Activity). Your score and notes open with **Edit score & progress**, or always show with a setting.
- Progress counters, rewatches, playtime, notes, tags, favorites, custom lists, and an **upcoming episodes** calendar.

### Finding things in your library
- Filters apply as you type. **Advanced filters**: tag, custom status, age rating range, your score, average rating, progress, release year, priority, text in notes, source (e.g. *not linked to TMDB*), local files, missing image or description. Every tag and genre is clickable.
- **Mean score** for each library, in its header.
- The top search bar can search **My libraries (offline)**: every type at once, without going online.
- **Pick one for me** opens a random entry from the current tab (Planning by default).
- The view you choose (covers, list, classic) **sticks** when you switch status tabs, per library.
- **Show all providers** in search and Find metadata: also search sources made for other types — e.g. look up a mod on VNDB from the Game Mods tab; the result is added where you searched.
- Edit **tags and genres as chips**: add, remove, rename and drag to reorder.
- The sidebar shows how many entries are in Owned, Local files, Favorites, Lists and Upcoming.
- **Views**: covers, compact list, or the **classic MyAnimeList list** (#, image, title, score, type, progress, tags, priority), grouped by status in its colours.
- Titles in **Romaji (Western order), Romaji or Native** script, and cast and staff names the same way.
- Statistics: click a day on the heatmap to see exactly what you did that day, and browse the heatmap **year by year**.

### Make it yours
- **Customisable home**: choose, reorder and size the sections, or limit one to a single type. The default is: library by type, statistics summary, activity heatmap, continue, upcoming episodes, recently added, up next, favourites, owned but not started, activity feed.
- **Themes**: Midnight, OLED, Slate, Frost, Forest, Rosé, Light, Sepia, follow-system, plus two that restyle the whole interface — **2000's** and **Classic**. **Icon sets**: Mono, Colourful, Retro and *Corporate 2005*.
- **Hover previews**: rest the mouse on a cover or row to see the background, description, ratings and progress (can be turned off).
- **Accessibility & motion**: high contrast, turn off all animations, or only card hover / progress bar / page fade-in animations. Your system's *reduce motion* setting is respected. Uses the full width of large (1440p, 4K) screens.
- **Translatable**: the interface reads its text from language files — see [Translating GoTracker](#translating-gotracker).
- A faint **random banner** from your library behind the library header, with opacity and blur sliders. 18+ titles are left out unless you turned blur-18+ off.
- A **profile** (avatar, display name, bio) in the user menu at the top right.
- **Status icons** everywhere (Planning, Watching, Completed, Paused, Dropped, Rewatching) and a **collapsible sidebar** (icons only).

### Metadata, with a link to every source
- Covers, backgrounds, descriptions, cast with voice actors, staff, studios, genres, runtimes, episode counts and trailers. **Each field links to the site it came from.**
- **Ratings from several sites side by side**: AniList, MyAnimeList, Kitsu, Shikimori, IMDb, TVmaze, TMDB, Steam, Metacritic, Open Library, Google Books, VNDB, MangaUpdates, BoardGameGeek…
- **Age ratings** (All, PG, 13+, M, 17+, 18+…) as colour-coded badges on every cover and a chip on the entry page; sort and filter by them (unknown ratings sort last). Edit them from a list (or type your own), and let the Metadata manager or a scan fill in missing ones.
- **Works offline**: covers and backgrounds are stored locally, and every other image (cast, characters, search results) is cached the first time you see it.
- **Metadata manager**: lists every entry with a problem (no background, no description, no rating, not linked to its usual source such as TMDB) so you can fix them one by one, or scan and approve fixes in bulk.
- **Per-field sources**: from an entry's *Sources* panel, replace everything from another site or only one field (just the description from AniList, say). In Edit metadata, **↻** next to a field restores it from the linked source if you deleted it by accident.
- **Duplicate finder** with merge, and **manual entries** (with image upload) for anything no database has.

### Search sources — most need no API key
| Tab | Sources |
|---|---|
| Anime / Manga | AniList, Kitsu, MangaDex, MangaUpdates, *MyAnimeList (free client ID)* |
| TV / Movies | TVmaze, *TMDB and TheTVDB with a free key* — **movies need TMDB** |
| Books / Audiobooks / Comics | Open Library, Google Books, Audible, *Hardcover, Comic Vine and Metron (optional key)* |
| Games / VNs / Mods | Steam, VNDB, Modrinth, *IGDB (optional free Twitch key)*, *Giant Bomb (optional key)* |
| Board games | BoardGameGeek (*BGG now requires an application token*) |
| Music / Podcasts | Apple Music, MusicBrainz + Cover Art Archive, Apple Podcasts + RSS, *Spotify and Listen Notes (optional key)* |

### Import, export, sync
| | Sources |
|---|---|
| **Files** | GoTracker backup, **Yamtrack CSV**, **Yamtrack database (`db.sqlite3`)**, MyAnimeList XML, Trakt, TV Time, Simkl, IMDb, Letterboxd, Goodreads, StoryGraph, any CSV |
| **Accounts** | AniList (two-way; **Connect with AniList** signs you in, no token copying), MyAnimeList (official API), Kitsu, Shikimori, VNDB, Open Library, MangaUpdates, Steam (Web API key), PlayStation, Xbox, Trakt |
| **Local** | **Calibre library**: books arrive as owned entries linked to their files, with covers, ratings, tags and your *read* column. **Playnite**: games with playtime, completion status, covers, backgrounds and install folders, exported with [`tools/playnite-export.ps1`](tools/playnite-export.ps1) or the *Library Exporter* extension's CSV |

- Imports **merge**: running one again never creates duplicates, and dated history fills your heatmap.
- Linked accounts **sync** on demand or on a timer. AniList titles are fetched **25 per request** and covers download in parallel, so large lists import quickly.
- **Verbose mode** shows what's happening right now, for example *"Downloading cover & background: Frieren"*.
- **Export** everything to CSV, or as a full backup zip, at any time, and import it back.

### Your files: watch & read
Link a file or folder to an entry (for example *D:\Anime\Darling in the FranXX*) and GoTracker lists the episodes or files in it:
- **Built-in player** (MP4/WebM/most MKV). An episode is marked watched once you pass 85%, and the next one plays automatically. Speed 0.5×–3×, subtitle tracks, your own `.srt`/`.vtt`, subtitle size and sync offset, switching between versions of the same episode (1080p / 720p…), picture-in-picture, theatre mode, resume where you left off, and keyboard shortcuts.
- A **Local files** page in the sidebar lists everything linked to files on this computer.
- **Naming**: episode numbers are read from names like `Darling in the Franxx (2018) S01E08.mkv`, `… - 08.mkv` or `Episode 8.mp4`. `SxxEyy` works best.
- **Subtitles are found automatically**: `.srt`/`.vtt` files next to the video that start with its name (`…S01E08.en.srt`), or in a `Subs`/`Subtitles` folder, matched by name, by episode number, or by a per-episode subfolder (`Subs/Show S01E08/2_English.srt`).
- **Scan media folders** (Local files page): GoTracker walks your media folders, reads titles and years from folder names (`[Group] Show (2018) [1080p]` → *Show*, 2018) and proposes links to your entries. You tick which to link.
- **Built-in reader** for EPUB, PDF and CBZ comics.
- **Open externally** in VLC, Calibre or your default app, or show the file in its folder.
- Admins choose which folders other users may link from (**Admin → Media folders**).

### Privacy & security
- Passwords are hashed with bcrypt. Logins use HttpOnly sessions and CSRF protection, and failed logins are rate-limited.
- **Multiple users**, each with their own library, settings, history and stats.
- **Per-user encrypted vault**: AES-256-GCM with a key derived from *your* password. Other users are never affected. ⚠️ If the password is lost, that data **cannot be recovered**.

  | Encrypted when the vault is on | Not encrypted by the vault (so search, sorting and stats work) |
  |---|---|
  | ✅ Notes and reviews on every entry | Titles in your library, status, score, progress, dates |
  | ✅ Your tags | History, activity, statistics, per-episode ratings |
  | ✅ Inventory location, store and notes | Prices and purchase dates (used for totals) |
  | ✅ Linked-account tokens and keys | Profile, settings, favourites |
  | | Server-wide provider keys an admin sets |

- **Encrypt the whole database** (Admin → Database): covers everything in the right-hand column too, for every user — which titles you have, statuses, scores, dates, history, activity, episode ratings, favourites, profiles and settings. The database is stored as `gotracker.db.enc` (AES-256-GCM, scrypt key) and GoTracker unlocks it into memory when it starts, so search and statistics keep working. You enter the passphrase on an unlock page in the browser, or set `GOTRACKER_DB_PASSPHRASE`. Backups are encrypted as well; changes are saved within about 2 seconds. Images are not encrypted. ⚠️ A lost passphrase can't be recovered.
- **Two-factor login**: a 6-digit code from an authenticator app (Aegis, 2FAS, Google/Microsoft Authenticator, 1Password, Bitwarden…), plus 8 one-time recovery codes. Settings → Account.
- Pages are served compressed, with strict security headers (CSP, no framing, no referrer, permissions policy).
- **Offline mode**: the Online/Offline switch in the top bar (admins) stops every request to the internet — metadata, sync, update checks and image downloads. Pages show only what's stored.
- **No requests to your network**: GoTracker refuses to fetch from private or local addresses (a cover URL typed into Edit metadata can't be used to probe your LAN), only redirects within itself, and checks every imported cover file really is an image.
- Checked on every push by CodeQL, govulncheck and gosec (0 findings; deliberate exceptions are annotated in the code with the reason).
- Automated security checks on every push: CodeQL, govulncheck, gosec and Dependabot. See [SECURITY.md](SECURITY.md).

### Database & maintenance (Admin)
- **Database updates**: when a new GoTracker version changes the database, it upgrades it automatically on start, **after taking a backup**. Admin → Database shows the schema version and whether an update is waiting, with an *Apply database update now* button.
- **Images**: optional compression of downloaded covers, backgrounds and cached images (scaled to a sensible size, saved at the JPEG quality you choose, only kept when smaller), a one-click *Compress existing images*, and a switch to turn the offline image cache off.
- **Second backup location** (an external drive, or a synced cloud folder such as OneDrive, Dropbox or Google Drive), with its own retention and an optional copy of the images.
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

Inside are `gotracker.db` (your library), `backups/` and `images/`, which is organised into folders:

```
images/covers/ab/…      cover art (split by the first two characters so no folder gets huge)
images/backdrops/ab/…   backgrounds
images/local/ab/…       covers copied from Calibre / Playnite
images/uploads/<user>/  your own uploads: custom covers, photos, avatars
images/cache/ab/…       offline cache of cast, character and search images
```
Older flat image folders are reorganised automatically the first time 1.2 starts. With whole-database encryption on, `gotracker.db` is replaced by `gotracker.db.enc` and backups end in `.db.enc`.
- **Portable mode**: put a `data` folder next to the executable.
- **Move it**: Admin → Database → *Move data & restart*.

## Metadata sources and their terms

GoTracker only contacts a site when you search, add, sync or refresh. It sends an honest User-Agent, stays under each site's published rate limit, and never sends personal details. Every source is either an **official API** or one that well-known trackers — Ryot, Yamtrack, MediaTracker, Playnite — use the same way; the unofficial ones show a notice in Admin → Providers. Removed in 1.2: the direct IMDb lookup (IMDb's terms forbid it), Cinemeta (no tracker uses it) and Jikan (a MyAnimeList scraper, replaced by MAL's official API). IMDb ids are still understood — they're looked up through TMDB and TVmaze. Where each source stands:

| Source | Status |
|---|---|
| AniList, Kitsu, Shikimori, MangaDex, MangaUpdates, VNDB, TVmaze, Open Library, MusicBrainz, Cover Art Archive, Modrinth, Google Books | ✅ Public APIs meant for apps like this, used within their limits |
| TMDB, TheTVDB, IGDB, Hardcover, Comic Vine, BoardGameGeek, Giant Bomb, Listen Notes, Metron, Spotify | ✅ Official APIs with your own free key. Every field links back to the site it came from |
| Audible | ⚠️ Public but undocumented catalogue API — the same one Ryot, MediaTracker and Audiobookshelf use. Read-only, slow requests |
| MyAnimeList | ✅ Search, details, ratings and sync all use the **official MAL API** with a free client ID (myanimelist.net/apiconfig), as Yamtrack and Ryot do |
| Steam | ✅ Library sync uses the **official Steam Web API** with your key. ⚠️ Search uses the store's public JSON endpoints, which Valve doesn't document but tolerates (Playnite and Lutris use them too) |
| Apple Music / Podcasts | ⚠️ iTunes Search API: public and meant for this, but limited to about 20 calls a minute, which GoTracker respects |
| Cinemeta, Jikan | ❌ **Removed** — no well-known tracker relies on them (Cinemeta is Stremio's IMDb-derived service; Jikan scrapes MyAnimeList) |
| IMDb (direct) | ❌ **Not supported.** IMDb's conditions of use don't allow automated access and no well-known tracker uses it. IMDb **CSV import** still works (it's your own export) |
| PlayStation | ⚠️ Uses Sony's unofficial app API with your own NPSSO token — the same approach as Playnite's PlayStation plugin. There is no official alternative; use at your own risk |
| Xbox | ⚠️ Uses the third-party OpenXBL service with your own key |

## Translating GoTracker

All interface text that has been moved into the catalog lives in [`internal/web/locales/en.json`](internal/web/locales/en.json) — a flat list of `"key": "text"`. To add a language:

1. Copy `en.json` to `<code>.json` (for example `de.json`) and translate the values. Set `"_name"` to the language's own name (`"Deutsch"`).
2. Either put the file in **`<data folder>/locales/`** and restart GoTracker (no rebuild needed), or add it to `internal/web/locales/` and build — then it's included for everyone.
3. Pick it under **Settings → Preferences → Interface language**.

Keys you don't translate fall back to English. In templates, text is written as `{{t . "nav.home"}}`; moving more strings into the catalog is a welcome contribution.

## Recovering an encrypted database without GoTracker

If the whole database is encrypted (`gotracker.db.enc`) and GoTracker won't start, [`tools/decrypt_db.py`](tools/decrypt_db.py) turns it (or any `*.db.enc` backup) back into a normal SQLite file with the passphrase. It never changes the original.

```powershell
pip install cryptography
python tools\decrypt_db.py "%AppData%\GoTracker\gotracker.db.enc" --out gotracker.db
```

Format: `"GTDBENC1"` | salt (16 bytes) | nonce (12) | AES-256-GCM ciphertext + tag, key = `scrypt(passphrase, salt, N=32768, r=8, p=1, 32)`, with the 8-byte header as additional authenticated data.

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
| Encrypted columns | `entries.notes`, `entries.tags` (a JSON array once decrypted), `entries.review`, `sync_accounts.token`, `inventory.location`, `inventory.store`, `inventory.notes` |

Every other column (titles, statuses, scores, progress, dates, history) is stored unencrypted, so any SQLite tool can read it, e.g. [DB Browser for SQLite](https://sqlitebrowser.org/).
</details>

## Project layout

```
main.go                         start-up, flags, data folder, restart
internal/core/                  domain model + SQLite
  sql_database_controller.go    open, migrations, backups, restore, check & repair
  entry_manager.go              entries, status rules (auto dates), advanced filters, lists, sync accounts
  inventory_manager.go          inventory, photos, episode ratings, bulk edit, category moves, metadata issues
  image_store.go                image folder layout, reorganising, clean-up
  db_encryption.go              whole-database encryption (in-memory, encrypted on disk)
  totp.go                       two-factor login (TOTP + recovery codes)
  people_favorites.go episodes.go  favourite people, episode lists
  metadata_store.go             media rows & external ids
  metadata_merge.go             field-by-field metadata replacement
  history_log.go                audit log
  vault_encryption.go           per-user encryption
  statistics.go / wrapped.go    stats, heatmap, duplicates, year in review
internal/meta/                  metadata providers
  metadata_manager.go           provider registry, search, fetch by id, images, terms-of-use notices
  keyed_providers.go            IGDB, TheTVDB, Hardcover (optional keys)
  more_providers.go             Audible, Giant Bomb, Listen Notes, Metron, Spotify
  episodes.go                   episode lists (TVmaze, TMDB, TheTVDB, Kitsu, AniList)
  mal_official.go               MyAnimeList official API v2
  netguard.go imgcompress.go    SSRF-safe HTTP client + offline mode, image compression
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
  playnite.go                   Playnite JSON / CSV
  backup_export.go              GoTracker CSV/zip export
tools/recover_vault.py          decrypt a vault without GoTracker (emergency recovery)
tools/decrypt_db.py             decrypt an encrypted database / backup without GoTracker
tools/playnite-export.ps1       export a Playnite library for import
tray_windows.go                 Windows system tray icon (console hide/show, stop)
.github/workflows/security.yml  CodeQL, govulncheck, gosec, tests, dependency review
internal/web/                   HTTP server, templates, static assets (embedded)
  unlock.go twofactor.go        encrypted-database unlock page, two-factor login
  netsettings.go i18n.go        offline mode / image settings, translations (locales/*.json)
  local_scan.go subtitles.go    media-folder scan, subtitle discovery
```

## Releases

Every push to `main` builds all six platforms and publishes a release through GitHub Actions (`.github/workflows/release.yml`):
- The version comes from **`version.txt`**. If you raise it, that exact version is released. If you leave it alone, the patch number goes up by one (1.1.0 → 1.1.1).
- Each release is created as a draft, all binaries and `SHA256SUMS.txt` are attached, and only then is it published.