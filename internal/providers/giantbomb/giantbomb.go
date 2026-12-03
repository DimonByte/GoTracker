// Package giantbomb is the Giant Bomb data provider: games. Needs a free
// API key.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Games.
package giantbomb

import (
	"context"
	"encoding/json"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"strings"
)

// ======================= Giant Bomb (free API key) =======================

// GiantBomb game database (used by Ryot). Key: giantbomb.com/api.
type GiantBomb struct{}

func (GiantBomb) Key() string             { return "giantbomb" }
func (GiantBomb) Name() string            { return "Giant Bomb" }
func (GiantBomb) Types() []core.MediaType { return []core.MediaType{core.Game} }
func (GiantBomb) KeySetting() string      { return "giantbomb_key" }
func (GiantBomb) KeyRequired() bool       { return true }

type gbGame struct {
	ID          int    `json:"id"`
	GUID        string `json:"guid"`
	Name        string `json:"name"`
	Deck        string `json:"deck"`
	Description string `json:"description"`
	Released    string `json:"original_release_date"`
	ExpYear     int    `json:"expected_release_year"`
	SiteURL     string `json:"site_detail_url"`
	Image       *struct {
		Original string `json:"original_url"`
		Medium   string `json:"medium_url"`
		Super    string `json:"super_url"`
	} `json:"image"`
	Platforms []struct {
		Name string `json:"name"`
	} `json:"platforms"`
	Developers []struct {
		Name string `json:"name"`
	} `json:"developers"`
	Publishers []struct {
		Name string `json:"name"`
	} `json:"publishers"`
	Genres []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Ratings []struct {
		Name string `json:"name"`
	} `json:"original_game_rating"`
}

func gbGet(ctx context.Context, path string, v any) error {
	key := meta.Setting(ctx, "giantbomb_key")
	if key == "" {
		return meta.ErrNeedsKey
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	var wrap struct {
		Error   string          `json:"error"`
		Status  int             `json:"status_code"`
		Results json.RawMessage `json:"results"`
	}
	if err := meta.GetJSON(ctx, "https://www.giantbomb.com/api/"+path+sep+"format=json&api_key="+meta.Q(key), &wrap, nil); err != nil {
		return err
	}
	if wrap.Status != 1 {
		return fmt.Errorf("Giant Bomb: %s", wrap.Error)
	}
	return json.Unmarshal(wrap.Results, v)
}

func (GiantBomb) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var games []gbGame
	if err := gbGet(ctx, "search/?resources=game&limit=20&field_list=id,guid,name,deck,original_release_date,expected_release_year,image,platforms,site_detail_url&query="+meta.Q(q), &games); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, g := range games {
		r := meta.Result{ID: g.GUID, Title: g.Name, Description: g.Deck, Year: core.YearOf(g.Released), URL: g.SiteURL}
		if r.Year == 0 {
			r.Year = g.ExpYear
		}
		if g.Image != nil {
			r.Cover = g.Image.Medium
		}
		if len(g.Platforms) > 0 {
			r.Format = g.Platforms[0].Name
		}
		res = append(res, r)
	}
	return res, nil
}

func (GiantBomb) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	if !strings.Contains(id, "-") {
		id = "3030-" + id
	}
	var g gbGame
	if err := gbGet(ctx, "game/"+url.PathEscape(id)+"/", &g); err != nil {
		return nil, err
	}
	desc := g.Deck
	if d := meta.CleanText(g.Description); len(d) > len(desc) {
		desc = d
	}
	md := &core.Media{Type: core.Game, Title: g.Name, Description: desc, ReleaseDate: core.NormDate(g.Released), Year: core.YearOf(g.Released)}
	if g.Image != nil {
		md.CoverURL = g.Image.Original
		md.BackdropURL = g.Image.Super
	}
	for _, p := range g.Platforms {
		md.Platforms = append(md.Platforms, p.Name)
	}
	for _, d := range g.Developers {
		md.Studios = append(md.Studios, d.Name)
	}
	for _, p := range g.Publishers {
		md.Creators = append(md.Creators, core.Person{Name: p.Name, Role: "Publisher"})
	}
	for _, x := range g.Genres {
		md.Genres = append(md.Genres, x.Name)
	}
	for _, r := range g.Ratings {
		if strings.HasPrefix(r.Name, "ESRB:") || strings.HasPrefix(r.Name, "PEGI:") {
			md.SetAge(strings.TrimSpace(strings.SplitN(r.Name, ":", 2)[1]), "Giant Bomb", g.SiteURL)
			break
		}
	}
	md.AddID("giantbomb", g.GUID, g.SiteURL)
	for _, f := range []string{"title", "description", "cover", "release_date", "genres", "platforms"} {
		md.SetSource(f, "Giant Bomb", g.SiteURL)
	}
	return md, nil
}

func init() { meta.Register(&GiantBomb{}) }
