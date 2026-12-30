# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

GoTracker is a self-hosted media tracker (films, anime, books, games…) for one or more accounts. It ships as a single Go executable holding its web server, SQLite engine (`modernc.org/sqlite`, pure Go, no C compiler) and every asset. There is no JavaScript build step and no framework.

## Commands

```sh
go build -o gotracker.exe .                 # this machine; .\build.ps1 or ./build.sh builds every platform into dist/
go run . -data ./scratch -addr 127.0.0.1:8397 -no-browser -no-tray   # try it without touching the real library
go vet ./... && GOOS=linux go vet ./...     # files ending _windows.go / _other.go: check both
go test ./...                               # everything; ./test/web is the slow one
go test ./test/web -run 'TestCommentReplies$' -v    # one test
node --check internal/web/static/app.js     # the only check on the JavaScript
gosec -quiet ./...                         # CI fails on findings
govulncheck ./...
go run ./tools/genlocales                   # after adding or changing any text; CI fails when locales/en.json is stale
go run ./tools/genlicenses                  # after any go.mod change; CI fails when THIRD_PARTY_LICENSES.txt is stale
```

Without `-data`, the program opens the user's real library in `%AppData%\GoTracker`. Always pass a scratch folder when testing.

Pushing to `main` publishes a release (version from `version.txt`) and the optional Docker image. Work happens on `develop`.

## Architecture

Dependencies go one way: `web` → `apis` → `imports` → `meta` → `core`; `providers` plug into `meta`.

- **`internal/core`**: domain model and all SQL, as methods on `*core.Store`. A **`Media`** row is a title and is *shared by every account*; an **`Entry`** is one account's relation to it (status, score, notes, files). Anything personal belongs on the entry or a table with `user_id`, never on `media`. Queries for personal data must filter by `user_id`.
- **Migrations** (`core/migrations.go`) are a list of SQL strings whose index is the schema version. Only append; never edit one that has shipped. The database is backed up before they run.
- **`internal/meta`**: the provider registry, plus the one HTTP client everything online must use (`netguard.go`): it enforces offline mode, refuses private addresses and sets the User-Agent. Don't create your own `http.Client`.
- **`internal/providers/<site>`**: one folder per metadata site, registering itself in `init()` and imported in `providers.go`. `local/` reads Calibre, Playnite, installed games, `.nfo`, ComicInfo and EPUB from disk. Each site's terms are summarised in `docs/providers.md`; check there before adding a request (HowLongToBeat, for one, forbids scraping: link only).
- **`internal/apis`**: two-way sync with online accounts. **`internal/imports`**: file and library imports, all going through the merge engine in `apply.go`.
- **`internal/web`**: routes are all in `server.go`. The wrappers there decide access: `a(…)` signed in, `ad(…)` admin, API routes take a token. Handlers are grouped by feature, one file each.

### Web layer

- A page is `s.render(w, "name", s.page(r, title, nav, data))` with `templates/name.html`; every page is parsed together with `base.html`, `partials.html` and `tvbase.html`. Template functions and the icon set are in `funcs.go`. The TV view has pages of its own (`tv*.html`, `tv.js`).
- **Tabs**: call `gtTabMove(nav, change)` so the selection slides from the old tab to the new one, and `gtPaneIn(el)` on what appears. `data-part-refresh="x"` on a form replaces only `[data-part="x"]`, so nothing being typed is lost.
- **CSP allows no inline event handlers, and inline scripts only with a nonce**: use `<script nonce="{{.Nonce}}">`, or data attributes with delegated listeners in `app.js`. Every link is a full page load; the smooth change between pages is a cross-document view transition (`pageswap` in `app.js`, `pagereveal` in `base.html`). No `:has()` that starts from a broad selector (`details:has(…)`, `body:has(…)`): the browser then checks it again on every small change to the page. Parts of a page are replaced in place, though, so listeners belong on `document`, not on elements found once.
- Every POST form needs `{{template "csrf" $p}}`. Finish with `redirectMsg(w, r, to, ok, err)`; pass a user-supplied return address through `localBack`.
- Paths from a request go through `localFile` (`safe_path.go`) and the media folder check before being opened. Starting a program needs `isLocalRequest(r)`.
- **No hard-coded text.** Every label, button, heading, tooltip, placeholder, `aria-label`, empty state, toast and error a person can see goes through the language files, also in new elements. The English wording is the key; the person's language is tried first, then `locales/en.json` (English US), which is the fallback for everything:
  - Templates: `{{tr "Added %s" .When}}`, `{{trn (eq .N 1) "%s title" "%s titles" .N}}`, `{{trh "Open <1>Settings</1> and press <b>Save</b>" (tags `<a href="/settings">`)}}` for markup inside a sentence, and `{{trv .Label}}` for a label or message that Go made. Never `trv` a title, a person's name, a tag or anything else that is somebody's data.
  - Scripts: `T("Saved")`, `TN(n === 1, "%s title", "%s titles", n)`; `TH` / `THN` when the result goes into HTML (they escape the words, you escape the values).
  - Go: write messages in English. `redirectMsg`, errors, JSON `error`/`msg`, page titles and job log lines are looked up when shown. A table or function of labels gets the comment `i18n: text`; a single string can use `uiText("…")`.
  - Write whole sentences with `%s` in them, never pieces joined together: other languages need another order.
  - Then run `go run ./tools/genlocales` (it collects the texts into `en.json`) and translate the new ones in the other files where you can: `go run ./tools/genlocales -missing=de` lists the gaps. `TestEveryPageRenders` fails on text that skipped the files, CI on an `en.json` that is out of date. More in `docs/translating.md`.
