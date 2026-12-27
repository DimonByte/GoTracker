package web

import (
	"fmt"
	"html/template"
	"strings"

	"gotracker/internal/core"
)

// Small country flags, drawn here (no emoji: Windows shows those as letters).
// A country without one gets a globe.

// flagBands: plain flags of equal bands, "v" upright or "h" across.
var flagBands = map[string]string{
	"France": "v0055a4,ffffff,ef4135", "Italy": "v009246,ffffff,ce2b37", "Ireland": "v169b62,ffffff,ff883e", "Belgium": "v000000,fae042,ed2939",
	"Germany": "h000000,dd0000,ffce00", "Netherlands": "hae1c28,ffffff,21468b", "Russia": "hffffff,0039a6,d52b1e", "Austria": "hed2939,ffffff,ed2939",
	"Poland": "hffffff,dc143c", "Ukraine": "h0057b7,ffd700", "Hungary": "hcd2a3e,ffffff,436f4d", "Romania": "v002b7f,fcd116,ce1126",
	"Indonesia": "hff0000,ffffff", "Bulgaria": "hffffff,00966e,d62612", "Mexico": "v006847,ffffff,ce1126", "Argentina": "h74acdf,ffffff,74acdf",
	"India": "hff9933,ffffff,138808", "Spain": "hc60b1e,ffc400,ffc400,c60b1e", "Thailand": "ha51931,ffffff,2d2a4a,2d2a4a,ffffff,a51931",
	"Singapore": "hed2939,ffffff",
}

// flagArt: the rest, on a 30×20 canvas.
var flagArt = map[string]string{
	"Japan": `<path fill="#fff" d="M0 0h30v20H0z"/><circle cx="15" cy="10" r="6" fill="#bc002d"/>`,
	"South Korea": `<path fill="#fff" d="M0 0h30v20H0z"/><circle cx="15" cy="10" r="5" fill="#cd2e3a"/><path fill="#0047a0" d="M10.2 8.6A5 5 0 0 0 19.8 11.4 2.5 2.5 0 0 1 15 10a2.5 2.5 0 0 0-4.8-1.4z"/>` +
		`<path stroke="#000" stroke-width="1" d="m4.5 6.5 2.5-3.5M6 7.5 8.5 4M21.5 16l2.5-3.5M23 17l2.5-3.5M21.5 4 24 7.5M23 3l2.5 3.5M4.5 13.5 7 17M6 12.5 8.5 16"/>`,
	"China":     `<path fill="#de2910" d="M0 0h30v20H0z"/><path fill="#ffde00" d="m5 2 .9 2.8h2.9L6.45 6.5l.9 2.8L5 7.6 2.65 9.3l.9-2.8L1.2 4.8h2.9z"/><circle cx="10.5" cy="2.5" r=".8" fill="#ffde00"/><circle cx="12.3" cy="4.5" r=".8" fill="#ffde00"/><circle cx="12.3" cy="7" r=".8" fill="#ffde00"/><circle cx="10.5" cy="9" r=".8" fill="#ffde00"/>`,
	"Taiwan":    `<path fill="#fe0000" d="M0 0h30v20H0z"/><path fill="#000095" d="M0 0h15v10H0z"/><circle cx="7.5" cy="5" r="3" fill="#fff"/>`,
	"Hong Kong": `<path fill="#de2910" d="M0 0h30v20H0z"/><g fill="#fff"><circle cx="15" cy="6.7" r="2"/><circle cx="18.1" cy="9" r="2"/><circle cx="16.9" cy="12.7" r="2"/><circle cx="13.1" cy="12.7" r="2"/><circle cx="11.9" cy="9" r="2"/></g>`,
	"United States": `<path fill="#fff" d="M0 0h30v20H0z"/><path stroke="#b22234" stroke-width="1.54" d="M0 .77h30M0 3.85h30M0 6.92h30M0 10h30M0 13.08h30M0 16.15h30M0 19.23h30"/><path fill="#3c3b6e" d="M0 0h13v10.77H0z"/>` +
		`<g fill="#fff"><circle cx="2.5" cy="2.5" r=".7"/><circle cx="6.5" cy="2.5" r=".7"/><circle cx="10.5" cy="2.5" r=".7"/><circle cx="4.5" cy="5.4" r=".7"/><circle cx="8.5" cy="5.4" r=".7"/><circle cx="2.5" cy="8.3" r=".7"/><circle cx="6.5" cy="8.3" r=".7"/><circle cx="10.5" cy="8.3" r=".7"/></g>`,
	"United Kingdom": ukFlag(30, 20),
	"Australia":      `<path fill="#00008b" d="M0 0h30v20H0z"/>` + ukFlag(15, 10) + `<g fill="#fff"><circle cx="7.5" cy="15" r="1.7"/><circle cx="22.5" cy="4" r="1.1"/><circle cx="22.5" cy="16" r="1.1"/><circle cx="18.8" cy="9" r="1.1"/><circle cx="26" cy="8" r="1.1"/></g>`,
	"New Zealand":    `<path fill="#00247d" d="M0 0h30v20H0z"/>` + ukFlag(15, 10) + `<g fill="#cc142b" stroke="#fff" stroke-width=".5"><circle cx="22.5" cy="4" r="1.2"/><circle cx="22.5" cy="16" r="1.2"/><circle cx="19" cy="9" r="1.2"/><circle cx="26" cy="8" r="1.2"/></g>`,
	"Canada":         `<path fill="#fff" d="M0 0h30v20H0z"/><path fill="#f00" d="M0 0h7.5v20H0zM22.5 0H30v20h-7.5zM15 3.5l1.5 2.8 1.5-.6-.5 3.3 2-1.5.5 1.3 2 .2-2.2 2.7.5 1-4.7.7V16.5h-1.2v-3.1l-4.7-.7.5-1L8 9l2-.2.5-1.3 2 1.5-.5-3.3 1.5.6z"/>`,
	"Sweden":         nordic("#006aa7", "#fecc00", ""), "Denmark": nordic("#c60c30", "#fff", ""), "Finland": nordic("#fff", "#003580", ""), "Norway": nordic("#ba0c2f", "#fff", "#00205b"),
	"Israel":      `<path fill="#fff" d="M0 0h30v20H0z"/><path fill="#0038b8" d="M0 2h30v3H0zM0 15h30v3H0z"/><path fill="none" stroke="#0038b8" d="m15 6.4 3 5.2h-6zM15 13.6l-3-5.2h6z"/>`,
	"Switzerland": `<path fill="#d52b1e" d="M0 0h30v20H0z"/><path fill="#fff" d="M13 4h4v4h4v4h-4v4h-4v-4H9V8h4z"/>`,
	"Czechia":     `<path fill="#fff" d="M0 0h30v10H0z"/><path fill="#d7141a" d="M0 10h30v10H0z"/><path fill="#11457e" d="m0 0 15 10L0 20z"/>`,
	"Philippines": `<path fill="#0038a8" d="M0 0h30v10H0z"/><path fill="#ce1126" d="M0 10h30v10H0z"/><path fill="#fff" d="m0 0 16 10L0 20z"/><circle cx="5.5" cy="10" r="2.3" fill="#fcd116"/>`,
	"Brazil":      `<path fill="#009b3a" d="M0 0h30v20H0z"/><path fill="#fedf00" d="m15 2.5 12 7.5-12 7.5L3 10z"/><circle cx="15" cy="10" r="4" fill="#002776"/>`,
	"Turkey":      `<path fill="#e30a17" d="M0 0h30v20H0z"/><circle cx="11" cy="10" r="5" fill="#fff"/><circle cx="12.4" cy="10" r="4" fill="#e30a17"/><circle cx="18" cy="10" r="1.5" fill="#fff"/>`,
}

