package core

import "strings"

// formatLabels gives the sites' format codes ("TV_SHORT", "movie", "game") one spelling,
// so Statistics doesn't list the same format twice in different cases.
// i18n: text
var formatLabels = map[string]string{
	"tv": "TV", "tv_short": "TV short", "tv short": "TV short", "movie": "Movie", "special": "Special",
	"ova": "OVA", "ona": "ONA", "music": "Music", "manga": "Manga", "novel": "Novel",
	"light_novel": "Light novel", "light novel": "Light novel", "one_shot": "One-shot", "one shot": "One-shot",
	"manhwa": "Manhwa", "manhua": "Manhua", "game": "Game", "book": "Book", "comic": "Comic",
	"ebook": "E-book", "audiobook": "Audiobook", "album": "Album", "single": "Single", "ep": "EP",
}

// FormatLabel is the display name of a format code.
func FormatLabel(f string) string {
	f = strings.TrimSpace(f)
	if l, ok := formatLabels[strings.ToLower(f)]; ok {
		return l
	}
	if f == "" {
		return ""
	}
	f = strings.ReplaceAll(f, "_", " ")
	if strings.ToUpper(f) == f && len(f) > 3 { // SHOUTED words read better in sentence case
		f = strings.ToLower(f)
	}
	return strings.ToUpper(f[:1]) + f[1:]
}

// countryNames turns the two-letter codes some sites give (AniList "JP", TMDB "US")
// into the names others give, so one country is counted once.
var countryNames = map[string]string{
	"US": "United States", "JP": "Japan", "GB": "United Kingdom", "UK": "United Kingdom", "KR": "South Korea",
	"CN": "China", "TW": "Taiwan", "HK": "Hong Kong", "FR": "France", "DE": "Germany", "CA": "Canada",
	"AU": "Australia", "IT": "Italy", "ES": "Spain", "IN": "India", "SE": "Sweden", "DK": "Denmark",
	"NO": "Norway", "FI": "Finland", "BR": "Brazil", "MX": "Mexico", "NZ": "New Zealand", "IE": "Ireland",
	"NL": "Netherlands", "BE": "Belgium", "PL": "Poland", "RU": "Russia", "TH": "Thailand", "PH": "Philippines",
	"AT": "Austria", "CH": "Switzerland", "CZ": "Czechia", "UA": "Ukraine", "AR": "Argentina", "SG": "Singapore",
	"ID": "Indonesia", "TR": "Turkey", "HU": "Hungary", "RO": "Romania", "BG": "Bulgaria",
}

// countryAliases: other names for a country (lower case).
var countryAliases = map[string]string{"united states of america": "United States", "usa": "United States", "korea": "South Korea"}

// CountryName is the display name of one country, given as a code or a name.
func CountryName(c string) string {
	c = strings.TrimSpace(c)
	if n, ok := countryNames[strings.ToUpper(c)]; ok && len(c) == 2 {
		return n
	}
	if n, ok := countryAliases[strings.ToLower(c)]; ok {
		return n
	}
	return c
}
