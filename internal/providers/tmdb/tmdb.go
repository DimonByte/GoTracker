// Package tmdb is The Movie Database data provider: movies and TV shows
// (and anime age ratings), with cast, crew, trailers and where to watch.
// Needs a free API key or read access token. The URL and header helpers stay
// in meta (TMDBURL, TMDBHeaders) because episode lists use them too.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Movies, TV.
package tmdb

import (
	"context"
	"errors"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"strconv"
	"strings"
)

// ======================= TMDB (optional free API key) =======================

// TMDB provider (requires a free API key; optional).
type TMDB struct{}

func (TMDB) Key() string             { return "tmdb" }
func (TMDB) Name() string            { return "TMDB" }
func (TMDB) Types() []core.MediaType { return []core.MediaType{core.Movie, core.TV} }
func (TMDB) KeySetting() string      { return "tmdb_api_key" }
func (TMDB) KeyRequired() bool       { return true }

func (TMDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	kind := "movie"
	if t == core.TV {
		kind = "tv"
	}
	var out struct {
		Results []struct {
			ID            int     `json:"id"`
			Title         string  `json:"title"`
			Name          string  `json:"name"`
			OriginalTitle string  `json:"original_title"`
			OriginalName  string  `json:"original_name"`
			Overview      string  `json:"overview"`
			PosterPath    string  `json:"poster_path"`
			ReleaseDate   string  `json:"release_date"`
			FirstAir      string  `json:"first_air_date"`
			VoteAverage   float64 `json:"vote_average"`
			Adult         bool    `json:"adult"`
		} `json:"results"`
	}
	if err := meta.GetJSON(ctx, meta.TMDBURL(ctx, "/search/"+kind, "query="+meta.Q(q)+"&include_adult="+strconv.FormatBool(adult)), &out, meta.TMDBHeaders(ctx)); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, r := range out.Results {
		x := meta.Result{ID: kind + ":" + strconv.Itoa(r.ID), Title: meta.FirstNonEmpty(r.Title, r.Name), AltTitle: meta.FirstNonEmpty(r.OriginalTitle, r.OriginalName),
			Year: core.YearOf(meta.FirstNonEmpty(r.ReleaseDate, r.FirstAir)), Description: r.Overview, Rating: r.VoteAverage * 10, IsAdult: r.Adult,
			URL: fmt.Sprintf("https://www.themoviedb.org/%s/%d", kind, r.ID)}
		if r.PosterPath != "" {
			x.Cover = "https://image.tmdb.org/t/p/w500" + r.PosterPath
		}
		res = append(res, x)
	}
	return res, nil
}

