package meta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Optional providers that need your own (free) credentials.
// Each one is disabled until the keys are filled in under Admin → Providers.

type cachedToken struct {
	mu     sync.Mutex
	tokens map[string]tokenEntry // by credentials: each user may bring their own key
}

type tokenEntry struct {
	token   string
	expires time.Time
}

func (c *cachedToken) get(key string, fetch func() (string, time.Duration, error)) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t, ok := c.tokens[key]; ok && t.token != "" && time.Now().Before(t.expires) {
		return t.token, nil
	}
	tok, ttl, err := fetch()
	if err != nil {
		return "", err
	}
	if c.tokens == nil {
		c.tokens = map[string]tokenEntry{}
	}
	c.tokens[key] = tokenEntry{tok, time.Now().Add(ttl - time.Minute)}
	return tok, nil
}

// ======================= IGDB (Twitch client id + secret) =======================

// IGDB provider (games). Credentials: dev.twitch.tv → Register application.
type IGDB struct{}

func (IGDB) Key() string             { return "igdb" }
func (IGDB) Name() string            { return "IGDB" }
func (IGDB) Types() []core.MediaType { return []core.MediaType{core.Game, core.VN} }
func (IGDB) KeySetting() string      { return "igdb_client_id" }
func (IGDB) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Admin → Providers.
func (IGDB) ExtraKeys() []string { return []string{"igdb_client_secret"} }

var igdbToken cachedToken

