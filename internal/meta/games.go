package meta

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// ======================= Steam store (no key) =======================

// Steam provider.
type Steam struct{}

func (Steam) Key() string             { return "steam" }
func (Steam) Name() string            { return "Steam" }
func (Steam) Types() []core.MediaType { return []core.MediaType{core.Game, core.VN} }
func (Steam) KeySetting() string      { return "" }
func (Steam) KeyRequired() bool       { return false }

// Notice explains the terms situation in Data Providers → Global metadata.
func (Steam) Notice() string {
	return "Search and details use the Steam store's public JSON endpoints. Valve doesn't document them but tolerates light use; Playnite, Lutris and many other game trackers use the same endpoints. Library sync uses the official Steam Web API."
}

func steamCover(id string) string {
	return "https://cdn.cloudflare.steamstatic.com/steam/apps/" + id + "/library_600x900_2x.jpg"
}

func (Steam) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct {
		Items []struct {
			ID        int    `json:"id"`
			Name      string `json:"name"`
			TinyImage string `json:"tiny_image"`
			Metascore string `json:"metascore"`
			Type      string `json:"type"`
		} `json:"items"`
	}
	if err := GetJSON(ctx, "https://store.steampowered.com/api/storesearch/?l=english&cc=US&term="+Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, it := range out.Items {
		id := strconv.Itoa(it.ID)
		res = append(res, Result{ID: id, Title: it.Name, Cover: "https://cdn.cloudflare.steamstatic.com/steam/apps/" + id + "/library_600x900.jpg",
			Rating: float64(atoiSafe(it.Metascore)), URL: "https://store.steampowered.com/app/" + id + "/"})
	}
	return res, nil
}