func (TMDB) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	kind := "movie"
	if t == core.TV {
		kind = "tv"
	}
	if i := strings.Index(id, ":"); i > 0 {
		kind, id = id[:i], id[i+1:]
	}
	if strings.HasPrefix(id, "tt") {
		// an IMDb id: look up the TMDB id first
		var f struct {
			Movie []struct {
				ID int `json:"id"`
			} `json:"movie_results"`
			TV []struct {
				ID int `json:"id"`
			} `json:"tv_results"`
		}
		if err := meta.GetJSON(ctx, meta.TMDBURL(ctx, "/find/"+url.PathEscape(id), "external_source=imdb_id"), &f, meta.TMDBHeaders(ctx)); err != nil {
			return nil, err
		}
		switch {
		case kind == "tv" && len(f.TV) > 0:
			id = strconv.Itoa(f.TV[0].ID)
		case kind == "movie" && len(f.Movie) > 0:
			id = strconv.Itoa(f.Movie[0].ID)
		case len(f.Movie) > 0:
			kind, id = "movie", strconv.Itoa(f.Movie[0].ID)
		case len(f.TV) > 0:
			kind, id = "tv", strconv.Itoa(f.TV[0].ID)
		default:
			return nil, errors.New("TMDB has no title with that IMDb id")
		}
	}
	var d struct {
		ID                  int                     `json:"id"`
		Title               string                  `json:"title"`
		Name                string                  `json:"name"`
		OriginalTitle       string                  `json:"original_title"`
		OriginalName        string                  `json:"original_name"`
		Overview            string                  `json:"overview"`
		Tagline             string                  `json:"tagline"`
		PosterPath          string                  `json:"poster_path"`
		BackdropPath        string                  `json:"backdrop_path"`
		ReleaseDate         string                  `json:"release_date"`
		FirstAir            string                  `json:"first_air_date"`
		LastAir             string                  `json:"last_air_date"`
		Runtime             int                     `json:"runtime"`
		EpisodeRunTime      []int                   `json:"episode_run_time"`
		NumEpisodes         int                     `json:"number_of_episodes"`
		NumSeasons          int                     `json:"number_of_seasons"`
		Status              string                  `json:"status"`
		VoteAverage         float64                 `json:"vote_average"`
		VoteCount           int                     `json:"vote_count"`
		Adult               bool                    `json:"adult"`
		Homepage            string                  `json:"homepage"`
		OriginalLanguage    string                  `json:"original_language"`
		IMDbID              string                  `json:"imdb_id"`
		Genres              []struct{ Name string } `json:"genres"`
		ProductionCompanies []struct{ Name string } `json:"production_companies"`
		Networks            []struct{ Name string } `json:"networks"`
		CreatedBy           []struct {
			Name        string `json:"name"`
			ProfilePath string `json:"profile_path"`
		} `json:"created_by"`
		NextEpisode *struct {
			AirDate       string `json:"air_date"`
			EpisodeNumber int    `json:"episode_number"`
		} `json:"next_episode_to_air"`
		Seasons []struct {
			SeasonNumber int    `json:"season_number"`
			EpisodeCount int    `json:"episode_count"`
			Name         string `json:"name"`
			AirDate      string `json:"air_date"`
		} `json:"seasons"`
		Credits struct {
			Cast []struct {
				Name        string `json:"name"`
				Character   string `json:"character"`
				ProfilePath string `json:"profile_path"`
				ID          int    `json:"id"`
			} `json:"cast"`
			Crew []struct {
				Name        string `json:"name"`
				Job         string `json:"job"`
				ProfilePath string `json:"profile_path"`
				ID          int    `json:"id"`
			} `json:"crew"`
		} `json:"credits"`
		ExternalIDs struct {
			IMDbID string `json:"imdb_id"`
			TVDBID int    `json:"tvdb_id"`
		} `json:"external_ids"`
		ReleaseDates struct {
			Results []struct {
				ISO          string `json:"iso_3166_1"`
				ReleaseDates []struct {
					Certification string `json:"certification"`
				} `json:"release_dates"`
			} `json:"results"`
		} `json:"release_dates"`
		ContentRatings struct {
			Results []struct {
				ISO    string `json:"iso_3166_1"`
				Rating string `json:"rating"`
			} `json:"results"`
		} `json:"content_ratings"`
		Videos struct {
			Results []meta.TMDBVideo `json:"results"`
		} `json:"videos"`
		Recommendations struct {
			Results []struct {
				ID           int    `json:"id"`
				Title        string `json:"title"`
				Name         string `json:"name"`
				PosterPath   string `json:"poster_path"`
				ReleaseDate  string `json:"release_date"`
				FirstAirDate string `json:"first_air_date"`
				Adult        bool   `json:"adult"`
			} `json:"results"`
		} `json:"recommendations"`
	}
	if err := meta.GetJSON(ctx, meta.TMDBURL(ctx, "/"+kind+"/"+url.PathEscape(id), "append_to_response=credits,external_ids,release_dates,content_ratings,recommendations,videos"), &d, meta.TMDBHeaders(ctx)); err != nil {
		return nil, err
	}
	page := fmt.Sprintf("https://www.themoviedb.org/%s/%d", kind, d.ID)
	img := func(p, size string) string {
		if p == "" {
			return ""
		}
		return "https://image.tmdb.org/t/p/" + size + p
	}
	mt := core.Movie
	if kind == "tv" {
		mt = core.TV
	}
	if d.Overview == "" && meta.Lang(ctx) != "en" { // not translated yet: the English description
		var en struct {
			Overview string `json:"overview"`
		}
		if meta.GetJSON(ctx, meta.TMDBURL(ctx, "/"+kind+"/"+url.PathEscape(id), "language=en-US"), &en, meta.TMDBHeaders(ctx)) == nil {
			d.Overview = en.Overview
		}
	}
	md := &core.Media{Type: mt, Title: meta.FirstNonEmpty(d.Title, d.Name), OriginalTitle: meta.FirstNonEmpty(d.OriginalTitle, d.OriginalName), Description: d.Overview,
		CoverURL: img(d.PosterPath, "w780"), BackdropURL: img(d.BackdropPath, "original"), ReleaseDate: core.NormDate(meta.FirstNonEmpty(d.ReleaseDate, d.FirstAir)),
		IsAdult: d.Adult, Language: d.OriginalLanguage, AirStatus: d.Status, Extra: map[string]string{}}
	if d.Tagline != "" {
		md.Extra["tagline"] = d.Tagline
	}
	if d.Homepage != "" {
		md.Extra["homepage"] = d.Homepage
	}
	if v := meta.BestTMDBTrailer(d.Videos.Results); v != "" {
		md.Extra["trailer"] = v
	}
	var recs []map[string]any
	for _, x := range d.Recommendations.Results {
		if len(recs) >= 8 {
			break
		}
		y := meta.Atoi(meta.FirstNonEmpty(d4(x.ReleaseDate), d4(x.FirstAirDate)))
		cover := ""
		if x.PosterPath != "" {
			cover = "https://image.tmdb.org/t/p/w342" + x.PosterPath
		}
		recs = append(recs, map[string]any{"t": meta.FirstNonEmpty(x.Title, x.Name), "c": cover, "p": "tmdb", "id": strconv.Itoa(x.ID), "y": y, "type": string(mt), "adult": x.Adult})
	}
	if len(recs) > 0 {
		md.Extra["recs"] = string(meta.MustJSON(recs))
		md.SetSource("recs", "TMDB", page)
	}

	if mt == core.Movie {
		md.Runtime, md.TotalUnits = d.Runtime, 1
	} else {
		md.TotalUnits, md.TotalSeasons, md.EndDate = d.NumEpisodes, d.NumSeasons, core.NormDate(d.LastAir)
		if len(d.EpisodeRunTime) > 0 {
			md.Runtime = d.EpisodeRunTime[0]
		}
		if d.Status == "Returning Series" {
			md.AirStatus = "Releasing"
		}
		if d.NextEpisode != nil && d.NextEpisode.AirDate != "" {
			md.NextAirAt = d.NextEpisode.AirDate + "T00:00:00Z"
			md.NextEpisode = d.NextEpisode.EpisodeNumber
		}
		for _, n := range d.Networks {
			md.Studios = append(md.Studios, n.Name)
		}
		for _, se := range d.Seasons {
			if se.SeasonNumber > 0 && se.EpisodeCount > 0 {
				md.Seasons = append(md.Seasons, core.Season{Number: se.SeasonNumber, Episodes: se.EpisodeCount, Title: se.Name, AirDate: se.AirDate})
			}
		}
		for _, c := range d.CreatedBy {
			md.Creators = append(md.Creators, core.Person{Name: c.Name, Role: "Creator", Image: img(c.ProfilePath, "w185")})
		}
	}
	for _, g := range d.Genres {
		md.Genres = append(md.Genres, g.Name)
	}
	for _, c := range d.ProductionCompanies {
		if len(md.Studios) < 4 {
			md.Studios = append(md.Studios, c.Name)
		}
	}
	for i, c := range d.Credits.Cast {
		p := core.Person{Name: c.Name, Character: c.Character, Image: img(c.ProfilePath, "w185"), URL: fmt.Sprintf("https://www.themoviedb.org/person/%d", c.ID)}
		if md.AllCast = append(md.AllCast, p); i < 18 {
			md.Cast = append(md.Cast, p)
		}
	}
	for _, c := range d.Credits.Crew {
		p := core.Person{Name: c.Name, Role: c.Job, Image: img(c.ProfilePath, "w185"), URL: fmt.Sprintf("https://www.themoviedb.org/person/%d", c.ID)}
		md.AllStaff = append(md.AllStaff, p)
		if c.Job == "Director" && mt == core.Movie {
			md.Creators = append(md.Creators, p)
		} else if (c.Job == "Screenplay" || c.Job == "Writer" || c.Job == "Producer" || c.Job == "Original Music Composer" || c.Job == "Director of Photography" || c.Job == "Novel") && len(md.Staff) < 16 {
			md.Staff = append(md.Staff, p)
		}
	}
	md.AddID("tmdb", kind+":"+strconv.Itoa(d.ID), page)
	if imdb := meta.FirstNonEmpty(d.IMDbID, d.ExternalIDs.IMDbID); imdb != "" {
		md.AddID("imdb", imdb, "https://www.imdb.com/title/"+imdb+"/")
	}
	if d.ExternalIDs.TVDBID > 0 {
		md.AddID("tvdb", strconv.Itoa(d.ExternalIDs.TVDBID), "")
	}
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "staff", "genres", "year", "runtime", "total"} {
		md.SetSource(f, "TMDB", page)
	}
	md.SetRating("TMDB", d.VoteAverage*10, d.VoteCount, page)
	// the age rating of your region, or the US one when your region has none
	for _, want := range []string{meta.Region(ctx), "US"} {
		found := false
		for _, rr := range d.ReleaseDates.Results {
			if rr.ISO == want {
				for _, x := range rr.ReleaseDates {
					if x.Certification != "" {
						md.SetAge(x.Certification, "TMDB ("+want+")", page)
						found = true
						break
					}
				}
			}
		}
		for _, cr := range d.ContentRatings.Results {
			if cr.ISO == want && cr.Rating != "" {
				md.SetAge(cr.Rating, "TMDB ("+want+")", page)
				found = true
			}
		}
		if found {
			break
		}
	}
	if d.Adult {
		md.SetAge("18+", "TMDB", page)
	}
	return md, nil
}

// d4 is the year part of a YYYY-MM-DD date.
func d4(s string) string {
	if len(s) >= 4 {
		return s[:4]
	}
	return ""
}

func init() { meta.Register(&TMDB{}) }
