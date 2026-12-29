package web

import (
	"html/template"
	"strings"
	"unicode"

	"gotracker/internal/core"
)

// Font groups for Settings → Appearance: each is a list of fonts, tried in
// order, ending in a generic family so something always shows.
type fontGroup struct {
	Key, Name string
	CSS       template.CSS
}

// i18n: text
var fontGroups = []fontGroup{
	{"", "System (default)", `ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif`},
	{"segoe", "Segoe UI & Helvetica", `"Segoe UI Variable", "Segoe UI", "Helvetica Neue", Helvetica, Arial, sans-serif`},
	{"inter", "Inter & Roboto", `Inter, "Inter Variable", Roboto, "Noto Sans", "Segoe UI", sans-serif`},
	{"rounded", "Rounded (SF Rounded, Nunito, Varela)", `ui-rounded, "SF Pro Rounded", Nunito, "Varela Round", "Arial Rounded MT Bold", sans-serif`},
	{"classic", "Verdana & Tahoma", `Verdana, Tahoma, Geneva, sans-serif`},
	{"humanist", "Gill Sans & Calibri", `"Gill Sans", "Gill Sans MT", Calibri, "Trebuchet MS", sans-serif`},
	{"serif", "Times New Roman & Georgia", `"Times New Roman", Times, Georgia, serif`},
	{"book", "Georgia & Cambria", `Georgia, Cambria, "Book Antiqua", Palatino, serif`},
	{"mono", "Monospace (Cascadia, Menlo, Consolas)", `"Cascadia Code", Menlo, Consolas, "Liberation Mono", monospace`},
}

func fontGroupCSS(key string) template.CSS {
	if key == "" {
		return ""
	}
	for _, g := range fontGroups {
		if g.Key == key {
			return g.CSS
		}
	}
	return ""
}

// cleanFontList keeps font names made of letters, digits, spaces and
// - _ . (so nothing else can reach the page's CSS), comma separated.
func cleanFontList(s string) string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(strings.Trim(strings.TrimSpace(f), `"'`))
		if f == "" || len(f) > 60 {
			continue
		}
		ok := true
		for _, r := range f {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.') {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, f)
		}
		if len(out) == 6 {
			break
		}
	}
	return strings.Join(out, ", ")
}

// fontStack is the --font value for the user's choice ("" = the default).
func fontStack(st core.UserSettings) template.CSS {
	if st.FontFamily == "custom" {
		var q []string
		for _, f := range strings.Split(cleanFontList(st.FontCustom), ", ") {
			if f != "" {
				q = append(q, `"`+f+`"`)
			}
		}
		if len(q) == 0 {
			return ""
		}
		return template.CSS(strings.Join(q, ", ") + `, ui-sans-serif, system-ui, sans-serif`) // #nosec G203 -- names are letters, digits, spaces and -_. only (cleanFontList)
	}
	return fontGroupCSS(st.FontFamily)
}
