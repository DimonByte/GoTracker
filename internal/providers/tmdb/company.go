package tmdb

import (
	"context"
	"net/url"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// CompanyLogo looks up a film or TV company's logo by its exact name ("" when
// TMDB has no such company, or no logo for it).
func CompanyLogo(ctx context.Context, name string) (string, error) {
	var out struct {
		Results []struct {
			Name string `json:"name"`
			Logo string `json:"logo_path"`
		} `json:"results"`
	}
	if err := meta.GetJSON(ctx, meta.TMDBURL(ctx, "/search/company", "query="+url.QueryEscape(name)), &out, meta.TMDBHeaders(ctx)); err != nil {
		return "", err
	}
	want := core.NormTitle(name)
	for _, c := range out.Results {
		if c.Logo != "" && core.NormTitle(c.Name) == want {
			return "https://image.tmdb.org/t/p/w185" + c.Logo, nil
		}
	}
	return "", nil
}
