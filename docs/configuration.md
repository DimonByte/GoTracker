[← Back to the README](../README.md)

# Install, build & configure

## Install

1. Download the file for your system from **[Releases](https://github.com/DimonByte/GoTracker/releases/latest)**. Windows users get `gotracker-…-windows-amd64.exe`.
2. Run it. Your browser opens at `http://127.0.0.1:8085`. On Windows GoTracker sits in the **system tray** (bottom-right) and opens no console window: the tray menu opens the app, shows or hides the log window, opens the data folder, or stops the server. Started from a terminal, it logs there instead.
3. Create your account. You can choose to encrypt your private data at this point.
4. Pick which metadata sites to use (each shows its terms), then search for something, or go to **Data Providers** and bring your lists over.

## Build it yourself
```powershell
go build -o gotracker.exe .       # this machine
.\build.ps1                        # every platform → dist\   (or ./build.sh)
go test ./test/...                 # tests (they live in test/<package>/)
```
No C compiler is needed, because the SQLite engine is pure Go.

## Other devices on your network
The network menu at the top (*Local PC*) switches between **Local PC only** (this computer only), **Offline** (nothing goes to or comes from the internet) and **Server** (phones and other devices on the same network can connect); the button then reads *No internet* or *Hosting*. An admin can also choose this in Admin → **Server hosting**, which shows the addresses to open on the other device. Switching to Server asks you to confirm first, then restarts GoTracker. The choice is saved in `listen.txt` in the data folder and used from the next start; an `-addr` flag or `GOTRACKER_ADDR` still wins.

## Behind a reverse proxy
Have the proxy pass on the site's name and the visitor's address. Without them, GoTracker can mistake a visitor for someone sitting at this computer, who may start programs with *Open externally*. Caddy and Traefik do this by themselves; nginx needs:

```nginx
proxy_set_header Host $host;
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
proxy_set_header X-Forwarded-Proto $scheme;
```

*Open externally* and the computer's own file dialog work only at `http://localhost:8085` on the computer itself, not through the proxy's address.

## Command-line options
| Flag | Meaning |
|---|---|
| `-addr 0.0.0.0:8085` | let phones and other PCs on your network connect. The default `127.0.0.1:8085` allows this computer only. |
| `-data <dir>` | use a specific data folder; this overrides the one chosen in Admin |
| `-no-browser` | don't open a browser tab |
| `-server` | server mode: no tray icon and no browser; other devices on your network can connect (listens on `0.0.0.0:8085` unless `-addr` says otherwise). Stop it with Ctrl+C or your service manager. Run it from a terminal to see the log |
| `-backup` / `-repair` | back up, or back up + repair the database, then exit |
| `-reset-password <user>` | reset a forgotten password from the terminal |
| `-reset-2fa <user>` | turn off two-factor login for someone who lost their phone and recovery codes |
| `-no-tray` | Windows: no tray icon; the log window is shown instead |
| `-version` | print the version |

## Environment variables

| Variable | Meaning |
|---|---|
| `GOTRACKER_ADDR` | same as `-addr` |
| `GOTRACKER_DATA` | same as `-data` |
| `GOTRACKER_NO_BROWSER` | same as `-no-browser` |
| `GOTRACKER_SERVER` | same as `-server` |
| `GOTRACKER_NO_TRAY` | same as `-no-tray` |
| `GOTRACKER_SHOW_CONSOLE` | tray icon, but keep the console window visible |
| `GOTRACKER_ALLOW_PRIVATE_FETCH=1` | let GoTracker fetch from private/LAN addresses, e.g. when your only way out is a proxy on your network. Off by default as SSRF protection |
| `GOTRACKER_DEBUG=1` | debug logging: every page and request with its time, every request to a website (site and path only, never keys) and background work. Also in Admin → Console |
| `GOTRACKER_DB_PASSPHRASE` | unlock an [encrypted database](encryption.md#whole-database-encryption) without the unlock page, e.g. when running as a service. It is removed from the environment as soon as it is read |
