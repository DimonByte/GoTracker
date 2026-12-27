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
		// taste drift: a line going up over time
		"trend": `<path d="M3 17l6-6 4 4 8-8"/><path d="M15 7h6v6"/>`,
		// tier list: rows of boxes
		"tiers": `<rect x="3" y="4" width="4" height="4" rx="1"/><rect x="3" y="10" width="4" height="4" rx="1"/><rect x="3" y="16" width="4" height="4" rx="1"/><path d="M10 6h11M10 12h8M10 18h5"/>`,
		// sleep timer
		"moon": `<path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z"/>`,
		// A-B loop
		"loop": `<path d="M7 7h10a4 4 0 0 1 0 8H7a4 4 0 0 1 0-8z"/><path d="M14 4.5 17 7l-3 2.5"/>`,
		// one frame on / back
		"frame-next": `<path d="M6 5v14l9-7z"/><path d="M18 5v14"/>`,
		"frame-prev": `<path d="M18 5v14l-9-7z"/><path d="M6 5v14"/>`,
		// a note pinned to a time
		"note": `<path d="M5 3h10l4 4v14H5z"/><path d="M15 3v4h4M8 12h8M8 16h5"/>`,
		// compare two people
		"compare": `<circle cx="8" cy="8" r="3"/><circle cx="16" cy="8" r="3"/><path d="M2.5 20a5.5 5.5 0 0 1 11 0M10.5 20a5.5 5.5 0 0 1 11 0"/>`,
		// backlog cleanup
		"broom": `<path d="M14 3 9.5 11.5"/><path d="M6 12h7l2 9H4z"/><path d="M8 16v5M11 16v5"/>`,
		// watch order: a numbered list
		"order": `<path d="M10 6h11M10 12h11M10 18h11"/><path d="M4 5l1.5-1V9M3.5 14.5c0-1 2.5-1.3 2.5.2 0 1-2.5 2.3-2.5 3.3H6"/>`,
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
	b, _ := json.Marshal(m) // escapes <, > and & (\u003c…), so it can't close the script
	return template.JS(b)   // #nosec G203 -- JSON of GoTracker's own icon markup, escaped by json.Marshal
}

// jsIcons: the icons the scripts draw with (music controls, the activity list,
// the command palette, test results…).
var jsIcons = []string{"monitor", "globe", "globe-off", "eye", "eye-off", "play", "pause", "skip-prev", "skip-next", "shuffle", "repeat", "repeat-one", "x", "check",
	"alert", "sync", "download", "calendar", "heart", "flag", "settings", "edit", "star", "clock", "external",
	"party", "lock", "arrow-left", "arrow-right", "arrow-up", "arrow-down", "folder-up", "music", "info", "trophy",
	"volume", "volume-x", "plus", "minus", "box", "layers", "tv", "sidebar", "moon", "loop", "frame-next", "frame-prev", "note", "marker", "photo", "subtitles", "building", "filter"}
