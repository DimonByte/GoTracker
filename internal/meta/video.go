package meta

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

func unixRFC(sec int64) string { return time.Unix(sec, 0).UTC().Format(time.RFC3339) }

// ======================= TVmaze (no key) =======================

// TVMaze provider.
type TVMaze struct{}

func (TVMaze) Key() string             { return "tvmaze" }
func (TVMaze) Name() string            { return "TVmaze" }
func (TVMaze) Types() []core.MediaType { return []core.MediaType{core.TV} }
func (TVMaze) KeySetting() string      { return "" }
func (TVMaze) KeyRequired() bool       { return false }

type tvmShow struct {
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

func (TVMaze) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out []struct {
		Show tvmShow `json:"show"`
	}
	if err := GetJSON(ctx, "https://api.tvmaze.com/search/shows?q="+Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, s := range out {
		r := Result{ID: strconv.Itoa(s.Show.ID), Title: s.Show.Name, Year: core.YearOf(s.Show.Premiered), Description: CleanText(s.Show.Summary),
			Rating: s.Show.Rating.Average * 10, Format: s.Show.Type, URL: s.Show.URL}
		if s.Show.Image != nil {
			r.Cover = firstNonEmpty(s.Show.Image.Original, s.Show.Image.Medium)
		}
		if s.Show.Network != nil {
			r.Creator = s.Show.Network.Name
		} else if s.Show.WebChannel != nil {
			r.Creator = s.Show.WebChannel.Name
		}
		res = append(res, r)
	}
	return res, nil
}

func (TVMaze) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var s tvmShow
	if err := GetJSON(ctx, "https://api.tvmaze.com/shows/"+Q(id)+"?embed[]=cast&embed[]=crew&embed[]=episodes&embed[]=nextepisode&embed[]=images", &s, nil); err != nil {
		return nil, err
	}
	md := &core.Media{Type: core.TV, Title: s.Name, Description: s.Summary, ReleaseDate: core.NormDate(s.Premiered), EndDate: core.NormDate(s.Ended),
		Genres: s.Genres, Language: s.Language, Format: s.Type, Runtime: firstPos(s.AverageRuntime, s.Runtime), AirStatus: s.Status, Extra: map[string]string{}}
	if s.Status == "Running" {
		md.AirStatus = "Releasing"
	}
	if s.OfficialSite != "" {
		md.Extra["homepage"] = s.OfficialSite
	}
	if s.Image != nil {
		md.CoverURL = firstNonEmpty(s.Image.Original, s.Image.Medium)
	}
	if s.Network != nil {
		md.Studios = append(md.Studios, s.Network.Name)
		if s.Network.Country != nil {
			md.Country = s.Network.Country.Code
		}
	}
	if s.WebChannel != nil {
		md.Studios = append(md.Studios, s.WebChannel.Name)
	}
	seasons := map[int]bool{}
	for _, e := range s.Embedded.Episodes {
		if e.Type == "significant_special" || e.Number == 0 {
			continue
		}
		md.TotalUnits++
		seasons[e.Season] = true
	}
	md.TotalSeasons = len(seasons)
	if ne := s.Embedded.NextEpisode; ne != nil && ne.Airstamp != "" {
		md.NextAirAt = ne.Airstamp
		md.NextEpisode = ne.Number
		md.Extra["next_episode_label"] = fmt.Sprintf("S%02dE%02d", ne.Season, ne.Number)
	}
	for _, img := range s.Embedded.Images {
		if img.Type == "background" {
			if r, ok := img.Resolutions["original"]; ok {
				md.BackdropURL = r.URL
				if img.Main {
					break
				}
			}
		}
	}
	for i, c := range s.Embedded.Cast {
		if i >= 18 {
			break
		}
		p := core.Person{Name: c.Person.Name, Character: c.Character.Name, URL: c.Person.URL}
		if c.Person.Image != nil {
			p.Image = c.Person.Image.Medium
		} else if c.Character.Image != nil {
			p.Image = c.Character.Image.Medium
		}
		md.Cast = append(md.Cast, p)
	}
	for _, c := range s.Embedded.Crew {
		p := core.Person{Name: c.Person.Name, Role: c.Type, URL: c.Person.URL}
		if c.Person.Image != nil {
			p.Image = c.Person.Image.Medium
		}
		if c.Type == "Creator" || c.Type == "Developer" {
			md.Creators = append(md.Creators, p)
		} else if len(md.Staff) < 16 {
			md.Staff = append(md.Staff, p)
		}
	}
	md.AddID("tvmaze", strconv.Itoa(s.ID), s.URL)
	if s.Externals.IMDb != "" {
		md.AddID("imdb", s.Externals.IMDb, "https://www.imdb.com/title/"+s.Externals.IMDb+"/")
	}
	if s.Externals.TheTVDB > 0 {
		md.AddID("tvdb", strconv.Itoa(s.Externals.TheTVDB), fmt.Sprintf("https://thetvdb.com/?tab=series&id=%d", s.Externals.TheTVDB))
	}
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "staff", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "TVmaze", s.URL)
	}
	md.SetRating("TVmaze", s.Rating.Average*10, 0, s.URL)
	// Enrich with IMDb rating via Cinemeta (no key).
	if s.Externals.IMDb != "" {
		if cm, err := (Cinemeta{}).Get(ctx, s.Externals.IMDb, core.TV); err == nil {
			if r, ok := cm.Ratings["IMDb"]; ok {
				md.SetRating("IMDb", r.Score, r.Count, r.URL)
			}
			if md.BackdropURL == "" && cm.BackdropURL != "" {
				md.BackdropURL = cm.BackdropURL
				md.SetSource("backdrop", "Cinemeta", cm.Sources["backdrop"].URL)
			}
		}
	}
	return md, nil
}

