// Package steamgriddb is the SteamGridDB provider: community-made covers,
// backgrounds and logos for games. Needs a free API key (steamgriddb.com →
// Preferences → API). Pictures belong to the people who made them; each
// links back to SteamGridDB.
//
// Capabilities: pictures (search + details), API key, no sign-in.
// Libraries: Games, Visual Novels, Game Mods.
package steamgriddb

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

type SteamGridDB struct{}

func (SteamGridDB) Key() string        { return "steamgriddb" }
func (SteamGridDB) Name() string       { return "SteamGridDB" }
func (SteamGridDB) KeySetting() string { return "steamgriddb_api_key" }
func (SteamGridDB) KeyRequired() bool  { return true }
func (SteamGridDB) Types() []core.MediaType {
	return []core.MediaType{core.Game, core.VN, core.Mod}
}

const base = "https://www.steamgriddb.com/api/v2"

func auth(ctx context.Context) map[string]string {
	return map[string]string{"Authorization": "Bearer " + meta.Setting(ctx, "steamgriddb_api_key")}
}

type img struct {
	URL   string `json:"url"`
	Thumb string `json:"thumb"`
}

func images(ctx context.Context, kind, id, extra string) []img {
	var out struct {
		Success bool  `json:"success"`
		Data    []img `json:"data"`
	}
	if meta.GetJSON(ctx, fmt.Sprintf("%s/%s/game/%s%s", base, kind, meta.Q(id), extra), &out, auth(ctx)) != nil {
		return nil
	}
	return out.Data
}

func (SteamGridDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Data []struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			ReleaseDate int64  `json:"release_date"`
		} `json:"data"`
	}
	if err := meta.GetJSON(ctx, base+"/search/autocomplete/"+meta.Q(q), &out, auth(ctx)); err != nil {
		return nil, err
	}
	var res []meta.Result
	for i, g := range out.Data {
		r := meta.Result{ID: strconv.Itoa(g.ID), Title: g.Name, URL: "https://www.steamgriddb.com/game/" + strconv.Itoa(g.ID)}
		if g.ReleaseDate > 0 {
			r.Year = time.Unix(g.ReleaseDate, 0).UTC().Year()
		}
		if i < 6 { // a cover for the first few
			if gs := images(ctx, "grids", r.ID, "?dimensions=600x900&types=static&limit=1"); len(gs) > 0 {
				r.Cover = meta.FirstNonEmpty(gs[0].Thumb, gs[0].URL)
			}
		}
		res = append(res, r)
	}
	return res, nil
}

func (SteamGridDB) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct {
		Success bool `json:"success"`
		Data    struct {
			ID          int    `json:"id"`
			Name        string `json:"name"`
			ReleaseDate int64  `json:"release_date"`
		} `json:"data"`
	}
	if err := meta.GetJSON(ctx, base+"/games/id/"+meta.Q(id), &out, auth(ctx)); err != nil {
		return nil, err
	}
	link := "https://www.steamgriddb.com/game/" + id
	if t == "" {
		t = core.Game
	}
	md := &core.Media{Type: t, Title: out.Data.Name, Extra: map[string]string{}}
	if out.Data.ReleaseDate > 0 {
		md.Year = time.Unix(out.Data.ReleaseDate, 0).UTC().Year()
	}
	if gs := images(ctx, "grids", id, "?dimensions=600x900,342x482,660x930&types=static"); len(gs) > 0 {
		md.CoverURL = gs[0].URL
		md.SetSource("cover", "SteamGridDB", link)
	}
	if hs := images(ctx, "heroes", id, "?types=static"); len(hs) > 0 {
		md.BackdropURL = hs[0].URL
		md.SetSource("backdrop", "SteamGridDB", link)
	}
	if ls := images(ctx, "logos", id, "?types=static"); len(ls) > 0 {
		md.Extra["logo"] = ls[0].URL
	}
	md.AddID("steamgriddb", id, link)
	md.SetSource("title", "SteamGridDB", link)
	return md, nil
}

func init() { meta.Register(&SteamGridDB{}) }
