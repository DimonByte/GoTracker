// Package igdb is the IGDB data provider (Twitch): games, with age ratings,
// platforms and companies. Needs a Twitch client id and secret.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Games, Visual novels.
package igdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ======================= IGDB (Twitch client id + secret) =======================

// IGDB provider (games). Credentials: dev.twitch.tv → Register application.
type IGDB struct{}

func (IGDB) Key() string             { return "igdb" }
func (IGDB) Name() string            { return "IGDB" }
func (IGDB) Types() []core.MediaType { return []core.MediaType{core.Game, core.VN} }
func (IGDB) KeySetting() string      { return "igdb_client_id" }
func (IGDB) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Data Providers → Global metadata.
func (IGDB) ExtraKeys() []string { return []string{"igdb_client_secret"} }

var igdbToken meta.CachedToken

func igdbAuth(ctx context.Context) (map[string]string, error) {
	id, secret := meta.Setting(ctx, "igdb_client_id"), meta.Setting(ctx, "igdb_client_secret")
	if id == "" || secret == "" {
		return nil, meta.ErrNeedsKey
	}
	tok, err := igdbToken.Get(id+secret, func() (string, time.Duration, error) {
		var out struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
		}
		u := "https://id.twitch.tv/oauth2/token?grant_type=client_credentials&client_id=" + url.QueryEscape(id) + "&client_secret=" + url.QueryEscape(secret)
		data, err := meta.Do(ctx, "POST", u, []byte{}, nil)
		if err != nil {
			return "", 0, fmt.Errorf("Twitch login for IGDB failed: %w", err)
		}
		if err := json.Unmarshal(data, &out); err != nil || out.AccessToken == "" {
			return "", 0, errors.New("Twitch did not return an IGDB token — check the client id/secret")
		}
		return out.AccessToken, time.Duration(out.ExpiresIn) * time.Second, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{"Client-ID": id, "Authorization": "Bearer " + tok, "Content-Type": "text/plain"}, nil
}

func igdbQuery(ctx context.Context, endpoint, body string, out any) error {
	h, err := igdbAuth(ctx)
	if err != nil {
		return err
	}
	data, err := meta.Do(ctx, "POST", "https://api.igdb.com/v4/"+endpoint, []byte(body), h)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

type igdbGame struct {
	ID               int     `json:"id"`
	Name             string  `json:"name"`
	Summary          string  `json:"summary"`
	Storyline        string  `json:"storyline"`
	FirstReleaseDate int64   `json:"first_release_date"`
	TotalRating      float64 `json:"total_rating"`
	TotalRatingCount int     `json:"total_rating_count"`
	AggregatedRating float64 `json:"aggregated_rating"`
	URL              string  `json:"url"`
	Cover            *struct {
		ImageID string `json:"image_id"`
	} `json:"cover"`
	Artworks []struct {
		ImageID string `json:"image_id"`
	} `json:"artworks"`
	Screenshots []struct {
		ImageID string `json:"image_id"`
	} `json:"screenshots"`
	Genres []struct{ Name string } `json:"genres"`
	Themes []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"themes"`
	Platforms []struct {
		Name         string `json:"name"`
		Abbreviation string `json:"abbreviation"`
	} `json:"platforms"`
	InvolvedCompanies []struct {
		Developer bool `json:"developer"`
		Publisher bool `json:"publisher"`
		Company   struct {
			Name string `json:"name"`
		} `json:"company"`
	} `json:"involved_companies"`
	AgeRatings []struct {
		Category int `json:"category"` // 1 ESRB, 2 PEGI (legacy fields)
		Rating   int `json:"rating"`
	} `json:"age_ratings"`
	ExternalGames []struct {
		Category int    `json:"category"` // 1 = Steam
		UID      string `json:"uid"`
	} `json:"external_games"`
	DLCs        []struct{ Name string } `json:"dlcs"`
	Expansions  []struct{ Name string } `json:"expansions"`
	GameModes   []struct{ Name string } `json:"game_modes"`
	GameEngines []struct{ Name string } `json:"game_engines"`
}

func names(xs []struct{ Name string }) []string {
	var out []string
	for _, x := range xs {
		if x.Name != "" {
			out = append(out, x.Name)
		}
	}
	return out
}

func igdbImg(id, size string) string {
	if id == "" {
		return ""
	}
	return "https://images.igdb.com/igdb/image/upload/" + size + "/" + id + ".jpg"
}

func (g igdbGame) adult() bool {
	for _, t := range g.Themes {
		if t.ID == 42 { // Erotic
			return true
		}
	}
	return false
}

func igdbEscape(s string) string { return strings.NewReplacer(`"`, ``, `\`, ``).Replace(s) }

func (IGDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	body := `search "` + igdbEscape(q) + `"; fields id,name,first_release_date,cover.image_id,total_rating,summary,platforms.abbreviation,themes; limit 20;`
	if !adult {
		body += ` where themes != (42);`
	}
	var games []igdbGame
	if err := igdbQuery(ctx, "games", body, &games); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, g := range games {
		r := meta.Result{ID: strconv.Itoa(g.ID), Title: g.Name, Description: g.Summary, Rating: g.TotalRating, IsAdult: g.adult(), URL: "https://www.igdb.com/games/" + strconv.Itoa(g.ID)}
		if g.Cover != nil {
			r.Cover = igdbImg(g.Cover.ImageID, "t_cover_big")
		}
		if g.FirstReleaseDate > 0 {
			r.Year = time.Unix(g.FirstReleaseDate, 0).UTC().Year()
		}
		var plats []string
		for _, p := range g.Platforms {
			plats = append(plats, p.Abbreviation)
		}
		r.Format = strings.Join(plats, ", ")
		res = append(res, r)
	}
	return res, nil
}

var esrbEnum = map[int]string{6: "", 7: "All", 8: "E", 9: "E10+", 10: "T", 11: "M", 12: "AO"}
var pegiEnum = map[int]string{1: "3", 2: "7", 3: "12", 4: "16", 5: "18"}

func (IGDB) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	body := `fields name,summary,storyline,first_release_date,cover.image_id,artworks.image_id,screenshots.image_id,genres.name,themes.id,themes.name,
platforms.name,involved_companies.developer,involved_companies.publisher,involved_companies.company.name,total_rating,total_rating_count,aggregated_rating,url,
age_ratings.category,age_ratings.rating,external_games.category,external_games.uid,dlcs.name,expansions.name,game_modes.name,game_engines.name; where id = ` + strconv.Itoa(meta.Atoi(id)) + `;`
	var games []igdbGame
	if err := igdbQuery(ctx, "games", body, &games); err != nil {
		return nil, err
	}
	if len(games) == 0 {
		return nil, fmt.Errorf("IGDB game %s not found", id)
	}
	g := games[0]
	page := meta.FirstNonEmpty(g.URL, "https://www.igdb.com/games/"+id)
	md := &core.Media{Type: t, Title: g.Name, Description: meta.FirstNonEmpty(g.Summary, g.Storyline), IsAdult: g.adult(), Extra: map[string]string{}}
	if g.Storyline != "" && g.Summary != "" {
		md.Extra["background"] = g.Storyline
	}
	if g.Cover != nil {
		md.CoverURL = igdbImg(g.Cover.ImageID, "t_cover_big_2x")
	}
	if len(g.Artworks) > 0 {
		md.BackdropURL = igdbImg(g.Artworks[0].ImageID, "t_1080p")
	} else if len(g.Screenshots) > 0 {
		md.BackdropURL = igdbImg(g.Screenshots[0].ImageID, "t_1080p")
	}
	if g.FirstReleaseDate > 0 {
		md.ReleaseDate = time.Unix(g.FirstReleaseDate, 0).UTC().Format("2006-01-02")
	}
	for _, x := range g.Genres {
		md.Genres = append(md.Genres, x.Name)
	}
	for _, x := range g.Themes {
		md.Tags = append(md.Tags, x.Name)
	}
	for _, p := range g.Platforms {
		md.Platforms = append(md.Platforms, p.Name)
	}
	if v := append(names(g.DLCs), names(g.Expansions)...); len(v) > 0 {
		md.Extra["dlc"] = strings.Join(v, ", ")
	}
	if v := names(g.GameModes); len(v) > 0 {
		md.Extra["modes"] = strings.Join(v, ", ")
	}
	if v := names(g.GameEngines); len(v) > 0 {
		md.Extra["engine"] = strings.Join(v, ", ")
	}
	for _, c := range g.InvolvedCompanies {
		switch {
		case c.Developer:
			md.Studios = append(md.Studios, c.Company.Name)
			md.Creators = append(md.Creators, core.Person{Name: c.Company.Name, Role: "Developer"})
		case c.Publisher:
			md.Staff = append(md.Staff, core.Person{Name: c.Company.Name, Role: "Publisher"})
		}
	}
	for _, a := range g.AgeRatings {
		switch a.Category {
		case 1:
			if v := esrbEnum[a.Rating]; v != "" {
				md.SetAge(v, "ESRB (IGDB)", page)
			}
		case 2:
			if v := pegiEnum[a.Rating]; v != "" {
				md.SetAge(v, "PEGI (IGDB)", page)
			}
		}
	}
	for _, x := range g.ExternalGames {
		if x.Category == 1 && x.UID != "" {
			md.AddID("steam", x.UID, "https://store.steampowered.com/app/"+x.UID+"/")
		}
	}
	md.AddID("igdb", strconv.Itoa(g.ID), page)
	for _, f := range []string{"title", "description", "cover", "backdrop", "genres", "year"} {
		md.SetSource(f, "IGDB", page)
	}
	if b, err := beatTimes(ctx, g.ID); err == nil && b.Any() {
		md.Extra["beat_fast"], md.Extra["beat_main"], md.Extra["beat_full"] = strconv.Itoa(b.Fast), strconv.Itoa(b.Main), strconv.Itoa(b.Full)
	}
	md.SetRating("IGDB", g.TotalRating, g.TotalRatingCount, page)
	return md, nil
}

func init() { meta.Register(&IGDB{}) }

// beatTimes are how long players took to finish a game (IGDB counts seconds).
func beatTimes(ctx context.Context, id int) (core.BeatTimes, error) {
	var out []struct {
		Hastily    int `json:"hastily"`
		Normally   int `json:"normally"`
		Completely int `json:"completely"`
	}
	if err := igdbQuery(ctx, "game_time_to_beats", "fields hastily,normally,completely; where game_id = "+strconv.Itoa(id)+"; limit 1;", &out); err != nil || len(out) == 0 {
		return core.BeatTimes{}, err
	}
	return core.BeatTimes{Fast: out[0].Hastily / 60, Main: out[0].Normally / 60, Full: out[0].Completely / 60, Source: "IGDB"}, nil
}

// TimesToBeat looks a game's times up by its IGDB id, or by its exact title
// when it isn't linked (the year must agree when both are known).
func (p IGDB) TimesToBeat(ctx context.Context, id, title string, year int) (core.BeatTimes, error) {
	if n := meta.Atoi(id); n > 0 {
		return beatTimes(ctx, n)
	}
	res, err := p.Search(ctx, title, core.Game, true)
	if err != nil {
		return core.BeatTimes{}, err
	}
	for _, r := range res {
		if core.NormTitle(r.Title) == core.NormTitle(title) && (year == 0 || r.Year == 0 || r.Year-year <= 1 && year-r.Year <= 1) {
			return beatTimes(ctx, meta.Atoi(r.ID))
		}
	}
	return core.BeatTimes{}, errors.New("no game with exactly this title on IGDB")
}
