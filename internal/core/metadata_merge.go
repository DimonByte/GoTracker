package core

import (
	"fmt"
	"strings"
)

// MetaFields are the fields the metadata scanner / enrich page can replace.
var MetaFields = []struct{ Key, Label string }{
	{"cover", "Cover image"}, {"backdrop", "Background image"}, {"title", "Title"}, {"original_title", "Original title"},
	{"description", "Description"}, {"rating", "Average rating"}, {"year", "Release date"}, {"runtime", "Runtime"},
	{"total", "Total episodes/chapters/pages"}, {"genres", "Genres & tags"}, {"creators", "Creators"}, {"cast", "Cast / characters"},
	{"staff", "Staff / tracks"}, {"studios", "Studios / publishers"}, {"status", "Airing status & next episode"}, {"platforms", "Platforms"},
	{"age", "Age rating"},
}

// FieldPreview renders a short human readable value of a field.
func FieldPreview(m *Media, field string) string {
	names := func(ps []Person, n int) string {
		var out []string
		for i, p := range ps {
			if i >= n {
				out = append(out, fmt.Sprintf("+%d more", len(ps)-n))
				break
			}
			out = append(out, p.Name)
		}
		return strings.Join(out, ", ")
	}
	switch field {
	case "cover":
		return m.Cover()
	case "backdrop":
		return m.Backdrop()
	case "title":
		return m.Title
	case "original_title":
		return m.OriginalTitle
	case "description":
		d := []rune(m.Description)
		if len(d) > 280 {
			return string(d[:280]) + "…"
		}
		return string(d)
	case "rating":
		if m.AvgRating == 0 {
			return ""
		}
		var parts []string
		for k, r := range m.Ratings {
			parts = append(parts, fmt.Sprintf("%s %.0f%%", k, r.Score))
		}
		if len(parts) == 0 {
			return fmt.Sprintf("%.0f%%", m.AvgRating)
		}
		return strings.Join(parts, " · ")
	case "year":
		if m.ReleaseDate != "" {
			return m.ReleaseDate
		}
		if m.Year > 0 {
			return fmt.Sprint(m.Year)
		}
	case "runtime":
		if m.Runtime > 0 {
			return FormatMinutes(m.Runtime)
		}
	case "total":
		if m.TotalUnits > 0 {
			s := fmt.Sprint(m.TotalUnits)
			if m.TotalSeasons > 0 {
				s += fmt.Sprintf(" (%d seasons)", m.TotalSeasons)
			}
			return s
		}
	case "genres":
		return strings.Join(append(append([]string{}, m.Genres...), m.Tags...), ", ")
	case "creators":
		return names(m.Creators, 4)
	case "cast":
		return names(m.Cast, 5)
	case "staff":
		return names(m.Staff, 5)
	case "studios":
		return strings.Join(m.Studios, ", ")
	case "status":
		s := m.AirStatus
		if m.NextEpisode > 0 {
			s += fmt.Sprintf(" · next ep %d", m.NextEpisode)
		}
		return s
	case "platforms":
		return strings.Join(m.Platforms, ", ")
	case "age":
		return m.AgeRating
	}
	return ""
}

func copySource(dst, src *Media, field string, srcField ...string) {
	k := field
	if len(srcField) > 0 {
		k = srcField[0]
	}
	if ref, ok := src.Sources[k]; ok {
		dst.SetSource(field, ref.Provider, ref.URL)
	}
}

