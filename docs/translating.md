[← Back to the README](../README.md)

# Translating GoTracker

Everything GoTracker writes on a page comes from its language files in [`internal/web/locales`](../internal/web/locales): menus, buttons, tooltips, messages, and what the scripts show. Each file is a flat list of `"key": "text"`.

- [`en.json`](../internal/web/locales/en.json) is English (US). It has every text, and it is what people see when their language has no translation for something.
- `en_gb.json` holds only what British English spells differently.
- `de.json`, `es.json`, `fr.json` and `ja.json` cover the menus, the headings and the most used buttons and labels. The rest shows in English (US) until somebody translates it.

Titles, people, tags, genres and descriptions are data, not interface text, and are never translated here. **Settings → Preferences** has separate choices for the language of titles and metadata.

## Add or improve a language

1. For a new language, make `<code>.json` (for example `it.json`) with `"_name"` set to the language's own name (`"Italiano"`). For an existing one, open its file.
2. Copy the lines you want to translate from `en.json` and change the part after the colon. You don't need all of them.
3. Put the file in **`<data folder>/locales/`** and restart GoTracker. No rebuild is needed, and a file there only has to hold what you add or change. To include it for everyone, put it in `internal/web/locales/` and open a pull request.
4. Pick the language under **Settings → Preferences → Interface language**.

To list what a language is still missing, ready to fill in:

```sh
go run ./tools/genlocales -missing=de
```

Most keys are the English wording with `text:` in front:

```json
"text:Coming up": "Demnächst",
"text:If you like %s, you might like…": "Wenn dir %s gefällt, gefällt dir vielleicht…",
"text:%s of %s": "%s von %s"
```

- `%s` and `%d` are where a name or a number goes. Keep them all. If your language needs another order, number them: `"%[2]s, %[1]s"`.
- Keep tags such as `<b>` and `<1>…</1>` around the matching words: they are the bold text and the links.
- Leave a line out instead of leaving it empty.

A test checks the values and the tags of every translation.

## Adding text to GoTracker

Write the English in the code with one of the lookups. Never put bare text on a page.

| Where | Write |
|---|---|
| Template | `{{tr "Added %s" .When}}` |
| One or many | `{{trn (eq .N 1) "%s title" "%s titles" .N}}` |
| Markup inside a sentence | `{{trh "Open <1>Settings</1> first" (tags "<a href=\"/settings\">")}}` |
| A label or message made in Go | `{{trv .Label}}` |
| Script | `T("Saved")`, `TN(n === 1, "%s title", "%s titles", n)`; `TH` and `THN` when it goes into HTML |
| Go | Plain English in `redirectMsg`, errors, JSON `error` / `msg` and page titles: they are looked up when shown. `// i18n: text` above a table or function of labels, `uiText("…")` for a single one |

Then run `go run ./tools/genlocales`, which adds the new texts to `en.json`. GitHub's checks fail when that was forgotten, and `TestEveryPageRenders` fails when a page shows text that didn't come from a language file.
