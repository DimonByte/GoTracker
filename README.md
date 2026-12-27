<p align="center">
  <img src="docs/logo.svg" width="112" alt="GoTracker logo">
</p>

<h1 align="center">GoTracker</h1>

<p align="center">
  <b>A self-hosted customizable media and inventory tracker, for everything you watch, read, play and listen to — in one small executable.</b><br>
  No Docker needed. No database server. No Python. Download, run, done.
  <br><i>Media tracker, physical and digital inventory, video player, EPUB reader, music player and games list manager</i>
</p>

<p align="center">
  <a href="https://github.com/DimonByte/GoTracker/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/DimonByte/GoTracker?label=release&color=7c5cff"></a>
  <a href="https://github.com/DimonByte/GoTracker/actions/workflows/release.yml"><img alt="Build" src="https://img.shields.io/github/actions/workflow/status/DimonByte/GoTracker/release.yml?label=build"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/runs%20on-Windows%20%7C%20macOS%20%7C%20Linux-2b3346">
  <img alt="Go" src="https://img.shields.io/badge/made%20with-Go-00ADD8">
</p>

<p align="center">
  <img src="docs/screenshots/library.jpg" alt="Anime library" width="49%">
  <img src="docs/screenshots/entry.jpg" alt="Entry page" width="49%">
</p>

---

## Why is this a thing?

I wanted an all-in-one advanced media tracker that I control that had physical media inventory tracking, but I hate installing Docker containers on my local machine. Thus GoTracker was born.

GoTracker is one executable that holds its own web server, database engine and every asset. Run it, and your browser opens. Your whole library is one SQLite file you can back up, move or open with any SQLite tool.

## Nothing goes in or out unless you allow it

- **Every website starts off.** GoTracker contacts a metadata site only after you have turned it on and agreed to its terms. Turn it off again and it isn't contacted at all, not even for the pictures of titles you already saved; the copies you have stay. Each automatic lookup (ratings, theme songs, studio logos…) has a switch of its own too, under **Data Providers → Other lookups**.
- **Only this computer can open it** until you let other devices in from the network menu (server mode and Docker are made for other devices, so they start open to your network). Every account needs a password.
- **Accounts are linked by you.** Nothing syncs with AniList, Steam or any other account until you link it.
- **Videos wait for you.** Nothing loads from YouTube, Niconico or AnimeThemes until you press play or allow it.
- **Your notes, scores, comments and file paths are never sent to a metadata site.** There is no telemetry, no analytics and no ads.
- **The one exception is the update check**, which asks GitHub for the latest version. Turn it off in **Tools → Scheduled jobs**.

To stop everything at once, untick **Use online services** in the network menu. [What is stored and sent](docs/data-map.md) lists every request GoTracker can make.

## What it tracks (Libraries List)

Movies · TV · Anime · Books · Comics · Manga · Games · Visual Novels · Game Mods · Board Games · Music · Podcasts · Fanfiction · Theatre Plays · Courses & Lectures

You can add your own libraries in **Admin → Libraries**, and mark any entry as something you own.

## Quick start

