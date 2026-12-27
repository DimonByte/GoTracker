[← Back to the README](../README.md)

# Install, build & configure

## Install

1. Download the file for your system from **[Releases](https://github.com/DimonByte/GoTracker/releases/latest)**. Windows users get `gotracker-…-windows-amd64.exe`.
2. Run it. Your browser opens at `http://127.0.0.1:8085`. On Windows GoTracker sits in the **system tray** (bottom-right) and opens no console window: the tray menu opens the app, shows or hides the log window, opens the data folder, or stops the server. Started from a terminal, it logs there instead.
3. Create your account. You can choose to encrypt your private data at this point.
4. Pick which metadata sites to use (each shows its terms), then search for something, or go to **Data Providers** and bring your lists over.

For a home server that runs everything in containers there is also a [Docker image](docker.md). It is optional.

## Build it yourself
```powershell
go build -o gotracker.exe .       # this machine
.\build.ps1                        # every platform → dist\   (or ./build.sh)
go test ./...                      # tests (most live in test/<package>/)
```
No C compiler is needed, because the SQLite engine is pure Go.

## Other devices on your network
The network menu at the top holds two separate choices, and its button shows both: a screen or a TV for who can open GoTracker, and a globe (crossed out when off) for the internet.

- **Local PC only** or **Server**: only this computer, or phones and other devices on the same network too. Switching to Server asks you to confirm first, then restarts GoTracker.
- **Use online services**: untick it and GoTracker sends nothing to the internet and gets nothing from it. It can still be a server for your own devices.

An admin can also choose who connects in Admin → **Server hosting**, which shows the addresses to open on the other device. The choice is saved in `listen.txt` in the data folder and used from the next start; an `-addr` flag or `GOTRACKER_ADDR` still wins.

## HTTPS
On one computer you don't need it: nothing leaves the machine. When other devices connect, HTTPS encrypts what they send, passwords included. Turn it on in Admin → **Server hosting → HTTPS**; it works straight away, on the same port. Other devices that open the `http://` address are sent on to `https://`. This computer can keep using `http://localhost:8085`.

- **A certificate GoTracker makes**: for a home network. Browsers warn about it until you tell each device to trust it once; the page has the steps. GoTracker throws away the key that signed it, so trusting it can't be used against other websites. It is renewed when it runs out (after two years or so), and trusted again then.
- **Your own certificate**: PEM files from Let's Encrypt, `tailscale cert`, mkcert and so on. When a tool renews the files, GoTracker picks them up within a minute.

The choice and GoTracker's own certificate are in the `tls` folder in the data folder. Or start it with `-https`, or with `-tls-cert` and `-tls-key`; those win over the page. If you already run a reverse proxy, let that do HTTPS instead.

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
| `-https` | HTTPS with a certificate GoTracker makes |
| `-tls-cert <file>` `-tls-key <file>` | HTTPS with your own certificate (PEM) |
| `-backup` / `-repair` | back up, or back up + repair the database, then exit |
| `-reset-password <user> <new password>` | reset a forgotten password from the terminal (8 or more characters; put quotes around one with spaces). Without the password it asks for it, which the Windows release can't do. Your terminal may keep the command in its history, so change the password again in Settings → Account afterwards |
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
| `GOTRACKER_DOCKER` | `1` or `0`: GoTracker runs in a container or not, instead of finding out itself ([what that changes](docker.md#what-doesnt-work-in-a-container)) |
| `GOTRACKER_NO_TRAY` | same as `-no-tray` |
| `GOTRACKER_HTTPS=1` | same as `-https` |
| `GOTRACKER_HTTPS_NAMES` | more names and addresses that certificate is for, separated by commas |
| `GOTRACKER_TLS_CERT`, `GOTRACKER_TLS_KEY` | same as `-tls-cert` and `-tls-key` |
| `GOTRACKER_SHOW_CONSOLE` | tray icon, but keep the console window visible |
| `GOTRACKER_ALLOW_PRIVATE_FETCH=1` | let GoTracker fetch from private/LAN addresses, e.g. when your only way out is a proxy on your network. Off by default as SSRF protection |
| `GOTRACKER_DEBUG=1` | debug logging: every page and request with its time, every request to a website (site and path only, never keys) and background work. Also in Admin → Console |
| `GOTRACKER_DB_PASSPHRASE` | unlock an [encrypted database](encryption.md#whole-database-encryption) without the unlock page, e.g. when running as a service. It is removed from the environment as soon as it is read |