func (Steam) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Name             string          `json:"name"`
			Type             string          `json:"type"`
			RequiredAge      any             `json:"required_age"`
			ShortDescription string          `json:"short_description"`
			AboutTheGame     string          `json:"about_the_game"`
			HeaderImage      string          `json:"header_image"`
			Background       string          `json:"background"`
			BackgroundRaw    string          `json:"background_raw"`
			Website          string          `json:"website"`
			Developers       []string        `json:"developers"`
			Publishers       []string        `json:"publishers"`
			Platforms        map[string]bool `json:"platforms"`
			Metacritic       *struct {
				Score int    `json:"score"`
				URL   string `json:"url"`
			} `json:"metacritic"`
			Genres []struct {
				Description string `json:"description"`
			} `json:"genres"`
			Categories []struct {
				Description string `json:"description"`
			} `json:"categories"`
			ReleaseDate struct {
				ComingSoon bool   `json:"coming_soon"`
				Date       string `json:"date"`
			} `json:"release_date"`
			ContentDescriptors struct {
				IDs []int `json:"ids"`
			} `json:"content_descriptors"`
			Ratings map[string]struct {
				Rating string `json:"rating"`
			} `json:"ratings"`
			Screenshots []struct {
				PathFull string `json:"path_full"`
			} `json:"screenshots"`
		} `json:"data"`
	}
	if err := GetJSON(ctx, "https://store.steampowered.com/api/appdetails?l=english&cc="+Region(ctx)+"&appids="+Q(id), &out, nil); err != nil {
		return nil, err
	}
	r, ok := out[id]
	if !ok || !r.Success {
		return nil, fmt.Errorf("steam app %s not found", id)
	}
	d := r.Data
	page := "https://store.steampowered.com/app/" + id + "/"
	md := &core.Media{Type: t, Title: d.Name, Description: firstNonEmpty(d.AboutTheGame, d.ShortDescription), CoverURL: steamCover(id),
		BackdropURL: firstNonEmpty(d.BackgroundRaw, d.Background), ReleaseDate: core.NormDate(d.ReleaseDate.Date), Format: d.Type,
		Extra: map[string]string{"cover_fallback": d.HeaderImage, "short_description": d.ShortDescription}}
	if len(d.Screenshots) > 0 && md.BackdropURL == "" {
		md.BackdropURL = d.Screenshots[0].PathFull
	}
	if d.ReleaseDate.ComingSoon {
		md.AirStatus = "Not yet released"
	}
	if d.Website != "" {
		md.Extra["homepage"] = d.Website
	}
	md.Year = core.YearOf(md.ReleaseDate)
	if md.Year == 0 {
		// e.g. "Q1 2025"
		if f := strings.Fields(d.ReleaseDate.Date); len(f) > 0 {
			md.Year = atoiSafe(f[len(f)-1])
		}
	}
	for _, g := range d.Genres {
		md.Genres = append(md.Genres, g.Description)
	}
	for _, c := range d.Categories {
		if len(md.Tags) < 8 {
			md.Tags = append(md.Tags, c.Description)
		}
	}
	md.Studios = append(md.Studios, d.Developers...)
	for _, dv := range d.Developers {
		md.Creators = append(md.Creators, core.Person{Name: dv, Role: "Developer"})
	}
	for _, p := range d.Publishers {
		md.Staff = append(md.Staff, core.Person{Name: p, Role: "Publisher"})
	}
	for k, v := range d.Platforms {
		if v {
			md.Platforms = append(md.Platforms, map[string]string{"windows": "Windows", "mac": "macOS", "linux": "Linux / Steam Deck"}[k])
		}
	}
	for _, cd := range d.ContentDescriptors.IDs {
		if cd == 3 || cd == 4 { // adult only sexual content / frequent nudity
			md.IsAdult = true
		}
	}
	// the rating board of your region first, then the common ones
	boards := []string{"esrb", "pegi", "usk", "oflc", "cero", "dejus", "kgrb", "csrr"}
	if b := map[string]string{"GB": "pegi", "DE": "usk", "AT": "usk", "AU": "oflc", "NZ": "oflc", "JP": "cero", "BR": "dejus", "KR": "kgrb", "TW": "csrr"}[Region(ctx)]; b != "" {
		boards = append([]string{b}, boards...)
	} else if Region(ctx) != "US" && Region(ctx) != "CA" && Region(ctx) != "MX" {
		boards = append([]string{"pegi"}, boards...) // the rest of Europe and most other places
	}
	for _, b := range boards {
		if r, ok := d.Ratings[b]; ok && r.Rating != "" && r.Rating != "rp" {
			md.SetAge(strings.ToUpper(r.Rating), strings.ToUpper(b)+" (Steam)", page)
			break
		}
	}
	switch v := d.RequiredAge.(type) {
	case float64:
		if v > 0 && md.AgeRating == "" {
			md.SetAge(fmt.Sprint(int(v)), "Steam", page)
		}
	case string:
		if v != "" && v != "0" && md.AgeRating == "" {
			md.SetAge(v, "Steam", page)
		}
	}
	md.AddID("steam", id, page)
	for _, f := range []string{"title", "description", "cover", "backdrop", "genres", "year"} {
		md.SetSource(f, "Steam", page)
	}
	// user review score (no key)
	var rv struct {
		QuerySummary struct {
			TotalPositive   int    `json:"total_positive"`
			TotalReviews    int    `json:"total_reviews"`
			ReviewScoreDesc string `json:"review_score_desc"`
		} `json:"query_summary"`
	}
	if GetJSON(ctx, "https://store.steampowered.com/appreviews/"+Q(id)+"?json=1&language=all&purchase_type=all&num_per_page=0", &rv, nil) == nil && rv.QuerySummary.TotalReviews > 0 {
		md.SetRating("Steam", float64(rv.QuerySummary.TotalPositive)*100/float64(rv.QuerySummary.TotalReviews), rv.QuerySummary.TotalReviews, page+"#app_reviews_hash")
		md.Extra["steam_reviews"] = rv.QuerySummary.ReviewScoreDesc
	}
	if d.Metacritic != nil && d.Metacritic.Score > 0 {
		md.SetRating("Metacritic", float64(d.Metacritic.Score), 0, d.Metacritic.URL)
	}
	return md, nil
}