- User preferences live in `core.UserSettings` (JSON on the user). Each Settings tab saves only its own part. Server-wide ones use `Store.GetSetting` / `SetSetting`.

### Tests

They live in `test/<package>` as external packages, so they use exported names; `internal/web/testhooks.go` exports the few private helpers they need. `newClient(t)` in `test/web/helpers_test.go` gives a signed-in admin against a temporary store. `pages_test.go` renders every page: add new ones there. Tests of private functions sit beside the code.

## Security and privacy

New code must not open a hole or leak anything. Before finishing a change, check it against this list:

- **SQL**: values are always `?` parameters. Only column names and fixed fragments chosen in code may be put into a query's text.
- **Requests to other servers** (SSRF): go through `internal/meta`'s client, never a client of your own. An address that comes from a user, a file or a website is checked with `meta.CheckURL`; private addresses stay refused. The one exception is `internal/cast`: it talks only to a device on the local network that just answered its search, at that very address.
- **Paths**: anything from a request, an import, an archive or the database goes through `core.SafeJoin`, `localFile` or `os.OpenRoot` before it is opened. Never build a path from a title or a file name without that.
- **Redirects**: only to paths on GoTracker itself, through `redirectMsg` / `localBack`.
- **HTML**: no `template.HTML` or `innerHTML` with anything that came from a user or a website; use `textContent`. Links go through `safeURL`.
- **Programs**: pass arguments as a list, never through a shell, and only for `isLocalRequest(r)`.
- **Access**: every route has a wrapper (`a`, `ad`, token), every form a CSRF token, and every query for personal data a `user_id`. An id in the address is not proof that it belongs to the person asking.
- **Errors**: file paths, SQL and network details are for admins only.
- **Nothing goes online unasked**: a site is contacted only when it is turned on (the registry checks; anything that calls a site directly asks `meta.On(ctx, key)` first), or the person did something that plainly needs it, and never while online services are off. Pictures count: a new provider lists its picture servers in `meta/picture_sites.go`. A lookup GoTracker makes by itself also gets a row in `web/lookups.go` (Data Providers → Other lookups) and asks `meta.LookupOn`. Adding a request means adding it to `docs/data-map.md` and the `dataUse` panel.
- **Players and embeds** (YouTube, Niconico, AnimeThemes) load only after the person presses play or has allowed it: no preloading, thumbnails or iframes from them before that.
- **Never sent to a website**: notes, scores, comments, file paths, names, or anything in the vault. Never put a key or token in a log or an address.

If a change needs an exception, say so in a comment and to the person asking for it, rather than working around the check.

## Conventions

- **UI changes follow the design kit**: `docs/design/README.md` (gitignored, so it may be missing from a fresh clone; `/styleguide` in the app shows it live). Reuse its tokens and components, and add new patterns to it. In short: one accent colour, gradients only as fades over artwork, sentence case, plain verbs, no emoji.
- A deliberate gosec exception is written `// #nosec G304 -- why it is safe` on that line.
- User-visible features are described in `docs/features.md` or the matching page in `docs/`; update them with the change. If it stores or sends something new, also update `docs/data-map.md` and the `dataUse` panel in `partials.html`.
- Never write to, rename or delete the user's media files.
