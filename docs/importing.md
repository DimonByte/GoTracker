[← Back to the README](../README.md)

# Import, export & sync

| | Sources |
|---|---|
| **Files** | GoTracker backup, **Yamtrack CSV**, **Yamtrack database (`db.sqlite3`)**, MyAnimeList XML, Trakt, TV Time, Simkl, IMDb, Letterboxd, Goodreads, StoryGraph, any CSV |
| **Accounts** | AniList (two-way; **Connect with AniList** signs you in, no token copying), MyAnimeList (official API), Kitsu, Shikimori, VNDB, Open Library, MangaUpdates, Steam (Web API key), PlayStation, Xbox, Trakt |
| **Local** | **Calibre library**: books arrive as owned entries linked to their files, with covers, ratings, tags and your *read* column. **Playnite**: games with playtime, completion status, covers, backgrounds and install folders, exported with [`tools/playnite-export.ps1`](../tools/playnite-export.ps1) or the *Library Exporter* extension's CSV |

- Imports **merge**: running one again never creates duplicates, and dated history fills your heatmap.
- Linked accounts **sync** on demand or on a timer. AniList titles are fetched **25 per request** and covers download in parallel, so large lists import quickly.
- **Two-way sync**: changes you make in GoTracker can also go to AniList, Trakt, Simkl, MDBList, or a web address of your own (webhook). It is a tick on each linked account, off until you choose it; signing in with AniList turns it on.
- **For other trackers**: Letterboxd (films watched, or a diary with one row for each watch), Goodreads, and IMDb ratings. Also JSON, Markdown, a printable list, your inventory, your history and a calendar (`.ics`) of what comes out in the next six months.
- **Verbose mode** shows what's happening right now, for example *"Downloading cover & background: Frieren"*.
- **Export** everything to CSV, or as a full backup zip, at any time, and import it back.
