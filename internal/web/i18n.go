package web

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Translations.
//
// Interface text is looked up by key in a catalog per language:
//   - locales/en.json (built in) is the reference and the fallback for missing keys
//   - more languages can be built in by adding locales/<code>.json, or dropped into
//     <data folder>/locales/<code>.json and picked up when GoTracker starts — no
//     rebuild needed
// Each file is a flat JSON object: {"_name": "Deutsch", "nav.home": "Startseite", …}.
// In templates: {{t . "nav.home"}} where "." is the page, and {{tr "Watching"}}
// for text that is translated by its English wording ("text:Watching" in a
// catalog), which is nearly all of it: see i18n_text.go.

//go:embed locales/*.json
var localeFS embed.FS

type catalog map[string]string

var (
	locMu   sync.RWMutex
	locales = map[string]catalog{}
)

// LoadLocales reads the built-in catalogs and any in dataDir/locales.
func LoadLocales(dataDir string) {
	all := map[string]catalog{}
	read := func(name string, b []byte, from string) {
		code := strings.ToLower(strings.TrimSuffix(filepath.Base(name), ".json"))
		var c catalog
		if err := json.Unmarshal(b, &c); err != nil {
			log.Printf("locale %s (%s): %v", code, from, err)
			return
		}
		if all[code] == nil {
			all[code] = catalog{}
		}
		for k, v := range c {
			all[code][k] = v
		}
	}
	_ = fs.WalkDir(localeFS, "locales", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".json") {
			if b, err := localeFS.ReadFile(p); err == nil {
				read(p, b, "built in")
			}
		}
		return nil
	})
	if dataDir != "" {
		dir := filepath.Join(dataDir, "locales")
		if ents, err := os.ReadDir(dir); err == nil {
			for _, e := range ents {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
					if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil { // #nosec G304 -- translation files in the data folder
						read(e.Name(), b, dir)
					}
				}
			}
		}
	}
	locMu.Lock()
	locales = all
	msgPatterns = buildPatterns(all["en"])
	locMu.Unlock()
	scriptMu.Lock()
	clear(scriptCache)
	scriptMu.Unlock()
}

// T translates key into lang, falling back to English (US) and then to the key.
func T(lang, key string) string {
	locMu.RLock()
	defer locMu.RUnlock()
	for _, code := range []string{strings.ToLower(lang), "en"} {
		if v := locales[code][key]; v != "" {
			if lang == pseudoLang {
				return pseudo(v)
			}
			return v
		}
	}
	return key
}

// TText translates a piece of English interface text by the catalog key
// "text:" + the text. A language without it shows the English (US) one from
// en.json. Names the admin or user changed aren't in any catalog, so they stay
// as they were set.
func TText(lang, text string) string {
	if text == "" {
		return ""
	}
	v, _ := lookText(lang, text)
	if lang == pseudoLang && !strings.HasPrefix(text, "⟦") {
		return pseudo(text)
	}
	return v
}

// Languages lists the available catalogs (code → display name), English first.
func Languages() []struct{ Code, Name string } {
	locMu.RLock()
	defer locMu.RUnlock()
	var out []struct{ Code, Name string }
	for code, c := range locales {
		name := c["_name"]
		if name == "" {
			name = code
		}
		out = append(out, struct{ Code, Name string }{code, name})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Code == "en" || out[j].Code == "en" {
			return out[i].Code == "en"
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// pageLang is the interface language of a page.
func pageLang(p *Page) string {
	if p != nil && p.User != nil && p.User.Settings.Language != "" {
		return p.User.Settings.Language
	}
	return "en"
}

// langOf is the interface language of whoever sent the request.
func (s *Server) langOf(r *http.Request) string {
	if u := s.currentUser(r); u != nil && u.Settings.Language != "" {
		return u.Settings.Language
	}
	return "en"
}

// hasLanguage reports whether there is a catalog for code.
func hasLanguage(code string) bool {
	locMu.RLock()
	defer locMu.RUnlock()
	return locales[strings.ToLower(code)] != nil
}
