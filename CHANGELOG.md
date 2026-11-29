# Changelog

## 1.3.0

Compared with 1.2.0. No database update is needed: 1.3.0 uses the same database as 1.2.0.

### ⚠️ Changed
- **Windows: no console window any more.** The Windows build is now a GUI program, so double-clicking it opens nothing but the system tray icon (before, the console could only be minimised under Windows Terminal). Tray → **Show console** opens a log window with the recent log; **Hide console** closes it. Started from a terminal, GoTracker still logs there. `-no-tray` shows the log window instead of the tray icon.
- **Age ratings are stricter.** A missing age rating, or one that only came from Kitsu (which rates many teen titles PG), is now also checked against MyAnimeList-based sources, and the stricter rating wins. For example, Grave of the Fireflies becomes PG-13 instead of PG 7+. Existing entries change after a refresh, or with the scanner's new *Re-check age ratings* option.
- The default number of entries per library page is now 50 (it was 120); the classic list view pages too.

### Fixes
- **Library paging:** *Next* / *Prev* always reopened page 1 (the page number in the link was being escaped).
- **Slow covers at the top of a library:** the first 40 covers faded in one after another, so the top rows appeared last. The covers on screen now load first and the fade-in is much shorter.
- **"Back" showed stale pages:** after saving (for example a new age rating) and going back, the browser showed its old copy until you refreshed.
- **New: err.log.** Errors, the stack trace of a page that crashed, and Go's crash report (if GoTracker itself dies) are written to `err.log` in the data folder. Admins can read it from Admin → Database → *Error log*.

### Metadata
- **New source: AniDB** (with your own registered AniDB client): ratings, the 18+ flag and details by id.
- **ARM id mapping**, used by many trackers: links an anime's MyAnimeList id to its AniDB, TMDB and IMDb pages, so those sites can add their ratings and age ratings.
- **Per-user providers** (Settings → Metadata providers): every user can switch sites off for themselves and use their own API keys instead of the admin's.
- **Metadata scanner:**
  - choose which sites to ask (fewer sites, faster scans)
  - re-check weak age ratings
  - each log line says where a match came from, e.g. *Exact match (From: AniList)*
  - the tab title shows progress, e.g. *Reviewing metadata (92%)*

### Entry pages
- **Quick bar** on every entry: status, episode **− / +** and score **− / +** (or type a value), all saved instantly, like on MyAnimeList. The full form is now *Notes, review & dates*.
- **Opening & ending themes** (MyAnimeList), **recommendations** (“If you like X, you might like…”, marked when already in your library), and **how people scored it** (AniList's votes per score).
- **Where to watch & links:**
  - streaming and official links from AniList (Crunchyroll, Netflix, Twitter…)
  - searches on Google, DuckDuckGo, Crunchyroll, Bilibili TV, Netflix and JustWatch
- **Voice actor photos** next to each character.
- **You vs. everyone:** your score compared with the community's (“Everyone loved this; you didn't :(”). Can be turned off.
- A note when something is completed but not scored yet.
- **Tooltips** that explain the chips and badges, e.g. the date chip shows when you started and finished.

### Library
- **Right-click menu** on covers and rows:
  - open, +1 progress, edit score, quick edit, set status, favourite, refresh metadata, find metadata, delete
  - right-click again for the browser's own menu
- **Entries per page:** 25, 50, 100 or All.
- **More views:** large covers, a dense cover wall, and a detailed list with descriptions (as well as covers, compact list and the classic list).
- **Searchable genre filter:** *Search genres…*
- **Reorder the status tabs** (Settings → Statuses).
- **“Completed, no score”** tab when there's something to score.
- A friendly label for your mean score (“Balanced scorer”), which can be turned off.
- A **Stats** link in every library.

### Statistics & badges
- **New totals:**
  - entries rewatched and how many times
  - episodes in total and episodes watched
  - time on completed and in-progress titles
  - time left on current titles
  - backlog time
  - completion rate
- **Where you disagree:** titles you liked much more, or much less, than everyone else.
- **Badges** (can be turned off), shown on Statistics and your profile with progress toward the next ones:
  - 10 / 100 / 1000 titles per type
  - episodes watched and hours spent
  - rewatches, scores given and owned titles
  - day streaks

### Look & feel
- **New themes:** Glass, Aero Glass, Mica and Acrylic.
- **Sidebar position:** left, right, or a **top bar** whose icons open hover menus (like MyAnimeList).
- **More animations, each with its own switch:**
  - a cover's progress bar replays on hover
  - a light sweep across covers
  - 3D tilt toward the mouse
- **Keep animations on** even when the system's *reduce motion* setting is on.
- The **version number** under the GoTracker logo.
- **Language switch** in the user menu.
- **Search the web** (Google / DuckDuckGo) from the top search bar.

### Windows
- `gotracker.exe` now has the **GoTracker icon**.

### Under the hood
- Dependency updates: fyne.io/systray 1.12.2 and the GitHub Actions used for builds and security checks.
- `tools/winres` regenerates the Windows icon resources from the built-in logo.
- Tests for paging and the error log; gosec still reports 0 issues.
- README screenshots retaken, with new ones for the right-click menu, entry extras, badges, the detailed list, the scanner and the Glass / Aero themes.
