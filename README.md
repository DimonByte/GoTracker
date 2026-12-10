<p align="center">
  <img src="docs/logo.svg" width="112" alt="GoTracker logo">
</p>

<h1 align="center">GoTracker</h1>

<p align="center">
  <b>A self-hosted customizable media and inventory tracker, for everything you watch, read, play and listen to — in one small executable.</b><br>
  No Docker. No database server. No Python — Download, run, done.
  <br><i>-Media tracker, physical and digital inventory tracker, video player, EPUB reader, music player, games list manager-</i>
</p>

<p align="center">
  <a href="https://github.com/DimonByte/GoTracker/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/DimonByte/GoTracker?label=release&color=7c5cff"></a>
  <a href="https://github.com/DimonByte/GoTracker/actions/workflows/release.yml"><img alt="Build" src="https://img.shields.io/github/actions/workflow/status/DimonByte/GoTracker/release.yml?label=build"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/runs%20on-Windows%20%7C%20macOS%20%7C%20Linux-2b3346">
  <img alt="Go" src="https://img.shields.io/badge/made%20with-Go-00ADD8">
</p>

<p align="center">
  <img src="docs/screenshots/library.jpg" alt="Anime library" width="49%">
  <img src="docs/screenshots/entry.jpg" alt="Entry page with the trailer playing" width="49%">
</p>

---

## Why is this a thing?

I wanted an all-in-one advanced media tracker that I control that had physical media inventory tracking, but I hate installing Docker containers on my local machine. Thus GoTracker was born.

GoTracker is one executable that holds its own web server, database engine and every asset. Run it, and your browser opens. Your whole library is one SQLite file you can back up, move or open with any SQLite tool.

## What it tracks (Libraries List)

Movies · TV · Anime · Books · Comics · Manga · Games · Visual Novels · Game Mods · Board Games · Music · Podcasts · Fanfiction · Theatre Plays · Courses & Lectures

(You can add custom libraries in Administration > Libraries. You can also mark an entry/entries as an owned item in these libraries)

## Quick start