// ======================= VNDB (no key) =======================

// VNDB provider.
type VNDB struct{}

func (VNDB) Key() string             { return "vndb" }
func (VNDB) Name() string            { return "VNDB" }
func (VNDB) Types() []core.MediaType { return []core.MediaType{core.VN, core.Game} }
func (VNDB) KeySetting() string      { return "" }
func (VNDB) KeyRequired() bool       { return false }

type vnItem struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	AltTitle    string   `json:"alttitle"`
	Aliases     []string `json:"aliases"`
	Released    string   `json:"released"`
	Rating      float64  `json:"rating"`
	VoteCount   int      `json:"votecount"`
	LengthMin   int      `json:"length_minutes"`
	Description string   `json:"description"`
	Olang       string   `json:"olang"`
	Platforms   []string `json:"platforms"`
	Image       *struct {
		URL    string  `json:"url"`
		Sexual float64 `json:"sexual"`
	} `json:"image"`
	Screenshots []struct {
		URL    string  `json:"url"`
		Sexual float64 `json:"sexual"`
	} `json:"screenshots"`
	Developers []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"developers"`
	Tags []struct {
		Name     string  `json:"name"`
		Rating   float64 `json:"rating"`
		Spoiler  int     `json:"spoiler"`
		Category string  `json:"category"`
	} `json:"tags"`
	VA []struct {
		Staff struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"staff"`
		Character struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Image *struct {
				URL string `json:"url"`
			} `json:"image"`
		} `json:"character"`
	} `json:"va"`
	Staff []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Role string `json:"role"`
	} `json:"staff"`
}

func (v vnItem) adult() bool {
	if v.Image != nil && v.Image.Sexual >= 1.5 {
		return true
	}
	for _, t := range v.Tags {
		if t.Category == "ero" && t.Rating >= 2 {
			return true
		}
	}
	return false
}

func vndbQuery(ctx context.Context, filters any, fields string, results int) ([]vnItem, error) {
	var out struct {
		Results []vnItem `json:"results"`
	}
	err := PostJSON(ctx, "https://api.vndb.org/kana/vn", map[string]any{"filters": filters, "fields": fields, "results": results, "sort": "searchrank"}, &out, nil)
	if err != nil && strings.Contains(err.Error(), "searchrank") {
		err = PostJSON(ctx, "https://api.vndb.org/kana/vn", map[string]any{"filters": filters, "fields": fields, "results": results}, &out, nil)
	}
	return out.Results, err
}

func (VNDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	items, err := vndbQuery(ctx, []any{"search", "=", q}, "id,title,alttitle,released,rating,image.url,image.sexual,description,developers.name,tags.category,tags.rating", 20)
	if err != nil {
		return nil, err
	}
	var res []Result
	for _, v := range items {
		r := Result{ID: v.ID, Title: v.Title, AltTitle: v.AltTitle, Year: core.YearOf(v.Released), Rating: v.Rating, Description: CleanText(v.Description),
			IsAdult: v.adult(), URL: "https://vndb.org/" + v.ID}
		if v.Image != nil {
			r.Cover = v.Image.URL
		}
		if len(v.Developers) > 0 {
			r.Creator = v.Developers[0].Name
		}
		res = append(res, r)
	}
	return res, nil
}

