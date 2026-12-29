// Package tvdb is TheTVDB v4 data provider: TV shows, movies and anime,
// with episode lists. Needs an API key (and a PIN for some keys). The sign-in
// headers live in meta (TVDBHeaders) because episode lists use them too.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: TV, Movies, Anime.
package tvdb

import (
	"context"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"strconv"
	"strings"
)

// ======================= TheTVDB v4 (API key, optional subscriber PIN) =======================

// TVDB provider (TV and movies). Key: thetvdb.com → Dashboard → API keys.
type TVDB struct{}

func (TVDB) Key() string             { return "tvdb" }
func (TVDB) Name() string            { return "TheTVDB" }
func (TVDB) Types() []core.MediaType { return []core.MediaType{core.TV, core.Movie, core.Anime} }
func (TVDB) KeySetting() string      { return "tvdb_api_key" }
func (TVDB) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Data Providers → Global metadata.
func (TVDB) ExtraKeys() []string { return []string{"tvdb_pin"} }

func (TVDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	h, err := meta.TVDBHeaders(ctx)
	if err != nil {
		return nil, err
	}
	kind := "series"
	if t == core.Movie {
		kind = "movie"
	}
	var out struct {
		Data []struct {
			TVDBID       string            `json:"tvdb_id"`
			Name         string            `json:"name"`
			Year         string            `json:"year"`
			ImageURL     string            `json:"image_url"`
			Overview     string            `json:"overview"`
			Translations map[string]string `json:"translations"`
			Overviews    map[string]string `json:"overviews"`
			Network      string            `json:"network"`
		} `json:"data"`
	}
	if err := meta.GetJSON(ctx, "https://api4.thetvdb.com/v4/search?type="+kind+"&limit=20&query="+meta.Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, d := range out.Data {
		res = append(res, meta.Result{ID: kind + ":" + d.TVDBID, Title: meta.FirstNonEmpty(d.Translations["eng"], d.Name), AltTitle: d.Name, Year: meta.Atoi(d.Year),
			Cover: d.ImageURL, Description: meta.FirstNonEmpty(d.Overviews["eng"], d.Overview), Creator: d.Network,
			URL: "https://thetvdb.com/dereferrer/" + kind + "/" + d.TVDBID})
	}
	return res, nil
}

func (TVDB) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := meta.TVDBHeaders(ctx)
	if err != nil {
		return nil, err
	}
	kind := "series"
	if t == core.Movie {
		kind = "movie"
	}
	if i := strings.Index(id, ":"); i > 0 {
		kind, id = id[:i], id[i+1:]
	}
	path := "series"
	if kind == "movie" {
		path = "movies"
	}
	var out struct {
		Data struct {
			ID               int    `json:"id"`
			Name             string `json:"name"`
			Slug             string `json:"slug"`
			Image            string `json:"image"`
			Year             string `json:"year"`
			FirstAired       string `json:"firstAired"`
			LastAired        string `json:"lastAired"`
			AverageRuntime   int    `json:"averageRuntime"`
			Runtime          int    `json:"runtime"`
			OriginalCountry  string `json:"originalCountry"`
			OriginalLanguage string `json:"originalLanguage"`
			Status           struct {
				Name string `json:"name"`
			} `json:"status"`
			Genres []struct {
				Name string `json:"name"`
			} `json:"genres"`
			Artworks []struct {
				Type  int     `json:"type"`
				Image string  `json:"image"`
				Score float64 `json:"score"`
			} `json:"artworks"`
			Characters []struct {
				Name         string `json:"name"`
				PeopleName   string `json:"personName"`
				Image        string `json:"image"`
				PersonImgURL string `json:"personImgURL"`
				Type         int    `json:"type"`
				PeopleType   string `json:"peopleType"`
				Sort         int    `json:"sort"`
			} `json:"characters"`
			RemoteIDs []struct {
				ID         string `json:"id"`
				SourceName string `json:"sourceName"`
			} `json:"remoteIds"`
			OriginalNetwork *struct {
				Name string `json:"name"`
			} `json:"originalNetwork"`
			Translations struct {
				NameTranslations []struct {
					Language string `json:"language"`
					Name     string `json:"name"`
				} `json:"nameTranslations"`
				OverviewTranslations []struct {
					Language string `json:"language"`
					Overview string `json:"overview"`
				} `json:"overviewTranslations"`
			} `json:"translations"`
			ContentRatings []struct {
				Name    string `json:"name"`
				Country string `json:"country"`
			} `json:"contentRatings"`
		} `json:"data"`
	}
	if err := meta.GetJSON(ctx, "https://api4.thetvdb.com/v4/"+path+"/"+url.PathEscape(id)+"/extended?meta=translations&short=false", &out, h); err != nil {
		return nil, err
	}
	d := out.Data
	page := "https://thetvdb.com/" + path + "/" + d.Slug
	mt := t
	if kind == "movie" {
		mt = core.Movie
	}
	md := &core.Media{Type: mt, Title: d.Name, CoverURL: d.Image, ReleaseDate: core.NormDate(d.FirstAired), EndDate: core.NormDate(d.LastAired),
		Runtime: meta.FirstPos(d.AverageRuntime, d.Runtime), Country: d.OriginalCountry, Language: d.OriginalLanguage, AirStatus: d.Status.Name}
	if md.AirStatus == "Continuing" {
		md.AirStatus = "Releasing"
	}
	if md.Year == 0 {
		md.Year = meta.Atoi(d.Year)
	}
	for _, n := range d.Translations.NameTranslations {
		if n.Language == "eng" && n.Name != "" {
			if n.Name != md.Title {
				md.OriginalTitle = md.Title
			}
			md.Title = n.Name
		}
	}
	for _, o := range d.Translations.OverviewTranslations {
		if o.Language == "eng" {
			md.Description = o.Overview
		}
	}
	for _, g := range d.Genres {
		md.Genres = append(md.Genres, g.Name)
	}
	best := -1.0
	for _, a := range d.Artworks {
		if (a.Type == 3 || a.Type == 15) && a.Score > best { // series/movie backgrounds
			md.BackdropURL, best = a.Image, a.Score
		}
	}
	for _, c := range d.Characters {
		if c.PeopleType != "" && c.PeopleType != "Actor" || len(md.Cast) >= 18 {
			continue
		}
		p := core.Person{Name: c.PeopleName, Character: c.Name, Image: meta.FirstNonEmpty(c.PersonImgURL, c.Image)}
		if c.Image != "" && c.PersonImgURL != "" && c.Image != c.PersonImgURL { // both faces
			p.Image, p.ActorImage = c.Image, c.PersonImgURL
		}
		md.Cast = append(md.Cast, p)
	}
	if d.OriginalNetwork != nil {
		md.Studios = []string{d.OriginalNetwork.Name}
	}
	for _, cr := range d.ContentRatings {
		if cr.Country == "usa" {
			md.SetAge(cr.Name, "TheTVDB (US)", page)
		}
	}
	for _, r := range d.RemoteIDs {
		switch r.SourceName {
		case "IMDB":
			md.AddID("imdb", r.ID, "https://www.imdb.com/title/"+r.ID+"/")
		case "TheMovieDB.com":
			k := "tv"
			if mt == core.Movie {
				k = "movie"
			}
			md.AddID("tmdb", k+":"+r.ID, "")
		}
	}
	if path == "series" {
		var eps struct {
			Data struct {
				Episodes []struct {
					SeasonNumber int    `json:"seasonNumber"`
					Number       int    `json:"number"`
					Aired        string `json:"aired"`
				} `json:"episodes"`
			} `json:"data"`
		}
		if meta.GetJSON(ctx, "https://api4.thetvdb.com/v4/series/"+url.PathEscape(id)+"/episodes/default?page=0", &eps, h) == nil {
			per := map[int]int{}
			maxS := 0
			for _, e := range eps.Data.Episodes {
				if e.SeasonNumber > 0 && e.Number > 0 {
					per[e.SeasonNumber]++
					md.TotalUnits++
					if e.SeasonNumber > maxS {
						maxS = e.SeasonNumber
					}
				}
			}
			for n := 1; n <= maxS; n++ {
				if per[n] > 0 {
					md.Seasons = append(md.Seasons, core.Season{Number: n, Episodes: per[n]})
				}
			}
			md.TotalSeasons = len(md.Seasons)
		}
	} else {
		md.TotalUnits = 1
	}
	md.AddID("tvdb", strconv.Itoa(d.ID), page)
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "TheTVDB", page)
	}
	return md, nil
}

func init() { meta.Register(&TVDB{}) }
