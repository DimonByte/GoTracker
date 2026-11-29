[← Back to the README](../README.md)

# Translating GoTracker

All interface text that has been moved into the catalog lives in [`internal/web/locales/en.json`](../internal/web/locales/en.json) — a flat list of `"key": "text"`. To add a language:

1. Copy `en.json` to `<code>.json` (for example `de.json`) and translate the values. Set `"_name"` to the language's own name (`"Deutsch"`).
2. Either put the file in **`<data folder>/locales/`** and restart GoTracker (no rebuild needed), or add it to `internal/web/locales/` and build — then it's included for everyone.
3. Pick it under **Settings → Preferences → Interface language**.

Keys you don't translate fall back to English. In templates, text is written as `{{t . "nav.home"}}`; moving more strings into the catalog is a welcome contribution.
