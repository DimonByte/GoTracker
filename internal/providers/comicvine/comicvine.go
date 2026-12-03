// Package comicvine is the Comic Vine data provider: western comics, by
// volume. Needs a free API key.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Comics.
package comicvine

import (
	"context"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strconv"
)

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

func (ComicVine) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Error   string     `json:"error"`
		Results []cvVolume `json:"results"`
	}
	u := "https://comicvine.gamespot.com/api/search/?format=json&resources=volume&limit=20&api_key=" + meta.Q(meta.Setting(ctx, "comicvine_api_key")) + "&query=" + meta.Q(q)
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, v := range out.Results {
		r := meta.Result{ID: strconv.Itoa(v.ID), Title: v.Name, Year: meta.Atoi(v.StartYear), Description: meta.CleanText(meta.FirstNonEmpty(v.Deck, v.Description)), Units: v.CountIssues, URL: v.SiteURL}
		if v.Image != nil {
			r.Cover = meta.FirstNonEmpty(v.Image.MediumURL, v.Image.OriginalURL)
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
	u := fmt.Sprintf("https://comicvine.gamespot.com/api/volume/4050-%s/?format=json&api_key=%s", meta.Q(id), meta.Q(meta.Setting(ctx, "comicvine_api_key")))
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	v := out.Results
	md := &core.Media{Type: core.Comic, Title: v.Name, Year: meta.Atoi(v.StartYear), Description: meta.FirstNonEmpty(v.Description, v.Deck), TotalUnits: v.CountIssues}
	if v.Image != nil {
		md.CoverURL = meta.FirstNonEmpty(v.Image.OriginalURL, v.Image.MediumURL)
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

func init() { meta.Register(&ComicVine{}) }
