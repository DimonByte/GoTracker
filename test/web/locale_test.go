package web_test

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	. "gotracker/internal/web"
)

// pseudoLang writes every text that was looked up as ⟦text⟧. What is left
// without the marks skipped the language files.
const pseudoLang = "x-pseudo"

var (
	reWords    = regexp.MustCompile(`\pL{3,}|\pL{2,} \pL{2,}`)
	reNotWords = regexp.MustCompile(`(?s)<!--.*?-->|<script.*?</script>|<style.*?</style>|<code.*?</code>|<pre.*?</pre>|<kbd.*?</kbd>|<time.*?</time>|<textarea.*?</textarea>|<option[^>]*>[a-z-]+</option>`)
	reSVG      = regexp.MustCompile(`(?s)<svg.*?</svg>`)
	reSVGText  = regexp.MustCompile(`(?s)<text.*?</text>`)
	reTag      = regexp.MustCompile(`(?s)<[a-zA-Z/!](?:"[^"]*"|'[^']*'|[^>"'])*>`)
	reWordAttr = regexp.MustCompile(`(?s)\s(title|aria-label|placeholder|alt|data-tip|data-confirm|data-hint|label)="([^"]*)"`)
)

// notLooked finds the words of a page that don't come from the language files.
func notLooked(page string) []string {
	var out []string
	depth := 0 // inside ⟦…⟧, which can go on past a <b> or a link
	check := func(where, s string) {
		var b strings.Builder
		for _, r := range html.UnescapeString(s) {
			switch {
			case r == '⟦':
				depth++
			case r == '⟧':
				depth--
				b.WriteByte('|')
			case depth == 0:
				b.WriteRune(r)
			}
		}
		if s = strings.Join(strings.Fields(b.String()), " "); reWords.MatchString(s) {
			out = append(out, strings.ReplaceAll(where, ": ", ":")+": "+s)
		}
	}
	page = reNotWords.ReplaceAllString(page, "")
	// of a drawing only its words count
	page = reSVG.ReplaceAllStringFunc(page, func(s string) string { return strings.Join(reSVGText.FindAllString(s, -1), " ") })
	last, tag := 0, ""
	for _, m := range reTag.FindAllStringIndex(page, -1) {
		check(tag, page[last:m[0]])
		tag, last = page[m[0]:m[1]], m[1]
		in := depth
		for _, a := range reWordAttr.FindAllStringSubmatch(tag, -1) {
			depth = 0
			check("@"+a[1], a[2])
		}
		depth = in
		if len(tag) > 60 {
			tag = tag[:60]
		}
	}
	check(tag, page[last:])
	return out
}

// dataWords are what may stay as it is on the pages of TestEveryPageRenders:
// the titles, people and tags of the test, and names of sites and languages.
// A label of GoTracker's own never belongs here: put it in the language files.
var dataWords = regexp.MustCompile(`(?i)(?:[^\pL]|^)(?:` + strings.Join([]string{
	// the test's own library and accounts
	`HBO Max`, "Hulu", "Peacock", "MUBI", "HIDIVE", "Audible", "BookWalker", "Spotify", "Netflix", "Crunchyroll", "Amazon Prime Video", "YouTube Premium", "Apple Music", "Kindle Unlimited", "Kobo Plus",
	"Marvel Unlimited", "DC Universe Infinite", "Xbox Game Pass", "PlayStation Plus", "Nintendo Switch Online", "EA Play", `Apple TV\+`, `Disney\+`, `Paramount\+`, "Standard", "12.50 EUR", "https://",
	"Test Show", "A Movie", "Paused Anime", "Another Show", "Pilot", "Back", "Drama", "comfort", "Hero", "Jane Actor", "Dir Ector",
	`A show\.`, "Great show", "Second paragraph", "It begins", `\d: "(?:Opening" by Band|Ending" by Singer)`, "Great", "Favs", "tester", "note", "test",
	"Might Continue", "Planning", "Game · Bedroom", "Shelf",
	// sites, stores and programs
	"GoTracker", "DuckDuckGo", "Bing", "Brave Search", "Ecosia", "Kagi", "Startpage", "Qwant", "Yahoo", "Yandex", "YouTube", "Niconico",
	"Jikan", "MyAnimeList", "TVmaze", "TMDB", "IMDb", "Playnite", "Steam", "Epic Games", "GOG", "Amazon", "eBay", `Blu-ray\.com`, "PlayStation Store", "Nintendo eShop",
	"Netflix", "Hulu", "Max", "Crunchyroll", `Disney\+`, `Paramount\+`, `Apple TV`, "Prime Video", "Twitter", "API", "USD", "ジェーン",
	// languages by their own names
	"English", "US", "GB", "Deutsch", "Español", "Français", "Italiano", "Nederlands", "Polski", "Português", "Svenska", "Türkçe", "Русский", "日本語", "한국어",
}, "|") + `)(?:[^\pL]|$)`)

