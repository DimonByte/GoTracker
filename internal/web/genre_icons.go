package web

import "strings"

// Icons for genres and tags (Tags & genres page, genre tiles): drawn for
// GoTracker in the same thick-line style as the other icons.
func init() {
	for k, v := range map[string]string{ // #nosec G101 -- SVG drawing instructions for icons, not credentials
		"g-smile":   `<circle cx="12" cy="12" r="9"/><path d="M8.5 14.5c1.8 2 5.2 2 7 0"/><path d="M9 9.5h.01M15 9.5h.01"/>`,
		"g-ghost":   `<path d="M5 20V10a7 7 0 0 1 14 0v10l-2.5-2-2.3 2-2.2-2-2.2 2-2.3-2z"/><path d="M9.5 10h.01M14.5 10h.01"/>`,
		"g-bolt":    `<path d="M13 2 5 13.5h6L10 22l9-12h-6z"/>`,
		"g-trophy":  `<path d="M7 4h10v5a5 5 0 0 1-10 0z"/><path d="M7 6H4v1.5A3.5 3.5 0 0 0 7.5 11M17 6h3v1.5a3.5 3.5 0 0 1-3.5 3.5"/><path d="M12 14v4M8 21h8M9.5 18h5"/>`,
		"g-compass": `<circle cx="12" cy="12" r="9"/><path d="m15.5 8.5-2 5-5 2 2-5z"/>`,
		"g-sparkle": `<path d="M12 3c.6 4.6 2.4 6.4 7 7-4.6.6-6.4 2.4-7 7-.6-4.6-2.4-6.4-7-7 4.6-.6 6.4-2.4 7-7z"/><path d="M19 17v4M17 19h4"/>`,
		"g-brain":   `<path d="M12 5.5A3 3 0 0 0 6.5 5 3 3 0 0 0 4 9a3.2 3.2 0 0 0 .5 5.5A3 3 0 0 0 8 19.5a2.5 2.5 0 0 0 4-.5z"/><path d="M12 5.5A3 3 0 0 1 17.5 5 3 3 0 0 1 20 9a3.2 3.2 0 0 1-.5 5.5 3 3 0 0 1-3.5 5 2.5 2.5 0 0 1-4-.5"/><path d="M12 5.5V19"/>`,
		"g-sword":   `<path d="M20 4h-4L6.5 13.5l4 4L20 8z"/><path d="m5 15 4 4M4 20l2.5-2.5"/>`,
		"g-cup":     `<path d="M5 9h11v5a5 5 0 0 1-5 5h-1a5 5 0 0 1-5-5z"/><path d="M16 10.5h1.5a2.5 2.5 0 0 1 0 5H16"/><path d="M9 3c-.8 1 .8 2 0 3M12.5 3c-.8 1 .8 2 0 3"/>`,
		"g-robot":   `<rect x="5" y="8" width="14" height="11" rx="3"/><path d="M12 8V4.5M10.5 4.5h3"/><path d="M9.5 13h.01M14.5 13h.01M9.5 16h5"/><path d="M3 12v3M21 12v3"/>`,
		"g-search":  `<circle cx="10.5" cy="10.5" r="6"/><path d="m15 15 5.5 5.5"/><path d="M10.5 8v3h2"/>`,
		"g-knife":   `<path d="M4 20 15.5 8.5l3-3a1.5 1.5 0 0 1 2 2l-3 3L6 22"/><path d="M4 20l2 2"/><path d="M12 12l2.5 2.5"/>`,
		"g-sun":     `<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4"/>`,
		"g-scroll":  `<path d="M7 4h11a2 2 0 0 1 2 2v1h-4"/><path d="M16 7v11a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-1h10"/><path d="M7 4a2 2 0 0 0-2 2v11"/><path d="M9 9h4M9 12.5h4"/>`,
		"g-cross":   `<path d="M12 3v18M5 9h14"/>`,
		"g-wave":    `<path d="M3 15c2.5 0 2.5-2 5-2s2.5 2 5 2 2.5-2 5-2 2.5 2 3 2"/><path d="M3 19.5c2.5 0 2.5-2 5-2s2.5 2 5 2 2.5-2 5-2 2.5 2 3 2"/><path d="M8 10c0-3 2-6 6-6"/>`,
		"g-baby":    `<circle cx="12" cy="11" r="7"/><path d="M9.5 10.5h.01M14.5 10.5h.01M10 14c1.2.8 2.8.8 4 0"/><path d="M12 4c-1 0-1.5.8-1 1.5"/>`,
		"g-fist":    `<path d="M7 11V8.5a1.5 1.5 0 0 1 3 0V11M10 10V7.5a1.5 1.5 0 0 1 3 0V10M13 10V8a1.5 1.5 0 0 1 3 0v2.5"/><path d="M16 10a1.5 1.5 0 0 1 3 0v3a7 7 0 0 1-7 7h-1a5 5 0 0 1-5-5v-3a1.5 1.5 0 0 1 3 0"/>`,
	} {
		icons[k] = v
	}
}

