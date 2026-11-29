package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// ======================= Open Library (no key) =======================

// OpenLibrary provider.
type OpenLibrary struct{}

func (OpenLibrary) Key() string             { return "openlibrary" }
func (OpenLibrary) Name() string            { return "Open Library" }
func (OpenLibrary) Types() []core.MediaType { return []core.MediaType{core.Book, core.Comic} }
func (OpenLibrary) KeySetting() string      { return "" }
func (OpenLibrary) KeyRequired() bool       { return false }

func (OpenLibrary) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct {
		Docs []struct {
			Key            string   `json:"key"`
			Title          string   `json:"title"`
			Subtitle       string   `json:"subtitle"`
			AuthorName     []string `json:"author_name"`
			FirstPublish   int      `json:"first_publish_year"`
			CoverI         int      `json:"cover_i"`
			Pages          int      `json:"number_of_pages_median"`
			RatingsAverage float64  `json:"ratings_average"`
		} `json:"docs"`
	}
	u := "https://openlibrary.org/search.json?limit=20&fields=key,title,subtitle,author_name,first_publish_year,cover_i,number_of_pages_median,ratings_average&q=" + Q(q)
	if t == core.Comic {
		u += "&subject=comics"
	}
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, d := range out.Docs {
		r := Result{ID: strings.TrimPrefix(d.Key, "/works/"), Title: d.Title, Year: d.FirstPublish, Units: d.Pages, Rating: d.RatingsAverage * 20,
			URL: "https://openlibrary.org" + d.Key, AltTitle: d.Subtitle}
		if len(d.AuthorName) > 0 {
			r.Creator = strings.Join(d.AuthorName, ", ")
		}
		if d.CoverI > 0 {
			r.Cover = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", d.CoverI)
		}
		res = append(res, r)
	}
	return res, nil
}

func olText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct{ Value string }
	_ = json.Unmarshal(raw, &o)
	return o.Value
}

func (OpenLibrary) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	id = strings.TrimPrefix(strings.TrimPrefix(id, "/works/"), "/books/")
	var w struct {
		Key          string          `json:"key"`
		Title        string          `json:"title"`
		Subtitle     string          `json:"subtitle"`
		Description  json.RawMessage `json:"description"`
		Covers       []int           `json:"covers"`
		Subjects     []string        `json:"subjects"`
		FirstPublish string          `json:"first_publish_date"`
		Authors      []struct {
			Author struct {
				Key string `json:"key"`
			} `json:"author"`
		} `json:"authors"`
		Works []struct {
			Key string `json:"key"`
		} `json:"works"`
	}
	path := "/works/" + id
	if strings.HasSuffix(id, "M") { // edition id → resolve work
		var ed struct {
			Works []struct {
				Key string `json:"key"`
			} `json:"works"`
		}
		if err := GetJSON(ctx, "https://openlibrary.org/books/"+Q(id)+".json", &ed, nil); err == nil && len(ed.Works) > 0 {
			path = ed.Works[0].Key
			id = strings.TrimPrefix(path, "/works/")
		}
	}
	if err := GetJSON(ctx, "https://openlibrary.org"+path+".json", &w, nil); err != nil {
		return nil, err
	}
	page := "https://openlibrary.org" + path
	md := &core.Media{Type: t, Title: w.Title, Description: olText(w.Description), ReleaseDate: core.NormDate(w.FirstPublish)}
	if w.Subtitle != "" {
		md.Extra = map[string]string{"subtitle": w.Subtitle}
	}
	for _, c := range w.Covers {
		if c > 0 {
			md.CoverURL = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", c)
			break
		}
	}
	if md.CoverURL == "" && strings.HasPrefix(path, "/works/") {
		var eds struct {
			Entries []struct {
				Covers []int `json:"covers"`
			} `json:"entries"`
		}
		if GetJSON(ctx, "https://openlibrary.org"+path+"/editions.json?limit=20", &eds, nil) == nil {
		found:
			for _, e := range eds.Entries {
				for _, c := range e.Covers {
					if c > 0 {
						md.CoverURL = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", c)
						break found
					}
				}
			}
		}
	}
	for i, s := range w.Subjects {
		if i >= 10 {
			break
		}
		if !strings.Contains(s, ":") && len(s) < 40 {
			md.Genres = append(md.Genres, s)
		}
	}
	for i, a := range w.Authors {
		if i >= 4 {
			break
		}
		var au struct {
			Name string `json:"name"`
		}
		if GetJSON(ctx, "https://openlibrary.org"+a.Author.Key+".json", &au, nil) == nil && au.Name != "" {
			olid := strings.TrimPrefix(a.Author.Key, "/authors/")
			md.Creators = append(md.Creators, core.Person{Name: au.Name, Role: "Author", URL: "https://openlibrary.org" + a.Author.Key,
				Image: "https://covers.openlibrary.org/a/olid/" + olid + "-M.jpg"})
		}
	}
	// search doc gives first publish year, page count and rating summary
	var sd struct {
		Docs []struct {
			FirstPublish int      `json:"first_publish_year"`
			Pages        int      `json:"number_of_pages_median"`
			ISBN         []string `json:"isbn"`
			Publisher    []string `json:"publisher"`
		} `json:"docs"`
	}
	if GetJSON(ctx, "https://openlibrary.org/search.json?fields=first_publish_year,number_of_pages_median,isbn,publisher&q=key:"+Q(path), &sd, nil) == nil && len(sd.Docs) > 0 {
		md.Year = sd.Docs[0].FirstPublish
		md.TotalUnits = sd.Docs[0].Pages
		if len(sd.Docs[0].Publisher) > 0 {
			md.Studios = sd.Docs[0].Publisher[:min(2, len(sd.Docs[0].Publisher))]
		}
		if len(sd.Docs[0].ISBN) > 0 {
			md.AddID("isbn", sd.Docs[0].ISBN[0], "")
		}
	}
	var rt struct {
		Summary struct {
			Average float64 `json:"average"`
			Count   int     `json:"count"`
		} `json:"summary"`
	}
	if GetJSON(ctx, "https://openlibrary.org"+path+"/ratings.json", &rt, nil) == nil {
		md.SetRating("Open Library", rt.Summary.Average*20, rt.Summary.Count, page)
	}
	md.AddID("openlibrary", id, page)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		md.SetSource(f, "Open Library", page)
	}
	return md, nil
}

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