func ukFlag(w, h int) string {
	return fmt.Sprintf(`<svg width="%d" height="%d" viewBox="0 0 30 20" preserveAspectRatio="none"><path fill="#012169" d="M0 0h30v20H0z"/><path stroke="#fff" stroke-width="4" d="m0 0 30 20M30 0 0 20"/><path stroke="#c8102e" stroke-width="1.6" d="m0 0 30 20M30 0 0 20"/><path stroke="#fff" stroke-width="6.6" d="M15 0v20M0 10h30"/><path stroke="#c8102e" stroke-width="4" d="M15 0v20M0 10h30"/></svg>`, w, h)
}

func nordic(field, cross, inner string) string {
	f := `<path fill="` + field + `" d="M0 0h30v20H0z"/><path stroke="` + cross + `" stroke-width="4" d="M10.5 0v20M0 10h30"/>`
	if inner != "" {
		f += `<path stroke="` + inner + `" stroke-width="2" d="M10.5 0v20M0 10h30"/>`
	}
	return f
}

type countryView struct {
	Name string
	Flag template.HTML // "" = none drawn
}

// countryViews splits a title's countries ("JP, US") into names and flags.
func countryViews(c string) []countryView {
	var out []countryView
	for _, p := range strings.Split(c, ",") {
		n := core.CountryName(p)
		if n == "" {
			continue
		}
		art := flagArt[n]
		if b := flagBands[n]; b != "" {
			cols := strings.Split(b[1:], ",")
			for i, col := range cols {
				at, size := float64(i), float64(len(cols))
				if b[0] == 'v' {
					art += fmt.Sprintf(`<path fill="#%s" d="M%.2f 0h%.2fv20h-%.2fz"/>`, col, 30*at/size, 30/size, 30/size)
				} else {
					art += fmt.Sprintf(`<path fill="#%s" d="M0 %.2fh30v%.2fH0z"/>`, col, 20*at/size, 20/size)
				}
			}
		}
		v := countryView{Name: n}
		if art != "" {
			v.Flag = template.HTML(`<svg class="flag" viewBox="0 0 30 20" aria-hidden="true">` + art + `</svg>`) // #nosec G203 -- fixed drawings from the tables above, nothing from outside
		}
		out = append(out, v)
	}
	return out
}