func (VNDB) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	if !strings.HasPrefix(id, "v") {
		id = "v" + id
	}
	items, err := vndbQuery(ctx, []any{"id", "=", id},
		"id,title,alttitle,aliases,released,rating,votecount,length_minutes,description,olang,platforms,image.url,image.sexual,screenshots.url,screenshots.sexual,developers.name,tags.name,tags.rating,tags.spoiler,tags.category,va.staff.name,va.character.name,va.character.image.url,staff.name,staff.role", 1)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("VNDB %s not found", id)
	}
	v := items[0]
	page := "https://vndb.org/" + v.ID
	if t == "" {
		t = core.VN
	}
	md := &core.Media{Type: t, Title: v.Title, OriginalTitle: v.AltTitle, AltTitles: v.Aliases, ReleaseDate: core.NormDate(v.Released), Description: v.Description,
		Platforms: v.Platforms, Language: v.Olang, IsAdult: v.adult(), Extra: map[string]string{}}
	if v.LengthMin > 0 {
		md.Extra["length"] = core.FormatMinutes(v.LengthMin)
		md.Runtime = v.LengthMin
	}
	if v.Image != nil {
		md.CoverURL = v.Image.URL
	}
	for _, s := range v.Screenshots {
		if s.Sexual < 1 {
			md.BackdropURL = s.URL
			break
		}
	}
	for _, d := range v.Developers {
		md.Studios = append(md.Studios, d.Name)
		md.Creators = append(md.Creators, core.Person{Name: d.Name, Role: "Developer", URL: "https://vndb.org/" + d.ID})
	}
	for _, tg := range v.Tags {
		if tg.Spoiler == 0 && tg.Rating >= 2 && tg.Category == "cont" && len(md.Genres) < 12 {
			md.Genres = append(md.Genres, tg.Name)
		}
	}
	seen := map[string]bool{}
	for _, va := range v.VA {
		if seen[va.Character.ID] || len(md.Cast) >= 18 {
			continue
		}
		seen[va.Character.ID] = true
		p := core.Person{Name: va.Staff.Name, Character: va.Character.Name, URL: "https://vndb.org/" + va.Staff.ID}
		if va.Character.Image != nil {
			p.Image = va.Character.Image.URL
		}
		md.Cast = append(md.Cast, p)
	}
	for _, s := range v.Staff {
		if len(md.Staff) < 16 {
			md.Staff = append(md.Staff, core.Person{Name: s.Name, Role: strings.Title(s.Role), URL: "https://vndb.org/" + s.ID})
		}
	}
	md.AddID("vndb", v.ID, page)
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "staff", "genres", "year"} {
		md.SetSource(f, "VNDB", page)
	}
	md.SetRating("VNDB", v.Rating, v.VoteCount, page)
	return md, nil
}

// ======================= Modrinth (game mods, no key) =======================

// Modrinth provider.
type Modrinth struct{}

func (Modrinth) Key() string             { return "modrinth" }
func (Modrinth) Name() string            { return "Modrinth" }
func (Modrinth) Types() []core.MediaType { return []core.MediaType{core.Mod} }
func (Modrinth) KeySetting() string      { return "" }
func (Modrinth) KeyRequired() bool       { return false }

func (Modrinth) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct {
		Hits []struct {
			ProjectID   string `json:"project_id"`
			Slug        string `json:"slug"`
			Title       string `json:"title"`
			Description string `json:"description"`
			IconURL     string `json:"icon_url"`
			Author      string `json:"author"`
			ProjectType string `json:"project_type"`
			DateCreated string `json:"date_created"`
			Featured    string `json:"featured_gallery"`
		} `json:"hits"`
	}
	if err := GetJSON(ctx, "https://api.modrinth.com/v2/search?limit=20&query="+Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, h := range out.Hits {
		res = append(res, Result{ID: h.ProjectID, Title: h.Title, Description: h.Description, Cover: h.IconURL, Creator: h.Author, Format: h.ProjectType,
			Year: core.YearOf(h.DateCreated), URL: "https://modrinth.com/" + h.ProjectType + "/" + h.Slug})
	}
	return res, nil
}