func igdbAuth(ctx context.Context) (map[string]string, error) {
	id, secret := settingCtx(ctx, "igdb_client_id"), settingCtx(ctx, "igdb_client_secret")
	if id == "" || secret == "" {
		return nil, ErrNeedsKey
	}
	tok, err := igdbToken.get(id+secret, func() (string, time.Duration, error) {
		var out struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
		}
		u := "https://id.twitch.tv/oauth2/token?grant_type=client_credentials&client_id=" + url.QueryEscape(id) + "&client_secret=" + url.QueryEscape(secret)
		data, err := Do(ctx, "POST", u, []byte{}, nil)
		if err != nil {
			return "", 0, fmt.Errorf("Twitch login for IGDB failed: %w", err)
		}
		if err := json.Unmarshal(data, &out); err != nil || out.AccessToken == "" {
			return "", 0, errors.New("Twitch did not return an IGDB token — check the client id/secret")
		}
		return out.AccessToken, time.Duration(out.ExpiresIn) * time.Second, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{"Client-ID": id, "Authorization": "Bearer " + tok, "Content-Type": "text/plain"}, nil
}

func igdbQuery(ctx context.Context, endpoint, body string, out any) error {
	h, err := igdbAuth(ctx)
	if err != nil {
		return err
	}
	data, err := Do(ctx, "POST", "https://api.igdb.com/v4/"+endpoint, []byte(body), h)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

type igdbGame struct {
	ID               int     `json:"id"`
	Name             string  `json:"name"`
	Summary          string  `json:"summary"`
	Storyline        string  `json:"storyline"`
	FirstReleaseDate int64   `json:"first_release_date"`
	TotalRating      float64 `json:"total_rating"`
	TotalRatingCount int     `json:"total_rating_count"`
	AggregatedRating float64 `json:"aggregated_rating"`
	URL              string  `json:"url"`
	Cover            *struct {
		ImageID string `json:"image_id"`
	} `json:"cover"`
	Artworks []struct {
		ImageID string `json:"image_id"`
	} `json:"artworks"`
	Screenshots []struct {
		ImageID string `json:"image_id"`
	} `json:"screenshots"`
	Genres []struct{ Name string } `json:"genres"`
	Themes []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"themes"`
	Platforms []struct {
		Name         string `json:"name"`
		Abbreviation string `json:"abbreviation"`
	} `json:"platforms"`
	InvolvedCompanies []struct {
		Developer bool `json:"developer"`
		Publisher bool `json:"publisher"`
		Company   struct {
			Name string `json:"name"`
		} `json:"company"`
	} `json:"involved_companies"`
	AgeRatings []struct {
		Category int `json:"category"` // 1 ESRB, 2 PEGI (legacy fields)
		Rating   int `json:"rating"`
	} `json:"age_ratings"`
	ExternalGames []struct {
		Category int    `json:"category"` // 1 = Steam
		UID      string `json:"uid"`
	} `json:"external_games"`
}

func igdbImg(id, size string) string {
	if id == "" {
		return ""
	}
	return "https://images.igdb.com/igdb/image/upload/" + size + "/" + id + ".jpg"
}

func (g igdbGame) adult() bool {
	for _, t := range g.Themes {
		if t.ID == 42 { // Erotic
			return true
		}
	}
	return false
}

func igdbEscape(s string) string { return strings.NewReplacer(`"`, ``, `\`, ``).Replace(s) }

func (IGDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	body := `search "` + igdbEscape(q) + `"; fields id,name,first_release_date,cover.image_id,total_rating,summary,platforms.abbreviation,themes; limit 20;`
	if !adult {
		body += ` where themes != (42);`
	}
	var games []igdbGame
	if err := igdbQuery(ctx, "games", body, &games); err != nil {
		return nil, err
	}
	var res []Result
	for _, g := range games {
		r := Result{ID: strconv.Itoa(g.ID), Title: g.Name, Description: g.Summary, Rating: g.TotalRating, IsAdult: g.adult(), URL: "https://www.igdb.com/games/" + strconv.Itoa(g.ID)}
		if g.Cover != nil {
			r.Cover = igdbImg(g.Cover.ImageID, "t_cover_big")
		}
		if g.FirstReleaseDate > 0 {
			r.Year = time.Unix(g.FirstReleaseDate, 0).UTC().Year()
		}
		var plats []string
		for _, p := range g.Platforms {
			plats = append(plats, p.Abbreviation)
		}
		r.Format = strings.Join(plats, ", ")
		res = append(res, r)
	}
	return res, nil
}

var esrbEnum = map[int]string{6: "", 7: "All", 8: "E", 9: "E10+", 10: "T", 11: "M", 12: "AO"}
var pegiEnum = map[int]string{1: "3", 2: "7", 3: "12", 4: "16", 5: "18"}

func (IGDB) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	body := `fields name,summary,storyline,first_release_date,cover.image_id,artworks.image_id,screenshots.image_id,genres.name,themes.id,themes.name,
platforms.name,involved_companies.developer,involved_companies.publisher,involved_companies.company.name,total_rating,total_rating_count,aggregated_rating,url,
age_ratings.category,age_ratings.rating,external_games.category,external_games.uid; where id = ` + strconv.Itoa(atoiSafe(id)) + `;`
	var games []igdbGame
	if err := igdbQuery(ctx, "games", body, &games); err != nil {
		return nil, err
	}
	if len(games) == 0 {
		return nil, fmt.Errorf("IGDB game %s not found", id)
	}
	g := games[0]
	page := firstNonEmpty(g.URL, "https://www.igdb.com/games/"+id)
	md := &core.Media{Type: t, Title: g.Name, Description: firstNonEmpty(g.Summary, g.Storyline), IsAdult: g.adult(), Extra: map[string]string{}}
	if g.Storyline != "" && g.Summary != "" {
		md.Extra["background"] = g.Storyline
	}
	if g.Cover != nil {
		md.CoverURL = igdbImg(g.Cover.ImageID, "t_cover_big_2x")
	}
	if len(g.Artworks) > 0 {
		md.BackdropURL = igdbImg(g.Artworks[0].ImageID, "t_1080p")
	} else if len(g.Screenshots) > 0 {
		md.BackdropURL = igdbImg(g.Screenshots[0].ImageID, "t_1080p")
	}
	if g.FirstReleaseDate > 0 {
		md.ReleaseDate = time.Unix(g.FirstReleaseDate, 0).UTC().Format("2006-01-02")
	}
	for _, x := range g.Genres {
		md.Genres = append(md.Genres, x.Name)
	}
	for _, x := range g.Themes {
		md.Tags = append(md.Tags, x.Name)
	}
	for _, p := range g.Platforms {
		md.Platforms = append(md.Platforms, p.Name)
	}
	for _, c := range g.InvolvedCompanies {
		switch {
		case c.Developer:
			md.Studios = append(md.Studios, c.Company.Name)
			md.Creators = append(md.Creators, core.Person{Name: c.Company.Name, Role: "Developer"})
		case c.Publisher:
			md.Staff = append(md.Staff, core.Person{Name: c.Company.Name, Role: "Publisher"})
		}
	}
	for _, a := range g.AgeRatings {
		switch a.Category {
		case 1:
			if v := esrbEnum[a.Rating]; v != "" {
				md.SetAge(v, "ESRB (IGDB)", page)
			}
		case 2:
			if v := pegiEnum[a.Rating]; v != "" {
				md.SetAge(v, "PEGI (IGDB)", page)
			}
		}
	}
	for _, x := range g.ExternalGames {
		if x.Category == 1 && x.UID != "" {
			md.AddID("steam", x.UID, "https://store.steampowered.com/app/"+x.UID+"/")
		}
	}
	md.AddID("igdb", strconv.Itoa(g.ID), page)
	for _, f := range []string{"title", "description", "cover", "backdrop", "genres", "year"} {
		md.SetSource(f, "IGDB", page)
	}
	md.SetRating("IGDB", g.TotalRating, g.TotalRatingCount, page)
	return md, nil
}

// ======================= TheTVDB v4 (API key, optional subscriber PIN) =======================

// TVDB provider (TV and movies). Key: thetvdb.com → Dashboard → API keys.
type TVDB struct{}

func (TVDB) Key() string             { return "tvdb" }
func (TVDB) Name() string            { return "TheTVDB" }
func (TVDB) Types() []core.MediaType { return []core.MediaType{core.TV, core.Movie, core.Anime} }
func (TVDB) KeySetting() string      { return "tvdb_api_key" }
func (TVDB) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Admin → Providers.
func (TVDB) ExtraKeys() []string { return []string{"tvdb_pin"} }

var tvdbToken cachedToken

func tvdbHeaders(ctx context.Context) (map[string]string, error) {
	key, pin := settingCtx(ctx, "tvdb_api_key"), settingCtx(ctx, "tvdb_pin")
	if key == "" {
		return nil, ErrNeedsKey
	}
	tok, err := tvdbToken.get(key+pin, func() (string, time.Duration, error) {
		body := map[string]string{"apikey": key}
		if pin != "" {
			body["pin"] = pin
		}
		var out struct {
			Data struct {
				Token string `json:"token"`
			} `json:"data"`
		}
		if err := PostJSON(ctx, "https://api4.thetvdb.com/v4/login", body, &out, nil); err != nil {
			return "", 0, fmt.Errorf("TheTVDB login failed: %w", err)
		}
		if out.Data.Token == "" {
			return "", 0, errors.New("TheTVDB did not return a token — check the API key / PIN")
		}
		return out.Data.Token, 25 * 24 * time.Hour, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{"Authorization": "Bearer " + tok}, nil
}

func (TVDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	h, err := tvdbHeaders(ctx)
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
	if err := GetJSON(ctx, "https://api4.thetvdb.com/v4/search?type="+kind+"&limit=20&query="+Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []Result
	for _, d := range out.Data {
		res = append(res, Result{ID: kind + ":" + d.TVDBID, Title: firstNonEmpty(d.Translations["eng"], d.Name), AltTitle: d.Name, Year: atoiSafe(d.Year),
			Cover: d.ImageURL, Description: firstNonEmpty(d.Overviews["eng"], d.Overview), Creator: d.Network,
			URL: "https://thetvdb.com/dereferrer/" + kind + "/" + d.TVDBID})
	}
	return res, nil
}

func (TVDB) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := tvdbHeaders(ctx)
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
	if err := GetJSON(ctx, "https://api4.thetvdb.com/v4/"+path+"/"+url.PathEscape(id)+"/extended?meta=translations&short=false", &out, h); err != nil {
		return nil, err
	}
	d := out.Data
	page := "https://thetvdb.com/" + path + "/" + d.Slug
	mt := t
	if kind == "movie" {
		mt = core.Movie
	}
	md := &core.Media{Type: mt, Title: d.Name, CoverURL: d.Image, ReleaseDate: core.NormDate(d.FirstAired), EndDate: core.NormDate(d.LastAired),
		Runtime: firstPos(d.AverageRuntime, d.Runtime), Country: d.OriginalCountry, Language: d.OriginalLanguage, AirStatus: d.Status.Name}
	if md.AirStatus == "Continuing" {
		md.AirStatus = "Releasing"
	}
	if md.Year == 0 {
		md.Year = atoiSafe(d.Year)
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
		p := core.Person{Name: c.PeopleName, Character: c.Name, Image: firstNonEmpty(c.PersonImgURL, c.Image)}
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
		if GetJSON(ctx, "https://api4.thetvdb.com/v4/series/"+url.PathEscape(id)+"/episodes/default?page=0", &eps, h) == nil {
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

// ======================= Hardcover (API token) =======================

// Hardcover provider (books). Token: hardcover.app → Settings → Hardcover API.
type Hardcover struct{}

func (Hardcover) Key() string             { return "hardcover" }
func (Hardcover) Name() string            { return "Hardcover" }
func (Hardcover) Types() []core.MediaType { return []core.MediaType{core.Book, core.Comic, core.Manga} }
func (Hardcover) KeySetting() string      { return "hardcover_token" }
func (Hardcover) KeyRequired() bool       { return true }

func hardcoverGQL(ctx context.Context, q string, vars map[string]any, out any) error {
	tok := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(settingCtx(ctx, "hardcover_token")), "Bearer "))
	if tok == "" {
		return ErrNeedsKey
	}
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := PostJSON(ctx, "https://api.hardcover.app/v1/graphql", map[string]any{"query": q, "variables": vars}, &resp, map[string]string{"Authorization": "Bearer " + tok}); err != nil {
		return err
	}
	if len(resp.Errors) > 0 {
		return fmt.Errorf("Hardcover: %s", resp.Errors[0].Message)
	}
	return json.Unmarshal(resp.Data, out)
}

func (Hardcover) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct {
		Search struct {
			Results json.RawMessage `json:"results"`
		} `json:"search"`
	}
	if err := hardcoverGQL(ctx, `query($q:String!){search(query:$q, query_type:"Book", per_page:20, page:1){results}}`, map[string]any{"q": q}, &out); err != nil {
		return nil, err
	}
	var r struct {
		Hits []struct {
			Document struct {
				ID          json.Number `json:"id"`
				Title       string      `json:"title"`
				AuthorNames []string    `json:"author_names"`
				ReleaseYear int         `json:"release_year"`
				Rating      float64     `json:"rating"`
				Pages       int         `json:"pages"`
				Slug        string      `json:"slug"`
				Description string      `json:"description"`
				Image       struct {
					URL string `json:"url"`
				} `json:"image"`
			} `json:"document"`
		} `json:"hits"`
	}
	_ = json.Unmarshal(out.Search.Results, &r)
	var res []Result
	for _, h := range r.Hits {
		d := h.Document
		res = append(res, Result{ID: d.ID.String(), Title: d.Title, Year: d.ReleaseYear, Cover: d.Image.URL, Rating: d.Rating * 20, Units: d.Pages,
			Creator: strings.Join(d.AuthorNames, ", "), Description: d.Description, URL: "https://hardcover.app/books/" + d.Slug})
	}
	return res, nil
}

func (Hardcover) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return nil, errors.New("invalid Hardcover id")
	}
	var out struct {
		Book *struct {
			ID           int     `json:"id"`
			Title        string  `json:"title"`
			Subtitle     string  `json:"subtitle"`
			Description  string  `json:"description"`
			ReleaseDate  string  `json:"release_date"`
			ReleaseYear  int     `json:"release_year"`
			Pages        int     `json:"pages"`
			Rating       float64 `json:"rating"`
			RatingsCount int     `json:"ratings_count"`
			Slug         string  `json:"slug"`
			Image        *struct {
				URL string `json:"url"`
			} `json:"image"`
			Contributions []struct {
				Author struct {
					Name string `json:"name"`
					Slug string `json:"slug"`
				} `json:"author"`
			} `json:"contributions"`
		} `json:"books_by_pk"`
	}
	q := `query($id:Int!){books_by_pk(id:$id){id title subtitle description release_date release_year pages rating ratings_count slug image{url} contributions{author{name slug}}}}`
	if err := hardcoverGQL(ctx, q, map[string]any{"id": n}, &out); err != nil {
		return nil, err
	}
	b := out.Book
	if b == nil {
		return nil, fmt.Errorf("Hardcover book %s not found", id)
	}
	page := "https://hardcover.app/books/" + b.Slug
	md := &core.Media{Type: t, Title: b.Title, Description: b.Description, ReleaseDate: core.NormDate(b.ReleaseDate), Year: b.ReleaseYear, TotalUnits: b.Pages}
	if b.Image != nil {
		md.CoverURL = b.Image.URL
	}
	if b.Subtitle != "" {
		md.Extra = map[string]string{"subtitle": b.Subtitle}
	}
	for _, c := range b.Contributions {
		md.Creators = append(md.Creators, core.Person{Name: c.Author.Name, Role: "Author", URL: "https://hardcover.app/authors/" + c.Author.Slug})
	}
	md.AddID("hardcover", strconv.Itoa(b.ID), page)
	for _, f := range []string{"title", "description", "cover", "year", "total"} {
		md.SetSource(f, "Hardcover", page)
	}
	md.SetRating("Hardcover", b.Rating*20, b.RatingsCount, page)
	return md, nil
}
