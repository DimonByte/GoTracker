package meta

import (
	"context"
)

// GbVolume is a Google Books volume (also read by the age-rating lookup).
type GbVolume struct {
	ID         string `json:"id"`
	VolumeInfo struct {
		Title               string            `json:"title"`
		Subtitle            string            `json:"subtitle"`
		Authors             []string          `json:"authors"`
		Publisher           string            `json:"publisher"`
		PublishedDate       string            `json:"publishedDate"`
		Description         string            `json:"description"`
		PageCount           int               `json:"pageCount"`
		Categories          []string          `json:"categories"`
		AverageRating       float64           `json:"averageRating"`
		RatingsCount        int               `json:"ratingsCount"`
		MaturityRating      string            `json:"maturityRating"`
		Language            string            `json:"language"`
		InfoLink            string            `json:"infoLink"`
		CanonicalLink       string            `json:"canonicalVolumeLink"`
		ImageLinks          map[string]string `json:"imageLinks"`
		IndustryIdentifiers []struct {
			Type       string `json:"type"`
			Identifier string `json:"identifier"`
		} `json:"industryIdentifiers"`
	} `json:"volumeInfo"`
}

// GbKey is the "&key=" part of a Google Books URL, when a key is set.
func GbKey(ctx context.Context) string {
	if k := settingCtx(ctx, "google_books_api_key"); k != "" {
		return "&key=" + Q(k)
	}
	return ""
}
