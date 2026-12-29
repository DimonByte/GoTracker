package core

import (
	"strconv"
	"strings"
)

// AutoTagRule gives a tag to titles that match it, e.g. "runtime under 15
// minutes → Short". Rules run when a title is added, and on the whole
// library from the Tags page.
type AutoTagRule struct {
	Field string `json:"field"` // runtime, total, year, genre, tag, type, format, country, language, studio
	Op    string `json:"op"`    // lt, gt, eq, has
	Value string `json:"value"`
	Tag   string `json:"tag"`
}

// AutoTagFields names the fields a rule can look at, in the order the form lists them.
// i18n: text
var AutoTagFields = [][2]string{
	{"runtime", "Length (minutes per episode / the film)"}, {"total", "Episodes / chapters"}, {"year", "Year"},
	{"genre", "Genre"}, {"tag", "Metadata tag"}, {"studio", "Studio / publisher"}, {"type", "Library"},
	{"format", "Format (TV, OVA, Hardcover…)"}, {"country", "Country"}, {"language", "Language"},
}

// AutoTagNumeric reports whether a field compares numbers (under / over / is).
func AutoTagNumeric(field string) bool {
	return field == "runtime" || field == "total" || field == "year"
}

// Valid reports whether the rule can be used.
func (r AutoTagRule) Valid() bool {
	ok := false
	for _, f := range AutoTagFields {
		ok = ok || f[0] == r.Field
	}
	if !ok || strings.TrimSpace(r.Tag) == "" || strings.TrimSpace(r.Value) == "" || len(r.Tag) > 60 || len(r.Value) > 100 {
		return false
	}
	if AutoTagNumeric(r.Field) {
		_, err := strconv.Atoi(strings.TrimSpace(r.Value))
		return err == nil && (r.Op == "lt" || r.Op == "gt" || r.Op == "eq")
	}
	return r.Op == "eq" || r.Op == "has"
}

// Describe is the rule in words: "Length under 15 → Short".
func (r AutoTagRule) Describe() string {
	name := r.Field
	for _, f := range AutoTagFields {
		if f[0] == r.Field {
			name, _, _ = strings.Cut(f[1], " (")
		}
	}
	op := map[string]string{"lt": "under", "gt": "over", "eq": "is", "has": "contains"}[r.Op]
	return name + " " + op + " " + r.Value
}

// Match reports whether the title fits the rule.
func (r AutoTagRule) Match(m *Media) bool {
	if m == nil {
		return false
	}
	if AutoTagNumeric(r.Field) {
		want, err := strconv.Atoi(strings.TrimSpace(r.Value))
		if err != nil {
			return false
		}
		v := map[string]int{"runtime": m.Runtime, "total": m.TotalUnits, "year": m.Year}[r.Field]
		if v <= 0 {
			return false // unknown isn't "under 15"
		}
		switch r.Op {
		case "lt":
			return v < want
		case "gt":
			return v > want
		}
		return v == want
	}
	want := strings.ToLower(strings.TrimSpace(r.Value))
	test := func(s string) bool {
		s = strings.ToLower(strings.TrimSpace(s))
		if r.Op == "has" {
			return strings.Contains(s, want)
		}
		return s == want
	}
	var list []string
	switch r.Field {
	case "genre":
		list = m.Genres
	case "tag":
		list = m.Tags
	case "studio":
		list = m.Studios
	case "type":
		list = []string{string(m.Type), m.Type.Info().Name, m.Type.Info().Singular}
	case "format":
		list = []string{m.Format}
	case "country":
		list = []string{m.Country}
	case "language":
		list = []string{m.Language}
	}
	for _, s := range list {
		if test(s) {
			return true
		}
	}
	return false
}

// ApplyAutoTags adds the tags of the rules the entry matches; it reports
// whether any tag was added. Entries whose tags are locked in the vault are left alone.
func ApplyAutoTags(rules []AutoTagRule, e *Entry) bool {
	if e == nil || e.Media == nil || len(rules) == 0 {
		return false
	}
	for _, t := range e.Tags {
		if IsEncrypted(t) {
			return false
		}
	}
	added := false
	for _, r := range rules {
		if !r.Valid() || !r.Match(e.Media) {
			continue
		}
		tag := strings.TrimSpace(r.Tag)
		have := false
		for _, t := range e.Tags {
			have = have || strings.EqualFold(t, tag)
		}
		if !have {
			e.Tags = append(e.Tags, tag)
			added = true
		}
	}
	return added
}

// TagColor is the colour you gave a tag, or its parent's ("Mood/Comfy" takes
// Mood's when it has none of its own); "" for none.
func (s UserSettings) TagColor(name string) string {
	if len(s.TagColors) == 0 {
		return ""
	}
	n := strings.ToLower(strings.TrimSpace(name))
	for n != "" {
		if c := s.TagColors[n]; c != "" {
			return c
		}
		i := strings.LastIndex(n, "/")
		if i < 0 {
			break
		}
		n = n[:i]
	}
	return ""
}
