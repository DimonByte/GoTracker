# Security policy

## Supported versions

Only the latest release gets security fixes. GoTracker checks GitHub for new
releases (Admin → Updates) so you can see when you're behind.

## Reporting a vulnerability

Please **don't open a public issue** for security problems. Use GitHub's private
reporting instead: **[Report a vulnerability](https://github.com/DimonByte/GoTracker/security/advisories/new)**.
Only the maintainer sees it.

Include what you found, how to reproduce it, and which version you're running.

GoTracker is looked after by one person in their spare time, so these are aims, not
guarantees:

- an answer within 7 days, saying whether it could be reproduced;
- a fix, or a plan for one, within 30 days for serious problems;
- public disclosure once a fixed version is out, or after 90 days, agreed with you first.

Fixes are released as a new version and credited in the release notes unless you'd
rather stay anonymous.

## What's checked automatically

Every push and pull request (and a weekly scheduled run) goes through
[`.github/workflows/security.yml`](.github/workflows/security.yml):

| Check | What it looks for |
|---|---|
| **CodeQL** (Go + JavaScript, `security-extended` queries) | Injection, path traversal, XSS, unsafe redirects, and similar code-level flaws |
| **govulncheck** | Known CVEs in Go modules and the standard library that GoTracker actually calls |
| **gosec** | Go-specific security smells (weak crypto, file permissions, unchecked input in SQL/paths) |
| **go vet + tests** | Includes a test that renders every page, so template mistakes can't ship |
| **Fuzz tests** | Random, broken input for the code that reads books, subtitles, paths and e-reader positions; their starting examples run with every test |
| **Workflow files** | actionlint and zizmor check the workflows themselves; every action is pinned to one exact commit |
| **Docker image** | Builds the [optional image](docs/docker.md), starts it without root or write access, and scans it for known vulnerabilities |
| **OpenSSF Scorecard** | How the repository is run: branch protection, token permissions, pinned dependencies |
| **Dependency review** | Blocks pull requests that add a dependency with a known high-severity vulnerability |

[Dependabot](.github/dependabot.yml) also opens pull requests for vulnerable or
outdated Go modules and GitHub Actions.

Nothing is released from `main` until these checks pass.

## Checking a download

Each release has a `SHA256SUMS.txt`, and a signed record that the file was built by
this repository's workflow from its public code:

```sh
gh attestation verify gotracker-v2.4.0-linux-amd64 --repo DimonByte/GoTracker
```

## Running the checks locally

```sh
go vet ./...
go test ./...
go test ./internal/web -run '^$' -fuzz FuzzBookPage -fuzztime 30s   # one fuzz test
go install github.com/securego/gosec/v2/cmd/gosec@latest && gosec -quiet ./...
go install golang.org/x/vuln/cmd/govulncheck@latest && govulncheck ./...
```

## Who is trusted with what

- **Anyone who isn't signed in** gets the sign-in page, shared list links and nothing else.
- **Accounts** can't read each other's libraries. They do share comments on titles
  they both have, watch parties, and the title details everyone uses.
- **Admins** are trusted with the whole computer: they can choose folders, open files
  and change every setting. Make someone an admin only if you'd let them sit at it.
- **The computer itself**: opening a file in another program, or playing a disc in VLC,
  only works from a browser on the computer GoTracker runs on. The disc drive is for
  admins and the accounts they allow (Admin → Users).
- **Not covered**: someone who can read the data folder (use encryption for that), and
  plain HTTP on a network you don't trust (turn on HTTPS in Admin → Server hosting, or
  use an HTTPS proxy).

What is stored, where, and what is sent: [docs/data-map.md](docs/data-map.md).

## Design notes

- Passwords are hashed with bcrypt; sessions are cryptographically random tokens in
  `HttpOnly`, `SameSite=Lax` cookies; every form has a CSRF token.
- Optional two-factor login (TOTP authenticator codes, single-use, plus hashed
  one-time recovery codes); failed codes are rate-limited like passwords.
- With the vault on, sensitive fields are encrypted with AES-256-GCM using a key
  derived from your password (scrypt). See
  [docs/encryption.md](docs/encryption.md) for exactly what's covered.
- Optionally the whole database is encrypted at rest (AES-256-GCM, scrypt key) and
  only ever decrypted in memory; backups are encrypted with it.
- Outgoing requests refuse private, loopback and link-local addresses (checked
  after DNS resolution, so no rebinding) — user-supplied URLs can't reach your LAN.
  Redirects only ever go to paths on GoTracker itself. Unticking "Use online services" blocks
  every outgoing request.
- Files are only served from inside the data folder or admin-approved media
  folders; image paths are cleaned and checked before they're read.
- Nothing goes in or out unless you allow it: GoTracker makes outgoing requests only
  to the metadata/sync services you enable, with an honest User-Agent and no personal
  details. The one exception is the update check (GitHub), which Tools → Scheduled jobs
  turns off.