// genreIcon picks an icon for a genre or tag by the words in its name; ""
// when none fits (the plain tag icon is used then).
func genreIcon(name string) string {
	n := strings.ToLower(name)
	for _, g := range []struct {
		icon  string
		words []string
	}{
		{"heart", []string{"romance", "romantic", "love", "shoujo ai", "yuri", "shounen ai", "boys' love", "girls' love"}},
		{"g-ghost", []string{"horror", "ghost", "supernatural", "paranormal", "zombie", "vampire"}},
		{"g-bolt", []string{"action", "superhero", "super power"}},
		{"g-smile", []string{"comedy", "parody", "gag", "sitcom", "satire"}},
		{"mask", []string{"drama", "theatre", "melodrama"}},
		{"rocket", []string{"sci-fi", "science fiction", "space", "cyberpunk", "sci fi"}},
		{"wand", []string{"fantasy", "magic", "isekai", "fairy"}},
		{"g-search", []string{"mystery", "detective", "investigation"}},
		{"g-knife", []string{"thriller", "suspense", "crime", "murder", "gore", "noir"}},
		{"g-brain", []string{"psychological", "mind"}},
		{"g-trophy", []string{"sport", "racing", "competition", "football", "basketball"}},
		{"music", []string{"music", "idol", "musical", "band", "concert"}},
		{"g-compass", []string{"adventure", "exploration", "travel", "survival"}},
		{"g-cup", []string{"slice of life", "iyashikei", "cooking", "food", "cozy", "comfort", "everyday"}},
		{"g-robot", []string{"mecha", "robot", "android", "artificial intelligence"}},
		{"g-sword", []string{"martial arts", "samurai", "war", "military", "historical", "medieval", "swordplay"}},
		{"g-fist", []string{"fighting", "boxing", "battle", "shounen"}},
		{"school", []string{"school", "college", "university", "student"}},
		{"g-scroll", []string{"history", "biography", "documentary", "non-fiction", "nonfiction", "educational"}},
		{"users", []string{"family", "kids", "children", "friendship", "ensemble"}},
		{"g-baby", []string{"baby", "parenting"}},
		{"g-sparkle", []string{"magical girl", "mahou shoujo", "ecchi", "harem", "fan service"}},
		{"g-sun", []string{"western", "summer", "beach", "desert"}},
		{"g-wave", []string{"ocean", "sea", "pirate", "nautical"}},
		{"palette", []string{"animation", "anime", "art", "artist"}},
		{"game", []string{"game", "video game", "rpg", "strategy", "puzzle", "shooter", "platformer"}},
		{"globe", []string{"world", "political", "politics", "foreign"}},
		{"tv", []string{"reality", "talk show", "game show", "news"}},
		{"book", []string{"literature", "novel", "poetry", "classic"}},
		{"g-cross", []string{"religion", "religious", "spiritual"}},
	} {
		for _, w := range g.words {
			if strings.Contains(n, w) {
				return g.icon
			}
		}
	}
	return ""
}