func tvmazeLookup(ctx context.Context, kind, id string) (string, error) {
	param := "imdb"
	if kind == "tvdb" {
		param = "thetvdb"
	}
	var s tvmShow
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
	var s tvmShow
	if err := GetJSON(ctx, "https://api.tvmaze.com/singlesearch/shows?q="+Q(title), &s, nil); err != nil {
		return "", err
	}
	if s.ID == 0 {
		return "", errors.New("not found")
	}
	return strconv.Itoa(s.ID), nil
}

// ======================= Cinemeta (IMDb-based, no key) =======================

// Cinemeta provider (Stremio's public IMDb metadata service).
type Cinemeta struct{}

func (Cinemeta) Key() string             { return "cinemeta" }
func (Cinemeta) Name() string            { return "Cinemeta (IMDb)" }
func (Cinemeta) Types() []core.MediaType { return []core.MediaType{core.Movie, core.TV} }
func (Cinemeta) KeySetting() string      { return "" }
func (Cinemeta) KeyRequired() bool       { return false }

type cmMeta struct {
	ID          string   `json:"id"`
	IMDbID      string   `json:"imdb_id"`
	Type        string   `json:"type"`
	Name        string   `json:"name"`
	Poster      string   `json:"poster"`
	Background  string   `json:"background"`
	Logo        string   `json:"logo"`
	Description string   `json:"description"`
	ReleaseInfo string   `json:"releaseInfo"`
	Year        string   `json:"year"`
	Released    string   `json:"released"`
	Runtime     string   `json:"runtime"`
	Genres      []string `json:"genres"`
	Genre       []string `json:"genre"`
	Cast        []string `json:"cast"`
	Director    []string `json:"director"`
	Writer      []string `json:"writer"`
	IMDbRating  string   `json:"imdbRating"`
	Country     string   `json:"country"`
	Awards      string   `json:"awards"`
	Status      string   `json:"status"`
	MovieDBID   int      `json:"moviedb_id"`
	Videos      []struct {
		Season   int    `json:"season"`
		Episode  int    `json:"episode"`
		Number   int    `json:"number"`
		Released string `json:"released"`
	} `json:"videos"`
	TrailerStreams []struct {
		YtID string `json:"ytId"`
	} `json:"trailerStreams"`
}

func cmType(t core.MediaType) string {
	if t == core.TV {
		return "series"
	}
	return "movie"
}

func (Cinemeta) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct{ Metas []cmMeta }
	u := fmt.Sprintf("https://v3-cinemeta.strem.io/catalog/%s/top/search=%s.json", cmType(t), url.PathEscape(q))
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, m := range out.Metas {
		id := firstNonEmpty(m.IMDbID, m.ID)
		r := Result{ID: id, Title: m.Name, Year: core.YearOf(firstNonEmpty(m.ReleaseInfo, m.Year)), Cover: m.Poster, Description: m.Description,
			URL: "https://www.imdb.com/title/" + id + "/"}
		if f, err := strconv.ParseFloat(m.IMDbRating, 64); err == nil {
			r.Rating = f * 10
		}
		res = append(res, r)
	}
	return res, nil
}

