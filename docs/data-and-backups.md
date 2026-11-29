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
images/uploads/<user>/  your own uploads: custom covers, photos, avatars
images/cache/ab/…       offline cache of cast, character and search images
```
Older flat image folders are reorganised automatically the first time 1.2 starts. With whole-database encryption on, `gotracker.db` is replaced by `gotracker.db.enc` and backups end in `.db.enc`.
- **Portable mode**: put a `data` folder next to the executable.
- **Move it**: Admin → Database → *Move data & restart*.

## Database & maintenance (Admin)
- **Database updates**: when a new GoTracker version changes the database, it upgrades it automatically on start, **after taking a backup**. Admin → Database shows the schema version and whether an update is waiting, with an *Apply database update now* button.
- **Images**: optional compression of downloaded covers, backgrounds and cached images (scaled to a sensible size, saved at the JPEG quality you choose, only kept when smaller), a one-click *Compress existing images*, and a switch to turn the offline image cache off.
- **Second backup location** (an external drive, or a synced cloud folder such as OneDrive, Dropbox or Google Drive), with its own retention and an optional copy of the images.
- Backup, download, restore, integrity check, and **Update & repair** (migrate, remove orphans, reindex, vacuum).
- **Move the data folder**: GoTracker copies everything, verifies the copy, switches over and restarts itself.
- **Update check** against GitHub releases, with download links.
