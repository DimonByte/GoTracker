package meta

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// FetchEpisodes builds an episode list (titles, synopses, thumbnails, air dates)
// from whichever linked source has one. Shows: TVmaze → TMDB → TheTVDB → Cinemeta.
// Anime: Kitsu (looked up from the MAL id when needed), with AniList thumbnails
// and Jikan titles filling gaps.
func (r *Registry) FetchEpisodes(ctx context.Context, m *core.Media) ([]core.Episode, error) {
	var eps []core.Episode
	var err error
	try := func(name string, f func() ([]core.Episode, error)) {
		if len(eps) > 0 {
			return
		}
		if p := r.Get(name); p != nil && !r.Enabled(p) {
			return
		}
		eps, err = f()
	}
	switch m.Type {
	case core.Anime:
		try("kitsu", func() ([]core.Episode, error) { return kitsuEpisodes(ctx, m) })
		try("tvmaze", func() ([]core.Episode, error) { return tvmazeEpisodesFor(ctx, m) })
		try("jikan", func() ([]core.Episode, error) { return jikanEpisodes(ctx, m.ExtID("mal")) })
		if len(eps) > 0 {
			anilistThumbs(ctx, m, eps)
		}
	case core.TV:
		try("tvmaze", func() ([]core.Episode, error) { return tvmazeEpisodesFor(ctx, m) })
		try("tmdb", func() ([]core.Episode, error) { return tmdbEpisodes(ctx, m) })
		try("tvdb", func() ([]core.Episode, error) { return tvdbEpisodes(ctx, m.ExtID("tvdb")) })
		try("cinemeta", func() ([]core.Episode, error) { return cinemetaEpisodes(ctx, m.ExtID("imdb")) })
	default:
		return nil, errors.New("episode lists are only available for TV shows and anime")
	}
	if len(eps) == 0 {
		if err == nil {
			err = errors.New("none of the linked sources has an episode list")
		}
		return nil, err
	}
	numberAbs(eps)
	return eps, nil
}

// numberAbs sorts by season/number (specials last) and assigns absolute numbers.
func numberAbs(eps []core.Episode) {
	sort.SliceStable(eps, func(i, j int) bool {
		si, sj := eps[i].Season, eps[j].Season
		if (si == 0) != (sj == 0) {
			return sj == 0 // specials (season 0) go last
		}
		if si != sj {
			return si < sj
		}
		return eps[i].Number < eps[j].Number
	})
	n := 0
	for i := range eps {
		if eps[i].Season == 0 && i > 0 && eps[0].Season > 0 {
			eps[i].Abs = 0 // specials don't count towards progress
			continue
		}
		n++
		eps[i].Abs = n
	}
	// keep specials, numbered after the regular episodes so they can still be shown
	for i := range eps {
		if eps[i].Abs == 0 {
			n++
			eps[i].Abs = n
			eps[i].Title = strings.TrimSpace("Special · " + eps[i].Title)
		}
	}
}

func plain(s string) string { return strings.TrimSpace(CleanText(s)) }

// ---------- TVmaze ----------

func tvmazeEpisodesFor(ctx context.Context, m *core.Media) ([]core.Episode, error) {
	id := m.ExtID("tvmaze")
	if id == "" {
		for _, k := range []string{"imdb", "tvdb"} {
			if v := m.ExtID(k); v != "" {
				if tid, err := tvmazeLookup(ctx, k, v); err == nil {
					id = tid
					break
				}
			}
		}
	}
	if id == "" {
		return nil, nil
	}
	var out []struct {
		Season  int    `json:"season"`
		Number  int    `json:"number"`
		Name    string `json:"name"`
		Summary string `json:"summary"`
		Airdate string `json:"airdate"`
		Runtime int    `json:"runtime"`
		Image   *struct {
			Medium   string `json:"medium"`
			Original string `json:"original"`
		} `json:"image"`
	}
	if err := GetJSON(ctx, "https://api.tvmaze.com/shows/"+url.PathEscape(id)+"/episodes", &out, nil); err != nil {
		return nil, err
	}
	var eps []core.Episode
	for _, e := range out {
		if e.Number == 0 {
			continue
		}
		ep := core.Episode{Season: e.Season, Number: e.Number, Title: e.Name, Synopsis: plain(e.Summary), Aired: e.Airdate, Runtime: e.Runtime, Source: "TVmaze"}
		if e.Image != nil {
			ep.Thumb = e.Image.Medium
		}
		eps = append(eps, ep)
	}
	return eps, nil
}

// ---------- TMDB ----------

