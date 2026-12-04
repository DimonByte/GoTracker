// Package kitsu is the Kitsu data provider: anime and manga. No key needed;
// your Kitsu list can be imported (Data → Sync).
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Anime, Manga.
package kitsu

import (
	"context"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strconv"
)

// ======================= Kitsu (no key) =======================

// Kitsu provider.
type Kitsu struct{}

func (Kitsu) Key() string             { return "kitsu" }
func (Kitsu) Name() string            { return "Kitsu" }
func (Kitsu) Types() []core.MediaType { return []core.MediaType{core.Anime, core.Manga} }
func (Kitsu) KeySetting() string      { return "" }
func (Kitsu) KeyRequired() bool       { return false }

type kitsuItem struct {
	ID         string `json:"id"`
	Attributes struct {
		Slug              string                                    `json:"slug"`
		Synopsis          string                                    `json:"synopsis"`
		CanonicalTitle    string                                    `json:"canonicalTitle"`
		Titles            map[string]string                         `json:"titles"`
		AbbreviatedTitles []string                                  `json:"abbreviatedTitles"`
		AverageRating     string                                    `json:"averageRating"`
		UserCount         int                                       `json:"userCount"`
		StartDate         string                                    `json:"startDate"`
		EndDate           string                                    `json:"endDate"`
		Subtype           string                                    `json:"subtype"`
		Status            string                                    `json:"status"`
		PosterImage       *struct{ Large, Original, Medium string } `json:"posterImage"`
		CoverImage        *struct{ Large, Original string }         `json:"coverImage"`
		EpisodeCount      int                                       `json:"episodeCount"`
		EpisodeLength     int                                       `json:"episodeLength"`
		ChapterCount      int                                       `json:"chapterCount"`
		VolumeCount       int                                       `json:"volumeCount"`
		NSFW              bool                                      `json:"nsfw"`
		AgeRating         string                                    `json:"ageRating"`
		YoutubeVideoID    string                                    `json:"youtubeVideoId"`
	} `json:"attributes"`
}

func (Kitsu) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	kind := meta.JikanKind(t)
	var out struct{ Data []kitsuItem }
	if err := meta.GetJSON(ctx, fmt.Sprintf("https://kitsu.io/api/edge/%s?filter[text]=%s&page[limit]=20", kind, meta.Q(q)), &out, map[string]string{"Accept": "application/vnd.api+json"}); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, it := range out.Data {
		a := it.Attributes
		r := meta.Result{ID: it.ID, Title: meta.FirstNonEmpty(a.Titles["en"], a.Titles["en_jp"], a.CanonicalTitle), AltTitle: meta.FirstNonEmpty(a.Titles["en_jp"], a.Titles["ja_jp"]),
			Year: core.YearOf(a.StartDate), Description: a.Synopsis, Format: a.Subtype, Units: a.EpisodeCount + a.ChapterCount, IsAdult: a.NSFW,
			URL: fmt.Sprintf("https://kitsu.app/%s/%s", kind, a.Slug)}
		if a.PosterImage != nil {
			r.Cover = meta.FirstNonEmpty(a.PosterImage.Large, a.PosterImage.Original)
		}
		if f, err := strconv.ParseFloat(a.AverageRating, 64); err == nil {
			r.Rating = f
		}
		res = append(res, r)
	}
	return res, nil
}

func (Kitsu) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	kind := meta.JikanKind(t)
	var out struct {
		Data     kitsuItem `json:"data"`
		Included []struct {
			Type       string `json:"type"`
			Attributes struct {
				Name  string `json:"name"`
				Title string `json:"title"`
				Slug  string `json:"slug"`
			} `json:"attributes"`
		} `json:"included"`
	}
	if err := meta.GetJSON(ctx, fmt.Sprintf("https://kitsu.io/api/edge/%s/%s?include=categories", kind, meta.Q(id)), &out, map[string]string{"Accept": "application/vnd.api+json"}); err != nil {
		return nil, err
	}
	a := out.Data.Attributes
	url := fmt.Sprintf("https://kitsu.app/%s/%s", kind, a.Slug)
	md := &core.Media{Type: t, Title: meta.FirstNonEmpty(a.Titles["en"], a.Titles["en_jp"], a.CanonicalTitle), OriginalTitle: a.Titles["ja_jp"], Description: a.Synopsis,
		ReleaseDate: core.NormDate(a.StartDate), EndDate: core.NormDate(a.EndDate), Format: a.Subtype, IsAdult: a.NSFW, AltTitles: a.AbbreviatedTitles,
		AirStatus: map[string]string{"current": "Releasing", "finished": "Finished", "upcoming": "Not yet released"}[a.Status]}
	if a.PosterImage != nil {
		md.CoverURL = meta.FirstNonEmpty(a.PosterImage.Original, a.PosterImage.Large)
	}
	if a.CoverImage != nil {
		md.BackdropURL = meta.FirstNonEmpty(a.CoverImage.Original, a.CoverImage.Large)
	}
	if t == core.Anime {
		md.TotalUnits, md.Runtime = a.EpisodeCount, a.EpisodeLength
	} else {
		md.TotalUnits, md.Volumes = a.ChapterCount, a.VolumeCount
	}
	for _, inc := range out.Included {
		if inc.Type == "categories" && len(md.Genres) < 12 {
			md.Genres = append(md.Genres, inc.Attributes.Title)
		}
	}
	md.SetAge(a.AgeRating, "Kitsu", url)
	if v := meta.YouTubeEmbed(a.YoutubeVideoID); v != "" {
		if md.Extra == nil {
			md.Extra = map[string]string{}
		}
		md.Extra["trailer"] = v
	}
	md.AddID("kitsu", out.Data.ID, url)
	for _, f := range []string{"title", "description", "cover", "backdrop", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "Kitsu", url)
	}
	if f, err := strconv.ParseFloat(a.AverageRating, 64); err == nil {
		md.SetRating("Kitsu", f, a.UserCount, url)
	}
	return md, nil
}

func init() { meta.Register(&Kitsu{}) }