func (Modrinth) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var p struct {
		ID           string   `json:"id"`
		Slug         string   `json:"slug"`
		Title        string   `json:"title"`
		Description  string   `json:"description"`
		Body         string   `json:"body"`
		IconURL      string   `json:"icon_url"`
		ProjectType  string   `json:"project_type"`
		Categories   []string `json:"categories"`
		Loaders      []string `json:"loaders"`
		GameVersions []string `json:"game_versions"`
		Published    string   `json:"published"`
		Downloads    int      `json:"downloads"`
		Followers    int      `json:"followers"`
		SourceURL    string   `json:"source_url"`
		Gallery      []struct {
			URL      string `json:"url"`
			Featured bool   `json:"featured"`
		} `json:"gallery"`
	}
	if err := GetJSON(ctx, "https://api.modrinth.com/v2/project/"+Q(id), &p, nil); err != nil {
		return nil, err
	}
	page := "https://modrinth.com/" + p.ProjectType + "/" + p.Slug
	md := &core.Media{Type: core.Mod, Title: p.Title, Description: p.Description + "\n\n" + p.Body, CoverURL: p.IconURL, ReleaseDate: core.NormDate(p.Published),
		Genres: p.Categories, Platforms: append([]string{"Minecraft"}, p.Loaders...), Format: p.ProjectType,
		Extra: map[string]string{"game": "Minecraft", "downloads": strconv.Itoa(p.Downloads)}}
	if p.SourceURL != "" {
		md.Extra["source"] = p.SourceURL
	}
	if len(p.GameVersions) > 0 {
		md.Extra["versions"] = p.GameVersions[0] + " – " + p.GameVersions[len(p.GameVersions)-1]
	}
	for _, g := range p.Gallery {
		if md.BackdropURL == "" || g.Featured {
			md.BackdropURL = g.URL
		}
	}
	md.AddID("modrinth", p.ID, page)
	for _, f := range []string{"title", "description", "cover", "backdrop", "genres", "year"} {
		md.SetSource(f, "Modrinth", page)
	}
	return md, nil
}

// ======================= BoardGameGeek (XML API; token optional) =======================

// BGG provider.
type BGG struct{}

func (BGG) Key() string             { return "bgg" }
func (BGG) Name() string            { return "BoardGameGeek" }
func (BGG) Types() []core.MediaType { return []core.MediaType{core.BoardGame} }
func (BGG) KeySetting() string      { return "bgg_token" }
func (BGG) KeyRequired() bool       { return false }

func bggHeaders(ctx context.Context) map[string]string {
	h := map[string]string{"Accept": "application/xml"}
	if tok := settingCtx(ctx, "bgg_token"); tok != "" {
		h["Authorization"] = "Bearer " + tok
	}
	return h
}

type bggVal struct {
	Value string `xml:"value,attr"`
}

func (BGG) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	data, err := Do(ctx, "GET", "https://boardgamegeek.com/xmlapi2/search?type=boardgame,boardgameexpansion&query="+Q(q), nil, bggHeaders(ctx))
	if err != nil {
		if he, ok := err.(*HTTPError); ok && (he.Status == 401 || he.Status == 403) {
			return nil, fmt.Errorf("BoardGameGeek now requires an application token — add one in Data Providers")
		}
		return nil, err
	}
	var out struct {
		Items []struct {
			ID    string `xml:"id,attr"`
			Type  string `xml:"type,attr"`
			Names []struct {
				Type  string `xml:"type,attr"`
				Value string `xml:"value,attr"`
			} `xml:"name"`
			Year bggVal `xml:"yearpublished"`
		} `xml:"item"`
	}
	if err := xml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	var res []Result
	for i, it := range out.Items {
		if i >= 25 {
			break
		}
		r := Result{ID: it.ID, Year: atoiSafe(it.Year.Value), Format: it.Type, URL: "https://boardgamegeek.com/boardgame/" + it.ID}
		for _, n := range it.Names {
			if n.Type == "primary" || r.Title == "" {
				r.Title = n.Value
			}
		}
		res = append(res, r)
	}
	return res, nil
}

