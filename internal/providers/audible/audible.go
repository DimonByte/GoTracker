// Package audible is the Audible data provider: audiobooks, from the store
// in your region. No key needed (it reads the store's public catalogue API).
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Books (audiobooks).
package audible

import (
	"context"
	"errors"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"strings"
)

// ======================= Audible (no key) =======================

// Audible audiobook catalogue. The same public catalogue API is used by Ryot,
// MediaTracker and Audiobookshelf. Audiobooks are tracked as books (format "Audiobook").
type Audible struct{}

func (Audible) Key() string             { return "audible" }
func (Audible) Name() string            { return "Audible" }
func (Audible) Types() []core.MediaType { return []core.MediaType{core.Book} }
func (Audible) KeySetting() string      { return "" }
func (Audible) KeyRequired() bool       { return false }

// ExtraKeys: the Audible store region (com, co.uk, de, fr, ca, com.au, co.jp, in, it, es).
func (Audible) ExtraKeys() []string { return []string{"audible_region"} }

// Notice explains the terms situation in Data Providers → Global metadata.
// i18n: text
func (Audible) Notice() string {
	return "Audible's catalogue API is public but not officially documented. It is the same API Ryot, MediaTracker and Audiobookshelf use; GoTracker only reads catalogue data, slowly."
}

func audibleBase(ctx context.Context) string {
	region := strings.TrimPrefix(strings.TrimSpace(meta.Setting(ctx, "audible_region")), ".")
	if region == "" { // follow the user's region
		region = map[string]string{"GB": "co.uk", "DE": "de", "FR": "fr", "IT": "it", "ES": "es", "CA": "ca", "AU": "com.au", "JP": "co.jp", "IN": "in"}[meta.Region(ctx)]
	}
	switch region {
	case "co.uk", "de", "fr", "it", "es", "ca", "com.au", "co.jp", "in":
	default:
		region = "com"
	}
	return "https://api.audible." + region + "/1.0/catalog/products"
}

const audibleGroups = "contributors,media,product_attrs,product_desc,product_extended_attrs,rating,series,category_ladders"

type audibleItem struct {
	ASIN     string `json:"asin"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Authors  []struct {
		Name string `json:"name"`
		ASIN string `json:"asin"`
	} `json:"authors"`
	Narrators []struct {
		Name string `json:"name"`
	} `json:"narrators"`
	ProductImages map[string]string `json:"product_images"`
	ReleaseDate   string            `json:"release_date"`
	Runtime       int               `json:"runtime_length_min"`
	Summary       string            `json:"publisher_summary"`
	Merch         string            `json:"merchandising_summary"`
	Publisher     string            `json:"publisher_name"`
	Language      string            `json:"language"`
	IsAdult       bool              `json:"is_adult_product"`
	Rating        *struct {
		Overall struct {
			Avg   float64 `json:"average_rating"`
			Count int     `json:"num_ratings"`
		} `json:"overall_distribution"`
	} `json:"rating"`
	Series []struct {
		Title    string `json:"title"`
		Sequence string `json:"sequence"`
	} `json:"series"`
	Ladders []struct {
		Ladder []struct {
			Name string `json:"name"`
		} `json:"ladder"`
	} `json:"category_ladders"`
}

func (a audibleItem) cover() string {
	for _, k := range []string{"2400", "1024", "500"} {
		if v := a.ProductImages[k]; v != "" {
			return v
		}
	}
	return ""
}

func (a audibleItem) url() string {
	return "https://www.audible.com/pd/" + a.ASIN
}

func (Audible) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Products []audibleItem `json:"products"`
	}
	u := audibleBase(ctx) + "?num_results=20&products_sort_by=Relevance&image_sizes=500&response_groups=" + meta.Q(audibleGroups) + "&title=" + meta.Q(q)
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, p := range out.Products {
		if p.IsAdult && !adult {
			continue
		}
		r := meta.Result{ID: p.ASIN, Title: p.Title, AltTitle: p.Subtitle, Cover: p.cover(), Year: core.YearOf(p.ReleaseDate), Format: "Audiobook", URL: p.url(), IsAdult: p.IsAdult}
		if len(p.Authors) > 0 {
			r.Creator = p.Authors[0].Name
		}
		if p.Rating != nil && p.Rating.Overall.Count > 0 {
			r.Rating = p.Rating.Overall.Avg * 20
		}
		res = append(res, r)
	}
	return res, nil
}

func (Audible) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct {
		Product audibleItem `json:"product"`
	}
	u := audibleBase(ctx) + "/" + url.PathEscape(id) + "?image_sizes=2400,500&response_groups=" + meta.Q(audibleGroups)
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	p := out.Product
	if p.ASIN == "" {
		return nil, errors.New("Audible: title not found")
	}
	page := p.url()
	desc := p.Summary
	if desc == "" {
		desc = p.Merch
	}
	md := &core.Media{Type: core.Book, Title: p.Title, Description: meta.CleanText(desc), ReleaseDate: core.NormDate(p.ReleaseDate),
		Year: core.YearOf(p.ReleaseDate), CoverURL: p.cover(), Runtime: p.Runtime, Format: "Audiobook", Language: p.Language, IsAdult: p.IsAdult}
	if p.Subtitle != "" {
		md.Extra = map[string]string{"subtitle": p.Subtitle}
	}
	for _, a := range p.Authors {
		md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: "Author"})
	}
	for _, n := range p.Narrators {
		md.Staff = append(md.Staff, core.Person{Name: n.Name, Role: "Narrator"})
	}
	if p.Publisher != "" {
		md.Studios = []string{p.Publisher}
	}
	seen := map[string]bool{}
	for _, l := range p.Ladders {
		for _, g := range l.Ladder {
			if !seen[g.Name] {
				seen[g.Name] = true
				md.Genres = append(md.Genres, g.Name)
			}
		}
	}
	if len(p.Series) > 0 {
		if md.Extra == nil {
			md.Extra = map[string]string{}
		}
		md.Extra["series"] = strings.TrimSpace(p.Series[0].Title + " " + p.Series[0].Sequence)
	}
	md.AddID("audible", p.ASIN, page)
	for _, f := range []string{"title", "description", "cover", "release_date", "runtime", "creators", "genres"} {
		md.SetSource(f, "Audible", page)
	}
	if p.Rating != nil && p.Rating.Overall.Count > 0 {
		md.SetRating("Audible", p.Rating.Overall.Avg*20, p.Rating.Overall.Count, page)
	}
	return md, nil
}

func init() { meta.Register(&Audible{}) }