type gbVolume struct {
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

func gbKey(ctx context.Context) string {
	if k := settingCtx(ctx, "google_books_api_key"); k != "" {
		return "&key=" + Q(k)
	}
	return ""
}

func (GoogleBooks) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct{ Items []gbVolume }
	u := "https://www.googleapis.com/books/v1/volumes?maxResults=20&printType=books&q=" + Q(q) + gbKey(ctx)
	if !adult {
		u += "&maxAllowedMaturityRating=not-mature"
	}
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, v := range out.Items {
		vi := v.VolumeInfo
		res = append(res, Result{ID: v.ID, Title: vi.Title, AltTitle: vi.Subtitle, Year: core.YearOf(vi.PublishedDate), Cover: strings.Replace(gbImage(vi.ImageLinks), "zoom=0", "zoom=1", 1),
			Description: CleanText(vi.Description), Rating: vi.AverageRating * 20, Units: vi.PageCount, Creator: strings.Join(vi.Authors, ", "),
			IsAdult: vi.MaturityRating == "MATURE", URL: firstNonEmpty(vi.CanonicalLink, vi.InfoLink)})
	}
	return res, nil
}

func (GoogleBooks) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var v gbVolume
	if err := GetJSON(ctx, "https://www.googleapis.com/books/v1/volumes/"+Q(id)+"?x=1"+gbKey(ctx), &v, nil); err != nil {
		return nil, err
	}
	vi := v.VolumeInfo
	page := firstNonEmpty(vi.CanonicalLink, vi.InfoLink, "https://books.google.com/books?id="+v.ID)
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

// ======================= Comic Vine (optional free key) =======================

// ComicVine provider (requires a free API key).
type ComicVine struct{}

func (ComicVine) Key() string             { return "comicvine" }
func (ComicVine) Name() string            { return "Comic Vine" }
func (ComicVine) Types() []core.MediaType { return []core.MediaType{core.Comic} }
func (ComicVine) KeySetting() string      { return "comicvine_api_key" }
func (ComicVine) KeyRequired() bool       { return true }

type cvVolume struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	StartYear   string `json:"start_year"`
	Description string `json:"description"`
	Deck        string `json:"deck"`
	CountIssues int    `json:"count_of_issues"`
	SiteURL     string `json:"site_detail_url"`
	Image       *struct {
		OriginalURL string `json:"original_url"`
		MediumURL   string `json:"medium_url"`
	} `json:"image"`
	Publisher *struct {
		Name string `json:"name"`
	} `json:"publisher"`
	People []struct {
		Name    string `json:"name"`
		SiteURL string `json:"site_detail_url"`
	} `json:"people"`
	Characters []struct {
		Name    string `json:"name"`
		SiteURL string `json:"site_detail_url"`
	} `json:"characters"`
}

func (ComicVine) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct {
		Error   string     `json:"error"`
		Results []cvVolume `json:"results"`
	}
	u := "https://comicvine.gamespot.com/api/search/?format=json&resources=volume&limit=20&api_key=" + Q(settingCtx(ctx, "comicvine_api_key")) + "&query=" + Q(q)
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, v := range out.Results {
		r := Result{ID: strconv.Itoa(v.ID), Title: v.Name, Year: atoiSafe(v.StartYear), Description: CleanText(firstNonEmpty(v.Deck, v.Description)), Units: v.CountIssues, URL: v.SiteURL}
		if v.Image != nil {
			r.Cover = firstNonEmpty(v.Image.MediumURL, v.Image.OriginalURL)
		}
		if v.Publisher != nil {
			r.Creator = v.Publisher.Name
		}
		res = append(res, r)
	}
	return res, nil
}

func (ComicVine) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct {
		Error   string   `json:"error"`
		Results cvVolume `json:"results"`
	}
	u := fmt.Sprintf("https://comicvine.gamespot.com/api/volume/4050-%s/?format=json&api_key=%s", Q(id), Q(settingCtx(ctx, "comicvine_api_key")))
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	v := out.Results
	md := &core.Media{Type: core.Comic, Title: v.Name, Year: atoiSafe(v.StartYear), Description: firstNonEmpty(v.Description, v.Deck), TotalUnits: v.CountIssues}
	if v.Image != nil {
		md.CoverURL = firstNonEmpty(v.Image.OriginalURL, v.Image.MediumURL)
	}
	if v.Publisher != nil {
		md.Studios = []string{v.Publisher.Name}
	}
	for i, p := range v.People {
		if i < 8 {
			md.Creators = append(md.Creators, core.Person{Name: p.Name, URL: p.SiteURL})
		}
	}
	for i, c := range v.Characters {
		if i < 18 {
			md.Cast = append(md.Cast, core.Person{Name: c.Name, URL: c.SiteURL})
		}
	}
	md.AddID("comicvine", id, v.SiteURL)
	for _, f := range []string{"title", "description", "cover", "cast", "year", "total"} {
		md.SetSource(f, "Comic Vine", v.SiteURL)
	}
	return md, nil
}