func tmdbEpisodes(ctx context.Context, m *core.Media) ([]core.Episode, error) {
	id := strings.TrimPrefix(m.ExtID("tmdb"), "tv:")
	if id == "" || strings.Contains(id, ":") || setting("tmdb_api_key") == "" {
		return nil, nil
	}
	var show struct {
		Seasons []struct {
			Number int `json:"season_number"`
		} `json:"seasons"`
	}
	if err := GetJSON(ctx, tmdbURL("/tv/"+url.PathEscape(id), ""), &show, tmdbHeaders()); err != nil {
		return nil, err
	}
	var eps []core.Episode
	for i, s := range show.Seasons {
		if i > 40 {
			break
		}
		var season struct {
			Episodes []struct {
				Number   int    `json:"episode_number"`
				Season   int    `json:"season_number"`
				Name     string `json:"name"`
				Overview string `json:"overview"`
				Still    string `json:"still_path"`
				Air      string `json:"air_date"`
				Runtime  int    `json:"runtime"`
			} `json:"episodes"`
		}
		if err := GetJSON(ctx, tmdbURL(fmt.Sprintf("/tv/%s/season/%d", url.PathEscape(id), s.Number), ""), &season, tmdbHeaders()); err != nil {
			continue
		}
		for _, e := range season.Episodes {
			ep := core.Episode{Season: e.Season, Number: e.Number, Title: e.Name, Synopsis: e.Overview, Aired: e.Air, Runtime: e.Runtime, Source: "TMDB"}
			if e.Still != "" {
				ep.Thumb = "https://image.tmdb.org/t/p/w300" + e.Still
			}
			eps = append(eps, ep)
		}
	}
	return eps, nil
}

// ---------- TheTVDB ----------

func tvdbEpisodes(ctx context.Context, id string) ([]core.Episode, error) {
	if id == "" {
		return nil, nil
	}
	h, err := tvdbHeaders(ctx)
	if err != nil {
		return nil, nil
	}
	var eps []core.Episode
	for page := 0; page < 10; page++ {
		var out struct {
			Data struct {
				Episodes []struct {
					Season   int    `json:"seasonNumber"`
					Number   int    `json:"number"`
					Name     string `json:"name"`
					Overview string `json:"overview"`
					Image    string `json:"image"`
					Aired    string `json:"aired"`
					Runtime  int    `json:"runtime"`
				} `json:"episodes"`
			} `json:"data"`
			Links struct {
				Next *string `json:"next"`
			} `json:"links"`
		}
		if err := GetJSON(ctx, fmt.Sprintf("https://api4.thetvdb.com/v4/series/%s/episodes/default?page=%d", url.PathEscape(id), page), &out, h); err != nil {
			return eps, err
		}
		for _, e := range out.Data.Episodes {
			eps = append(eps, core.Episode{Season: e.Season, Number: e.Number, Title: e.Name, Synopsis: e.Overview, Thumb: e.Image, Aired: e.Aired, Runtime: e.Runtime, Source: "TheTVDB"})
		}
		if out.Links.Next == nil || *out.Links.Next == "" {
			break
		}
	}
	return eps, nil
}

// ---------- Cinemeta ----------

func cinemetaEpisodes(ctx context.Context, imdb string) ([]core.Episode, error) {
	if imdb == "" {
		return nil, nil
	}
	var out struct {
		Meta struct {
			Videos []struct {
				Season      int    `json:"season"`
				Episode     int    `json:"episode"`
				Number      int    `json:"number"`
				Name        string `json:"name"`
				Title       string `json:"title"`
				Overview    string `json:"overview"`
				Description string `json:"description"`
				Thumbnail   string `json:"thumbnail"`
				Released    string `json:"released"`
			} `json:"videos"`
		} `json:"meta"`
	}
	if err := GetJSON(ctx, "https://v3-cinemeta.strem.io/meta/series/"+url.PathEscape(imdb)+".json", &out, nil); err != nil {
		return nil, err
	}
	var eps []core.Episode
	for _, v := range out.Meta.Videos {
		n := v.Episode
		if n == 0 {
			n = v.Number
		}
		if n == 0 {
			continue
		}
		t := v.Name
		if t == "" {
			t = v.Title
		}
		syn := v.Overview
		if syn == "" {
			syn = v.Description
		}
		aired := v.Released
		if len(aired) >= 10 {
			aired = aired[:10]
		}
		eps = append(eps, core.Episode{Season: v.Season, Number: n, Title: t, Synopsis: syn, Thumb: v.Thumbnail, Aired: aired, Source: "Cinemeta"})
	}
	return eps, nil
}

// ---------- Kitsu (anime) ----------

func kitsuIDFor(ctx context.Context, m *core.Media) string {
	if id := m.ExtID("kitsu"); id != "" {
		return id
	}
	mal := m.ExtID("mal")
	if mal == "" {
		return ""
	}
	var out struct {
		Data []struct {
			Relationships struct {
				Item struct {
					Data struct {
						ID   string `json:"id"`
						Type string `json:"type"`
					} `json:"data"`
				} `json:"item"`
			} `json:"relationships"`
		} `json:"data"`
	}
	u := "https://kitsu.io/api/edge/mappings?filter[externalSite]=myanimelist/anime&filter[externalId]=" + url.QueryEscape(mal) + "&include=item"
	if GetJSON(ctx, u, &out, map[string]string{"Accept": "application/vnd.api+json"}) != nil {
		return ""
	}
	for _, d := range out.Data {
		if d.Relationships.Item.Data.Type == "anime" {
			return d.Relationships.Item.Data.ID
		}
	}
	return ""
}

