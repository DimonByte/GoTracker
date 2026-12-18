package web

import (
	"encoding/json"
	"html/template"
)

// Icons that stand in for the arrows, faces and media symbols the interface
// used to draw with text characters (design kit §6: no emoji or symbols as
// icons). Same 24 × 24 grid and round ends as the rest of the set.
func init() {
	for k, v := range map[string]string{
		"arrow-left":   `<path d="M19 12H5M11 6l-6 6 6 6"/>`,
		"arrow-right":  `<path d="M5 12h14M13 6l6 6-6 6"/>`,
		"arrow-up":     `<path d="M12 19V5M6 11l6-6 6 6"/>`,
		"arrow-down":   `<path d="M12 5v14M6 13l6 6 6-6"/>`,
		"repeat":       `<path d="M17 2.5 20.5 6 17 9.5"/><path d="M3.5 11V9.5A3.5 3.5 0 0 1 7 6h13.5"/><path d="M7 21.5 3.5 18 7 14.5"/><path d="M20.5 13v1.5A3.5 3.5 0 0 1 17 18H3.5"/>`,
		"repeat-one":   `<path d="M17 2.5 20.5 6 17 9.5"/><path d="M3.5 11V9.5A3.5 3.5 0 0 1 7 6h13.5"/><path d="M7 21.5 3.5 18 7 14.5"/><path d="M20.5 13v1.5A3.5 3.5 0 0 1 17 18H3.5"/><path d="M11.5 10.5 13 9.5v5"/>`,
		"face-sad":     `<circle cx="12" cy="12" r="9"/><path d="M8.5 16c1.8-2 5.2-2 7 0"/><path d="M9 9.5h.01M15 9.5h.01"/>`,
		"face-neutral": `<circle cx="12" cy="12" r="9"/><path d="M8.5 15h7"/><path d="M9 9.5h.01M15 9.5h.01"/>`,
		"face-happy":   `<circle cx="12" cy="12" r="9"/><path d="M8.5 14c1.8 2.3 5.2 2.3 7 0"/><path d="M9 9.5h.01M15 9.5h.01"/>`,
		// a calendar with a clock: things coming up (the plain calendar is the month view)
		"upcoming": `<path d="M11 21H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v5"/><path d="M16 2v4M8 2v4M3 10h18"/><circle cx="17.5" cy="17.5" r="4.5"/><path d="M17.5 15.5v2l1.3 1.2"/>`,
		// seasons: a title's numbered seasons, stacked tabs
		"seasons":   `<rect x="3" y="8" width="18" height="13" rx="2"/><path d="M6 8V5.5A1.5 1.5 0 0 1 7.5 4H11l1.5 2"/><path d="M13 8V5.5A1.5 1.5 0 0 1 14.5 4H18l1.5 2"/><path d="M8 13h8M8 16.5h5"/>`,
		"folder-up": `<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M12 17v-6M9.5 13.5 12 11l2.5 2.5"/>`,
		"trophy":    `<path d="M7 4h10v5a5 5 0 0 1-10 0z"/><path d="M7 6H4v1.5A3.5 3.5 0 0 0 7.5 11M17 6h3v1.5a3.5 3.5 0 0 1-3.5 3.5"/><path d="M12 14v4M8 21h8M9.5 18h5"/>`,
		"party":     `<path d="M4 20 8.5 7.5l8 8z"/><path d="M13 4c.5 1.5 0 2.5-1 3M20 11c-1.5-.5-2.5 0-3 1M17 3.5v1M20.5 7h-1M15 8l1.5-1.5"/>`,
	} {
		icons[k] = v
	}
}

// iconSet: some icons as a JSON object for app.js and tv.js, so buttons drawn
// in the browser use the real set instead of text characters.
func iconSet(names ...string) template.JS {
	m := map[string]string{}
	for _, n := range names {
		if v, ok := icons[n]; ok {
			m[n] = v
		}
	}
	b, _ := json.Marshal(m)
	return template.JS(b)
}

// jsIcons: the icons the scripts draw with (music controls, the activity list,
// the command palette, test results…).
var jsIcons = []string{"play", "pause", "skip-prev", "skip-next", "shuffle", "repeat", "repeat-one", "x", "check",
	"alert", "sync", "download", "calendar", "heart", "flag", "settings", "edit", "star", "clock", "external",
	"party", "lock", "arrow-left", "arrow-right", "arrow-up", "arrow-down", "folder-up", "music", "info", "trophy",
	"volume", "volume-x", "plus", "minus", "box", "layers", "tv", "sidebar"}
