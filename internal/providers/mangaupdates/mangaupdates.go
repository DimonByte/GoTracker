// Package mangaupdates is the MangaUpdates data provider (Baka-Updates):
// manga, manhwa, manhua and comics. No key needed.
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Manga, Comics.
package mangaupdates

import (
	"context"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"strconv"
)

// ======================= MangaUpdates (no key) =======================

// MangaUpdates provider (manga, manhwa, manhua, comics).
type MangaUpdates struct{}

func (MangaUpdates) Key() string             { return "mangaupdates" }
func (MangaUpdates) Name() string            { return "MangaUpdates" }
func (MangaUpdates) Types() []core.MediaType { return []core.MediaType{core.Manga, core.Comic} }
func (MangaUpdates) KeySetting() string      { return "" }
func (MangaUpdates) KeyRequired() bool       { return false }

type muSeries struct {
	SeriesID    int64  `json:"series_id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Image       struct {
		URL struct {
			Original string `json:"original"`
			Thumb    string `json:"thumb"`
		} `json:"url"`
	} `json:"image"`
	Type           string  `json:"type"`
	Year           string  `json:"year"`
	BayesianRating float64 `json:"bayesian_rating"`
	RatingVotes    int     `json:"rating_votes"`
	Genres         []struct {
		Genre string `json:"genre"`
	} `json:"genres"`
	Associated []struct {
		Title string `json:"title"`
	} `json:"associated"`
	Authors []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"authors"`
	Publishers []struct {
		PublisherName string `json:"publisher_name"`
		Type          string `json:"type"`
	} `json:"publishers"`
	LatestChapter int    `json:"latest_chapter"`
	Completed     bool   `json:"completed"`
	Status        string `json:"status"`
}

func (s muSeries) adult() bool {
	for _, g := range s.Genres {
		switch g.Genre {
		case "Hentai", "Adult", "Smut":
			return true
		}
	}
	return false
}

func (MangaUpdates) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Results []struct {
			Record muSeries `json:"record"`
		} `json:"results"`
	}
	body := map[string]any{"search": q, "perpage": 20}
	if !adult {
		body["exclude_genre"] = []string{"Hentai", "Adult", "Smut"}
	}
	if err := meta.PostJSON(ctx, "https://api.mangaupdates.com/v1/series/search", body, &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, r := range out.Results {
		s := r.Record
		res = append(res, meta.Result{ID: strconv.FormatInt(s.SeriesID, 10), Title: s.Title, Year: meta.Atoi(s.Year), Cover: meta.FirstNonEmpty(s.Image.URL.Original, s.Image.URL.Thumb),
			Description: meta.CleanText(s.Description), Rating: s.BayesianRating * 10, Format: s.Type, IsAdult: s.adult(), URL: s.URL})
	}
	return res, nil
}

func (MangaUpdates) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var s muSeries
	if err := meta.GetJSON(ctx, "https://api.mangaupdates.com/v1/series/"+url.PathEscape(id), &s, nil); err != nil {
		return nil, err
	}
	md := &core.Media{Type: t, Title: s.Title, Description: s.Description, CoverURL: s.Image.URL.Original, Year: meta.Atoi(s.Year), Format: s.Type,
		TotalUnits: s.LatestChapter, IsAdult: s.adult()}
	if !s.Completed {
		md.AirStatus = "Releasing"
	} else {
		md.AirStatus = "Finished"
	}
	for _, a := range s.Associated {
		if len(md.AltTitles) < 8 {
			md.AltTitles = append(md.AltTitles, a.Title)
		}
	}
	for _, g := range s.Genres {
		md.Genres = append(md.Genres, g.Genre)
	}
	for _, a := range s.Authors {
		md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: a.Type})
	}
	for _, p := range s.Publishers {
		if p.Type == "Original" && len(md.Studios) < 2 {
			md.Studios = append(md.Studios, p.PublisherName)
		}
	}
	if md.IsAdult {
		md.SetAge("18+", "MangaUpdates", s.URL)
	}
	md.AddID("mangaupdates", id, s.URL)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		md.SetSource(f, "MangaUpdates", s.URL)
	}
	md.SetRating("MangaUpdates", s.BayesianRating*10, s.RatingVotes, s.URL)
	return md, nil
}

func init() { meta.Register(&MangaUpdates{}) }
