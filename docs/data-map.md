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
| Owned copies: format, price, date; if lent, since when and due back | `inventory` | place, shop, notes and who has it | You |
| Lists, goals, reminders, follows, tiers | `lists` and tables of those names | no | You, and people you share a list link with |
| Subscriptions you type in: service, plan, price, renewal day, what it is for | `subscriptions` | account page and notes | You |
| Public profile (off to begin with) | `users.settings` (`allow_compare`) | no | Other accounts here that have one too see your name, picture and scores for titles they have scored, on the Compare page. Hidden and blurred titles are left out |
| Lists chosen on the Compare page | nowhere: in memory for up to two hours | – | You. Only titles, ids, years and scores are kept from the file; no site is asked about it |
| **Comments and replies** | `comments` | no | **Every account that has the same title**; admins can delete them. They can stay, by “Deleted user”, when their writer's account is deleted |
| Markers and screenshots | `shots`, `users/<name>/screenshots/` | no | You |
| Where you stopped in a file | `play_positions` | no | You |
| Books: how far, highlights and their notes, the device last read on, and a hash of the e-reader key | `book_positions`, `book_marks`, `reader_keys` | no | You |
| Limits on an account: age limit (no date of birth), features off, the admin's message, when it was read | `user_limits` | no | That account and admins |
| Linked accounts: names and sign-in tokens | `sync_accounts` | **yes** (tokens) | You |
| Local files: folders, linked paths, game sizes | `settings`, `entries`, `disk_sizes` | no | You and admins |
| What scans added, and what they should skip: folder or game, title, when | `scan_items` | no | You |
| Folders and games you linked to another title | `entry_links` | no | You |
| Titles, covers, cast, voice actors, ratings | `media`, `media_ids`, `media_voices`, `media_lookups`, `images/`, `cache/` | no | Shared by every account: it is public information |
| Studio logos and pictures of people found by name: the name, the picture's address, when | `studio_logos`, `person_pictures`, `cache/` | no | Shared by every account: it is public information |
| HTTPS choice, certificate and its private key | `tls/` | no | Admins see the choice; the key never leaves the folder |
| Error log | `err.log` | no | Admins |
| Backups | `backups/`, and a second place if set | as the database | Whoever can open the folder |

Whoever can open the data folder can read everything in it that isn't encrypted. That includes the person who runs the server.

Pictures under `/img/` need a sign-in, but aren't checked per account: a signed-in person who knows the exact address of another's uploaded picture could open it. The addresses aren't listed anywhere.

## Sent over the internet

**The rule: nothing goes in or out unless you allow it.** Every website starts off and is contacted only after someone turns it on and agrees to its terms; accounts sync only once linked; players load only when you press play or have allowed them. Only this computer can open GoTracker until other devices are let in (server mode and Docker start open to the network). The one thing that is on from the start is the update check, which asks GitHub for the latest version (Tools → Scheduled jobs turns it off).

Everything goes through one HTTP client, which unticking **Use online services** (the network menu) shuts off entirely.

| To | What | When |
|---|---|---|
| Metadata sites that are on | The words searched for, or a title's id; the server's internet address; a User-Agent naming GoTracker | Searching, adding, refreshing, scanning, and by itself in the cases below |
| Picture hosts | The picture's address | The first time it's shown, while the site it belongs to is on; then it comes from the cache. A site that was turned off isn't asked again: copies already here are still shown, a missing one stays a placeholder |
| Accounts you link | Your list changes, with that account's token | On sync |
| Komga, Kavita (your own servers) | Your key; nothing is written to them | On sync |
| GitHub | A request for the latest release | Every few hours (Tools → Scheduled jobs turns it off) |
| YouTube, Niconico, AnimeThemes | Your *browser* contacts them | Only when you press play |
| MusicBrainz | An audio CD's track lengths | When a CD is put in |
| Discord | What you're playing, through the Discord app on the same computer | Only if you turn on *Share my activity* |
| A TV on your network (DLNA) | A search on the local network, then the address of one video. The address holds a random code, works only for that TV, and ends when casting stops (12 hours at most). The title is shown on the TV | When you open the player's Cast menu and pick a TV. Admin → Streaming turns it off |

What GoTracker looks up without a search. Only sites that are on are asked, and each lookup has a switch of its own under Data Providers → **Other lookups** (for you, and for an admin also for everyone):

- **Opening a title**: its id, for where to watch and its film series (TMDB). For an anime, its AniList or MyAnimeList id, for theme songs (AnimeThemes). The first time an anime or manga is opened, its AniList id, for its voice actors. The first time any title is opened, its id at the site its cast came from (AniList, TMDB, TVmaze or VNDB), for everyone in it. Theme songs and people are kept, so they are not asked for again every time.
- **Adding, refreshing or scanning a title**: its ids, for ratings and age ratings from the other sites, with ARM matching an anime's ids between them. For an anime's episode list, its title and ids, for missing pictures (AniList, TVmaze).
- **A studio shown for the first time**, on a page or a hover card: its name, for its logo (Jikan, TMDB or IGDB).
- **A character, voice actor, actor or crew member without a picture**, when they are on screen under Characters & people: their name, for a picture (characters, voice actors and staff on AniList; actors and film crew on TMDB). Asked once, and again after a month if nobody had one. People in titles you made up by hand are never looked up.
- **Titles still coming out**: their ids, about once a day each, for the next episode. Tools → Scheduled jobs shows when this last ran.
- **Titles whose TMDB details are five months old**: their ids, to fetch the details again. TMDB's API terms allow keeping them for six months. A few at a time, up to 40 every 20 minutes.
- **Every 12 hours**: the names of studios and people you follow, for the release radar (AniList, Open Library).

Comments, notes, scores, profile details and file paths are never sent to a metadata site.

## Kept in the browser

Four cookies, all needed to work: `gotracker_session`, `gt_remember`, `gt_2fa` and `gt_incognito`. View choices, player settings and the music queue are in localStorage, which is never sent.

## Taking it out, and deleting it

- **Export**: Data Providers → Export data gives your library as files. Replies come back from a backup file as plain comments, because the comment they answered may belong to someone else.
- **Delete an account** (Admin → Users): removes every database row of that account. The admin is asked about two things. **Comments** can stay, by "Deleted user" and with nothing that points to who wrote them, or go together with the replies to them. **Picture files** (screenshots, attachments, own covers and the profile picture) are deleted, or left in the data folder where nothing shows them. A file someone else's entry uses always stays. Titles no one else has go too, with their comments.
- **Not removed with the account**: older backups still hold it until you delete them. One line in the history says which account was deleted and by whom.
