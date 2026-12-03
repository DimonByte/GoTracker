// Package googlebooks is the Google Books data provider: books, comics and
// manga by volume. Works without a key; a key raises the daily limit.
//
// Capabilities: metadata (search + details), optional API key, no sign-in.
// Libraries: Books, Comics, Manga.
package googlebooks

import (
	"context"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strings"
)

// ======================= Google Books (no key needed) =======================

// GoogleBooks provider.
type GoogleBooks struct{}

func (GoogleBooks) Key() string  { return "googlebooks" }
func (GoogleBooks) Name() string { return "Google Books" }
func (GoogleBooks) Types() []core.MediaType {
	return []core.MediaType{core.Book, core.Comic, core.Manga}
}
func (GoogleBooks) KeySetting() string { return "google_books_api_key" }
func (GoogleBooks) KeyRequired() bool  { return false }

func gbImage(links map[string]string) string {
	for _, k := range []string{"extraLarge", "large", "medium", "small", "thumbnail", "smallThumbnail"} {
		if v := links[k]; v != "" {
			v = strings.Replace(v, "http://", "https://", 1)
			v = strings.Replace(v, "&edge=curl", "", 1)
			if k == "thumbnail" || k == "smallThumbnail" {
				v = strings.Replace(v, "zoom=1", "zoom=0", 1)
				v = strings.Replace(v, "zoom=5", "zoom=0", 1)
			}
			return v
		}
	}
	return ""
}

func (GoogleBooks) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct{ Items []meta.GbVolume }
	u := "https://www.googleapis.com/books/v1/volumes?maxResults=20&printType=books&q=" + meta.Q(q) + meta.GbKey(ctx)
	if !adult {
		u += "&maxAllowedMaturityRating=not-mature"
	}
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, v := range out.Items {
		vi := v.VolumeInfo
		res = append(res, meta.Result{ID: v.ID, Title: vi.Title, AltTitle: vi.Subtitle, Year: core.YearOf(vi.PublishedDate), Cover: strings.Replace(gbImage(vi.ImageLinks), "zoom=0", "zoom=1", 1),
			Description: meta.CleanText(vi.Description), Rating: vi.AverageRating * 20, Units: vi.PageCount, Creator: strings.Join(vi.Authors, ", "),
			IsAdult: vi.MaturityRating == "MATURE", URL: meta.FirstNonEmpty(vi.CanonicalLink, vi.InfoLink)})
	}
	return res, nil
}

func (GoogleBooks) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var v meta.GbVolume
	if err := meta.GetJSON(ctx, "https://www.googleapis.com/books/v1/volumes/"+meta.Q(id)+"?x=1"+meta.GbKey(ctx), &v, nil); err != nil {
		return nil, err
	}
	vi := v.VolumeInfo
	page := meta.FirstNonEmpty(vi.CanonicalLink, vi.InfoLink, "https://books.google.com/books?id="+v.ID)
	md := &core.Media{Type: t, Title: vi.Title, Description: vi.Description, ReleaseDate: core.NormDate(vi.PublishedDate), Year: core.YearOf(vi.PublishedDate),
		TotalUnits: vi.PageCount, CoverURL: gbImage(vi.ImageLinks), IsAdult: vi.MaturityRating == "MATURE", Language: vi.Language}
	if vi.Subtitle != "" {
		md.Extra = map[string]string{"subtitle": vi.Subtitle}
	}
	if thumb := vi.ImageLinks["thumbnail"]; thumb != "" {
		if md.Extra == nil {
			md.Extra = map[string]string{}
		}
		md.Extra["cover_fallback"] = strings.Replace(thumb, "http://", "https://", 1)
	}
	if vi.Publisher != "" {
		md.Studios = []string{vi.Publisher}
	}
	for _, a := range vi.Authors {
		md.Creators = append(md.Creators, core.Person{Name: a, Role: "Author"})
	}
	seen := map[string]bool{}
	for _, c := range vi.Categories {
		for _, part := range strings.Split(c, " / ") {
			part = strings.TrimSpace(part)
			if part != "" && part != "General" && !seen[part] && len(md.Genres) < 8 {
				seen[part] = true
				md.Genres = append(md.Genres, part)
			}
		}
	}
	for _, ii := range vi.IndustryIdentifiers {
		if ii.Type == "ISBN_13" {
			md.AddID("isbn", ii.Identifier, "")
		}
	}
	md.SetAge(vi.MaturityRating, "Google Books", page)
	md.AddID("googlebooks", v.ID, page)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		md.SetSource(f, "Google Books", page)
	}
	md.SetRating("Google Books", vi.AverageRating*20, vi.RatingsCount, page)
	return md, nil
}

func init() { meta.Register(&GoogleBooks{}) }