1. Download the file for your system from **[Releases](https://github.com/DimonByte/GoTracker/releases/latest)**. Windows users get `gotracker-…-windows-amd64.exe`.
2. Run it. Your browser opens at `http://127.0.0.1:8085`. On Windows GoTracker sits in the **system tray** (bottom-right): its menu opens the app, shows or hides the log window, opens the data folder, or stops the server.
3. Create your account. You can choose to encrypt your private data at this point.
4. Pick which metadata sites to use (each shows its terms), then search for something, or go to **Data Providers** and bring your lists over.

More: [install & command-line options](docs/configuration.md) · [HTTPS](docs/configuration.md#https) · [build it yourself](docs/development.md)

## Skip intros and credits

GoTracker finds each season's intro and end credits by listening for the sound that repeats, all on your computer. It needs [FFmpeg](https://ffmpeg.org/download.html), a free program:

1. **Install FFmpeg.** Windows: `winget install Gyan.FFmpeg`. macOS: `brew install ffmpeg`. Debian or Ubuntu: `sudo apt install ffmpeg`.
2. **Check it:** open a *new* terminal and run `ffmpeg -version`. It should print a version.
3. **Restart GoTracker**, then look in **Settings → Video player → Intros, credits and the next episode**. It should say *FFmpeg found*.
4. **Link a season's folder** to its entry and play an episode, or press **Find intros now**. A season takes a minute or so, in the background, and is remembered.

The player then shows **Skip intro** and, at the credits, **Next episode**. More, and what to do when it finds nothing: [set up intro and credits detection](docs/local-files.md#set-up-intro-and-credits-detection).

## Docker, if you really want it

GoTracker is made to be one executable, and that stays the main way to run it. For those who keep everything on a home server in containers, there is an image as well: see [Docker](docs/docker.md).

## Highlights

- **Tracking**: custom statuses, priorities, auto-filling start and end dates when changing an entry's status, seasons & episode count and metadata, per-episode ratings, advanced scoring, reviews, an inventory of what you own, drag & drop and bulk edits you can undo. → [All features](docs/features.md)
- **Metadata from 25+ sites**, each field linking to its source, with ratings side by side and age ratings. Most sources need no API key. → [Sources & their terms](docs/providers.md)
- **Import & sync** from AniList, MyAnimeList, Trakt, Steam, Letterboxd, Goodreads, Yamtrack, Calibre, Playnite and more. Imports merge and never duplicate. → [Import, export & sync](docs/importing.md)
- **Your own files**: a built-in video player (subtitles, auto-next, marks episodes watched, finds each season's intro and credits by listening for what repeats, carries on where you stopped on another device, notes pinned to a moment, a sleep timer, looping a part, frame by frame, and a "Previously on" reminder when you come back to a show), an EPUB/PDF/CBZ reader, a music player, starting your installed games, and DVDs, Blu-rays and audio CDs. → [Watch & read](docs/local-files.md)
- **Plan and discover**: smart lists that update themselves, goals like "52 books this year", the seasonal anime chart, a release radar for studios and people you follow, barcode scanning to add books you own, and a Ctrl+K command palette. → [All features](docs/features.md)
- **Look back and sort it out**: a tier list and a 3×3 grid you can save as pictures, ranking by picking the better of two, a library health check, a backlog cleanup for what you planned years ago, watch orders for franchises, a finish-by date at your own pace, your history with each title, *On this day*, how your taste changed year by year, and comparing scores with someone on your server. → [All features](docs/features.md#plan-and-discover)
- **Privacy**: multiple users, a per-user encrypted vault, optional whole-database encryption, two-factor login, HTTPS for other devices, and a switch that stops everything going online. → [Encryption & security](docs/encryption.md)
- **REST API** plus Plex / Jellyfin / Emby webhooks. → [API & automation](docs/api.md)
- **On the sofa**: a full-screen TV view you move around with arrow keys, a remote or a game controller. It lists what you can play on this computer, previews it when you rest on a cover, and **Play now** picks something and starts it. → [All features](docs/features.md#on-the-sofa-the-tv-view)

## Guides

| Guide | What's in it |
|---|---|
| [Install & configure](docs/configuration.md) | downloads, command-line flags, environment variables |
| [Docker](docs/docker.md) | optional: the container image for home servers |
| [Features](docs/features.md) | everything GoTracker does, by area |
| [Encryption, 2FA & security](docs/encryption.md) | the vault, whole-database encryption, two-factor login, network protections |
| [What is stored and sent](docs/data-map.md) | every kind of data, where it is kept, who sees it, and what goes online |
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

All in the default **Midnight** theme, unless the caption says otherwise.

| | |
|---|---|
| ![Home](docs/screenshots/home.jpg) | ![Owned & Inventory](docs/screenshots/owned.jpg) |
| **Home**: a featured banner, your library by type, the activity heatmap and *Continue*, with *Next up* further down and *On this day* when it has something; you choose which sections appear, in what order and how wide | **Owned & Inventory**: everything you own, physical and digital copies, with format, where it's kept and what it cost |
| ![TV view home](docs/screenshots/tv-home.jpg) | ![TV view entry](docs/screenshots/tv-entry.jpg) |
| **TV view**: full screen, for a remote or a game controller, listing what you can play on this computer | **TV view entry**: score, progress and status with the arrow keys; rest on a cover and it starts a preview |
| ![Find similar](docs/screenshots/similar.jpg) | ![Search](docs/screenshots/search.jpg) |
| **Find similar**: what in your libraries shares an entry's genres, tags and studio; drag the tags to choose what counts most | **Search** goes to the right sites for the tab you're on, and results stream in as each site answers |
| ![Recommendations](docs/screenshots/entry-extras.jpg) | ![Right-click menu](docs/screenshots/context-menu.jpg) |
| **Entry extras**: recommendations, where it came from (per field), how people scored it, where to watch | **Right-click** any cover for quick actions (right-click again for the browser's menu) |
| ![Hover preview](docs/screenshots/hover-preview.jpg) | ![Quick edit](docs/screenshots/quick-edit.jpg) |
| **Hover preview**: rest the mouse on a cover for the trailer or your file, description, ratings and progress | **Quick edit**: drag a cover onto a status tab, or press its edit button |
| ![Episodes](docs/screenshots/episodes.jpg) | ![Statistics](docs/screenshots/stats.jpg) |
| **Episodes**: thumbnails, synopses, per-episode ratings and a play button when the file is on your computer | **Statistics**: activity heatmap, time per month, scores, genres… |
| ![Badges](docs/screenshots/badges.jpg) | ![Detailed list](docs/screenshots/detail-view.jpg) |
| **Badges** for milestones, with progress toward the next ones | **Views**: covers, large covers, cover wall, detailed list, compact list or the classic list |
| ![Classic list](docs/screenshots/mal-list.jpg) | ![Large covers](docs/screenshots/large-covers.jpg) |
| **Classic list view** in the MyAnimeList style, grouped by status, with your mean score | **Large covers** view, here for anime |
| ![Characters & People](docs/screenshots/people.jpg) | ![Wrapped](docs/screenshots/wrapped.jpg) |
| **Characters & People**: everyone in the cast and crew of what you track, with voice actors by language | **Wrapped**: your year in review |
| ![Command palette](docs/screenshots/command-palette.jpg) | ![Reader](docs/screenshots/reader.jpg) |
| **Command palette** (Ctrl+K): jump to a title, page or setting, or run an action like "mark the next episode watched" | **Built-in reader** for your own comics and books: fit the page to the screen, centre it, pick the page and background colours; finishing a chapter marks it read |
| ![Data Providers](docs/screenshots/import.jpg) | ![Sync & accounts](docs/screenshots/data-providers.jpg) |
| **Data Providers**: every metadata site, account and import in one place, with what each can do | **Sync & accounts**: link AniList, MyAnimeList, Steam and more, then sync by hand or on a schedule |
| ![Metadata Quality](docs/screenshots/scanner.jpg) | ![Theme picker](docs/screenshots/theme-glass.jpg) |
| **Metadata Quality**: fix missing details in bulk, choosing which sites to ask | **Themes**: over 20 to pick from, including Liquid Glass, Glass, Mica and Acrylic |
| ![Light theme](docs/screenshots/library-light.jpg) | ![Aero Glass theme with the top bar](docs/screenshots/theme-aero.jpg) |
| **Light** theme, plus follow-system, accent colour, text size and corners | **Aero Glass** theme with the sidebar as a **top bar**: hover an icon for its menu |
| ![Pill bar](docs/screenshots/pill.jpg) | ![Library tools](docs/screenshots/library-tools.jpg) |
| **Pill** layout: no sidebar; every menu, the search and your profile in one floating bar | **Tools** in every library: a tier list, backlog cleanup, and comparing with someone on the same server |
| ![2000's theme](docs/screenshots/theme-2000s.jpg) | ![Classic theme](docs/screenshots/theme-classic.jpg) |
| **2000's** theme: glossy blue, bevelled buttons, Tahoma | **Classic** theme: the clean blue-and-white tracker look |
| ![Video player](docs/screenshots/player.jpg) | ![TV player](docs/screenshots/tv-player.jpg) |
| **Video player** for your own files: subtitles you can move and resize, **Skip intro** where the season's intro really is, "Continue from 12:34 (on your phone)" | **TV player**: the same, made for a remote; subtitle settings are shared with the PC player |
| ![History](docs/screenshots/history.jpg) | ![Seasonal anime](docs/screenshots/seasonal.jpg) |
| **History**: every change, old → new value, and where it came from | **Seasonal anime**: the season's shows from AniList, one click to Plan to watch |
| ![Release radar](docs/screenshots/release-radar.jpg) | ![Tier list](docs/screenshots/tier-list.jpg) |
| **Release radar**: follow a studio, author or director and see their new and announced titles | **Tier list**: drag covers into S to D rows, then save it as a picture |
| ![Watch order](docs/screenshots/watch-order.jpg) | ![Previously on](docs/screenshots/previously-on.jpg) |
| **Watch order** for a franchise, in your order or release order, with where you are; plus when you'll finish at your pace | **"Previously on"**: back after a while, a card in the top corner shows your score and notes for the last episode while it plays; it hides by itself and can be turned off |
| ![Taste drift](docs/screenshots/taste-drift.jpg) | ![Backlog cleanup](docs/screenshots/backlog.jpg) |
| **How your taste changed**: your top genres and average score, year by year | **Backlog cleanup**: planned for over a year and never started; keep, drop or be reminded |

## Licence

GoTracker is under the [MIT licence](LICENSE). The libraries it's built on keep their own licences ([THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt)), and data from online services is theirs ([Sources & their terms](docs/providers.md)).
