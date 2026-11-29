package meta

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Providers used by other well-known self-hosted trackers (Ryot, MediaTracker)
// that GoTracker didn't have yet: Audible, Giant Bomb, Listen Notes, Metron and Spotify.

// ======================= Audible (no key) =======================

// Audible audiobook catalogue. The same public catalogue API is used by Ryot,
// MediaTracker and Audiobookshelf. Audiobooks are tracked as books (format "Audiobook").
type Audible struct{}

func (Audible) Key() string             { return "audible" }
func (Audible) Name() string            { return "Audible" }
func (Audible) Types() []core.MediaType { return []core.MediaType{core.Book} }
func (Audible) KeySetting() string      { return "" }
func (Audible) KeyRequired() bool       { return false }

// ExtraKeys: the Audible store region (com, co.uk, de, fr, ca, com.au, co.jp, in, it, es).
func (Audible) ExtraKeys() []string { return []string{"audible_region"} }

// Notice explains the terms situation in Admin → Providers.
func (Audible) Notice() string {
	return "Audible's catalogue API is public but not officially documented. It is the same API Ryot, MediaTracker and Audiobookshelf use; GoTracker only reads catalogue data, slowly."
}

func audibleBase(ctx context.Context) string {
	region := strings.TrimPrefix(strings.TrimSpace(settingCtx(ctx, "audible_region")), ".")
	if region == "" { // follow the user's region
		region = map[string]string{"GB": "co.uk", "DE": "de", "FR": "fr", "IT": "it", "ES": "es", "CA": "ca", "AU": "com.au", "JP": "co.jp", "IN": "in"}[Region(ctx)]
	}
	switch region {
	case "co.uk", "de", "fr", "it", "es", "ca", "com.au", "co.jp", "in":
	default:
		region = "com"
	}
	return "https://api.audible." + region + "/1.0/catalog/products"
}

const audibleGroups = "contributors,media,product_attrs,product_desc,product_extended_attrs,rating,series,category_ladders"

