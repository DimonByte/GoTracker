package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gotracker/internal/core"
)

// icon paths (24x24, stroke-based, lucide-style)
var icons = map[string]string{
	"home":     `<path d="M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/>`,
	"film":     `<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M7 3v18M17 3v18M3 8h4M3 16h4M17 8h4M17 16h4M3 12h18"/>`,
	"tv":       `<rect x="2" y="6" width="20" height="14" rx="2"/><path d="m7 2 5 4 5-4"/>`,
	"anime":    `<path d="M12 3c4 0 8 3 8 8 0 4-3 7-6 9l-2-3-2 3c-3-2-6-5-6-9 0-5 4-8 8-8z"/><circle cx="9" cy="11" r="1.2"/><circle cx="15" cy="11" r="1.2"/>`,
	"book":     `<path d="M4 19.5V5a2 2 0 0 1 2-2h14v16H6.5A2.5 2.5 0 0 0 4 21.5 2.5 2.5 0 0 0 6.5 24H20"/><path d="M8 7h8M8 11h6"/>`,
	"comic":    `<path d="M4 4h16v12H9l-5 4z"/><path d="M8 8h8M8 12h5"/>`,
	"manga":    `<rect x="4" y="3" width="16" height="18" rx="1"/><path d="M12 3v18M4 9h8M12 14h8"/>`,
	"game":     `<path d="M6 11h4M8 9v4M15 12h.01M18 10h.01"/><rect x="2" y="6" width="20" height="12" rx="6"/>`,
	"vn":       `<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M5 19h14M8 9h8M8 12h5"/>`,
	"mod":      `<path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.6 2.6-2.4-.6-.6-2.4z"/>`,
	"dice":     `<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8" cy="8" r="1.3"/><circle cx="16" cy="16" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="16" cy="8" r="1.3"/><circle cx="8" cy="16" r="1.3"/>`,
	"music":    `<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`,
	"mic":      `<rect x="9" y="2" width="6" height="12" rx="3"/><path d="M5 10a7 7 0 0 0 14 0M12 17v5M8 22h8"/>`,
	"box":      `<path d="M21 8 12 3 3 8v8l9 5 9-5z"/><path d="m3 8 9 5 9-5M12 13v8"/>`,
	"search":   `<circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/>`,
	"plus":     `<path d="M12 5v14M5 12h14"/>`,
	"minus":    `<path d="M5 12h14"/>`,
	"chart":    `<path d="M3 3v18h18"/><path d="M7 15l4-4 3 3 5-6"/>`,
	"settings": `<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>`,
	"import":   `<path d="M12 3v12M7 10l5 5 5-5"/><path d="M5 21h14"/>`,
	"export":   `<path d="M12 21V9M7 14l5-5 5 5"/><path d="M5 3h14"/>`,
	"owned":    `<path d="M20 7 12 3 4 7v10l8 4 8-4z"/><path d="m4 7 8 4 8-4M12 11v10"/><path d="m8 5 8 4"/>`,
	"heart":    `<path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1-1.1a5.5 5.5 0 0 0-7.8 7.8l1 1.1L12 21l7.8-7.5 1-1.1a5.5 5.5 0 0 0 0-7.8z"/>`,
	"star":     `<path d="m12 2 3.1 6.3 6.9 1-5 4.9 1.2 6.8L12 17.8 5.8 21l1.2-6.8-5-4.9 6.9-1z"/>`,
	"list":     `<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>`,
	"grid":     `<rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/>`,
	"calendar": `<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>`,
	"copy":     `<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`,
	"scan":     `<path d="M3 7V5a2 2 0 0 1 2-2h2M17 3h2a2 2 0 0 1 2 2v2M21 17v2a2 2 0 0 1-2 2h-2M7 21H5a2 2 0 0 1-2-2v-2M7 12h10"/>`,
	"shield":   `<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>`,
	"refresh":  `<path d="M21 12a9 9 0 0 1-15 6.7L3 16M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M21 3v5h-5M3 21v-5h5"/>`,
	"edit":     `<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>`,
	"trash":    `<path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6"/>`,
	"link":     `<path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7"/>`,
	"external": `<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6M15 3h6v6M10 14 21 3"/>`,
	"logout":   `<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/>`,
	"check":    `<path d="M20 6 9 17l-5-5"/>`,
	"x":        `<path d="M18 6 6 18M6 6l12 12"/>`,
	"menu":     `<path d="M3 6h18M3 12h18M3 18h18"/>`,
	"db":       `<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v14c0 1.7 4 3 9 3s9-1.3 9-3V5M3 12c0 1.7 4 3 9 3s9-1.3 9-3"/>`,
	"user":     `<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>`,
	"key":      `<circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6M15.5 7.5l3 3L22 7l-3-3"/>`,
	"clock":    `<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/>`,
	"api":      `<path d="m16 18 6-6-6-6M8 6l-6 6 6 6"/>`,
	"eye-off":  `<path d="M17.9 17.9A10 10 0 0 1 12 20c-7 0-10-8-10-8a18 18 0 0 1 5-5.9M9.9 4.2A9 9 0 0 1 12 4c7 0 10 8 10 8a18 18 0 0 1-2.2 3.2M1 1l22 22"/>`,
	"sync":     `<path d="M21 12a9 9 0 1 1-3-6.7L21 8"/><path d="M21 3v5h-5"/>`,
	"play":     `<path d="m6 3 14 9-14 9z"/>`,
}

