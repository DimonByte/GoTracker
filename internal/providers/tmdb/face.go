package tmdb

import (
	"context"
	"net/url"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Face looks up somebody's photo by their exact name. When several people have
// that name, it is the one known for one of the titles given, or nobody.
func Face(ctx context.Context, name string, titles []string) (string, error) {
	var out struct {
		Results []struct {
			Name  string `json:"name"`
			Photo string `json:"profile_path"`
			Known []struct {
				Title string `json:"title"`
				Name  string `json:"name"`
			} `json:"known_for"`
		} `json:"results"`
	}
	if err := meta.GetJSON(ctx, meta.TMDBURL(ctx, "/search/person", "query="+url.QueryEscape(name)), &out, meta.TMDBHeaders(ctx)); err != nil {
		return "", err
	}
	in := map[string]bool{}
	for _, t := range titles {
		if t = core.NormTitle(t); t != "" {
			in[t] = true
		}
	}
	want, same, photo := core.NormTitle(name), 0, ""
	for _, p := range out.Results {
		if core.NormTitle(p.Name) != want {
			continue
		}
		same++
		for _, k := range p.Known {
			if p.Photo != "" && (in[core.NormTitle(k.Title)] || in[core.NormTitle(k.Name)]) {
				return "https://image.tmdb.org/t/p/w185" + p.Photo, nil
			}
		}
		if p.Photo != "" {
			photo = "https://image.tmdb.org/t/p/w185" + p.Photo
		}
	}
	if same != 1 {
		return "", nil
	}
	return photo, nil
}