func (BGG) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	data, err := Do(ctx, "GET", "https://boardgamegeek.com/xmlapi2/thing?stats=1&id="+Q(id), nil, bggHeaders(ctx))
	if err != nil {
		return nil, err
	}
	var out struct {
		Items []struct {
			ID        string `xml:"id,attr"`
			Type      string `xml:"type,attr"`
			Thumbnail string `xml:"thumbnail"`
			Image     string `xml:"image"`
			Names     []struct {
				Type  string `xml:"type,attr"`
				Value string `xml:"value,attr"`
			} `xml:"name"`
			Description string `xml:"description"`
			Year        bggVal `xml:"yearpublished"`
			MinPlayers  bggVal `xml:"minplayers"`
			MaxPlayers  bggVal `xml:"maxplayers"`
			PlayingTime bggVal `xml:"playingtime"`
			MinAge      bggVal `xml:"minage"`
			Links       []struct {
				Type  string `xml:"type,attr"`
				ID    string `xml:"id,attr"`
				Value string `xml:"value,attr"`
			} `xml:"link"`
			Stats struct {
				Ratings struct {
					UsersRated bggVal `xml:"usersrated"`
					Average    bggVal `xml:"average"`
					Weight     bggVal `xml:"averageweight"`
				} `xml:"ratings"`
			} `xml:"statistics"`
		} `xml:"item"`
	}
	if err := xml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if len(out.Items) == 0 {
		return nil, fmt.Errorf("BGG item %s not found", id)
	}
	it := out.Items[0]
	page := "https://boardgamegeek.com/boardgame/" + it.ID
	md := &core.Media{Type: core.BoardGame, Description: it.Description, CoverURL: it.Image, Year: atoiSafe(it.Year.Value), Runtime: atoiSafe(it.PlayingTime.Value),
		Format: it.Type, Extra: map[string]string{}}
	for _, n := range it.Names {
		if n.Type == "primary" {
			md.Title = n.Value
		} else if len(md.AltTitles) < 6 {
			md.AltTitles = append(md.AltTitles, n.Value)
		}
	}
	if it.MinPlayers.Value != "" {
		md.Extra["players"] = it.MinPlayers.Value + "–" + it.MaxPlayers.Value
	}
	if it.MinAge.Value != "" && it.MinAge.Value != "0" {
		md.Extra["min_age"] = it.MinAge.Value + "+"
		md.SetAge(it.MinAge.Value, "BoardGameGeek", page)
	}
	if w := it.Stats.Ratings.Weight.Value; w != "" && w != "0" {
		md.Extra["weight"] = w + " / 5"
	}
	for _, l := range it.Links {
		switch l.Type {
		case "boardgamecategory", "boardgamemechanic":
			if l.Type == "boardgamecategory" {
				md.Genres = append(md.Genres, l.Value)
			} else if len(md.Tags) < 10 {
				md.Tags = append(md.Tags, l.Value)
			}
		case "boardgamedesigner":
			md.Creators = append(md.Creators, core.Person{Name: l.Value, Role: "Designer", URL: "https://boardgamegeek.com/boardgamedesigner/" + l.ID})
		case "boardgameartist":
			if len(md.Staff) < 10 {
				md.Staff = append(md.Staff, core.Person{Name: l.Value, Role: "Artist", URL: "https://boardgamegeek.com/boardgameartist/" + l.ID})
			}
		case "boardgamepublisher":
			if len(md.Studios) < 3 {
				md.Studios = append(md.Studios, l.Value)
			}
		}
	}
	md.AddID("bgg", it.ID, page)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "runtime"} {
		md.SetSource(f, "BoardGameGeek", page)
	}
	if f, err := strconv.ParseFloat(it.Stats.Ratings.Average.Value, 64); err == nil {
		md.SetRating("BoardGameGeek", f*10, atoiSafe(it.Stats.Ratings.UsersRated.Value), page)
	}
	return md, nil
}

// keep encoding/json referenced for future fields
var _ = json.Marshal
