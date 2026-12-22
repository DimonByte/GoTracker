package jikan

import (
	"context"
	"net/url"
	"strings"

	"gotracker/internal/core"
)

// StudioLogo looks up an anime studio's picture on MyAnimeList by its exact
// name ("" when there is no such studio, or it has no picture).
func StudioLogo(ctx context.Context, name string) (string, error) {
	var out struct {
		Data []struct {
			Titles []struct {
				Title string `json:"title"`
			} `json:"titles"`
			Images struct {
				Jpg struct {
					ImageURL string `json:"image_url"`
				} `json:"jpg"`
			} `json:"images"`
		} `json:"data"`
	}
	if _, err := fetch(ctx, "/producers?limit=10&q="+url.QueryEscape(name), &out); err != nil {
		return "", err
	}
	want := core.NormTitle(name)
	for _, p := range out.Data {
		u := p.Images.Jpg.ImageURL
		if !strings.HasPrefix(u, "https://") || strings.Contains(u, "no_picture") {
			continue
		}
		for _, t := range p.Titles {
			if core.NormTitle(t.Title) == want {
				return u, nil
			}
		}
	}
	return "", nil
}