func kitsuEpisodes(ctx context.Context, m *core.Media) ([]core.Episode, error) {
	id := kitsuIDFor(ctx, m)
	if id == "" {
		return nil, nil
	}
	var eps []core.Episode
	for off := 0; off < 2000; off += 20 {
		var out struct {
			Data []struct {
				Attributes struct {
					Number    int    `json:"number"`
					Season    int    `json:"seasonNumber"`
					Title     string `json:"canonicalTitle"`
					Synopsis  string `json:"synopsis"`
					Airdate   string `json:"airdate"`
					Length    int    `json:"length"`
					Thumbnail *struct {
						Original string `json:"original"`
					} `json:"thumbnail"`
				} `json:"attributes"`
			} `json:"data"`
			Links struct {
				Next string `json:"next"`
			} `json:"links"`
		}
		u := fmt.Sprintf("https://kitsu.io/api/edge/anime/%s/episodes?page[limit]=20&page[offset]=%d&sort=number", url.PathEscape(id), off)
		if err := GetJSON(ctx, u, &out, map[string]string{"Accept": "application/vnd.api+json"}); err != nil {
			if len(eps) > 0 {
				break
			}
			return nil, err
		}
		for _, d := range out.Data {
			a := d.Attributes
			if a.Number == 0 {
				continue
			}
			ep := core.Episode{Season: 1, Number: a.Number, Title: a.Title, Synopsis: a.Synopsis, Aired: a.Airdate, Runtime: a.Length, Source: "Kitsu"}
			if a.Thumbnail != nil {
				ep.Thumb = a.Thumbnail.Original
			}
			eps = append(eps, ep)
		}
		if out.Links.Next == "" || len(out.Data) == 0 {
			break
		}
	}
	// Kitsu numbers anime episodes 1..N in one "season"
	for i := range eps {
		eps[i].Season = 1
	}
	return eps, nil
}

// ---------- Jikan (titles only) ----------

func jikanEpisodes(ctx context.Context, mal string) ([]core.Episode, error) {
	if mal == "" {
		return nil, nil
	}
	var eps []core.Episode
	for page := 1; page <= 20; page++ {
		var out struct {
			Data []struct {
				ID    int    `json:"mal_id"`
				Title string `json:"title"`
				Aired string `json:"aired"`
			} `json:"data"`
			Pagination struct {
				HasNext bool `json:"has_next_page"`
			} `json:"pagination"`
		}
		if err := GetJSON(ctx, "https://api.jikan.moe/v4/anime/"+url.PathEscape(mal)+"/episodes?page="+strconv.Itoa(page), &out, nil); err != nil {
			if len(eps) > 0 {
				break
			}
			return nil, err
		}
		for _, d := range out.Data {
			aired := d.Aired
			if len(aired) >= 10 {
				aired = aired[:10]
			}
			eps = append(eps, core.Episode{Season: 1, Number: d.ID, Title: d.Title, Aired: aired, Source: "MyAnimeList"})
		}
		if !out.Pagination.HasNext {
			break
		}
	}
	return eps, nil
}

// ---------- AniList thumbnails ----------

var reEpisodeNum = regexp.MustCompile(`(?i)episode\s+(\d+)`)

// anilistThumbs fills missing thumbnails/titles from AniList's streaming episodes.
func anilistThumbs(ctx context.Context, m *core.Media, eps []core.Episode) {
	id := m.ExtID("anilist")
	if id == "" {
		return
	}
	n, err := strconv.Atoi(id)
	if err != nil {
		return
	}
	var out struct {
		Media struct {
			Streaming []struct {
				Title     string `json:"title"`
				Thumbnail string `json:"thumbnail"`
			} `json:"streamingEpisodes"`
		} `json:"Media"`
	}
	if AniListGQL(ctx, `query($id:Int){Media(id:$id){streamingEpisodes{title thumbnail}}}`, map[string]any{"id": n}, "", &out) != nil {
		return
	}
	byNum := map[int]int{}
	for i, e := range eps {
		byNum[e.Number] = i
	}
	for _, s := range out.Media.Streaming {
		mm := reEpisodeNum.FindStringSubmatch(s.Title)
		if mm == nil {
			continue
		}
		num, _ := strconv.Atoi(mm[1])
		i, ok := byNum[num]
		if !ok {
			continue
		}
		if eps[i].Thumb == "" {
			eps[i].Thumb = s.Thumbnail
		}
		if eps[i].Title == "" {
			if t := strings.TrimSpace(strings.TrimLeft(s.Title[len(mm[0]):], " -:")); t != "" {
				eps[i].Title = t
			}
		}
	}
}