type audibleItem struct {
	ASIN     string `json:"asin"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Authors  []struct {
		Name string `json:"name"`
		ASIN string `json:"asin"`
	} `json:"authors"`
	Narrators []struct {
		Name string `json:"name"`
	} `json:"narrators"`
	ProductImages map[string]string `json:"product_images"`
	ReleaseDate   string            `json:"release_date"`
	Runtime       int               `json:"runtime_length_min"`
	Summary       string            `json:"publisher_summary"`
	Merch         string            `json:"merchandising_summary"`
	Publisher     string            `json:"publisher_name"`
	Language      string            `json:"language"`
	IsAdult       bool              `json:"is_adult_product"`
	Rating        *struct {
		Overall struct {
			Avg   float64 `json:"average_rating"`
			Count int     `json:"num_ratings"`
		} `json:"overall_distribution"`
	} `json:"rating"`
	Series []struct {
		Title    string `json:"title"`
		Sequence string `json:"sequence"`
	} `json:"series"`
	Ladders []struct {
		Ladder []struct {
			Name string `json:"name"`
		} `json:"ladder"`
	} `json:"category_ladders"`
}

func (a audibleItem) cover() string {
	for _, k := range []string{"2400", "1024", "500"} {
		if v := a.ProductImages[k]; v != "" {
			return v
		}
	}
	return ""
}

func (a audibleItem) url() string {
	return "https://www.audible.com/pd/" + a.ASIN
}

func (Audible) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct {
		Products []audibleItem `json:"products"`
	}
	u := audibleBase(ctx) + "?num_results=20&products_sort_by=Relevance&image_sizes=500&response_groups=" + Q(audibleGroups) + "&title=" + Q(q)
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, p := range out.Products {
		if p.IsAdult && !adult {
			continue
		}
		r := Result{ID: p.ASIN, Title: p.Title, AltTitle: p.Subtitle, Cover: p.cover(), Year: core.YearOf(p.ReleaseDate), Format: "Audiobook", URL: p.url(), IsAdult: p.IsAdult}
		if len(p.Authors) > 0 {
			r.Creator = p.Authors[0].Name
		}
		if p.Rating != nil && p.Rating.Overall.Count > 0 {
			r.Rating = p.Rating.Overall.Avg * 20
		}
		res = append(res, r)
	}
	return res, nil
}

func (Audible) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct {
		Product audibleItem `json:"product"`
	}
	u := audibleBase(ctx) + "/" + url.PathEscape(id) + "?image_sizes=2400,500&response_groups=" + Q(audibleGroups)
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	p := out.Product
	if p.ASIN == "" {
		return nil, errors.New("Audible: title not found")
	}
	page := p.url()
	desc := p.Summary
	if desc == "" {
		desc = p.Merch
	}
	md := &core.Media{Type: core.Book, Title: p.Title, Description: CleanText(desc), ReleaseDate: core.NormDate(p.ReleaseDate),
		Year: core.YearOf(p.ReleaseDate), CoverURL: p.cover(), Runtime: p.Runtime, Format: "Audiobook", Language: p.Language, IsAdult: p.IsAdult}
	if p.Subtitle != "" {
		md.Extra = map[string]string{"subtitle": p.Subtitle}
	}
	for _, a := range p.Authors {
		md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: "Author"})
	}
	for _, n := range p.Narrators {
		md.Staff = append(md.Staff, core.Person{Name: n.Name, Role: "Narrator"})
	}
	if p.Publisher != "" {
		md.Studios = []string{p.Publisher}
	}
	seen := map[string]bool{}
	for _, l := range p.Ladders {
		for _, g := range l.Ladder {
			if !seen[g.Name] {
				seen[g.Name] = true
				md.Genres = append(md.Genres, g.Name)
			}
		}
	}
	if len(p.Series) > 0 {
		if md.Extra == nil {
			md.Extra = map[string]string{}
		}
		md.Extra["series"] = strings.TrimSpace(p.Series[0].Title + " " + p.Series[0].Sequence)
	}
	md.AddID("audible", p.ASIN, page)
	for _, f := range []string{"title", "description", "cover", "release_date", "runtime", "creators", "genres"} {
		md.SetSource(f, "Audible", page)
	}
	if p.Rating != nil && p.Rating.Overall.Count > 0 {
		md.SetRating("Audible", p.Rating.Overall.Avg*20, p.Rating.Overall.Count, page)
	}
	return md, nil
}

// ======================= Giant Bomb (free API key) =======================

// GiantBomb game database (used by Ryot). Key: giantbomb.com/api.
type GiantBomb struct{}

func (GiantBomb) Key() string             { return "giantbomb" }
func (GiantBomb) Name() string            { return "Giant Bomb" }
func (GiantBomb) Types() []core.MediaType { return []core.MediaType{core.Game} }
func (GiantBomb) KeySetting() string      { return "giantbomb_key" }
func (GiantBomb) KeyRequired() bool       { return true }

type gbGame struct {
	ID          int    `json:"id"`
	GUID        string `json:"guid"`
	Name        string `json:"name"`
	Deck        string `json:"deck"`
	Description string `json:"description"`
	Released    string `json:"original_release_date"`
	ExpYear     int    `json:"expected_release_year"`
	SiteURL     string `json:"site_detail_url"`
	Image       *struct {
		Original string `json:"original_url"`
		Medium   string `json:"medium_url"`
		Super    string `json:"super_url"`
	} `json:"image"`
	Platforms []struct {
		Name string `json:"name"`
	} `json:"platforms"`
	Developers []struct {
		Name string `json:"name"`
	} `json:"developers"`
	Publishers []struct {
		Name string `json:"name"`
	} `json:"publishers"`
	Genres []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Ratings []struct {
		Name string `json:"name"`
	} `json:"original_game_rating"`
}

func gbGet(ctx context.Context, path string, v any) error {
	key := settingCtx(ctx, "giantbomb_key")
	if key == "" {
		return ErrNeedsKey
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	var wrap struct {
		Error   string          `json:"error"`
		Status  int             `json:"status_code"`
		Results json.RawMessage `json:"results"`
	}
	if err := GetJSON(ctx, "https://www.giantbomb.com/api/"+path+sep+"format=json&api_key="+Q(key), &wrap, nil); err != nil {
		return err
	}
	if wrap.Status != 1 {
		return fmt.Errorf("Giant Bomb: %s", wrap.Error)
	}
	return json.Unmarshal(wrap.Results, v)
}

func (GiantBomb) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var games []gbGame
	if err := gbGet(ctx, "search/?resources=game&limit=20&field_list=id,guid,name,deck,original_release_date,expected_release_year,image,platforms,site_detail_url&query="+Q(q), &games); err != nil {
		return nil, err
	}
	var res []Result
	for _, g := range games {
		r := Result{ID: g.GUID, Title: g.Name, Description: g.Deck, Year: core.YearOf(g.Released), URL: g.SiteURL}
		if r.Year == 0 {
			r.Year = g.ExpYear
		}
		if g.Image != nil {
			r.Cover = g.Image.Medium
		}
		if len(g.Platforms) > 0 {
			r.Format = g.Platforms[0].Name
		}
		res = append(res, r)
	}
	return res, nil
}

func (GiantBomb) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	if !strings.Contains(id, "-") {
		id = "3030-" + id
	}
	var g gbGame
	if err := gbGet(ctx, "game/"+url.PathEscape(id)+"/", &g); err != nil {
		return nil, err
	}
	desc := g.Deck
	if d := CleanText(g.Description); len(d) > len(desc) {
		desc = d
	}
	md := &core.Media{Type: core.Game, Title: g.Name, Description: desc, ReleaseDate: core.NormDate(g.Released), Year: core.YearOf(g.Released)}
	if g.Image != nil {
		md.CoverURL = g.Image.Original
		md.BackdropURL = g.Image.Super
	}
	for _, p := range g.Platforms {
		md.Platforms = append(md.Platforms, p.Name)
	}
	for _, d := range g.Developers {
		md.Studios = append(md.Studios, d.Name)
	}
	for _, p := range g.Publishers {
		md.Creators = append(md.Creators, core.Person{Name: p.Name, Role: "Publisher"})
	}
	for _, x := range g.Genres {
		md.Genres = append(md.Genres, x.Name)
	}
	for _, r := range g.Ratings {
		if strings.HasPrefix(r.Name, "ESRB:") || strings.HasPrefix(r.Name, "PEGI:") {
			md.SetAge(strings.TrimSpace(strings.SplitN(r.Name, ":", 2)[1]), "Giant Bomb", g.SiteURL)
			break
		}
	}
	md.AddID("giantbomb", g.GUID, g.SiteURL)
	for _, f := range []string{"title", "description", "cover", "release_date", "genres", "platforms"} {
		md.SetSource(f, "Giant Bomb", g.SiteURL)
	}
	return md, nil
}

// ======================= Listen Notes (free API key) =======================

// ListenNotes podcast directory (used by Ryot). Key: listennotes.com/api.
type ListenNotes struct{}

func (ListenNotes) Key() string             { return "listennotes" }
func (ListenNotes) Name() string            { return "Listen Notes" }
func (ListenNotes) Types() []core.MediaType { return []core.MediaType{core.Podcast} }
func (ListenNotes) KeySetting() string      { return "listennotes_key" }
func (ListenNotes) KeyRequired() bool       { return true }

func lnHeaders(ctx context.Context) (map[string]string, error) {
	k := settingCtx(ctx, "listennotes_key")
	if k == "" {
		return nil, ErrNeedsKey
	}
	return map[string]string{"X-ListenAPI-Key": k}, nil
}

func (ListenNotes) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	h, err := lnHeaders(ctx)
	if err != nil {
		return nil, err
	}
	var out struct {
		Results []struct {
			ID        string `json:"id"`
			Title     string `json:"title_original"`
			Publisher string `json:"publisher_original"`
			Desc      string `json:"description_original"`
			Thumbnail string `json:"thumbnail"`
			Episodes  int    `json:"total_episodes"`
			Explicit  bool   `json:"explicit_content"`
			URL       string `json:"listennotes_url"`
			Latest    int64  `json:"latest_pub_date_ms"`
		} `json:"results"`
	}
	safe := "1"
	if adult {
		safe = "0"
	}
	if err := GetJSON(ctx, "https://listen-api.listennotes.com/api/v2/search?type=podcast&safe_mode="+safe+"&q="+Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []Result
	for _, p := range out.Results {
		res = append(res, Result{ID: p.ID, Title: p.Title, Creator: p.Publisher, Description: CleanText(p.Desc), Cover: p.Thumbnail, Units: p.Episodes, IsAdult: p.Explicit, URL: p.URL})
	}
	return res, nil
}

func (ListenNotes) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := lnHeaders(ctx)
	if err != nil {
		return nil, err
	}
	var p struct {
		ID          string   `json:"id"`
		Title       string   `json:"title"`
		Publisher   string   `json:"publisher"`
		Description string   `json:"description"`
		Image       string   `json:"image"`
		Episodes    int      `json:"total_episodes"`
		Explicit    bool     `json:"explicit_content"`
		Language    string   `json:"language"`
		Country     string   `json:"country"`
		Website     string   `json:"website"`
		URL         string   `json:"listennotes_url"`
		RSS         string   `json:"rss"`
		Earliest    int64    `json:"earliest_pub_date_ms"`
		GenreIDs    []int    `json:"genre_ids"`
		Extra       struct{} `json:"extra"`
	}
	if err := GetJSON(ctx, "https://listen-api.listennotes.com/api/v2/podcasts/"+url.PathEscape(id)+"?sort=recent_first", &p, h); err != nil {
		return nil, err
	}
	md := &core.Media{Type: core.Podcast, Title: p.Title, Description: CleanText(p.Description), CoverURL: p.Image, TotalUnits: p.Episodes,
		IsAdult: p.Explicit, Language: p.Language, Country: p.Country}
	if p.Earliest > 0 {
		d := time.UnixMilli(p.Earliest).UTC()
		md.ReleaseDate, md.Year = d.Format("2006-01-02"), d.Year()
	}
	if p.Publisher != "" {
		md.Creators = []core.Person{{Name: p.Publisher, Role: "Publisher"}}
	}
	md.Extra = map[string]string{}
	if p.Website != "" {
		md.Extra["homepage"] = p.Website
	}
	if p.RSS != "" {
		md.Extra["rss"] = p.RSS
	}
	md.AddID("listennotes", p.ID, p.URL)
	for _, f := range []string{"title", "description", "cover", "total_units"} {
		md.SetSource(f, "Listen Notes", p.URL)
	}
	return md, nil
}

// ======================= Metron (free account) =======================

// Metron comic database (used by Ryot). Uses your metron.cloud username and password.
type Metron struct{}

func (Metron) Key() string             { return "metron" }
func (Metron) Name() string            { return "Metron" }
func (Metron) Types() []core.MediaType { return []core.MediaType{core.Comic} }
func (Metron) KeySetting() string      { return "metron_username" }
func (Metron) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Admin → Providers.
func (Metron) ExtraKeys() []string { return []string{"metron_password"} }

func metronHeaders(ctx context.Context) (map[string]string, error) {
	u, p := settingCtx(ctx, "metron_username"), settingCtx(ctx, "metron_password")
	if u == "" || p == "" {
		return nil, ErrNeedsKey
	}
	return map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(u+":"+p))}, nil
}

func (Metron) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	h, err := metronHeaders(ctx)
	if err != nil {
		return nil, err
	}
	var out struct {
		Results []struct {
			ID     int    `json:"id"`
			Series string `json:"series"`
			Year   int    `json:"year_began"`
			Volume int    `json:"volume"`
			Issues int    `json:"issue_count"`
		} `json:"results"`
	}
	if err := GetJSON(ctx, "https://metron.cloud/api/series/?name="+Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []Result
	for i, s := range out.Results {
		if i >= 20 {
			break
		}
		r := Result{ID: strconv.Itoa(s.ID), Title: s.Series, Year: s.Year, Units: s.Issues, URL: fmt.Sprintf("https://metron.cloud/series/%d/", s.ID)}
		if s.Volume > 1 {
			r.Format = fmt.Sprintf("Vol. %d", s.Volume)
		}
		res = append(res, r)
	}
	return res, nil
}

func (Metron) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := metronHeaders(ctx)
	if err != nil {
		return nil, err
	}
	var s struct {
		ID         int    `json:"id"`
		Name       string `json:"name"`
		Volume     int    `json:"volume"`
		Desc       string `json:"desc"`
		YearBegan  int    `json:"year_began"`
		YearEnd    int    `json:"year_end"`
		IssueCount int    `json:"issue_count"`
		CVID       int    `json:"cv_id"`
		Publisher  struct {
			Name string `json:"name"`
		} `json:"publisher"`
		SeriesType struct {
			Name string `json:"name"`
		} `json:"series_type"`
		Genres []struct {
			Name string `json:"name"`
		} `json:"genres"`
		URL string `json:"resource_url"`
	}
	if err := GetJSON(ctx, "https://metron.cloud/api/series/"+url.PathEscape(id)+"/", &s, h); err != nil {
		return nil, err
	}
	page := s.URL
	if page == "" {
		page = fmt.Sprintf("https://metron.cloud/series/%d/", s.ID)
	}
	md := &core.Media{Type: core.Comic, Title: s.Name, Description: CleanText(s.Desc), Year: s.YearBegan, TotalUnits: s.IssueCount, Format: s.SeriesType.Name}
	if s.Publisher.Name != "" {
		md.Studios = []string{s.Publisher.Name}
	}
	for _, g := range s.Genres {
		md.Genres = append(md.Genres, g.Name)
	}
	if s.YearEnd > 0 {
		md.AirStatus = "Finished"
	}
	// the series has no cover of its own: use the first issue's
	var issues struct {
		Results []struct {
			Image string `json:"image"`
		} `json:"results"`
	}
	if GetJSON(ctx, "https://metron.cloud/api/issue/?series_id="+url.QueryEscape(id), &issues, h) == nil {
		for _, i := range issues.Results {
			if i.Image != "" {
				md.CoverURL = i.Image
				break
			}
		}
	}
	md.AddID("metron", strconv.Itoa(s.ID), page)
	if s.CVID > 0 {
		md.AddID("comicvine", "4050-"+strconv.Itoa(s.CVID), "")
	}
	for _, f := range []string{"title", "description", "cover", "total_units", "genres"} {
		md.SetSource(f, "Metron", page)
	}
	return md, nil
}

// ======================= Spotify (client id + secret) =======================

// Spotify albums (used by Ryot). Credentials: developer.spotify.com → Create app.
type Spotify struct{}

func (Spotify) Key() string             { return "spotify" }
func (Spotify) Name() string            { return "Spotify" }
func (Spotify) Types() []core.MediaType { return []core.MediaType{core.Music} }
func (Spotify) KeySetting() string      { return "spotify_client_id" }
func (Spotify) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Admin → Providers.
func (Spotify) ExtraKeys() []string { return []string{"spotify_client_secret"} }

var spotifyToken cachedToken

func spotifyAuth(ctx context.Context) (map[string]string, error) {
	id, secret := settingCtx(ctx, "spotify_client_id"), settingCtx(ctx, "spotify_client_secret")
	if id == "" || secret == "" {
		return nil, ErrNeedsKey
	}
	tok, err := spotifyToken.get(id+secret, func() (string, time.Duration, error) {
		var out struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
		}
		data, err := Do(ctx, "POST", "https://accounts.spotify.com/api/token", []byte("grant_type=client_credentials"), map[string]string{
			"Content-Type":  "application/x-www-form-urlencoded",
			"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(id+":"+secret)),
		})
		if err != nil {
			return "", 0, fmt.Errorf("Spotify login failed: %w", err)
		}
		if err := json.Unmarshal(data, &out); err != nil || out.AccessToken == "" {
			return "", 0, errors.New("Spotify did not return a token — check the client id/secret")
		}
		return out.AccessToken, time.Duration(out.ExpiresIn) * time.Second, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{"Authorization": "Bearer " + tok}, nil
}

type spAlbum struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AlbumType   string `json:"album_type"`
	ReleaseDate string `json:"release_date"`
	TotalTracks int    `json:"total_tracks"`
	Label       string `json:"label"`
	Popularity  int    `json:"popularity"`
	Genres      []string
	Images      []struct {
		URL string `json:"url"`
	} `json:"images"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	External struct {
		Spotify string `json:"spotify"`
	} `json:"external_urls"`
	Tracks struct {
		Items []struct {
			DurationMS int `json:"duration_ms"`
		} `json:"items"`
	} `json:"tracks"`
}