func iconHTML(name string, class ...string) template.HTML {
	p, ok := icons[name]
	if !ok {
		p = icons["box"]
	}
	c := "icon"
	if len(class) > 0 {
		c += " " + strings.Join(class, " ")
	}
	return template.HTML(`<svg class="` + c + `" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` + p + `</svg>`)
}

var funcs = template.FuncMap{
	"icon":        iconHTML,
	"img":         cacheImageURL,
	"typeInfo":    func(t core.MediaType) core.TypeInfo { return t.Info() },
	"statusLabel": func(s core.Status, t core.MediaType) string { return s.Label(t) },
	"statuses":    func() []core.Status { return core.Statuses },
	"types":       func() []core.TypeInfo { return core.Types },
	"score": func(rs core.RatingSystem, v *float64) string {
		if v == nil {
			return ""
		}
		return rs.Format(*v)
	},
	"scoreShort": func(rs core.RatingSystem, v *float64) string {
		if v == nil {
			return ""
		}
		return rs.FormatShort(*v)
	},
	"scoreF":   func(rs core.RatingSystem, v float64) string { return rs.FormatShort(v) },
	"toStatus": func(s string) core.Status { return core.Status(s) },
	"scoreInput": func(rs core.RatingSystem, v *float64) string {
		if v == nil {
			return ""
		}
		u := rs.ToUser(*v)
		if rs.Step >= 1 {
			return fmt.Sprintf("%.0f", u)
		}
		return strings.TrimSuffix(fmt.Sprintf("%.1f", u), ".0")
	},
	"avg": func(v float64) string {
		if v <= 0 {
			return ""
		}
		return fmt.Sprintf("%.0f%%", v)
	},
	"avg10": func(v float64) string {
		if v <= 0 {
			return ""
		}
		return fmt.Sprintf("%.1f", v/10)
	},
	"minutes": core.FormatMinutes,
	"hours":   func(m int) string { return fmt.Sprintf("%.1f", float64(m)/60) },
	"days":    func(m int) string { return fmt.Sprintf("%.1f", float64(m)/1440) },
	"add":     func(a, b int) int { return a + b },
	"sub":     func(a, b int) int { return a - b },
	"mul":     func(a, b int) int { return a * b },
	"div": func(a, b int) int {
		if b == 0 {
			return 0
		}
		return a / b
	},
	"pct": func(a, b int) int {
		if b <= 0 {
			return 0
		}
		p := a * 100 / b
		if p > 100 {
			return 100
		}
		return p
	},
	"maxKV": func(kv []core.KV) int {
		m := 0
		for _, x := range kv {
			if x.Value > m {
				m = x.Value
			}
		}
		return m
	},
	"maxArr": func(a [10]int) int {
		m := 0
		for _, x := range a {
			if x > m {
				m = x
			}
		}
		return m
	},
	"join":  strings.Join,
	"lower": strings.ToLower,
	"upper": strings.ToUpper,
	"title": func(s string) string {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	},
	"truncate": func(s string, n int) string {
		r := []rune(s)
		if len(r) <= n {
			return s
		}
		return strings.TrimSpace(string(r[:n])) + "…"
	},
	"paragraphs": func(s string) template.HTML {
		var b strings.Builder
		for _, p := range strings.Split(strings.TrimSpace(s), "\n") {
			if p = strings.TrimSpace(p); p != "" {
				b.WriteString("<p>" + template.HTMLEscapeString(p) + "</p>")
			}
		}
		return template.HTML(b.String())
	},
	"json": func(v any) template.JS {
		b, _ := json.Marshal(v)
		return template.JS(b)
	},
	"dict": func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[fmt.Sprint(kv[i])] = kv[i+1]
		}
		return m
	},
	"seq": func(n int) []int {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out
	},
	"has": func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	},
	"date": func(s string) string {
		d := core.NormDate(s)
		if d == "" {
			return s
		}
		t, _ := time.Parse("2006-01-02", d)
		return t.Format("Jan 2, 2006")
	},
	"ago": func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			if t2, err2 := time.Parse("2006-01-02", s); err2 == nil {
				t = t2
			} else {
				return s
			}
		}
		d := time.Since(t)
		switch {
		case d < time.Minute:
			return "just now"
		case d < time.Hour:
			return fmt.Sprintf("%dm ago", int(d.Minutes()))
		case d < 24*time.Hour:
			return fmt.Sprintf("%dh ago", int(d.Hours()))
		case d < 30*24*time.Hour:
			return fmt.Sprintf("%dd ago", int(d.Hours()/24))
		}
		return t.Format("Jan 2, 2006")
	},
	"until": func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return ""
		}
		d := time.Until(t)
		if d < 0 {
			return "aired"
		}
		days := int(d.Hours() / 24)
		h := int(d.Hours()) % 24
		if days > 0 {
			return fmt.Sprintf("in %dd %dh", days, h)
		}
		return fmt.Sprintf("in %dh %dm", h, int(d.Minutes())%60)
	},
	"localTime": func(s string) string {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return s
		}
		return t.Local().Format("Mon Jan 2, 15:04")
	},
	"bytes": func(n int64) string {
		f := float64(n)
		for _, u := range []string{"B", "KB", "MB", "GB"} {
			if f < 1024 {
				return fmt.Sprintf("%.1f %s", f, u)
			}
			f /= 1024
		}
		return fmt.Sprintf("%.1f TB", f)
	},
	"host": func(s string) string {
		u, err := url.Parse(s)
		if err != nil {
			return s
		}
		return strings.TrimPrefix(u.Host, "www.")
	},
	"safeURL": func(s string) template.URL {
		if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") {
			return template.URL(s)
		}
		return ""
	},
	"query":    func(r interface{ URLQuery() url.Values }, k string) string { return r.URLQuery().Get(k) },
	"round":    func(f float64) int { return int(math.Round(f)) },
	"fmtf":     func(f float64) string { return strings.TrimSuffix(fmt.Sprintf("%.1f", f), ".0") },
	"homeName": func(k string) string { return core.HomeSectionNames[k] },
	"heatTitle": func(h core.HeatDay) string {
		t, _ := time.Parse("2006-01-02", h.Day)
		s := t.Format("Mon, Jan 2 2006")
		if h.Count == 0 {
			return "No activity · " + s
		}
		x := fmt.Sprintf("%d updates", h.Count)
		if h.Count == 1 {
			x = "1 update"
		}
		if h.Minutes > 0 {
			x += " · " + core.FormatMinutes(h.Minutes)
		}
		return x + " · " + s
	},
	"monthLabels": func(weeks [][]core.HeatDay) []string {
		out := make([]string, len(weeks))
		last := ""
		for i, w := range weeks {
			if len(w) == 0 {
				continue
			}
			t, _ := time.Parse("2006-01-02", w[0].Day)
			m := t.Format("Jan")
			if m != last {
				if i < len(weeks)-2 {
					out[i] = m
				}
				last = m
			}
		}
		return out
	},
	"monthShort": func(k string) string {
		t, err := time.Parse("2006-01", k)
		if err != nil {
			return k
		}
		return t.Format("Jan")
	},
	"providerURL": func(m *core.Media, provider string) string {
		for _, id := range m.IDs {
			if id.Provider == provider {
				return id.URL
			}
		}
		return ""
	},
	"idLabel": func(p string) string {
		if l, ok := idLabels[p]; ok {
			return l
		}
		return p
	},
	"isAdmin":   func(u *core.User) bool { return u != nil && u.IsAdmin },
	"histValue": histValue,
	"fieldLabel": func(f string) string {
		if l, ok := fieldLabels[f]; ok {
			return l
		}
		return f
	},
	"themes":    func() any { return Themes },
	"encrypted": core.IsEncrypted,
	"weekday":   func(i int) string { return [...]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}[i%7] },
	"maxArr7": func(a [7]int) int {
		m := 0
		for _, x := range a {
			if x > m {
				m = x
			}
		}
		return m
	},
	"fsize": func(n int64) string {
		f := float64(n)
		for _, u := range []string{"B", "KB", "MB", "GB"} {
			if f < 1024 {
				return fmt.Sprintf("%.0f %s", f, u)
			}
			f /= 1024
		}
		return fmt.Sprintf("%.1f TB", f)
	},
	"pageQuery": func(r *http.Request, page int) string {
		q := r.URL.Query()
		q.Set("page", fmt.Sprint(page))
		return q.Encode()
	},
}

var idLabels = map[string]string{
	"anilist": "AniList", "mal": "MyAnimeList", "kitsu": "Kitsu", "mangadex": "MangaDex", "tvmaze": "TVmaze", "imdb": "IMDb", "tmdb": "TMDB", "tvdb": "TheTVDB",
	"openlibrary": "Open Library", "googlebooks": "Google Books", "comicvine": "Comic Vine", "steam": "Steam", "vndb": "VNDB", "modrinth": "Modrinth",
	"bgg": "BoardGameGeek", "itunes": "Apple Music", "musicbrainz": "MusicBrainz", "podcast": "Apple Podcasts", "trakt": "Trakt", "simkl": "Simkl",
	"letterboxd": "Letterboxd", "goodreads": "Goodreads", "isbn": "ISBN", "psn": "PlayStation", "xbox": "Xbox", "igdb": "IGDB", "hardcover": "Hardcover",
	"mangaupdates": "MangaUpdates",
}