// ApplyFields copies the given fields from src to dst (external ids are always merged).
// It returns true when the cover or backdrop changed (so images should be re-cached).
func ApplyFields(dst, src *Media, fields []string) (imagesChanged bool) {
	for _, f := range fields {
		switch f {
		case "age":
			if src.AgeRating != "" {
				dst.AgeRating, dst.AgeMin = src.AgeRating, src.AgeMin
				if dst.AgeMin >= 18 {
					dst.IsAdult = true
				}
				copySource(dst, src, "age")
			}
		case "cover":
			if src.CoverURL != "" && (src.CoverURL != dst.CoverURL || dst.CoverLocal == "") {
				dst.CoverURL, dst.CoverLocal = src.CoverURL, ""
				imagesChanged = true
				copySource(dst, src, "cover")
				if v := src.Extra["cover_fallback"]; v != "" {
					if dst.Extra == nil {
						dst.Extra = map[string]string{}
					}
					dst.Extra["cover_fallback"] = v
				}
			}
		case "backdrop":
			if src.BackdropURL != "" && (src.BackdropURL != dst.BackdropURL || dst.BackdropLocal == "") {
				dst.BackdropURL, dst.BackdropLocal = src.BackdropURL, ""
				imagesChanged = true
				copySource(dst, src, "backdrop")
			}
		case "title":
			if src.Title != "" {
				if dst.Title != src.Title && dst.Title != "" {
					dst.AltTitles = appendUnique(dst.AltTitles, dst.Title)
				}
				dst.Title = src.Title
				copySource(dst, src, "title")
			}
			for _, a := range src.AltTitles {
				dst.AltTitles = appendUnique(dst.AltTitles, a)
			}
			for k, v := range src.Extra {
				if strings.HasPrefix(k, "title_") {
					if dst.Extra == nil {
						dst.Extra = map[string]string{}
					}
					dst.Extra[k] = v
				}
			}
		case "original_title":
			if src.OriginalTitle != "" {
				dst.OriginalTitle = src.OriginalTitle
			}
		case "description":
			if src.Description != "" {
				dst.Description = src.Description
				copySource(dst, src, "description")
			}
		case "rating":
			for k, r := range src.Ratings {
				if dst.Ratings == nil {
					dst.Ratings = map[string]Rating{}
				}
				dst.Ratings[k] = r
			}
			if src.AvgRating > 0 {
				dst.AvgRating, dst.RatingCount = src.AvgRating, src.RatingCount
				copySource(dst, src, "rating")
			}
		case "year":
			if src.ReleaseDate != "" || src.Year > 0 {
				dst.ReleaseDate, dst.Year = src.ReleaseDate, src.Year
				if src.EndDate != "" {
					dst.EndDate = src.EndDate
				}
				copySource(dst, src, "year")
			}
		case "runtime":
			if src.Runtime > 0 {
				dst.Runtime = src.Runtime
				copySource(dst, src, "runtime")
			}
		case "total":
			if src.TotalUnits > 0 {
				dst.TotalUnits = src.TotalUnits
				copySource(dst, src, "total")
			}
			if src.TotalSeasons > 0 {
				dst.TotalSeasons = src.TotalSeasons
			}
			if len(src.Seasons) > 0 {
				dst.Seasons = src.Seasons
			}
			if src.Volumes > 0 {
				dst.Volumes = src.Volumes
			}
		case "genres":
			if len(src.Genres) > 0 {
				dst.Genres = src.Genres
				copySource(dst, src, "genres")
			}
			if len(src.Tags) > 0 {
				dst.Tags = src.Tags
			}
		case "creators":
			if len(src.Creators) > 0 {
				dst.Creators = src.Creators
			}
		case "cast":
			if len(src.Cast) > 0 {
				dst.Cast, dst.AllCast = src.Cast, src.AllCast
				copySource(dst, src, "cast")
			}
			if src.Voices != nil {
				dst.Voices = src.Voices
			}
		case "staff":
			if len(src.Staff) > 0 {
				dst.Staff, dst.AllStaff = src.Staff, src.AllStaff
				copySource(dst, src, "staff")
				if v := src.Extra["staff_label"]; v != "" {
					if dst.Extra == nil {
						dst.Extra = map[string]string{}
					}
					dst.Extra["staff_label"] = v
				}
			}
		case "studios":
			if len(src.Studios) > 0 {
				dst.Studios = src.Studios
			}
		case "status":
			if src.AirStatus != "" {
				dst.AirStatus = src.AirStatus
			}
			dst.NextAirAt, dst.NextEpisode = src.NextAirAt, src.NextEpisode
			if v := src.Extra["next_episode_label"]; v != "" {
				if dst.Extra == nil {
					dst.Extra = map[string]string{}
				}
				dst.Extra["next_episode_label"] = v
			}
		case "platforms":
			if len(src.Platforms) > 0 {
				dst.Platforms = src.Platforms
			}
		}
	}
	// always merge ids, extra info and adult flag
	for _, id := range src.IDs {
		if dst.ExtID(id.Provider) == "" {
			dst.AddID(id.Provider, id.ID, id.URL)
		}
	}
	for k, v := range src.Extra {
		if dst.Extra == nil {
			dst.Extra = map[string]string{}
		}
		if _, ok := dst.Extra[k]; !ok {
			dst.Extra[k] = v
		}
	}
	if src.IsAdult {
		dst.IsAdult = true
	}
	if src.AgeRating != "" && (dst.AgeRating == "" || src.AgeMin > dst.AgeMin) {
		dst.AgeRating, dst.AgeMin = src.AgeRating, src.AgeMin
		copySource(dst, src, "age")
	}
	if src.Format != "" && dst.Format == "" {
		dst.Format = src.Format
	}
	if src.Country != "" && dst.Country == "" {
		dst.Country = src.Country
	}
	if src.Language != "" && dst.Language == "" {
		dst.Language = src.Language
	}
	if src.MetaUpdatedAt != "" {
		dst.MetaUpdatedAt = src.MetaUpdatedAt
	}
	// community extras (score distribution, links, recommendations, theme
	// songs) are refreshed whenever the source has them
	for _, k := range CommunityExtras {
		if v := src.Extra[k]; v != "" {
			if dst.Extra == nil {
				dst.Extra = map[string]string{}
			}
			dst.Extra[k] = v
		}
	}
	for _, k := range []string{"links", "recs", "score_dist", "themes"} {
		if _, ok := src.Sources[k]; ok {
			copySource(dst, src, k)
		}
	}
	return imagesChanged
}

// CommunityExtras are Media.Extra keys holding JSON or text from sources:
// score_dist (AniList votes per score), links (streaming / official / social),
// recs (recommendations), op / ed (opening and ending theme songs, one per line).
var CommunityExtras = []string{"score_dist", "links", "recs", "op", "ed"}

// RefreshFields are updated by a non-destructive "refresh": volatile data plus anything missing.
func RefreshFields(dst, src *Media) []string {
	fields := []string{"rating", "status"}
	if src.TotalUnits > dst.TotalUnits || dst.AirStatus == "Releasing" {
		fields = append(fields, "total")
	}
	for _, f := range dst.MissingFields() {
		switch f {
		case "year", "description", "cover", "backdrop", "genres", "runtime", "total":
			fields = append(fields, f)
		}
	}
	if len(dst.Cast) == 0 {
		fields = append(fields, "cast")
	}
	if len(dst.Staff) == 0 {
		fields = append(fields, "staff")
	}
	if len(dst.Creators) == 0 {
		fields = append(fields, "creators")
	}
	if len(dst.Studios) == 0 {
		fields = append(fields, "studios")
	}
	if len(dst.Platforms) == 0 {
		fields = append(fields, "platforms")
	}
	return fields
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return list
		}
	}
	return append(list, v)
}
