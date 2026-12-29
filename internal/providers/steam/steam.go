// Package steam is the Steam store data provider: PC games, with prices,
// reviews and screenshots. No key needed. (Importing your Steam library is in
// internal/APIs.)
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Games, Visual novels.
package steam

import (
	"context"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strconv"
	"strings"
)

// ======================= Steam store (no key) =======================

// Steam provider.
type Steam struct{}

func (Steam) Key() string             { return "steam" }
func (Steam) Name() string            { return "Steam" }
func (Steam) Types() []core.MediaType { return []core.MediaType{core.Game, core.VN} }
func (Steam) KeySetting() string      { return "" }
func (Steam) KeyRequired() bool       { return false }

// Notice explains the terms situation in Data Providers → Global metadata.
// i18n: text
func (Steam) Notice() string {
	return "Search and details use the Steam store's public JSON endpoints. Valve doesn't document them but tolerates light use; Playnite, Lutris and many other game trackers use the same endpoints. Library sync uses the official Steam Web API."
}

func steamCover(id string) string {
	return "https://cdn.cloudflare.steamstatic.com/steam/apps/" + id + "/library_600x900_2x.jpg"
}

func (Steam) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Items []struct {
			ID        int    `json:"id"`
			Name      string `json:"name"`
			TinyImage string `json:"tiny_image"`
			Metascore string `json:"metascore"`
			Type      string `json:"type"`
		} `json:"items"`
	}
	if err := meta.GetJSON(ctx, "https://store.steampowered.com/api/storesearch/?l=english&cc=US&term="+meta.Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, it := range out.Items {
		id := strconv.Itoa(it.ID)
		res = append(res, meta.Result{ID: id, Title: it.Name, Cover: "https://cdn.cloudflare.steamstatic.com/steam/apps/" + id + "/library_600x900.jpg",
			Rating: float64(meta.Atoi(it.Metascore)), URL: "https://store.steampowered.com/app/" + id + "/"})
	}
	return res, nil
}

