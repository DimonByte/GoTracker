package web

import (
	"strings"

	"gotracker/internal/core"
)

// Suggestions for the metadata editor's boxes (country, genres, format…):
// what's already in your library, most used first, then common values.

var suggestStore *core.Store

// i18n: text
var commonSuggest = map[string][]string{
	"country":    {"US", "JP", "GB", "KR", "CN", "TW", "FR", "DE", "CA", "AU", "IT", "ES", "IN", "SE", "DK", "NO", "BR", "MX", "NZ", "IE", "NL", "BE", "PL", "RU", "TH", "HK", "PH"},
	"language":   {"en", "ja", "ko", "zh", "fr", "de", "es", "it", "pt", "ru", "sv", "da", "no", "pl", "nl", "hi", "th", "tr", "ar"},
	"format":     {"TV", "Movie", "OVA", "ONA", "Special", "Music video", "Short", "Manga", "Light novel", "Novel", "One-shot", "Manhwa", "Manhua", "Comic", "Graphic novel", "Hardcover", "Paperback", "Ebook", "Audiobook", "Album", "EP", "Single", "LP", "CD", "Vinyl", "PC", "Console", "Mobile", "Board game", "Podcast", "Miniseries", "Documentary"},
	"air_status": {"Finished", "Releasing", "Not yet released", "Cancelled", "Hiatus", "Ended", "Returning series", "In production"},
	"genres":     {"Action", "Adventure", "Comedy", "Drama", "Fantasy", "Horror", "Mystery", "Romance", "Sci-Fi", "Slice of Life", "Sports", "Supernatural", "Thriller", "Psychological", "Mecha", "Music", "Crime", "Documentary", "Family", "Animation", "History", "War", "Western", "Ecchi", "Mahou Shoujo", "Biography", "Puzzle", "RPG", "Strategy", "Simulation", "Platformer", "Shooter", "Visual Novel"},
	"media_tags": {"Based on a novel", "Based on a manga", "Coming of age", "Female protagonist", "Male protagonist", "Ensemble cast", "Time travel", "Isekai", "School", "Workplace", "Military", "Space", "Post-apocalyptic", "Dystopia", "Magic", "Vampire", "Zombie", "Found family", "Revenge", "Tragedy", "Iyashikei", "LGBTQ+", "Anthology", "Nonlinear", "Open world", "Multiplayer", "Co-op", "Roguelike", "Soundtrack"},
	"platforms":  {"PC", "Windows", "macOS", "Linux", "Steam Deck", "PlayStation 5", "PlayStation 4", "Xbox Series X|S", "Xbox One", "Nintendo Switch", "iOS", "Android", "Web"},
	"studios":    {},
	"tags":       {"Rewatch", "Recommended", "To buy", "Borrowed", "Gift", "Comfort", "Dropped early", "With friends"},
}

// suggestions returns the values for one box: the user's own first (most
// used), then common ones, without duplicates; at most 80.
func suggestions(userID int64, kind string) []string {
	var mine []string
	if suggestStore != nil {
		var q string
		switch kind {
		case "country", "language", "format", "air_status":
			q = `SELECT m.` + kind + `, count(*) c FROM entries e JOIN media m ON m.id=e.media_id AND` + core.AgeOK + ` WHERE e.user_id=? AND m.` + kind + `<>'' GROUP BY m.` + kind + ` ORDER BY c DESC LIMIT 60` // #nosec G202 -- kind is one of the constants above
		case "genres", "studios", "platforms":
			q = `SELECT trim(j.value), count(*) c FROM entries e JOIN media m ON m.id=e.media_id AND` + core.AgeOK + `, json_each(m.` + kind + `) j WHERE e.user_id=? AND json_valid(m.` + kind + `) GROUP BY trim(j.value) ORDER BY c DESC LIMIT 60` // #nosec G202 -- kind is one of the constants above
		case "media_tags":
			q = `SELECT trim(j.value), count(*) c FROM entries e JOIN media m ON m.id=e.media_id AND` + core.AgeOK + `, json_each(m.tags) j WHERE e.user_id=? AND json_valid(m.tags) GROUP BY trim(j.value) ORDER BY c DESC LIMIT 60`
		case "tags":
			q = `SELECT trim(j.value), count(*) c FROM entries e, json_each(e.tags) j WHERE e.user_id=? AND json_valid(e.tags) GROUP BY trim(j.value) ORDER BY c DESC LIMIT 60`
		}
		switch kind {
		case "countries":
			q = `SELECT m.country, count(*) c FROM entries e JOIN media m ON m.id=e.media_id AND` + core.AgeOK + ` WHERE e.user_id=? AND m.country<>'' GROUP BY m.country ORDER BY c DESC LIMIT 200`
		case "seasons":
			q = `SELECT json_extract(m.extra,'$.season') v, count(*) c FROM entries e JOIN media m ON m.id=e.media_id AND` + core.AgeOK + ` WHERE e.user_id=? AND json_valid(m.extra) AND coalesce(json_extract(m.extra,'$.season'),'')<>'' GROUP BY v ORDER BY substr(v,-4) DESC, v LIMIT 80`
		}
		if q != "" {
			if rows, err := suggestStore.DB.Query(q, userID); err == nil {
				for rows.Next() {
					var v string
					var n int
					if rows.Scan(&v, &n) == nil && strings.TrimSpace(v) != "" {
						if kind == "countries" { // "JP, US" → Japan, United States
							for _, c := range strings.Split(v, ",") {
								mine = append(mine, core.CountryName(c))
							}
							continue
						}
						mine = append(mine, v)
					}
				}
				_ = rows.Close()
			}
		}
		if kind == "tags" {
			if u, err := suggestStore.GetUser(userID); err == nil {
				mine = append(mine, u.Settings.SavedTags...)
			}
		}
	}
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		k := strings.ToLower(strings.TrimSpace(v))
		if k == "" || seen[k] || len(out) >= 80 {
			return
		}
		seen[k] = true
		out = append(out, strings.TrimSpace(v))
	}
	for _, v := range mine {
		add(v)
	}
	for _, v := range commonSuggest[kind] {
		add(v)
	}
	return out
}
