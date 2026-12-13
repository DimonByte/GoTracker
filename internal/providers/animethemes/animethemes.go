// Package animethemes reads anime opening and ending videos from
// AnimeThemes.moe's public API (no key; credited where shown).
package animethemes

import (
	"context"
	"fmt"
	"net/url"
	"sort"

	"gotracker/internal/meta"
)

// Theme is one opening or ending, with a video to watch.
type Theme struct {
	Kind     string // OP, ED
	Sequence int
	Title    string
	Artist   string
	Episodes string
	Video    string // a .webm link
	Spoiler  bool
	NSFW     bool
}

// ForAnime finds a show's themes by its AniList or MyAnimeList id
// (site: "AniList" or "MyAnimeList").
func ForAnime(ctx context.Context, site, id string) ([]Theme, string, error) {
	q := url.Values{}
	q.Set("filter[has]", "resources")
	q.Set("filter[site]", site)
	q.Set("filter[external_id]", id)
	q.Set("include", "animethemes.song.artists,animethemes.animethemeentries.videos")
	var out struct {
		Anime []struct {
			Slug        string `json:"slug"`
			AnimeThemes []struct {
				Type     string `json:"type"`
				Sequence int    `json:"sequence"`
				Song     *struct {
					Title   string `json:"title"`
					Artists []struct {
						Name string `json:"name"`
					} `json:"artists"`
				} `json:"song"`
				Entries []struct {
					Episodes string `json:"episodes"`
					NSFW     bool   `json:"nsfw"`
					Spoiler  bool   `json:"spoiler"`
					Videos   []struct {
						Link       string `json:"link"`
						Resolution int    `json:"resolution"`
					} `json:"videos"`
				} `json:"animethemeentries"`
			} `json:"animethemes"`
		} `json:"anime"`
	}
	if err := meta.GetJSON(ctx, "https://api.animethemes.moe/anime?"+q.Encode(), &out, map[string]string{"Accept": "application/json"}); err != nil {
		return nil, "", err
	}
	if len(out.Anime) == 0 {
		return nil, "", nil
	}
	a := out.Anime[0]
	var res []Theme
	for _, t := range a.AnimeThemes {
		th := Theme{Kind: t.Type, Sequence: t.Sequence}
		if t.Song != nil {
			th.Title = t.Song.Title
			for i, ar := range t.Song.Artists {
				if i > 0 {
					th.Artist += ", "
				}
				th.Artist += ar.Name
			}
		}
		if len(t.Entries) > 0 {
			e := t.Entries[0]
			th.Episodes, th.NSFW, th.Spoiler = e.Episodes, e.NSFW, e.Spoiler
			best := 0
			for _, v := range e.Videos {
				if v.Resolution >= best {
					best, th.Video = v.Resolution, v.Link
				}
			}
		}
		res = append(res, th)
	}
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].Kind != res[j].Kind {
			return res[i].Kind > res[j].Kind // OP before ED
		}
		return res[i].Sequence < res[j].Sequence
	})
	return res, fmt.Sprintf("https://animethemes.moe/anime/%s", a.Slug), nil
}
