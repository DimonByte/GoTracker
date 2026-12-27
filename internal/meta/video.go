package meta

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func UnixRFC(sec int64) string { return time.Unix(sec, 0).UTC().Format(time.RFC3339) }

// TvmShow is a TVmaze show (also read by lookups and age ratings).
type TvmShow struct {
	ID             int      `json:"id"`
	URL            string   `json:"url"`
	Name           string   `json:"name"`
	Type           string   `json:"type"`
	Language       string   `json:"language"`
	Genres         []string `json:"genres"`
	Status         string   `json:"status"`
	Runtime        int      `json:"runtime"`
	AverageRuntime int      `json:"averageRuntime"`
	Premiered      string   `json:"premiered"`
	Ended          string   `json:"ended"`
	OfficialSite   string   `json:"officialSite"`
	Rating         struct {
		Average float64 `json:"average"`
	} `json:"rating"`
	Network *struct {
		Name    string `json:"name"`
		Country *struct {
			Code string `json:"code"`
		} `json:"country"`
	} `json:"network"`
	WebChannel *struct {
		Name string `json:"name"`
	} `json:"webChannel"`
	Externals struct {
		TVRage  int    `json:"tvrage"`
		TheTVDB int    `json:"thetvdb"`
		IMDb    string `json:"imdb"`
	} `json:"externals"`
	Image *struct {
		Medium   string `json:"medium"`
		Original string `json:"original"`
	} `json:"image"`
	Summary  string `json:"summary"`
	Embedded struct {
		Cast []struct {
			Person struct {
				Name  string `json:"name"`
				URL   string `json:"url"`
				Image *struct {
					Medium string `json:"medium"`
				} `json:"image"`
			} `json:"person"`
			Character struct {
				Name  string `json:"name"`
				Image *struct {
					Medium string `json:"medium"`
				} `json:"image"`
			} `json:"character"`
		} `json:"cast"`
		Crew []struct {
			Type   string `json:"type"`
			Person struct {
				Name  string `json:"name"`
				URL   string `json:"url"`
				Image *struct {
					Medium string `json:"medium"`
				} `json:"image"`
			} `json:"person"`
		} `json:"crew"`
		Episodes []struct {
			Season  int    `json:"season"`
			Number  int    `json:"number"`
			Airdate string `json:"airdate"`
			Runtime int    `json:"runtime"`
			Type    string `json:"type"`
		} `json:"episodes"`
		NextEpisode *struct {
			Season   int    `json:"season"`
			Number   int    `json:"number"`
			Airstamp string `json:"airstamp"`
		} `json:"nextepisode"`
		Images []struct {
			Type        string `json:"type"`
			Main        bool   `json:"main"`
			Resolutions map[string]struct {
				URL string `json:"url"`
			} `json:"resolutions"`
		} `json:"images"`
	} `json:"_embedded"`
}

// TVMazeLookup finds the TVmaze id for an IMDb or TheTVDB id.
func TVMazeLookup(ctx context.Context, kind, id string) (string, error) {
	if !On(ctx, "tvmaze") {
		return "", ErrOff
	}
	param := "imdb"
	if kind == "tvdb" {
		param = "thetvdb"
	}
	var s TvmShow
	if err := GetJSON(ctx, "https://api.tvmaze.com/lookup/shows?"+param+"="+Q(id), &s, nil); err != nil {
		return "", err
	}
	if s.ID == 0 {
		return "", errors.New("not found")
	}
	return strconv.Itoa(s.ID), nil
}

// TVMazeSearchSingle returns the best TVmaze match id for a title (used by importers).
func TVMazeSearchSingle(ctx context.Context, title string) (string, error) {
	if !On(ctx, "tvmaze") {
		return "", ErrOff
	}
	var s TvmShow
	if err := GetJSON(ctx, "https://api.tvmaze.com/singlesearch/shows?q="+Q(title), &s, nil); err != nil {
		return "", err
	}
	if s.ID == 0 {
		return "", errors.New("not found")
	}
	return strconv.Itoa(s.ID), nil
}

// TMDBURL builds a TMDB API URL with the language and key.
func TMDBURL(ctx context.Context, path string, params string) string {
	key := settingCtx(ctx, "tmdb_api_key")
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	u := "https://api.themoviedb.org/3" + path + sep + "api_key=" + url.QueryEscape(key)
	if params != "" {
		u += "&" + params
	}
	if !strings.Contains(u, "language=") {
		u += "&language=" + url.QueryEscape(Lang(ctx)+"-"+Region(ctx))
	}
	return u
}

// TMDBHeaders are the sign-in headers for TMDB (a read access token).
func TMDBHeaders(ctx context.Context) map[string]string {
	key := settingCtx(ctx, "tmdb_api_key")
	if strings.HasPrefix(key, "eyJ") { // v4 read access token
		return map[string]string{"Authorization": "Bearer " + key}
	}
	return nil
}

// TMDBVideo is one of a title's videos on TMDB.
type TMDBVideo struct {
	Key      string `json:"key"`
	Site     string `json:"site"`
	Type     string `json:"type"`
	Official bool   `json:"official"`
	Name     string `json:"name"`
}

// BestTMDBTrailer picks the official YouTube trailer (then a teaser, then any
// trailer) and returns YouTube's embed address, or "".
func BestTMDBTrailer(vs []TMDBVideo) string {
	best, score := "", -1
	for _, v := range vs {
		if !strings.EqualFold(v.Site, "YouTube") || YouTubeEmbed(v.Key) == "" {
			continue
		}
		sc := 0
		switch v.Type {
		case "Trailer":
			sc = 4
		case "Teaser":
			sc = 2
		default:
			continue
		}
		if v.Official {
			sc++
		}
		if sc > score {
			best, score = YouTubeEmbed(v.Key), sc
		}
	}
	return best
}