func (Steam) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Name             string          `json:"name"`
			Type             string          `json:"type"`
			RequiredAge      any             `json:"required_age"`
			ShortDescription string          `json:"short_description"`
			AboutTheGame     string          `json:"about_the_game"`
			HeaderImage      string          `json:"header_image"`
			Background       string          `json:"background"`
			BackgroundRaw    string          `json:"background_raw"`
			Website          string          `json:"website"`
			Developers       []string        `json:"developers"`
			Publishers       []string        `json:"publishers"`
			Platforms        map[string]bool `json:"platforms"`
			Metacritic       *struct {
				Score int    `json:"score"`
				URL   string `json:"url"`
			} `json:"metacritic"`
			Genres []struct {
				Description string `json:"description"`
			} `json:"genres"`
			Categories []struct {
				Description string `json:"description"`
			} `json:"categories"`
			ReleaseDate struct {
				ComingSoon bool   `json:"coming_soon"`
				Date       string `json:"date"`
			} `json:"release_date"`
			ContentDescriptors struct {
				IDs []int `json:"ids"`
			} `json:"content_descriptors"`
			Ratings map[string]struct {
				Rating string `json:"rating"`
			} `json:"ratings"`
			Screenshots []struct {
				PathFull string `json:"path_full"`
			} `json:"screenshots"`
		} `json:"data"`
	}
	if err := meta.GetJSON(ctx, "https://store.steampowered.com/api/appdetails?l="+meta.SteamLang(ctx)+"&cc="+meta.Region(ctx)+"&appids="+meta.Q(id), &out, nil); err != nil {
		return nil, err
	}
	r, ok := out[id]
	if !ok || !r.Success {
		return nil, fmt.Errorf("steam app %s not found", id)
	}
	d := r.Data
	page := "https://store.steampowered.com/app/" + id + "/"
	md := &core.Media{Type: t, Title: d.Name, Description: meta.FirstNonEmpty(d.AboutTheGame, d.ShortDescription), CoverURL: steamCover(id),
		BackdropURL: meta.FirstNonEmpty(d.BackgroundRaw, d.Background), ReleaseDate: core.NormDate(d.ReleaseDate.Date), Format: d.Type,
		Extra: map[string]string{"cover_fallback": d.HeaderImage, "short_description": d.ShortDescription}}
	if len(d.Screenshots) > 0 && md.BackdropURL == "" {
		md.BackdropURL = d.Screenshots[0].PathFull
	}
	if d.ReleaseDate.ComingSoon {
		md.AirStatus = "Not yet released"
	}
	if d.Website != "" {
		md.Extra["homepage"] = d.Website
	}
	md.Year = core.YearOf(md.ReleaseDate)
	if md.Year == 0 {
		// e.g. "Q1 2025"
		if f := strings.Fields(d.ReleaseDate.Date); len(f) > 0 {
			md.Year = meta.Atoi(f[len(f)-1])
		}
	}
	for _, g := range d.Genres {
		md.Genres = append(md.Genres, g.Description)
	}
	for _, c := range d.Categories {
		if len(md.Tags) < 8 {
			md.Tags = append(md.Tags, c.Description)
		}
	}
	md.Studios = append(md.Studios, d.Developers...)
	for _, dv := range d.Developers {
		md.Creators = append(md.Creators, core.Person{Name: dv, Role: "Developer"})
	}
	for _, p := range d.Publishers {
		md.Staff = append(md.Staff, core.Person{Name: p, Role: "Publisher"})
	}
	for k, v := range d.Platforms {
		if v {
			md.Platforms = append(md.Platforms, map[string]string{"windows": "Windows", "mac": "macOS", "linux": "Linux / Steam Deck"}[k])
		}
	}
	for _, cd := range d.ContentDescriptors.IDs {
		if cd == 3 || cd == 4 { // adult only sexual content / frequent nudity
			md.IsAdult = true
		}
	}
	// the rating board of your region first, then the common ones
	boards := []string{"esrb", "pegi", "usk", "oflc", "cero", "dejus", "kgrb", "csrr"}
	if b := map[string]string{"GB": "pegi", "DE": "usk", "AT": "usk", "AU": "oflc", "NZ": "oflc", "JP": "cero", "BR": "dejus", "KR": "kgrb", "TW": "csrr"}[meta.Region(ctx)]; b != "" {
		boards = append([]string{b}, boards...)
	} else if meta.Region(ctx) != "US" && meta.Region(ctx) != "CA" && meta.Region(ctx) != "MX" {
		boards = append([]string{"pegi"}, boards...) // the rest of Europe and most other places
	}
	for _, b := range boards {
		if r, ok := d.Ratings[b]; ok && r.Rating != "" && r.Rating != "rp" {
			md.SetAge(strings.ToUpper(r.Rating), strings.ToUpper(b)+" (Steam)", page)
			break
		}
	}
	switch v := d.RequiredAge.(type) {
	case float64:
		if v > 0 && md.AgeRating == "" {
			md.SetAge(fmt.Sprint(int(v)), "Steam", page)
		}
	case string:
		if v != "" && v != "0" && md.AgeRating == "" {
			md.SetAge(v, "Steam", page)
		}
	}
	md.AddID("steam", id, page)
	for _, f := range []string{"title", "description", "cover", "backdrop", "genres", "year"} {
		md.SetSource(f, "Steam", page)
	}
	// user review score (no key)
	var rv struct {
		QuerySummary struct {
			TotalPositive   int    `json:"total_positive"`
			TotalReviews    int    `json:"total_reviews"`
			ReviewScoreDesc string `json:"review_score_desc"`
		} `json:"query_summary"`
	}
	if meta.GetJSON(ctx, "https://store.steampowered.com/appreviews/"+meta.Q(id)+"?json=1&language=all&purchase_type=all&num_per_page=0", &rv, nil) == nil && rv.QuerySummary.TotalReviews > 0 {
		md.SetRating("Steam", float64(rv.QuerySummary.TotalPositive)*100/float64(rv.QuerySummary.TotalReviews), rv.QuerySummary.TotalReviews, page+"#app_reviews_hash")
		md.Extra["steam_reviews"] = rv.QuerySummary.ReviewScoreDesc
	}
	if d.Metacritic != nil && d.Metacritic.Score > 0 {
		md.SetRating("Metacritic", float64(d.Metacritic.Score), 0, d.Metacritic.URL)
	}
	return md, nil
}

func init() { meta.Register(&Steam{}) }
