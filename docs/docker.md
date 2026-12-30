[← Back to the README](../README.md)

# Docker (optional)

GoTracker is one executable, and [running that](configuration.md) is the main way to use it. For those who run a home server where everything lives in containers, there is an image too. It is the same program, with FFmpeg already in it so [intro detection](local-files.md#set-up-intro-and-credits-detection) works.

## Start it

With the [docker-compose.yml](../docker-compose.yml) from this repository:

```sh
docker compose up -d
```

or by hand:

```sh
docker run -d --name gotracker --restart unless-stopped \
  -p 127.0.0.1:8085:8085 -v gotracker-data:/data \
  ghcr.io/dimonbyte/gotracker:latest
```

1. **Make your account first.** Open `http://localhost:8085` on the server. The first account made is the admin, so both examples let only the server itself connect until you have one. Server without a screen? Use `ssh -L 8085:localhost:8085 your-server` and open the same address on your own computer.
2. **Then let other devices in**: change `127.0.0.1:8085:8085` to `8085:8085` and run `docker compose up -d` again.

To build the image yourself: `docker build -t gotracker .`

The image includes FFmpeg, a separate program under the GPL. Its notice and where to get its source are in `/usr/share/licenses/gotracker/FFMPEG-NOTICE.txt` ([the same text](../FFMPEG-NOTICE.txt)); keep it with any copy you publish.

## Your data and your media

- Everything GoTracker keeps is in `/data`. A named volume works as it is. A folder of your own (`-v /srv/gotracker:/data`) has to belong to user 1000: `sudo chown 1000:1000 /srv/gotracker`.
- Media: add `-v /path/to/media:/media:ro`, then add `/media` under **Data Providers → Media folders**. `:ro` is read-only; GoTracker never changes your media files.
- Back up from **Admin → Database**, or with `docker exec gotracker gotracker -backup`.
- A forgotten password: `docker exec -it gotracker gotracker -reset-password <user>`.

## HTTPS

Set `GOTRACKER_HTTPS=1`, and `GOTRACKER_HTTPS_NAMES` to the names and addresses you open it with (a container doesn't know the server's own): `GOTRACKER_HTTPS_NAMES=192.168.1.20,nas.local`. To use your own certificate, mount it and set `GOTRACKER_TLS_CERT` and `GOTRACKER_TLS_KEY`. More under [HTTPS](configuration.md#https). Behind Caddy, Traefik or nginx, leave this off and let the proxy do it.

## Updating

```sh
docker compose pull && docker compose up -d
```

Your data stays in the volume, and the database is backed up before it is upgraded. Use a version instead of `latest` (`ghcr.io/dimonbyte/gotracker:2.4.0`) to choose when.

## What doesn't work in a container

Whatever needs the computer's own screen or drives: the tray icon, *Open externally*, starting games, the disc drive, and finding installed games. Those settings are greyed out, with the reason beside them. GoTracker knows it is in a container from `GOTRACKER_DOCKER=1` (set in this image) or the file Docker and Podman put in every container; `GOTRACKER_DOCKER=0` turns that off. Admin → Server hosting can't show the server's address, because the container only knows its own.

The image runs without root, and the compose file also takes away write access outside `/data` and every special permission. Its builds carry a signed record you can check:

```sh
gh attestation verify oci://ghcr.io/dimonbyte/gotracker:latest --repo DimonByte/GoTracker
```
