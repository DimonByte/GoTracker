// Package jikan is the Jikan data provider: MyAnimeList's anime and manga
// data without a MyAnimeList account or app key (api.jikan.moe, a free,
// unofficial API that reads MyAnimeList's public pages).
//
// When api.jikan.moe can't be reached or fails, the same request goes to
// Tenrai (api.tenrai.org/v1), a separate free API that serves the same
// MyAnimeList catalogue in Jikan's v4 format from its own copy (no request
// reaches MyAnimeList). Its terms allow metadata plugins without a key, at
// up to 4 requests a second and 120 a minute per address; GoTracker asks
// once a second at most and backs off a minute after "too many requests".
//
// It is off until an admin turns it on (with a warning first). GoTracker
// keeps under Jikan's limits of 3 requests a second and 60 a minute by
// asking at most once a second (meta/client.go), and leaves it alone for a
// minute after a "too many requests" answer.
//
// Capabilities: metadata (search + details), no API key, no sign-in, unofficial.
// Libraries: Anime, Manga.
package jikan

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Jikan provider.
type Jikan struct{}

func (Jikan) Key() string             { return "jikan" }
func (Jikan) Name() string            { return "Jikan (MyAnimeList)" }
func (Jikan) Types() []core.MediaType { return []core.MediaType{core.Anime, core.Manga} }
func (Jikan) KeySetting() string      { return "" }
func (Jikan) KeyRequired() bool       { return false }
func (Jikan) Caps() meta.Caps         { return meta.Caps{Metadata: true, KeyFree: true, Scrape: true} }

// DefaultOff: an unofficial source, so an admin chooses to use it.
func (Jikan) DefaultOff() bool { return true }

// Notice is shown next to Jikan, and asked before an admin turns it on.
// i18n: text
func (Jikan) Notice() string {
	return "Unofficial: Jikan isn't run by MyAnimeList; it reads MyAnimeList's public pages. When Jikan is down, GoTracker asks Tenrai (tenrai.org), another free, unofficial API with the same MyAnimeList data. GoTracker asks each at most once a second (well within their limits) and only when you search, add or refresh, and MyAnimeList's terms apply to the data. Use it as a spare for when AniList is down; the official MyAnimeList source (with a free client ID) is preferred."
}

type named struct {
	Name string `json:"name"`
}

type item struct {
	MalID         int    `json:"mal_id"`
	URL           string `json:"url"`
	Title         string `json:"title"`
	TitleEnglish  string `json:"title_english"`
	TitleJapanese string `json:"title_japanese"`
	TitleSynonyms []string
	Type          string  `json:"type"`
	Episodes      int     `json:"episodes"`
	Chapters      int     `json:"chapters"`
	Volumes       int     `json:"volumes"`
	Status        string  `json:"status"`
	Score         float64 `json:"score"`
	ScoredBy      int     `json:"scored_by"`
	Synopsis      string  `json:"synopsis"`
	Rating        string  `json:"rating"`
	Duration      string  `json:"duration"`
	Images        struct {
		Jpg struct {
			LargeImageURL string `json:"large_image_url"`
			ImageURL      string `json:"image_url"`
		} `json:"jpg"`
	} `json:"images"`
	Aired struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"aired"`
	Published struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"published"`
	Genres  []named `json:"genres"`
	Themes  []named `json:"themes"`
	Studios []named `json:"studios"`
	Authors []named `json:"authors"`
	Trailer struct {
		YoutubeID string `json:"youtube_id"`
	} `json:"trailer"`
}

// sources: Jikan first, then Tenrai with the same paths and answers.
var sources = []struct{ base, name string }{
	{"https://api.jikan.moe/v4", "Jikan"},
	{"https://api.tenrai.org/v1", "Tenrai"},
}

// Jikan gets this long to answer, then is left alone for a few minutes.
var firstWait = 15 * time.Second // (shorter in a test)

var restUntil atomic.Int64

