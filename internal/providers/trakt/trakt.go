// Package trakt is the Trakt data provider for movies and TV shows: details,
// ratings and certifications from Trakt's official API. It needs a free Trakt
// client ID (trakt.tv/oauth/applications), the same one the Trakt import uses.
//
// Capabilities: metadata, API key (client ID), import (see internal/APIs/trakt_sync.go).
// Libraries: Movies, TV Shows.
package trakt

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

const api = "https://api.trakt.tv"

func init() { meta.Register(&Provider{}) }

// Provider implements meta.Provider.
type Provider struct{}

func (Provider) Key() string             { return "trakt" }
func (Provider) Name() string            { return "Trakt" }
func (Provider) Types() []core.MediaType { return []core.MediaType{core.Movie, core.TV} }
func (Provider) KeySetting() string      { return "trakt_client_id" }
func (Provider) KeyRequired() bool       { return true }
func (Provider) Caps() meta.Caps         { return meta.Caps{APIKey: true, Import: true} }

type ids struct {
	Trakt int    `json:"trakt"`
	Slug  string `json:"slug"`
	IMDb  string `json:"imdb"`
	TMDB  int    `json:"tmdb"`
	TVDB  int    `json:"tvdb"`
}

type item struct {
	Title         string   `json:"title"`
	Year          int      `json:"year"`
	IDs           ids      `json:"ids"`
	Overview      string   `json:"overview"`
	Runtime       int      `json:"runtime"`
	Genres        []string `json:"genres"`
	Rating        float64  `json:"rating"`
	Votes         int      `json:"votes"`
	Certification string   `json:"certification"`
	Status        string   `json:"status"`
	Network       string   `json:"network"`
	Country       string   `json:"country"`
	Language      string   `json:"language"`
	Released      string   `json:"released"`
	FirstAired    string   `json:"first_aired"`
	AiredEpisodes int      `json:"aired_episodes"`
	Trailer       string   `json:"trailer"`
	Homepage      string   `json:"homepage"`
	Tagline       string   `json:"tagline"`
	Images        struct {
		Poster []string `json:"poster"`
		Fanart []string `json:"fanart"`
	} `json:"images"`
}

func img(list []string) string {
	if len(list) == 0 || list[0] == "" {
		return ""
	}
	if strings.HasPrefix(list[0], "http") {
		return list[0]
	}
	return "https://" + list[0]
}

func kind(t core.MediaType) string {
	if t == core.TV {
		return "show"
	}
	return "movie"
}

func headers(ctx context.Context) (map[string]string, error) {
	id := meta.Setting(ctx, "trakt_client_id")
	if id == "" {
		return nil, errors.New("Trakt needs a client ID (Data Providers → Global or your own)")
	}
	return map[string]string{"trakt-api-key": id, "trakt-api-version": "2"}, nil
}

func (Provider) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	h, err := headers(ctx)
	if err != nil {
		return nil, err
	}
	k := kind(t)
	var out []map[string]item
	if err := meta.GetJSON(ctx, api+"/search/"+k+"?limit=20&extended=full,images&query="+meta.Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, r := range out {
		it, ok := r[k]
		if !ok || it.IDs.Slug == "" {
			continue
		}
		res = append(res, meta.Result{ID: it.IDs.Slug, Title: it.Title, Year: it.Year, Cover: img(it.Images.Poster), Description: it.Overview,
			Rating: it.Rating * 10, Units: it.AiredEpisodes, URL: "https://trakt.tv/" + k + "s/" + it.IDs.Slug})
	}
	return res, nil
}

func (Provider) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := headers(ctx)
	if err != nil {
		return nil, err
	}
	k := kind(t)
	var it item
	if err := meta.GetJSON(ctx, api+"/"+k+"s/"+meta.Q(id)+"?extended=full,images", &it, h); err != nil {
		return nil, err
	}
	if it.IDs.Slug == "" {
		return nil, fmt.Errorf("Trakt has no %s %s", k, id)
	}
	u := "https://trakt.tv/" + k + "s/" + it.IDs.Slug
	m := &core.Media{Type: t, Title: it.Title, Year: it.Year, Description: it.Overview, Runtime: it.Runtime, CoverURL: img(it.Images.Poster),
		BackdropURL: img(it.Images.Fanart), Language: it.Language, Country: strings.ToUpper(it.Country), TotalUnits: it.AiredEpisodes,
		ReleaseDate: meta.FirstNonEmpty(it.Released, cut10(it.FirstAired))}
	for _, g := range it.Genres {
		m.Genres = append(m.Genres, strings.Title(strings.ReplaceAll(g, "-", " ")))
	}
	if it.Network != "" {
		m.Studios = []string{it.Network}
	}
	switch it.Status {
	case "returning series", "in production", "planned", "upcoming", "post production", "rumored":
		m.AirStatus = map[string]string{"returning series": "Releasing"}[it.Status]
		if m.AirStatus == "" {
			m.AirStatus = "Not yet released"
		}
	case "ended", "released":
		m.AirStatus = "Finished"
	case "canceled":
		m.AirStatus = "Cancelled"
	}
	m.AddID("trakt", it.IDs.Slug, u)
	if it.IDs.IMDb != "" {
		m.AddID("imdb", it.IDs.IMDb, "https://www.imdb.com/title/"+it.IDs.IMDb)
	}
	if it.IDs.TMDB > 0 {
		tk := "movie"
		if t == core.TV {
			tk = "tv"
		}
		m.AddID("tmdb", fmt.Sprint(it.IDs.TMDB), "https://www.themoviedb.org/"+tk+"/"+fmt.Sprint(it.IDs.TMDB))
	}
	if it.IDs.TVDB > 0 {
		m.AddID("tvdb", fmt.Sprint(it.IDs.TVDB), "")
	}
	if it.Rating > 0 {
		m.SetRating("Trakt", it.Rating*10, it.Votes, u)
	}
	if it.Certification != "" {
		m.SetAge(it.Certification, "Trakt", u)
	}
	if it.Trailer != "" {
		if m.Extra == nil {
			m.Extra = map[string]string{}
		}
		if v := youtubeEmbed(it.Trailer); v != "" {
			m.Extra["trailer"] = v
		}
	}
	for _, f := range []string{"title", "description", "cover", "genres", "year", "runtime"} {
		m.SetSource(f, "Trakt", u)
	}
	return m, nil
}

func cut10(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

// youtubeEmbed turns a youtube.com/watch?v=ID link into an embed URL.
func youtubeEmbed(u string) string {
	if _, v, ok := strings.Cut(u, "v="); ok {
		if i := strings.IndexAny(v, "&#"); i >= 0 {
			v = v[:i]
		}
		if v != "" {
			return "https://www.youtube-nocookie.com/embed/" + v
		}
	}
	return ""
}
