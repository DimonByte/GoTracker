// Package animethemes reads anime opening and ending videos from
// AnimeThemes.moe's public GraphQL API (no key; credited where shown).
package animethemes

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"

	"gotracker/internal/meta"
)

// Endpoint is AnimeThemes' GraphQL address (a variable so tests can replace
// it). The older JSON:API at api.animethemes.moe stopped answering in 2026.
var Endpoint = "https://graphql.animethemes.moe/"

// Theme is one opening, ending or insert song, with a video to watch.
type Theme struct {
	Kind     string // OP, ED, IN (insert song)
	Sequence int
	Title    string
	Artist   string
	Episodes string
	Video    string // a .webm link
	Spoiler  bool
	NSFW     bool
}

const findQuery = `query($site: ResourceSite!, $id: [Int!]) {
  findAnimeByExternalSite(site: $site, id: $id) {
    slug
    animethemes {
      type sequence
      song { title { romaji native } performances { alias as artist { name { main } } } }
      animethemeentries { episodes nsfw spoiler videos { nodes { link resolution } } }
    }
  }
}`

type entry struct {
	Episodes string `json:"episodes"`
	NSFW     bool   `json:"nsfw"`
	Spoiler  bool   `json:"spoiler"`
	Videos   struct {
		Nodes []struct {
			Link       string `json:"link"`
			Resolution int    `json:"resolution"`
		} `json:"nodes"`
	} `json:"videos"`
}

// ForAnime finds a show's themes by its AniList or MyAnimeList id
// (site: "ANILIST" or "MAL"). No themes and no error means AnimeThemes
// doesn't have the show.
func ForAnime(ctx context.Context, site, id string) ([]Theme, string, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return nil, "", fmt.Errorf("not a number: %q", id)
	}
	var out struct {
		Data struct {
			Anime []struct {
				Slug   string `json:"slug"`
				Themes []struct {
					Type     string `json:"type"`
					Sequence int    `json:"sequence"`
					Song     *struct {
						Title struct {
							Romaji string `json:"romaji"`
							Native string `json:"native"`
						} `json:"title"`
						Performances []struct {
							Alias  string `json:"alias"`
							As     string `json:"as"`
							Artist struct {
								Name struct {
									Main string `json:"main"`
								} `json:"name"`
							} `json:"artist"`
						} `json:"performances"`
					} `json:"song"`
					Entries []entry `json:"animethemeentries"`
				} `json:"animethemes"`
			} `json:"findAnimeByExternalSite"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	ask := map[string]any{"query": findQuery, "variables": map[string]any{"site": site, "id": []int{n}}}
	if err := meta.PostJSON(ctx, Endpoint, ask, &out, map[string]string{"Accept": "application/json"}); err != nil {
		return nil, "", err
	}
	if len(out.Errors) > 0 {
		return nil, "", errors.New("AnimeThemes: " + out.Errors[0].Message)
	}
	if len(out.Data.Anime) == 0 {
		return nil, "", nil
	}
	a := out.Data.Anime[0]
	var res []Theme
	for _, t := range a.Themes {
		th := Theme{Kind: t.Type, Sequence: t.Sequence}
		if t.Song != nil {
			th.Title = t.Song.Title.Romaji
			if th.Title == "" {
				th.Title = t.Song.Title.Native
			}
			for _, p := range t.Song.Performances {
				name := p.Artist.Name.Main
				if p.Alias != "" {
					name = p.Alias
				}
				if name == "" {
					continue
				}
				if p.As != "" {
					name += " (as " + p.As + ")"
				}
				if th.Artist != "" {
					th.Artist += ", "
				}
				th.Artist += name
			}
		}
		if e := pickEntry(t.Entries); e != nil {
			th.Episodes, th.NSFW, th.Spoiler = e.Episodes, e.NSFW, e.Spoiler
			best := -1
			for _, v := range e.Videos.Nodes {
				if v.Resolution > best {
					best, th.Video = v.Resolution, v.Link
				}
			}
		}
		res = append(res, th)
	}
	order := map[string]int{"OP": 0, "ED": 1, "IN": 2}
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].Kind != res[j].Kind {
			return order[res[i].Kind] < order[res[j].Kind]
		}
		return res[i].Sequence < res[j].Sequence
	})
	return res, "https://animethemes.moe/anime/" + a.Slug, nil
}

// pickEntry chooses which version of a theme to show: the first with a video
// that gives nothing away, otherwise the first with a video.
func pickEntry(es []entry) *entry {
	var first *entry
	for i := range es {
		if len(es[i].Videos.Nodes) == 0 {
			continue
		}
		if !es[i].Spoiler {
			return &es[i]
		}
		if first == nil {
			first = &es[i]
		}
	}
	if first == nil && len(es) > 0 {
		return &es[0]
	}
	return first
}
