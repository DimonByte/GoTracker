package core

import (
	"fmt"
	"strconv"
	"strings"
)

// Anime seasons ("Spring 2019") and countries as library filters.

// i18n: text
var seasonNames = []string{"Winter", "Spring", "Summer", "Fall"}

// ParseSeason reads "Spring 2019" ("autumn 2019" is Fall): its spelling here
// and the first and last month it covers ("2019-04", "2019-06").
func ParseSeason(s string) (name, from, to string, ok bool) {
	p := strings.Fields(s)
	if len(p) != 2 {
		return "", "", "", false
	}
	if strings.EqualFold(p[0], "autumn") {
		p[0] = "Fall"
	}
	year, err := strconv.Atoi(p[1])
	if err != nil || year < 1900 || year > 2200 {
		return "", "", "", false
	}
	for i, n := range seasonNames {
		if strings.EqualFold(n, p[0]) {
			return fmt.Sprintf("%s %d", n, year), fmt.Sprintf("%04d-%02d", year, i*3+1), fmt.Sprintf("%04d-%02d", year, i*3+3), true
		}
	}
	return "", "", "", false
}

// SeasonOf is the season an anime came out in: the metadata site's, or worked
// out from its release date. "" when neither says.
func SeasonOf(m *Media) string {
	if n, _, _, ok := ParseSeason(m.Extra["season"]); ok {
		return n
	}
	if m.Type != Anime || len(m.ReleaseDate) < 7 {
		return m.Extra["season"]
	}
	mon, err := strconv.Atoi(m.ReleaseDate[5:7])
	if err != nil || mon < 1 || mon > 12 {
		return ""
	}
	n, _, _, _ := ParseSeason(seasonNames[(mon-1)/3] + " " + m.ReleaseDate[:4])
	return n
}

// countrySpellings: every way a country is written in the metadata (its name,
// two-letter codes, older names), in lower case.
func countrySpellings(c string) []string {
	name := CountryName(c)
	out := []string{strings.ToLower(name)}
	for code, n := range countryNames {
		if strings.EqualFold(n, name) {
			out = append(out, strings.ToLower(code))
		}
	}
	for alias, n := range countryAliases {
		if strings.EqualFold(n, name) {
			out = append(out, alias)
		}
	}
	return out
}
