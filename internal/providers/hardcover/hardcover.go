// Package hardcover is the Hardcover data provider: books, with series and
// community ratings. Needs an API token from your Hardcover account.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Books, Comics, Manga.
package hardcover

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strconv"
	"strings"
)

// ======================= Hardcover (API token) =======================

// Hardcover provider (books). Token: hardcover.app → Settings → Hardcover API.
type Hardcover struct{}

func (Hardcover) Key() string             { return "hardcover" }
func (Hardcover) Name() string            { return "Hardcover" }
func (Hardcover) Types() []core.MediaType { return []core.MediaType{core.Book, core.Comic, core.Manga} }
func (Hardcover) KeySetting() string      { return "hardcover_token" }
func (Hardcover) KeyRequired() bool       { return true }

func hardcoverGQL(ctx context.Context, q string, vars map[string]any, out any) error {
	tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(meta.Setting(ctx, "hardcover_token")), "Bearer "))
	if tok == "" {
		return meta.ErrNeedsKey
	}
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := meta.PostJSON(ctx, "https://api.hardcover.app/v1/graphql", map[string]any{"query": q, "variables": vars}, &resp, map[string]string{"Authorization": "Bearer " + tok}); err != nil {
		return err
	}
	if len(resp.Errors) > 0 {
		return fmt.Errorf("Hardcover: %s", resp.Errors[0].Message)
	}
	return json.Unmarshal(resp.Data, out)
}

func (Hardcover) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Search struct {
			Results json.RawMessage `json:"results"`
		} `json:"search"`
	}
	if err := hardcoverGQL(ctx, `query($q:String!){search(query:$q, query_type:"Book", per_page:20, page:1){results}}`, map[string]any{"q": q}, &out); err != nil {
		return nil, err
	}
	var r struct {
		Hits []struct {
			Document struct {
				ID          json.Number `json:"id"`
				Title       string      `json:"title"`
				AuthorNames []string    `json:"author_names"`
				ReleaseYear int         `json:"release_year"`
				Rating      float64     `json:"rating"`
				Pages       int         `json:"pages"`
				Slug        string      `json:"slug"`
				Description string      `json:"description"`
				Image       struct {
					URL string `json:"url"`
				} `json:"image"`
			} `json:"document"`
		} `json:"hits"`
	}
	_ = json.Unmarshal(out.Search.Results, &r)
	var res []meta.Result
	for _, h := range r.Hits {
		d := h.Document
		res = append(res, meta.Result{ID: d.ID.String(), Title: d.Title, Year: d.ReleaseYear, Cover: d.Image.URL, Rating: d.Rating * 20, Units: d.Pages,
			Creator: strings.Join(d.AuthorNames, ", "), Description: d.Description, URL: "https://hardcover.app/books/" + d.Slug})
	}
	return res, nil
}

func (Hardcover) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return nil, errors.New("invalid Hardcover id")
	}
	var out struct {
		Book *struct {
			ID           int     `json:"id"`
			Title        string  `json:"title"`
			Subtitle     string  `json:"subtitle"`
			Description  string  `json:"description"`
			ReleaseDate  string  `json:"release_date"`
			ReleaseYear  int     `json:"release_year"`
			Pages        int     `json:"pages"`
			Rating       float64 `json:"rating"`
			RatingsCount int     `json:"ratings_count"`
			Slug         string  `json:"slug"`
			Image        *struct {
				URL string `json:"url"`
			} `json:"image"`
			Contributions []struct {
				Author struct {
					Name string `json:"name"`
					Slug string `json:"slug"`
				} `json:"author"`
			} `json:"contributions"`
		} `json:"books_by_pk"`
	}
	q := `query($id:Int!){books_by_pk(id:$id){id title subtitle description release_date release_year pages rating ratings_count slug image{url} contributions{author{name slug}}}}`
	if err := hardcoverGQL(ctx, q, map[string]any{"id": n}, &out); err != nil {
		return nil, err
	}
	b := out.Book
	if b == nil {
		return nil, fmt.Errorf("Hardcover book %s not found", id)
	}
	page := "https://hardcover.app/books/" + b.Slug
	md := &core.Media{Type: t, Title: b.Title, Description: b.Description, ReleaseDate: core.NormDate(b.ReleaseDate), Year: b.ReleaseYear, TotalUnits: b.Pages}
	if b.Image != nil {
		md.CoverURL = b.Image.URL
	}
	if b.Subtitle != "" {
		md.Extra = map[string]string{"subtitle": b.Subtitle}
	}
	for _, c := range b.Contributions {
		md.Creators = append(md.Creators, core.Person{Name: c.Author.Name, Role: "Author", URL: "https://hardcover.app/authors/" + c.Author.Slug})
	}
	md.AddID("hardcover", strconv.Itoa(b.ID), page)
	for _, f := range []string{"title", "description", "cover", "year", "total"} {
		md.SetSource(f, "Hardcover", page)
	}
	md.SetRating("Hardcover", b.Rating*20, b.RatingsCount, page)
	return md, nil
}

func init() { meta.Register(&Hardcover{}) }