func (Cinemeta) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct{ Meta cmMeta }
	if err := GetJSON(ctx, fmt.Sprintf("https://v3-cinemeta.strem.io/meta/%s/%s.json", cmType(t), url.PathEscape(id)), &out, nil); err != nil {
		return nil, err
	}
	m := out.Meta
	if m.Name == "" {
		// The id may belong to the other kind (movie vs series).
		other := core.TV
		if t == core.TV {
			other = core.Movie
		}
		if err := GetJSON(ctx, fmt.Sprintf("https://v3-cinemeta.strem.io/meta/%s/%s.json", cmType(other), url.PathEscape(id)), &out, nil); err != nil || out.Meta.Name == "" {
			return nil, errors.New("not found on Cinemeta")
		}
		m = out.Meta
		t = other
	}
	imdb := firstNonEmpty(m.IMDbID, m.ID)
	page := "https://www.imdb.com/title/" + imdb + "/"
	md := &core.Media{Type: t, Title: m.Name, Description: m.Description, CoverURL: m.Poster, BackdropURL: m.Background, Runtime: ParseRuntime(m.Runtime),
		Genres: m.Genres, Country: m.Country, ReleaseDate: core.NormDate(m.Released), Year: core.YearOf(firstNonEmpty(m.ReleaseInfo, m.Year)), Extra: map[string]string{}}
	if len(md.Genres) == 0 {
		md.Genres = m.Genre
	}
	if m.Awards != "" {
		md.Extra["awards"] = m.Awards
	}
	if m.Logo != "" {
		md.Extra["logo"] = m.Logo
	}
	if len(m.TrailerStreams) > 0 {
		md.Extra["trailer"] = "https://www.youtube.com/embed/" + m.TrailerStreams[0].YtID
	}
	for _, c := range m.Cast {
		md.Cast = append(md.Cast, core.Person{Name: c, URL: "https://www.imdb.com/find/?q=" + url.QueryEscape(c)})
	}
	for _, d := range m.Director {
		md.Creators = append(md.Creators, core.Person{Name: d, Role: "Director"})
	}
	for _, w := range m.Writer {
		md.Staff = append(md.Staff, core.Person{Name: w, Role: "Writer"})
	}
	if t == core.TV {
		seasons := map[int]bool{}
		for _, v := range m.Videos {
			if v.Season > 0 {
				md.TotalUnits++
				seasons[v.Season] = true
			}
		}
		md.TotalSeasons = len(seasons)
		if strings.Contains(m.ReleaseInfo, "–") && strings.HasSuffix(m.ReleaseInfo, "–") {
			md.AirStatus = "Releasing"
		}
	} else {
		md.TotalUnits = 1
	}
	md.AddID("imdb", imdb, page)
	if m.MovieDBID > 0 {
		kind := "movie"
		if t == core.TV {
			kind = "tv"
		}
		md.AddID("tmdb", kind+":"+strconv.Itoa(m.MovieDBID), fmt.Sprintf("https://www.themoviedb.org/%s/%d", kind, m.MovieDBID))
	}
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "genres", "year", "runtime", "total"} {
		md.SetSource(f, "Cinemeta / IMDb", page)
	}
	if f, err := strconv.ParseFloat(m.IMDbRating, 64); err == nil {
		md.SetRating("IMDb", f*10, 0, page)
	}
	return md, nil
}

// ======================= IMDb suggestion search (no key) =======================

// IMDb provider: uses IMDb's public suggestion endpoint for search and Cinemeta for details.
type IMDb struct{}

func (IMDb) Key() string             { return "imdb" }
func (IMDb) Name() string            { return "IMDb" }
func (IMDb) Types() []core.MediaType { return []core.MediaType{core.Movie, core.TV} }
func (IMDb) KeySetting() string      { return "" }
func (IMDb) KeyRequired() bool       { return false }

func (IMDb) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	first := strings.ToLower(string([]rune(q)[0]))
	var out struct {
		D []struct {
			ID  string `json:"id"`
			L   string `json:"l"`
			Y   int    `json:"y"`
			Q   string `json:"q"`
			QID string `json:"qid"`
			S   string `json:"s"`
			I   *struct {
				ImageURL string `json:"imageUrl"`
			} `json:"i"`
		} `json:"d"`
	}
	if err := GetJSON(ctx, fmt.Sprintf("https://v3.sg.media-imdb.com/suggestion/%s/%s.json", url.PathEscape(first), url.PathEscape(q)), &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, d := range out.D {
		if !strings.HasPrefix(d.ID, "tt") {
			continue
		}
		isTV := strings.Contains(d.QID, "tvSeries") || strings.Contains(d.QID, "tvMiniSeries")
		if (t == core.TV) != isTV || d.QID == "tvEpisode" || d.QID == "videoGame" {
			continue
		}
		r := Result{ID: d.ID, Title: d.L, Year: d.Y, Format: d.Q, Creator: d.S, URL: "https://www.imdb.com/title/" + d.ID + "/"}
		if d.I != nil {
			r.Cover = d.I.ImageURL
		}
		res = append(res, r)
	}
	return res, nil
}

func (IMDb) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	if t == core.TV {
		// prefer TVmaze for episode data, fall back to Cinemeta
		if tid, err := tvmazeLookup(ctx, "imdb", id); err == nil {
			if m, err := (TVMaze{}).Get(ctx, tid, t); err == nil {
				return m, nil
			}
		}
	}
	return Cinemeta{}.Get(ctx, id, t)
}