var reAddress = regexp.MustCompile(`(?i)https?://\S+|[A-Z]:\\[^|]*|/tmp/\S+`)

// isData reports whether nothing but such words is left in a text.
func isData(s string) bool {
	_, s, _ = strings.Cut(s, ": ")
	s = reAddress.ReplaceAllString(s, "")
	for {
		t := dataWords.ReplaceAllString(s, " | ")
		if t == s {
			return !reWords.MatchString(s)
		}
		s = t
	}
}

// A language changes the pages, the scripts' texts, messages with values in
// them and the search for settings. What it has no words for is English.
func TestLanguageEverywhere(t *testing.T) {
	c, st, u := newClient(t)
	set := u.Settings
	set.Language = "de"
	if err := st.SaveUserSettings(u.ID, set); err != nil {
		t.Fatal(err)
	}
	b := c.do("GET", "/settings", nil).Body.String()
	if !strings.Contains(b, "Einstellungen") || !strings.Contains(b, "/i18n.js?l=de&amp;v=") {
		t.Error("the settings page isn't in German")
	}
	js := c.do("GET", "/i18n.js?l=de", nil).Body.String()
	if !strings.Contains(js, "Schließen") || !strings.Contains(js, "window.T =") || strings.Contains(js, "%!") {
		t.Error("the scripts have no texts")
	}
	if js := c.do("GET", "/i18n.js?l=../../x", nil).Body.String(); strings.Contains(js, "Schließen") || !strings.Contains(js, "window.T =") {
		t.Error("an unknown language should be English")
	}
	if got := TMessage("de", "Something that was never translated"); got != "Something that was never translated" {
		t.Errorf("no translation: %q", got)
	}
	if got := TMessage(pseudoLang, "Added the tag “Dark: %s”. Give it to entries from their Edit page or with Select → Add a tag."); !strings.HasPrefix(got, "⟦Added the tag “Dark: %s”.") {
		t.Errorf("a message with a name in it: %q", got)
	}
}

// A translation needs the values and the markup of its English text, or a page
// would miss a name or leave a link open.
func TestTranslationsFit(t *testing.T) {
	reValue, reMark := regexp.MustCompile(`%(?:\[\d\])?[a-z%]`), regexp.MustCompile(`</?\w+>`)
	parts := func(re *regexp.Regexp, s string) []string {
		var out []string
		for _, m := range re.FindAllString(s, -1) {
			out = append(out, regexp.MustCompile(`\[\d\]|[ds]$`).ReplaceAllString(m, ""))
		}
		slices.Sort(out)
		return out
	}
	files, _ := filepath.Glob("../../internal/web/locales/*.json")
	if len(files) < 5 {
		t.Fatal("no language files")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for k, v := range m {
			en, ok := strings.CutPrefix(k, "text:")
			if !ok {
				continue
			}
			if v == "" {
				t.Errorf("%s: %q is empty: leave it out to show the English", f, en)
			}
			if !slices.Equal(parts(reValue, en), parts(reValue, v)) || !slices.Equal(parts(reMark, en), parts(reMark, v)) {
				t.Errorf("%s: %q doesn't have the values or tags of %q", f, v, en)
			}
		}
	}
}

// Words that a script shows go through T, TN, TH or THN too.
func TestScriptsHaveNoBareText(t *testing.T) {
	bare := regexp.MustCompile("(?:toast|confirm|alert|prompt)\\(\\s*[\"`][A-Za-z]|\\.(?:textContent|innerText|title|placeholder|ariaLabel) = [\"`][A-Z][a-z]|setAttribute\\(\"(?:aria-label|title|placeholder)\", [\"`][A-Za-z]")
	files, _ := filepath.Glob("../../internal/web/static/*.js")
	if len(files) < 5 {
		t.Fatal("no scripts")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			if bare.MatchString(l) {
				t.Errorf("%s:%d: text that isn't looked up: %s", filepath.Base(f), i+1, strings.TrimSpace(l))
			}
		}
	}
}
