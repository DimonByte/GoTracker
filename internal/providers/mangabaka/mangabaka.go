// Package mangabaka is the MangaBaka data provider: a free manga, manhwa and
// manhua database that merges AniList, MyAnimeList, MangaDex, MangaUpdates and
// others into one record per series. No key needed.
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Manga, Comics.
package mangabaka

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

const (
	api  = "https://api.mangabaka.org/v1"
	site = "https://mangabaka.org/"
)

func init() { meta.Register(&Provider{}) }

// Provider implements meta.Provider.
type Provider struct{}

func (Provider) Key() string             { return "mangabaka" }
func (Provider) Name() string            { return "MangaBaka" }
func (Provider) Types() []core.MediaType { return []core.MediaType{core.Manga, core.Comic} }
func (Provider) KeySetting() string      { return "" }
func (Provider) KeyRequired() bool       { return false }
func (Provider) Caps() meta.Caps         { return meta.Caps{KeyFree: true} }

// series is the part of a MangaBaka series record GoTracker uses. Fields the
// API may send as a number or a string are decoded loosely.
type series struct {
	ID             json.Number     `json:"id"`
	Title          string          `json:"title"`
	NativeTitle    string          `json:"native_title"`
	RomanizedTitle string          `json:"romanized_title"`
	Description    string          `json:"description"`
	Year           json.Number     `json:"year"`
	Status         string          `json:"status"`
	Type           string          `json:"type"`
	ContentRating  string          `json:"content_rating"`
	Cover          json.RawMessage `json:"cover"`
	Genres         []string        `json:"genres"`
	Tags           []string        `json:"tags"`
	Authors        []string        `json:"authors"`
	Artists        []string        `json:"artists"`
	Publishers     json.RawMessage `json:"publishers"`
	TotalChapters  any             `json:"total_chapters"`
	FinalVolume    any             `json:"final_volume"`
	Rating         any             `json:"rating"`
	Source         map[string]struct {
		ID     any `json:"id"`
		Rating any `json:"rating"`
	} `json:"source"`
}

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		var f float64
		_, _ = fmt.Sscan(x, &f)
		return f
	}
	return 0
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return fmt.Sprintf("%.0f", x)
	}
	return ""
}

// cover finds the best image URL in the cover object, whatever its layout
// ({"raw":{"url":…}}, {"x350":{"x2":…}}, or a plain string).
func (s series) cover() string {
	var plain string
	if json.Unmarshal(s.Cover, &plain) == nil {
		return plain
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(s.Cover, &m) != nil {
		return ""
	}
	for _, k := range []string{"x350", "x250", "raw", "x150"} {
		var v map[string]any
		if json.Unmarshal(m[k], &v) != nil {
			continue
		}
		for _, f := range []string{"x2", "url", "x1", "x3"} {
			if u, _ := v[f].(string); strings.HasPrefix(u, "http") {
				return u
			}
		}
	}
	return ""
}

func (s series) url() string { return site + s.ID.String() }

func (s series) adult() bool {
	return s.ContentRating == "erotica" || s.ContentRating == "pornographic"
}

func (s series) year() int { n, _ := s.Year.Int64(); return int(n) }

func (Provider) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct{ Data []series }
	if err := meta.GetJSON(ctx, api+"/series/search?limit=20&q="+meta.Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, s := range out.Data {
		if s.adult() && !adult {
			continue
		}
		res = append(res, meta.Result{ID: s.ID.String(), Title: meta.FirstNonEmpty(s.Title, s.RomanizedTitle), AltTitle: s.NativeTitle, Year: s.year(),
			Cover: s.cover(), Description: s.Description, IsAdult: s.adult(), URL: s.url(), Format: s.Type, Units: int(num(s.TotalChapters)),
			Rating: num(s.Rating), Creator: strings.Join(s.Authors, ", ")})
	}
	return res, nil
}

func (Provider) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct{ Data series }
	if err := meta.GetJSON(ctx, api+"/series/"+meta.Q(id), &out, nil); err != nil {
		return nil, err
	}
	s := out.Data
	if s.ID.String() == "" {
		return nil, fmt.Errorf("MangaBaka has no series %s", id)
	}
	u := s.url()
	m := &core.Media{Type: t, Title: meta.FirstNonEmpty(s.Title, s.RomanizedTitle), OriginalTitle: s.NativeTitle, Description: meta.CleanText(s.Description),
		Year: s.year(), CoverURL: s.cover(), IsAdult: s.adult(), Genres: s.Genres, Tags: s.Tags,
		TotalUnits: int(num(s.TotalChapters)), Volumes: int(num(s.FinalVolume)), Format: s.Type,
		AirStatus: map[string]string{"releasing": "Releasing", "completed": "Finished", "hiatus": "Hiatus", "cancelled": "Cancelled", "upcoming": "Not yet released"}[strings.ToLower(s.Status)]}
	for _, a := range s.Authors {
		m.Creators = append(m.Creators, core.Person{Name: a, Role: "Story"})
	}
	for _, a := range s.Artists {
		m.Creators = append(m.Creators, core.Person{Name: a, Role: "Art"})
	}
	m.AddID("mangabaka", s.ID.String(), u)
	links := map[string]string{"anilist": "https://anilist.co/manga/", "my_anime_list": "https://myanimelist.net/manga/", "mangadex": "https://mangadex.org/title/",
		"manga_updates": "https://www.mangaupdates.com/series/", "kitsu": "https://kitsu.app/manga/"}
	keys := map[string]string{"my_anime_list": "mal", "manga_updates": "mangaupdates"}
	for k, src := range s.Source {
		id := str(src.ID)
		base, ok := links[k]
		if id == "" || !ok {
			continue
		}
		key := k
		if v, ok := keys[k]; ok {
			key = v
		}
		m.AddID(key, id, base+id)
	}
	if r := num(s.Rating); r > 0 {
		m.SetRating("MangaBaka", r, 0, u)
	}
	m.SetAge(s.ContentRating, "MangaBaka", u)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		m.SetSource(f, "MangaBaka", u)
	}
	return m, nil
}
