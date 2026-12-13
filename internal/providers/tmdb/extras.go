package tmdb

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/meta"
)

// WatchProvider is a streaming service, shop or rental place for a title in
// one country. TMDB's where-to-watch data comes from JustWatch, which must be
// credited wherever it's shown.
type WatchProvider struct {
	Name, Logo, Kind string // Kind: stream, free, ads, rent, buy
}

// WatchProviders lists where a title can be watched in a country (ISO code).
// id is GoTracker's TMDB id ("movie:603", "tv:1396").
func WatchProviders(ctx context.Context, id, region string) (list []WatchProvider, link string, err error) {
	kind, n, ok := strings.Cut(id, ":")
	if !ok || (kind != "movie" && kind != "tv") {
		return nil, "", errors.New("not a TMDB id")
	}
	if _, err := strconv.Atoi(n); err != nil {
		return nil, "", errors.New("not a TMDB id")
	}
	type prov struct {
		Name     string `json:"provider_name"`
		Logo     string `json:"logo_path"`
		Priority int    `json:"display_priority"`
	}
	var out struct {
		Results map[string]struct {
			Link     string `json:"link"`
			Flatrate []prov `json:"flatrate"`
			Free     []prov `json:"free"`
			Ads      []prov `json:"ads"`
			Rent     []prov `json:"rent"`
			Buy      []prov `json:"buy"`
		} `json:"results"`
	}
	if err := meta.GetJSON(ctx, meta.TMDBURL(ctx, "/"+kind+"/"+n+"/watch/providers", ""), &out, meta.TMDBHeaders(ctx)); err != nil {
		return nil, "", err
	}
	r, ok := out.Results[strings.ToUpper(region)]
	if !ok {
		return nil, "", nil
	}
	seen := map[string]bool{}
	add := func(ps []prov, k string) {
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].Priority < ps[j].Priority })
		for _, p := range ps {
			if seen[p.Name+k] {
				continue
			}
			seen[p.Name+k] = true
			logo := ""
			if p.Logo != "" {
				logo = "https://image.tmdb.org/t/p/w92" + p.Logo
			}
			list = append(list, WatchProvider{Name: p.Name, Logo: logo, Kind: k})
		}
	}
	add(r.Flatrate, "stream")
	add(r.Free, "free")
	add(r.Ads, "ads")
	add(r.Rent, "rent")
	add(r.Buy, "buy")
	return list, r.Link, nil
}

// Part is one film of a collection.
type Part struct {
	ID, Title, Poster, Release string
}

// Collection is the franchise a film belongs to (TMDB collections).
func Collection(ctx context.Context, id string) (name string, parts []Part, err error) {
	kind, n, ok := strings.Cut(id, ":")
	if !ok || kind != "movie" {
		return "", nil, nil
	}
	if _, err := strconv.Atoi(n); err != nil {
		return "", nil, errors.New("not a TMDB id")
	}
	var mv struct {
		Belongs *struct {
			ID int `json:"id"`
		} `json:"belongs_to_collection"`
	}
	if err := meta.GetJSON(ctx, meta.TMDBURL(ctx, "/movie/"+n, ""), &mv, meta.TMDBHeaders(ctx)); err != nil {
		return "", nil, err
	}
	if mv.Belongs == nil || mv.Belongs.ID == 0 {
		return "", nil, nil
	}
	var c struct {
		Name  string `json:"name"`
		Parts []struct {
			ID          int    `json:"id"`
			Title       string `json:"title"`
			PosterPath  string `json:"poster_path"`
			ReleaseDate string `json:"release_date"`
		} `json:"parts"`
	}
	if err := meta.GetJSON(ctx, meta.TMDBURL(ctx, "/collection/"+strconv.Itoa(mv.Belongs.ID), ""), &c, meta.TMDBHeaders(ctx)); err != nil {
		return "", nil, err
	}
	for _, p := range c.Parts {
		poster := ""
		if p.PosterPath != "" {
			poster = "https://image.tmdb.org/t/p/w342" + p.PosterPath
		}
		parts = append(parts, Part{ID: "movie:" + strconv.Itoa(p.ID), Title: p.Title, Poster: poster, Release: p.ReleaseDate})
	}
	sort.SliceStable(parts, func(i, j int) bool {
		if parts[i].Release == "" {
			return false
		}
		if parts[j].Release == "" {
			return true
		}
		return parts[i].Release < parts[j].Release
	})
	return c.Name, parts, nil
}
