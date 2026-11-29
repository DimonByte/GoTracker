[← Back to the README](../README.md)

# Encryption, 2FA & security

How your data is protected. If GoTracker itself is broken, see [Recovering data without GoTracker](recovery.md).

## Accounts
- Passwords are hashed with bcrypt. Logins use HttpOnly sessions and CSRF protection, and failed logins are rate-limited.
- **Multiple users**, each with their own library, settings, history and stats.

## Per-user vault

Turn it on when you create your account, or later in Settings → Account.

- **Per-user encrypted vault**: AES-256-GCM with a key derived from *your* password. Other users are never affected. ⚠️ If the password is lost, that data **cannot be recovered**.

  | Encrypted when the vault is on | Not encrypted by the vault (so search, sorting and stats work) |
  |---|---|
  | ✅ Notes and reviews on every entry | Titles in your library, status, score, progress, dates |
  | ✅ Your tags | History, activity, statistics, per-episode ratings |
  | ✅ Inventory location, store and notes | Prices and purchase dates (used for totals) |
  | ✅ Linked-account tokens and keys | Profile, settings, favourites |
  | | Server-wide provider keys an admin sets |

## Whole-database encryption

- **Encrypt the whole database** (Admin → Database): covers everything in the right-hand column too, for every user — which titles you have, statuses, scores, dates, history, activity, episode ratings, favourites, profiles and settings. The database is stored as `gotracker.db.enc` (AES-256-GCM, scrypt key) and GoTracker unlocks it into memory when it starts, so search and statistics keep working. You enter the passphrase on an unlock page in the browser, or set `GOTRACKER_DB_PASSPHRASE`. Backups are encrypted as well; changes are saved within about 2 seconds. Images are not encrypted. ⚠️ A lost passphrase can't be recovered.
## Two-factor login

- **Two-factor login**: a 6-digit code from an authenticator app (Aegis, 2FAS, Google/Microsoft Authenticator, 1Password, Bitwarden…), plus 8 one-time recovery codes. Settings → Account.
## Network & web protections

- Pages are served compressed, with strict security headers (CSP, no framing, no referrer, permissions policy).
- **Offline mode**: the Online/Offline switch in the top bar (admins) stops every request to the internet — metadata, sync, update checks and image downloads. Pages show only what's stored.
- **No requests to your network**: GoTracker refuses to fetch from private or local addresses (a cover URL typed into Edit metadata can't be used to probe your LAN), only redirects within itself, and checks every imported cover file really is an image.
- Checked on every push by CodeQL, govulncheck and gosec (0 findings; deliberate exceptions are annotated in the code with the reason). See [SECURITY.md](../SECURITY.md) for how to report a vulnerability.
