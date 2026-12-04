// Package mangadex is the MangaDex data provider: manga, manhwa, manhua and
// comics, with covers in several languages. No key needed.
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Manga, Comics.
package mangadex

import (
	"context"
	"encoding/json"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strings"
)

// ======================= MangaDex (no key) =======================

// MangaDex provider.
type MangaDex struct{}

func (MangaDex) Key() string             { return "mangadex" }
func (MangaDex) Name() string            { return "MangaDex" }
func (MangaDex) Types() []core.MediaType { return []core.MediaType{core.Manga, core.Comic} }
func (MangaDex) KeySetting() string      { return "" }
func (MangaDex) KeyRequired() bool       { return false }

type mdManga struct {
	ID         string `json:"id"`
	Attributes struct {
		Title            map[string]string   `json:"title"`
		AltTitles        []map[string]string `json:"altTitles"`
		Description      map[string]string   `json:"description"`
		Year             int                 `json:"year"`
		Status           string              `json:"status"`
		ContentRating    string              `json:"contentRating"`
		LastChapter      string              `json:"lastChapter"`
		LastVolume       string              `json:"lastVolume"`
		OriginalLanguage string              `json:"originalLanguage"`
		Tags             []struct {
			Attributes struct {
				Name  map[string]string `json:"name"`
				Group string            `json:"group"`
			} `json:"attributes"`
		} `json:"tags"`
		Links map[string]string `json:"links"`
	} `json:"attributes"`
	Relationships []struct {
		ID         string          `json:"id"`
		Type       string          `json:"type"`
		Attributes json.RawMessage `json:"attributes"`
	} `json:"relationships"`
}

func (m mdManga) cover() string {
	for _, r := range m.Relationships {
		if r.Type == "cover_art" {
			var a struct {
				FileName string `json:"fileName"`
			}
			_ = json.Unmarshal(r.Attributes, &a)
			if a.FileName != "" {
				return fmt.Sprintf("https://uploads.mangadex.org/covers/%s/%s.512.jpg", m.ID, a.FileName)
			}
		}
	}
	return ""
}

func (m mdManga) title() (string, string) {
	t := meta.FirstNonEmpty(m.Attributes.Title["en"])
	orig := ""
	for _, alt := range m.Attributes.AltTitles {
		if v := alt["en"]; v != "" && t == "" {
			t = v
		}
		if v := alt[m.Attributes.OriginalLanguage]; v != "" && orig == "" {
			orig = v
		}
	}
	for _, v := range m.Attributes.Title {
		if t == "" {
			t = v
		}
		if orig == "" {
			orig = v
		}
	}
	return t, orig
}

func (MangaDex) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	u := "https://api.mangadex.org/manga?limit=20&includes[]=cover_art&order[relevance]=desc&title=" + meta.Q(q) + "&contentRating[]=safe&contentRating[]=suggestive"
	if adult {
		u += "&contentRating[]=erotica&contentRating[]=pornographic"
	}
	var out struct{ Data []mdManga }
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, m := range out.Data {
		ti, orig := m.title()
		res = append(res, meta.Result{ID: m.ID, Title: ti, AltTitle: orig, Year: m.Attributes.Year, Cover: m.cover(), Description: meta.PickLang(ctx, m.Attributes.Description),
			IsAdult: m.Attributes.ContentRating == "erotica" || m.Attributes.ContentRating == "pornographic", URL: "https://mangadex.org/title/" + m.ID,
			Units: meta.Atoi(m.Attributes.LastChapter)})
	}
	return res, nil
}

func (MangaDex) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct{ Data mdManga }
	if err := meta.GetJSON(ctx, "https://api.mangadex.org/manga/"+meta.Q(id)+"?includes[]=cover_art&includes[]=author&includes[]=artist", &out, nil); err != nil {
		return nil, err
	}
	m := out.Data
	url := "https://mangadex.org/title/" + m.ID
	ti, orig := m.title()
	md := &core.Media{Type: t, Title: ti, OriginalTitle: orig, Description: meta.PickLang(ctx, m.Attributes.Description), Year: m.Attributes.Year, CoverURL: m.cover(),
		IsAdult: m.Attributes.ContentRating == "erotica" || m.Attributes.ContentRating == "pornographic", TotalUnits: meta.Atoi(m.Attributes.LastChapter),
		Volumes: meta.Atoi(m.Attributes.LastVolume), Language: m.Attributes.OriginalLanguage,
		AirStatus: map[string]string{"ongoing": "Releasing", "completed": "Finished", "hiatus": "Hiatus", "cancelled": "Cancelled"}[m.Attributes.Status]}
	for _, tg := range m.Attributes.Tags {
		if tg.Attributes.Group == "genre" {
			md.Genres = append(md.Genres, tg.Attributes.Name["en"])
		} else if tg.Attributes.Group == "theme" {
			md.Tags = append(md.Tags, tg.Attributes.Name["en"])
		}
	}
	for _, r := range m.Relationships {
		if r.Type == "author" || r.Type == "artist" {
			var a struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(r.Attributes, &a)
			if a.Name != "" {
				md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: strings.Title(r.Type), URL: "https://mangadex.org/author/" + r.ID})
			}
		}
	}
	md.SetAge(m.Attributes.ContentRating, "MangaDex", url)
	md.AddID("mangadex", m.ID, url)
	if v := m.Attributes.Links["al"]; v != "" {
		md.AddID("anilist", v, "https://anilist.co/manga/"+v)
	}
	if v := m.Attributes.Links["mal"]; v != "" {
		md.AddID("mal", v, "https://myanimelist.net/manga/"+v)
	}
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		md.SetSource(f, "MangaDex", url)
	}
	var st struct {
		Statistics map[string]struct {
			Rating struct {
				Bayesian float64 `json:"bayesian"`
			} `json:"rating"`
			Follows int `json:"follows"`
		} `json:"statistics"`
	}
	if meta.GetJSON(ctx, "https://api.mangadex.org/statistics/manga/"+meta.Q(id), &st, nil) == nil {
		if s, ok := st.Statistics[m.ID]; ok {
			md.SetRating("MangaDex", s.Rating.Bayesian*10, s.Follows, url)
		}
	}
	return md, nil
}

func init() { meta.Register(&MangaDex{}) }