1. Download the file for your system from **[Releases](https://github.com/DimonByte/GoTracker/releases/latest)**. Windows users get `gotracker-…-windows-amd64.exe`.
2. Run it. Your browser opens at `http://127.0.0.1:8085`. On Windows GoTracker sits in the **system tray** (bottom-right): its menu opens the app, shows or hides the log window, opens the data folder, or stops the server.
3. Create your account. You can choose to encrypt your private data at this point.
4. Search for something, or go to **Import & Sync** and bring your lists over.

More: [install & command-line options](docs/configuration.md) · [build it yourself](docs/development.md)

## Highlights

- **Tracking**: custom statuses, priorities, auto-filling start and end dates when changing a entry's status, seasons & episode count and metadata, per-episode ratings, advanced scoring, reviews, an inventory of what you own, drag & drop and bulk edits. → [All features](docs/features.md)
- **Metadata from 25+ sites**, each field linking to its source, with ratings side by side and age ratings. Most sources need no API key. → [Sources & their terms](docs/providers.md)
- **Import & sync** from AniList, MyAnimeList, Trakt, Steam, Letterboxd, Goodreads, Yamtrack, Calibre, Playnite and more. Imports merge and never duplicate. → [Import, export & sync](docs/importing.md)
- **Your own files**: a built-in video player (subtitles, auto-next, marks episodes watched) and an EPUB/PDF/CBZ reader. → [Watch & read](docs/local-files.md)
- **Privacy**: multiple users, a per-user encrypted vault, optional whole-database encryption, two-factor login and an offline mode. → [Encryption & security](docs/encryption.md)
- **REST API** plus Plex / Jellyfin / Emby webhooks. → [API & automation](docs/api.md)
- **On the sofa**: a TV view you move around with arrow keys, a remote or a game controller, and **Play now** to pick something and start it.

## Guides

| Guide | What's in it |
|---|---|
| [Install & configure](docs/configuration.md) | downloads, command-line flags, environment variables |
| [Features](docs/features.md) | everything GoTracker does, by area |
| [Encryption, 2FA & security](docs/encryption.md) | the vault, whole-database encryption, two-factor login, network protections |
| [**Recovering data without GoTracker**](docs/recovery.md) | decrypt a database or vault with a standalone script if GoTracker won't start |
| [Data folder & backups](docs/data-and-backups.md) | where your data lives, image folders, backups, moving the folder, database updates |
| [Import, export & sync](docs/importing.md) | supported files, accounts and local libraries |
| [Watch & read your files](docs/local-files.md) | file naming, subtitles, folder scans, the player and reader |
| [Metadata sources & terms](docs/providers.md) | which site is used for what, and how each is used within its terms |
| [API & automation](docs/api.md) | tokens, an example request, webhooks |
| [Translating](docs/translating.md) | add a language without rebuilding |
| [Development & releases](docs/development.md) | building, project layout, how releases are made |

Security issues: see [SECURITY.md](SECURITY.md).

## Where is my data?

One folder: `%AppData%\GoTracker` on Windows, `~/Library/Application Support/GoTracker` on macOS, `~/.config/GoTracker` on Linux. Your library is the single file `gotracker.db` inside it, a normal SQLite database that is optionally encrypted. Details, portable mode and backups: [Data folder & backups](docs/data-and-backups.md).

## Screenshots

| | |
|---|---|
| ![Home](docs/screenshots/home.jpg) | ![Statistics](docs/screenshots/stats.jpg) |
| **Home**: you choose which sections appear and in what order | **Statistics**: activity heatmap, time per month, scores, genres… |
| ![Recommendations and theme songs](docs/screenshots/entry-extras.jpg) | ![Right-click menu](docs/screenshots/context-menu.jpg) |
| **Entry extras**: recommendations, opening & ending themes, how people scored it, where to watch | **Right-click** any cover for quick actions (right-click again for the browser's menu) |
| ![Badges](docs/screenshots/badges.jpg) | ![Detailed list](docs/screenshots/detail-view.jpg) |
| **Badges** for milestones, with progress toward the next ones | **Views**: covers, large covers, cover wall, detailed list, compact list or the classic list |
| ![Theme picker](docs/screenshots/theme-glass.jpg) | ![Aero Glass theme with the top bar](docs/screenshots/theme-aero.jpg) |
| **Themes**: over 20 to pick from, including **Liquid Glass** (the default), **Glass** (shown in most of these screenshots), Mica and Acrylic | **Aero Glass** theme with the sidebar as a **top bar**: hover an icon for its menu |
| ![Wrapped](docs/screenshots/wrapped.jpg) | ![History](docs/screenshots/history.jpg) |
| **Wrapped**: your year in review | **History**: every change, old → new value, and where it came from |
| ![Quick edit](docs/screenshots/quick-edit.jpg) | ![Reader](docs/screenshots/reader.jpg) |
| **Quick edit**: drag a cover onto a status tab, or press ✎ | **Built-in reader & player** for your own files |
| ![Light theme](docs/screenshots/library-light.jpg) | ![Search](docs/screenshots/search-light.jpg) |
| **Light** theme, plus follow-system, accent colour, text size and corners | **Search** goes to the right sites for the tab you're on, and results stream in as each site answers |
| ![Episodes](docs/screenshots/episodes.jpg) | ![Classic list](docs/screenshots/mal-list.jpg) |
| **Episodes**: thumbnails, synopses, per-episode ratings and a ▶ play button when the file is on your computer | **Classic list view** in the MyAnimeList style, grouped by status, with your mean score |
| ![Data Providers](docs/screenshots/import.jpg) | ![Hover preview](docs/screenshots/hover-preview.jpg) |
| **Data Providers**: every metadata site, account and import in one place, with what each can do | **Hover preview**: rest the mouse on a cover for the background, description, ratings and progress |
| ![Metadata scanner](docs/screenshots/scanner.jpg) | ![Sync & accounts](docs/screenshots/data-providers.jpg) |
| **Metadata scanner**: fix missing details in bulk, choosing which sites to ask | **Sync & accounts**: link AniList, MyAnimeList, Steam and more, then sync by hand or on a schedule |
| ![Characters & People](docs/screenshots/people.jpg) | ![Games](docs/screenshots/games.jpg) |
| **Characters & People**: everyone in the cast and crew of what you track | **Large covers** view, here for games with playtime |
| ![2000's theme](docs/screenshots/theme-2000s.jpg) | ![Classic theme](docs/screenshots/theme-classic.jpg) |
| **2000's** theme: glossy blue, bevelled buttons, Tahoma | **Classic** theme: the clean blue-and-white tracker look |

## Licence

GoTracker is under the [MIT licence](LICENSE). The libraries it's built on keep their own licences ([THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt)), and data from online services is theirs ([Sources & their terms](docs/providers.md)).
