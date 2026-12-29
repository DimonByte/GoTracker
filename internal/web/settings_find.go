package web

import (
	"html"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// "Find a setting": an index of every option on the Settings, Data Providers
// and Admin pages, built from the templates themselves so it never goes stale.
// A search answers with where the option lives ("User › Settings ›
// Appearance › Accessibility & motion") and a link straight to it.

type settingHit struct {
	Label string `json:"label"`
	Where string `json:"where"`
	URL   string `json:"url"`
	Admin bool   `json:"-"`
	more  string // its explanation: searched, not shown
}

var (
	settingsIdxMu sync.Mutex
	settingsIdx   = map[string][]settingHit{} // per language

	reTplAction = regexp.MustCompile(`\{\{[^}]*\}\}`)
	reTplText   = regexp.MustCompile(`\{\{trh? ("(?:[^"\\]|\\.)*")[^}]*\}\}`)
	reHint      = regexp.MustCompile(`(?s)<span class="hint">.*?</span>`)
	reTag       = regexp.MustCompile(`<[^>]+>`)
	reSection   = regexp.MustCompile(`<section class="panel[^"]*" id="([^"]+)"`)
	reH2        = regexp.MustCompile(`(?s)<h2>(.*?)</h2>`)
	reLegend    = regexp.MustCompile(`(?s)<legend>(.*?)</legend>`)
	reLabel     = regexp.MustCompile(`(?s)<label[^>]*>(.*?)</label>`)
	reControls  = regexp.MustCompile(`(?s)<select.*?</select>|<textarea.*?</textarea>|<span[^>]*data-out[^>]*>.*?</span>|<span class="muted small">.*?</span>`)
	reH3        = regexp.MustCompile(`(?s)<h3>(.*?)</h3>`)
	reAnyMark   = regexp.MustCompile(`<section class="panel[^"]*" id="[^"]+"|<h2>|<legend>|<label[^>]*>|<h3>|</fieldset>`)
)

// cleanText strips template actions and tags: "{{icon "eye"}} Accessibility &amp; motion" → "Accessibility & motion".
func cleanText(lang, s string) string {
	s = reTplText.ReplaceAllStringFunc(s, func(m string) string {
		t, err := strconv.Unquote(reTplText.FindStringSubmatch(m)[1])
		if err != nil {
			return ""
		}
		return reVerb.ReplaceAllString(TText(lang, t), "")
	})
	s = reTplAction.ReplaceAllString(s, "")
	s = reTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.Join(strings.Fields(s), " ")
	return strings.Trim(s, " :·—-")
}

// crumbs translates a path like uiText("User") + " › " + uiText("Settings").
func crumbs(lang, s string) string {
	parts := strings.Split(s, " › ")
	for i, p := range parts {
		parts[i] = TText(lang, p)
	}
	return strings.Join(parts, " › ")
}

func settingsIndex(lang string) []settingHit {
	settingsIdxMu.Lock()
	defer settingsIdxMu.Unlock()
	if settingsIdx[lang] == nil {
		settingsIdx[lang] = buildSettingsIndex(lang)
	}
	return settingsIdx[lang]
}

func buildSettingsIndex(lang string) []settingHit {
	pages := []struct {
		file, crumb, url string
		admin            bool
	}{
		{"settings.html", uiText("User") + " › " + uiText("Settings"), "/settings", false},
		{"import.html", uiText("Tools") + " › " + uiText("Data Providers"), "/data", false},
		{"schedule.html", uiText("Tools") + " › " + uiText("Scheduled jobs"), "/schedule", false},
		{"admin.html", uiText("Tools") + " › " + uiText("Admin"), "/admin", true},
	}
	var out []settingHit
	for _, pg := range pages {
		b, err := templateFS.ReadFile("templates/" + pg.file)
		if err != nil {
			continue
		}
		src := string(b)
		pg.crumb = crumbs(lang, pg.crumb)
		section, sectionID, legend := "", "", ""
		admin := pg.admin
		for _, loc := range reAnyMark.FindAllStringIndex(src, -1) {
			chunk := src[loc[0]:]
			switch {
			case strings.HasPrefix(chunk, "<section"):
				m := reSection.FindStringSubmatch(chunk)
				sectionID, section, legend = m[1], "", ""
				admin = pg.admin || sectionID == "globalmeta"
			case strings.HasPrefix(chunk, "<h2>"):
				if m := reH2.FindStringSubmatch(chunk); m != nil && section == "" {
					section = cleanText(lang, m[1])
					out = append(out, settingHit{Label: section, Where: pg.crumb, URL: pg.url + "#" + sectionID, Admin: admin})
				}
			case strings.HasPrefix(chunk, "<legend>"):
				if m := reLegend.FindStringSubmatch(chunk); m != nil {
					legend = cleanText(lang, m[1])
				}
			case strings.HasPrefix(chunk, "</fieldset>"):
				legend = ""
			case strings.HasPrefix(chunk, "<h3>"):
				if m := reH3.FindStringSubmatch(chunk); m != nil {
					legend = cleanText(lang, m[1])
				}
			default: // a label
				m := reLabel.FindStringSubmatch(chunk)
				if m == nil {
					continue
				}
				text := reControls.ReplaceAllString(m[1], " ")
				label := cleanText(lang, reHint.ReplaceAllString(text, " "))
				if len(label) < 3 || sectionID == "" {
					continue
				}
				if len(label) > 120 {
					label = label[:117] + "…"
				}
				where := pg.crumb
				if section != "" {
					where += " › " + section
				}
				if legend != "" {
					where += " › " + legend
				}
				out = append(out, settingHit{Label: label, Where: where, URL: pg.url + "#" + sectionID, Admin: admin, more: strings.ToLower(cleanText(lang, strings.Join(reHint.FindAllString(text, -1), " ")))})
			}
		}
	}
	return out
}

// settingsFind answers GET /settings/find?q=trailer with the best matches.
func (s *Server) settingsFind(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	lang := s.langOf(r)
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	type scored struct {
		settingHit
		score int
	}
	var hits []scored
	if q != "" {
		words := strings.Fields(q)
		// the sites and accounts are listed by the program, not in the templates
		idx := settingsIndex(lang)
		idx = idx[:len(idx):len(idx)]
		for _, p := range s.Reg.All() {
			idx = append(idx, settingHit{Label: p.Name(), Where: crumbs(lang, "Tools › Data Providers › "+uiText("My metadata")), URL: "/data#mymeta"})
		}
		for _, p := range syncProviders {
			if p.Key != "calibre" && p.Key != "playnite" {
				idx = append(idx, settingHit{Label: p.Name, Where: crumbs(lang, "Tools › Data Providers › "+uiText("My sync & accounts")), URL: "/data#acc-" + p.Key})
			}
		}
		for _, h := range idx {
			if h.Admin && !u.IsAdmin {
				continue
			}
			label, where := strings.ToLower(h.Label), strings.ToLower(h.Where)
			sc := 0
			for _, w := range words {
				switch {
				case strings.HasPrefix(label, w):
					sc += 5
				case strings.Contains(label, w):
					sc += 3
				case strings.Contains(where, w), strings.Contains(h.more, w):
					sc++
				default:
					sc = -1000
				}
			}
			if sc > 0 {
				hits = append(hits, scored{h, sc})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := []settingHit{}
	seen := map[string]bool{}
	for _, h := range hits {
		k := h.Label + "|" + h.Where
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, h.settingHit)
		if len(out) >= 12 {
			break
		}
	}
	writeJSON(w, 200, map[string]any{"results": out})
}