// ======================= TMDB (optional free API key) =======================

// TMDB provider (requires a free API key; optional).
type TMDB struct{}

func (TMDB) Key() string             { return "tmdb" }
func (TMDB) Name() string            { return "TMDB" }
func (TMDB) Types() []core.MediaType { return []core.MediaType{core.Movie, core.TV} }
func (TMDB) KeySetting() string      { return "tmdb_api_key" }
func (TMDB) KeyRequired() bool       { return true }

func tmdbURL(path string, params string) string {
	key := setting("tmdb_api_key")
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	u := "https://api.themoviedb.org/3" + path + sep + "api_key=" + url.QueryEscape(key)
	if params != "" {
		u += "&" + params
	}
	return u
}

func tmdbHeaders() map[string]string {
	key := setting("tmdb_api_key")
	if strings.HasPrefix(key, "eyJ") { // v4 read access token
		return map[string]string{"Authorization": "Bearer " + key}
	}
	return nil
}

func (TMDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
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
	if err := GetJSON(ctx, tmdbURL("/search/"+kind, "query="+Q(q)+"&include_adult="+strconv.FormatBool(adult)), &out, tmdbHeaders()); err != nil {
		return nil, err
	}
	var res []Result
	for _, r := range out.Results {
		x := Result{ID: kind + ":" + strconv.Itoa(r.ID), Title: firstNonEmpty(r.Title, r.Name), AltTitle: firstNonEmpty(r.OriginalTitle, r.OriginalName),
			Year: core.YearOf(firstNonEmpty(r.ReleaseDate, r.FirstAir)), Description: r.Overview, Rating: r.VoteAverage * 10, IsAdult: r.Adult,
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
	}
	if err := GetJSON(ctx, tmdbURL("/"+kind+"/"+url.PathEscape(id), "append_to_response=credits,external_ids,release_dates,content_ratings"), &d, tmdbHeaders()); err != nil {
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
	md := &core.Media{Type: mt, Title: firstNonEmpty(d.Title, d.Name), OriginalTitle: firstNonEmpty(d.OriginalTitle, d.OriginalName), Description: d.Overview,
		CoverURL: img(d.PosterPath, "w780"), BackdropURL: img(d.BackdropPath, "original"), ReleaseDate: core.NormDate(firstNonEmpty(d.ReleaseDate, d.FirstAir)),
		IsAdult: d.Adult, Language: d.OriginalLanguage, AirStatus: d.Status, Extra: map[string]string{}}
	if d.Tagline != "" {
		md.Extra["tagline"] = d.Tagline
	}
	if d.Homepage != "" {
		md.Extra["homepage"] = d.Homepage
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
		if i >= 18 {
			break
		}
		md.Cast = append(md.Cast, core.Person{Name: c.Name, Character: c.Character, Image: img(c.ProfilePath, "w185"), URL: fmt.Sprintf("https://www.themoviedb.org/person/%d", c.ID)})
	}
	for _, c := range d.Credits.Crew {
		p := core.Person{Name: c.Name, Role: c.Job, Image: img(c.ProfilePath, "w185"), URL: fmt.Sprintf("https://www.themoviedb.org/person/%d", c.ID)}
		if c.Job == "Director" && mt == core.Movie {
			md.Creators = append(md.Creators, p)
		} else if (c.Job == "Screenplay" || c.Job == "Writer" || c.Job == "Producer" || c.Job == "Original Music Composer" || c.Job == "Director of Photography" || c.Job == "Novel") && len(md.Staff) < 16 {
			md.Staff = append(md.Staff, p)
		}
	}
	md.AddID("tmdb", kind+":"+strconv.Itoa(d.ID), page)
	if imdb := firstNonEmpty(d.IMDbID, d.ExternalIDs.IMDbID); imdb != "" {
		md.AddID("imdb", imdb, "https://www.imdb.com/title/"+imdb+"/")
	}
	if d.ExternalIDs.TVDBID > 0 {
		md.AddID("tvdb", strconv.Itoa(d.ExternalIDs.TVDBID), "")
	}
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "staff", "genres", "year", "runtime", "total"} {
		md.SetSource(f, "TMDB", page)
	}
	md.SetRating("TMDB", d.VoteAverage*10, d.VoteCount, page)
	for _, rr := range d.ReleaseDates.Results {
		if rr.ISO == "US" {
			for _, x := range rr.ReleaseDates {
				if x.Certification != "" {
					md.SetAge(x.Certification, "TMDB (US)", page)
					break
				}
			}
		}
	}
	for _, cr := range d.ContentRatings.Results {
		if cr.ISO == "US" && cr.Rating != "" {
			md.SetAge(cr.Rating, "TMDB (US)", page)
		}
	}
	if d.Adult {
		md.SetAge("18+", "TMDB", page)
	}
	return md, nil
}
