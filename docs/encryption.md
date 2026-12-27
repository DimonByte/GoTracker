[← Back to the README](../README.md)

# Security & Data Protection

Understand how your data is protected. If GoTracker itself becomes unusable, please see [Recovering data without GoTracker](recovery.md) for manual recovery steps.

---

## Account-Level Security

*   **Password Handling:** Passwords are secured using **bcrypt** hashing.
*   **Session Security:** Logins utilize `HttpOnly` sessions and comprehensive CSRF protection. Failed login attempts are rate-limited to mitigate brute-force attacks.
*   **Isolation:** Each user account is fully isolated. You have multiple independent users, each maintaining their own library, settings, history, and statistics. The exception is comments: everyone with the same title in their library sees them.

## Encryption Methods

GoTracker offers two primary ways to encrypt your stored data, giving you flexibility based on your privacy needs.

### 1. Per-User Encrypted Vault

This feature should be activated when you create your account (or later in `Settings → Account`).

*   **Mechanism:** AES-256-GCM encryption, using a key derived solely from *your* password. This ensures other users' data remains completely unaffected.
*   **Critical Warning:** If you lose the vault password, the encrypted data **cannot be recovered**.
*   **What is protected?**
    *   ✅ Notes and reviews on every entry
    *   ✅ Your custom tags
    *   ✅ Inventory location, store, and notes
    *   ✅ Linked-account tokens and API keys
*   **What remains unencrypted?** (Required for functionality, searching, and statistics)
    *   Titles in your library, status, score, and progress dates
    *   History, activity, and episode ratings
    *   Prices and purchase dates (used for calculating totals)
    *   Profile, general settings, and favorite items
    *   Comments and replies, because other people read them

### 2. Whole-Database Encryption (Admin Feature)

(In **Admin → Encryption**)

*   **Scope:** Encrypts *everything* in the database, covering all columns for every user—including titles, statuses, scores, dates, history, activity, and preferences.
*   **Mechanism:** The database is stored as `gotracker.db.enc` (AES-256-GCM, scrypt key). GoTracker decrypts the data into memory upon startup, allowing search and statistics to function normally.
*   **Process:** You provide the passphrase either on a browser unlock page or via the `GOTRACKER_DB_PASSPHRASE` environment variable.
*   **Limitations:** Backups are encrypted. Images are *not* encrypted.
*   ⚠️ **Critical Warning:** A lost database passphrase results in permanent data loss.

## Multi-Factor & Network Protections

### Two-Factor Authentication (2FA)

Secure your account with a 6-digit code from an authenticator app (e.g., Aegis, 2FA, Google/Microsoft Authenticator, 1Password, Bitwarden...). Always set up the 8 one-time recovery codes in `Settings → Account`.

### Network & Web Security Hardening

*   **Security Headers:** Pages are served compressed and include strict security headers (CSP, no framing, no referrer, permissions policy) to mitigate common web vulnerabilities.
*   **Online Services Off:** Unticking *Use online services* in the network menu (admins only) stops every internet request: metadata, sync, updates and picture downloads. GoTracker then shows only what is stored locally. It is separate from who can connect, so a server for your own devices can run without the internet.
*   **HTTPS:** Admin → Server hosting encrypts what other devices send and get, with a certificate GoTracker makes or your own. See [HTTPS](configuration.md#https).
*   **Private Network Guard:** GoTracker actively prevents requests to local or private IP addresses. This prevents "cover URLs" typed into metadata from being used to probe or interact with your private local area network (LAN).
*   **Code Auditing:** Every push is rigorously checked using industry-standard tools (CodeQL, govulncheck, gosec) to ensure code quality and security. (Current findings: 0. Deliberate exceptions are thoroughly annotated in the code.)

See [what GoTracker stores and sends](data-map.md) for a full list, and [SECURITY.md](../SECURITY.md) for details on how to report a vulnerability.
