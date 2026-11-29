[← Back to the README](../README.md)

# API & automation

Create a token in **Settings → API tokens**. The full reference is in the app at `/api-docs`.

```sh
curl -X POST http://127.0.0.1:8085/api/v1/entries \
  -H "Authorization: Bearer gt_..." -H "Content-Type: application/json" \
  -d '{"type":"anime","provider":"anilist","provider_id":"154587","status":"current"}'
```
Entries, search, stats and scrobbling are covered, plus **Plex / Jellyfin / Emby webhooks** that mark things watched automatically.