// fetch gets path (e.g. "/anime/52991/full") from Jikan, or from Tenrai
// when Jikan is down or failing. A "not found" or a bad request is an
// answer, not an outage, so it isn't asked again elsewhere. The name of the
// service that answered is returned for the field sources.
func fetch(ctx context.Context, path string, out any) (string, error) {
	var first error
	for i, s := range sources {
		if i == 0 && time.Now().UnixNano() < restUntil.Load() {
			continue
		}
		one, cancel := ctx, context.CancelFunc(func() {})
		if i == 0 { // hanging counts as down: leave time for the other one
			one, cancel = context.WithTimeout(ctx, firstWait)
		}
		err := meta.GetJSON(one, s.base+path, out, nil)
		hung := one.Err() != nil && ctx.Err() == nil
		cancel()
		if err == nil {
			return s.name, nil
		}
		if hung {
			restUntil.Store(time.Now().Add(5 * time.Minute).UnixNano())
		}
		if ctx.Err() != nil {
			return "", err
		}
		var he *meta.HTTPError
		if errors.As(err, &he) && he.Status >= 400 && he.Status < 500 && he.Status != 429 {
			return "", err
		}
		if first == nil {
			first = err
		}
	}
	return "", first
}

func (it item) start() string { return meta.FirstNonEmpty(it.Aired.From, it.Published.From) }

func (Jikan) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	kind := meta.JikanKind(t)
	u := fmt.Sprintf("/%s?limit=20&q=%s", kind, meta.Q(q))
	if !adult {
		u += "&sfw=true"
	}
	var out struct{ Data []item }
	if _, err := fetch(ctx, u, &out); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, it := range out.Data {
		res = append(res, meta.Result{ID: strconv.Itoa(it.MalID), Title: meta.FirstNonEmpty(it.TitleEnglish, it.Title), AltTitle: meta.FirstNonEmpty(it.Title, it.TitleJapanese),
			Year: core.YearOf(it.start()), Cover: meta.FirstNonEmpty(it.Images.Jpg.LargeImageURL, it.Images.Jpg.ImageURL), Description: it.Synopsis,
			Rating: it.Score * 10, Format: it.Type, Units: it.Episodes + it.Chapters, IsAdult: it.Rating == "Rx - Hentai", URL: it.URL})
	}
	return res, nil
}

func (Jikan) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	kind := meta.JikanKind(t)
	if _, err := strconv.Atoi(id); err != nil {
		return nil, fmt.Errorf("invalid MyAnimeList id %q", id)
	}
	var out struct{ Data item }
	via, err := fetch(ctx, fmt.Sprintf("/%s/%s/full", kind, id), &out)
	if err != nil {
		return nil, err
	}
	it := out.Data
	md := &core.Media{Type: t, Title: meta.FirstNonEmpty(it.TitleEnglish, it.Title), OriginalTitle: it.TitleJapanese, Description: meta.CleanText(it.Synopsis),
		ReleaseDate: core.NormDate(it.start()), EndDate: core.NormDate(meta.FirstNonEmpty(it.Aired.To, it.Published.To)), Format: it.Type,
		IsAdult: it.Rating == "Rx - Hentai", AirStatus: it.Status, CoverURL: meta.FirstNonEmpty(it.Images.Jpg.LargeImageURL, it.Images.Jpg.ImageURL)}
	if it.Title != md.Title {
		md.AltTitles = append(md.AltTitles, it.Title)
	}
	md.AltTitles = append(md.AltTitles, it.TitleSynonyms...)
	if t == core.Anime {
		md.TotalUnits = it.Episodes
		md.Runtime = meta.ParseRuntime(it.Duration)
	} else {
		md.TotalUnits, md.Volumes = it.Chapters, it.Volumes
	}
	for _, g := range append(it.Genres, it.Themes...) {
		md.Genres = append(md.Genres, g.Name)
	}
	for _, s := range it.Studios {
		md.Studios = append(md.Studios, s.Name)
	}
	for _, a := range it.Authors {
		md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: "Author"})
	}
	md.SetAge(it.Rating, "MyAnimeList", it.URL)
	if v := meta.YouTubeEmbed(it.Trailer.YoutubeID); v != "" {
		md.Extra = map[string]string{"trailer": v}
	}
	md.AddID("mal", id, it.URL)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total", "runtime", "studios"} {
		md.SetSource(f, "MyAnimeList ("+via+")", it.URL)
	}
	if it.Score > 0 {
		md.SetRating("MyAnimeList", it.Score*10, it.ScoredBy, it.URL)
	}
	return md, nil
}

func init() { meta.Register(&Jikan{}) }
