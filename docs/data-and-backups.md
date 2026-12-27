[← Back to the README](../README.md)

# Data folder, backups & maintenance

## Where is my data?

| OS | Default folder |
|---|---|
| Windows | `%AppData%\GoTracker` (e.g. `C:\Users\you\AppData\Roaming\GoTracker`) |
| macOS | `~/Library/Application Support/GoTracker` |
| Linux | `~/.config/GoTracker` |

Inside are `gotracker.db` (your library), `backups/`, `err.log` (errors and crash reports, also under Admin → Database → *Error log*; it is kept under 2 MB with one older copy, `err.log.1`) and `images/`, which is organised into folders:

```
images/covers/ab/…      cover art (split by the first two characters so no folder gets huge)
images/backdrops/ab/…   backgrounds
images/local/ab/…       covers copied from Calibre / Playnite
images/uploads/<user id>/  your own uploads: custom covers, photos, avatars
cache/ab/…              offline copies of every other picture (cast, characters, search results)
cache/frames/…          episode pictures taken from videos with FFmpeg
cache/strips/…          small pictures along a video, for the seek bar
users/<name>/screenshots/  screenshots you save in the player
```
It can also hold `listen.txt` (the network choice, Local PC only or Server), `tls/` ([HTTPS](configuration.md#https): the choice, and the certificate GoTracker made with its key), `sounds/` (your own sound files) and `locales/` (extra languages, see [Translating](translating.md)).
Older flat image folders are reorganised automatically the first time 1.2 starts. With whole-database encryption on, `gotracker.db` is replaced by `gotracker.db.enc` and backups end in `.db.enc`.
- **Portable mode**: put a `data` folder next to the executable.
- **Move it**: Admin → Database → *Move data & restart*.

## Database & maintenance (Admin)
- **Database updates**: when a new GoTracker version changes the database, it upgrades it automatically on start, **after taking a backup**. Admin → Database shows the schema version and whether an update is waiting, with an *Apply database update now* button.
- **Images** (Admin → Storage): optional compression of downloaded covers, backgrounds and cached images (scaled to a sensible size, saved at the JPEG quality you choose, only kept when smaller), a one-click *Compress existing images*, and a switch to turn the offline image cache off. **Cached pictures** there says how long each kind is kept after it was last shown, from 2 days to forever.
- **Duplicates** (Admin → Storage): *Check for duplicates* counts what is stored more than once: covers, character, voice actor, staff and episode pictures, uploads, video previews, backups, long texts, people, records and titles. The check changes nothing. Cleaning up (there, or with the daily clean-up) only touches cached pictures: one that is already saved as a cover is removed, and identical ones from different addresses share one file on disk.
- **Scheduled backups** (Tools → Scheduled jobs): choose how many hours apart, or 0 for never. The newest 30 are kept.
- **Second backup location** (an external drive, or a synced cloud folder such as OneDrive, Dropbox or Google Drive), with its own retention and an optional copy of the images.
- Backup, download, restore, integrity check, and **Update & repair** (migrate, remove orphans, reindex, vacuum).
- **Data check** (Admin → Database, and every week unless you untick *Every week*): looks for damage in GoTracker's own data and fixes what it can on its own:
  - covers and backgrounds that are missing, empty, cut off or overwritten are downloaded again from where they came from (when offline, the next check does it);
  - damaged copies in the picture cache (cast, episodes…) are removed, and downloaded again when they're next shown;
  - text garbled on the way in ("CafÃ©", "donâ€™t") is decoded back to what it said;
  - a title whose stored details (genres, cast…) can't be read is fetched again from its source.

  What it can't fix (your own pictures, database damage, text it can't decode safely) is listed in the job's log, and admins get a notification. Your media files are never read or changed by it.
- **Move the data folder**: GoTracker copies everything, verifies the copy, switches over and restarts itself.
- **Update check** against GitHub releases, with download links.
