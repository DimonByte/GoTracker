// Package spotify is the Spotify Web API data provider: albums. Needs a
// client id and secret from the Spotify developer dashboard.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Music.
package spotify

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"strings"
	"time"
)

// ======================= Spotify (client id + secret) =======================

// Spotify albums (used by Ryot). Credentials: developer.spotify.com → Create app.
type Spotify struct{}

func (Spotify) Key() string             { return "spotify" }
func (Spotify) Name() string            { return "Spotify" }
func (Spotify) Types() []core.MediaType { return []core.MediaType{core.Music} }
func (Spotify) KeySetting() string      { return "spotify_client_id" }
func (Spotify) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Data Providers → Global metadata.
func (Spotify) ExtraKeys() []string { return []string{"spotify_client_secret"} }

var spotifyToken meta.CachedToken

func spotifyAuth(ctx context.Context) (map[string]string, error) {
	id, secret := meta.Setting(ctx, "spotify_client_id"), meta.Setting(ctx, "spotify_client_secret")
	if id == "" || secret == "" {
		return nil, meta.ErrNeedsKey
	}
	tok, err := spotifyToken.Get(id+secret, func() (string, time.Duration, error) {
		var out struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
		}
		data, err := meta.Do(ctx, "POST", "https://accounts.spotify.com/api/token", []byte("grant_type=client_credentials"), map[string]string{
			"Content-Type":  "application/x-www-form-urlencoded",
			"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(id+":"+secret)),
		})
		if err != nil {
			return "", 0, fmt.Errorf("Spotify login failed: %w", err)
		}
		if err := json.Unmarshal(data, &out); err != nil || out.AccessToken == "" {
			return "", 0, errors.New("Spotify did not return a token — check the client id/secret")
		}
		return out.AccessToken, time.Duration(out.ExpiresIn) * time.Second, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{"Authorization": "Bearer " + tok}, nil
}

type spAlbum struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AlbumType   string `json:"album_type"`
	ReleaseDate string `json:"release_date"`
	TotalTracks int    `json:"total_tracks"`
	Label       string `json:"label"`
	Popularity  int    `json:"popularity"`
	Genres      []string
	Images      []struct {
		URL string `json:"url"`
	} `json:"images"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	External struct {
		Spotify string `json:"spotify"`
	} `json:"external_urls"`
	Tracks struct {
		Items []struct {
			DurationMS int `json:"duration_ms"`
		} `json:"items"`
	} `json:"tracks"`
}

func (Spotify) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	h, err := spotifyAuth(ctx)
	if err != nil {
		return nil, err
	}
	var out struct {
		Albums struct {
			Items []spAlbum `json:"items"`
		} `json:"albums"`
	}
	if err := meta.GetJSON(ctx, "https://api.spotify.com/v1/search?type=album&limit=20&q="+meta.Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, a := range out.Albums.Items {
		r := meta.Result{ID: a.ID, Title: a.Name, Year: core.YearOf(a.ReleaseDate), Units: a.TotalTracks, Format: strings.Title(a.AlbumType), URL: a.External.Spotify} //nolint:staticcheck
		if len(a.Images) > 0 {
			r.Cover = a.Images[0].URL
		}
		if len(a.Artists) > 0 {
			r.Creator = a.Artists[0].Name
		}
		res = append(res, r)
	}
	return res, nil
}

func (Spotify) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := spotifyAuth(ctx)
	if err != nil {
		return nil, err
	}
	var a spAlbum
	if err := meta.GetJSON(ctx, "https://api.spotify.com/v1/albums/"+url.PathEscape(id), &a, h); err != nil {
		return nil, err
	}
	md := &core.Media{Type: core.Music, Title: a.Name, ReleaseDate: core.NormDate(a.ReleaseDate), Year: core.YearOf(a.ReleaseDate),
		TotalUnits: a.TotalTracks, Format: strings.Title(a.AlbumType), Genres: a.Genres} //nolint:staticcheck
	if len(a.Images) > 0 {
		md.CoverURL = a.Images[0].URL
	}
	for _, ar := range a.Artists {
		md.Creators = append(md.Creators, core.Person{Name: ar.Name, Role: "Artist"})
	}
	if a.Label != "" {
		md.Studios = []string{a.Label}
	}
	total := 0
	for _, tr := range a.Tracks.Items {
		total += tr.DurationMS
	}
	if total > 0 && a.TotalTracks > 0 {
		md.Runtime = total / 60000 / a.TotalTracks
		md.Extra = map[string]string{"length": fmt.Sprintf("%d min", total/60000)}
	}
	md.AddID("spotify", a.ID, a.External.Spotify)
	for _, f := range []string{"title", "cover", "release_date", "total_units", "creators"} {
		md.SetSource(f, "Spotify", a.External.Spotify)
	}
	return md, nil
}

func init() { meta.Register(&Spotify{}) }