func (Spotify) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	h, err := spotifyAuth(ctx)
	if err != nil {
		return nil, err
	}
	var out struct {
		Albums struct {
			Items []spAlbum `json:"items"`
		} `json:"albums"`
	}
	if err := GetJSON(ctx, "https://api.spotify.com/v1/search?type=album&limit=20&q="+Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []Result
	for _, a := range out.Albums.Items {
		r := Result{ID: a.ID, Title: a.Name, Year: core.YearOf(a.ReleaseDate), Units: a.TotalTracks, Format: strings.Title(a.AlbumType), URL: a.External.Spotify} //nolint:staticcheck
		if len(a.Images) > 0 {
			r.Cover = a.Images[0].URL
		}
		if len(a.Artists) > 0 {
			r.Creator = a.Artists[0].Name
		}
		res = append(res, r)
	}
	return res, nil
}

func (Spotify) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := spotifyAuth(ctx)
	if err != nil {
		return nil, err
	}
	var a spAlbum
	if err := GetJSON(ctx, "https://api.spotify.com/v1/albums/"+url.PathEscape(id), &a, h); err != nil {
		return nil, err
	}
	md := &core.Media{Type: core.Music, Title: a.Name, ReleaseDate: core.NormDate(a.ReleaseDate), Year: core.YearOf(a.ReleaseDate),
		TotalUnits: a.TotalTracks, Format: strings.Title(a.AlbumType), Genres: a.Genres} //nolint:staticcheck
	if len(a.Images) > 0 {
		md.CoverURL = a.Images[0].URL
	}
	for _, ar := range a.Artists {
		md.Creators = append(md.Creators, core.Person{Name: ar.Name, Role: "Artist"})
	}
	if a.Label != "" {
		md.Studios = []string{a.Label}
	}
	total := 0
	for _, tr := range a.Tracks.Items {
		total += tr.DurationMS
	}
	if total > 0 && a.TotalTracks > 0 {
		md.Runtime = total / 60000 / a.TotalTracks
		md.Extra = map[string]string{"length": fmt.Sprintf("%d min", total/60000)}
	}
	md.AddID("spotify", a.ID, a.External.Spotify)
	for _, f := range []string{"title", "cover", "release_date", "total_units", "creators"} {
		md.SetSource(f, "Spotify", a.External.Spotify)
	}
	return md, nil
}
