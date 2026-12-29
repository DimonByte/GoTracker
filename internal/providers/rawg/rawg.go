// Package rawg is the RAWG data provider: games. Needs a free API key;
// RAWG's terms ask for a link back to RAWG wherever its data is shown (each
// title's source links to its RAWG page).
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Games.
package rawg

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// RAWG provider.
type RAWG struct{}

func (RAWG) Key() string             { return "rawg" }
func (RAWG) Name() string            { return "RAWG" }
func (RAWG) Types() []core.MediaType { return []core.MediaType{core.Game} }
func (RAWG) KeySetting() string      { return "rawg_key" }
func (RAWG) KeyRequired() bool       { return true }

type game struct {
	ID              int     `json:"id"`
	Slug            string  `json:"slug"`
	Name            string  `json:"name"`
	NameOriginal    string  `json:"name_original"`
	Released        string  `json:"released"`
	BackgroundImage string  `json:"background_image"`
	Extra           string  `json:"background_image_additional"`
	Metacritic      int     `json:"metacritic"`
	Rating          float64 `json:"rating"`
	RatingsCount    int     `json:"ratings_count"`
	Playtime        int     `json:"playtime"`
	Description     string  `json:"description_raw"`
	Website         string  `json:"website"`
	Genres          []struct{ Name string }
	Developers      []struct{ Name string }
	Publishers      []struct{ Name string }
	Platforms       []struct {
		Platform struct{ Name string }
	}
	ESRB *struct{ Name string } `json:"esrb_rating"`
}

func key(ctx context.Context) (string, error) {
	k := meta.Setting(ctx, "rawg_key")
	if k == "" {
		return "", errors.New("RAWG needs an API key (Data Providers → My metadata)")
	}
	return k, nil
}

func (RAWG) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	k, err := key(ctx)
	if err != nil {
		return nil, err
	}
	var out struct{ Results []game }
	if err := meta.GetJSON(ctx, "https://api.rawg.io/api/games?page_size=20&search="+meta.Q(q)+"&key="+meta.Q(k), &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, g := range out.Results {
		res = append(res, meta.Result{ID: strconv.Itoa(g.ID), Title: g.Name, Year: core.YearOf(g.Released), Cover: g.BackgroundImage,
			Rating: g.Rating * 20, URL: "https://rawg.io/games/" + g.Slug})
	}
	return res, nil
}

func (RAWG) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	k, err := key(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := strconv.Atoi(id); err != nil {
		return nil, fmt.Errorf("invalid RAWG id %q", id)
	}
	var g game
	if err := meta.GetJSON(ctx, "https://api.rawg.io/api/games/"+id+"?key="+meta.Q(k), &g, nil); err != nil {
		return nil, err
	}
	page := "https://rawg.io/games/" + g.Slug
	md := &core.Media{Type: core.Game, Title: g.Name, Description: g.Description, ReleaseDate: core.NormDate(g.Released),
		BackdropURL: meta.FirstNonEmpty(g.BackgroundImage, g.Extra)}
	if g.NameOriginal != "" && g.NameOriginal != g.Name {
		md.OriginalTitle = g.NameOriginal
	}
	for _, x := range g.Genres {
		md.Genres = append(md.Genres, x.Name)
	}
	for _, x := range append(g.Developers, g.Publishers...) {
		md.Studios = append(md.Studios, x.Name)
	}
	if g.ESRB != nil {
		md.SetAge("ESRB "+g.ESRB.Name, "RAWG", page)
	}
	md.AddID("rawg", id, page)
	for _, f := range []string{"title", "description", "backdrop", "genres", "year", "studios"} {
		md.SetSource(f, "RAWG", page)
	}
	if g.RatingsCount > 0 {
		md.SetRating("RAWG", g.Rating*20, g.RatingsCount, page)
	}
	if g.Metacritic > 0 {
		md.SetRating("Metacritic", float64(g.Metacritic), 0, page)
	}
	return md, nil
}

func init() { meta.Register(&RAWG{}) }
