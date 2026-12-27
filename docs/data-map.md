[← Back to the README](../README.md)

# What GoTracker stores, and what it sends

For whoever runs a GoTracker server, and for anyone changing the code. The same thing in short is in the app under **Settings → Privacy**. GoTracker has no telemetry, analytics or ads.

## Stored in the data folder

Tables are in `gotracker.db`. *Vault* means the optional per-account encryption covers it. [Whole-database encryption](encryption.md) covers every table, but not files such as pictures.

| What | Where | Vault | Who can see it |
|---|---|---|---|
| Username, password (bcrypt hash), two-factor secret | `users` | no | You; admins see names |
| Profile: display name, bio, location, website, picture, background | `users`, `images/uploads/<id>/` | no | You; name and picture are shown beside your comments |
| Settings, API keys you enter | `users`, `sync_accounts` | keys only | You |
| Server settings, provider keys | `settings` | no | Admins |
| Sign-ins: time, address, browser (last 200) | `sign_ins`, `sessions` | no | You |
| API tokens (hash, first characters) | `api_tokens` | no | You |
| Library: status, score, progress, dates, playtime | `entries`, `activity`, `history`, `plays`, `rewatches`, `episode_ratings`, `season_ratings` | no | You |
| Notes, reviews, your tags | `entries` | **yes** | You |
| Owned copies: format, price, date | `inventory` | place, shop and notes | You |
| Lists, goals, reminders, follows, tiers | `lists` and tables of those names | no | You, and people you share a list link with |
| **Comments and replies** | `comments` | no | **Every account that has the same title**; admins can delete them. They can stay, by “Deleted user”, when their writer's account is deleted |
| Markers and screenshots | `shots`, `users/<name>/screenshots/` | no | You |
| Where you stopped in a file | `play_positions` | no | You |
| Linked accounts: names and sign-in tokens | `sync_accounts` | **yes** (tokens) | You |
| Local files: folders, linked paths, game sizes | `settings`, `entries`, `disk_sizes` | no | You and admins |
| Titles, covers, cast, voice actors, ratings | `media`, `media_ids`, `media_voices`, `images/`, `cache/` | no | Shared by every account: it is public information |
| HTTPS choice, certificate and its private key | `tls/` | no | Admins see the choice; the key never leaves the folder |
| Error log | `err.log` | no | Admins |
| Backups | `backups/`, and a second place if set | as the database | Whoever can open the folder |

Whoever can open the data folder can read everything in it that isn't encrypted. That includes the person who runs the server.

Pictures under `/img/` need a sign-in, but aren't checked per account: a signed-in person who knows the exact address of another's uploaded picture could open it. The addresses aren't listed anywhere.

## Sent over the internet

Everything goes through one HTTP client, which unticking **Use online services** (the network menu) shuts off entirely.

| To | What | When |
|---|---|---|
| Metadata sites that are on | The words searched for, or a title's id; the server's internet address; a User-Agent naming GoTracker | Searching, adding, refreshing, scanning. The first time an anime or manga is opened, its AniList id, for its voice actors. The first time a studio is shown, on a page or a hover card, its name, for its logo |
| Picture hosts | The picture's address | The first time it's shown; then it comes from the cache |
| Accounts you link | Your list changes, with that account's token | On sync |
| GitHub | A request for the latest release | Every few hours (Admin → Updates turns it off) |
| YouTube, Niconico, AnimeThemes | Your *browser* contacts them | Only when you press play |
| MusicBrainz | An audio CD's track lengths | When a CD is put in |
| Discord | What you're playing, through the Discord app on the same computer | Only if you turn on *Share my activity* |

Comments, notes, scores, profile details and file paths are never sent to a metadata site.

## Kept in the browser

Four cookies, all needed to work: `gotracker_session`, `gt_remember`, `gt_2fa` and `gt_incognito`. View choices, player settings and the music queue are in localStorage, which is never sent.

## Taking it out, and deleting it

- **Export**: Data Providers → Export data gives your library as files. Replies come back from a backup file as plain comments, because the comment they answered may belong to someone else.
- **Delete an account** (Admin → Users): removes every database row of that account. The admin is asked about two things. **Comments** can stay, by "Deleted user" and with nothing that points to who wrote them, or go together with the replies to them. **Picture files** (screenshots, attachments, own covers and the profile picture) are deleted, or left in the data folder where nothing shows them. A file someone else's entry uses always stays. Titles no one else has go too, with their comments.
- **Not removed with the account**: older backups still hold it until you delete them. One line in the history says which account was deleted and by whom.
