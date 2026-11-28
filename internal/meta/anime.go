package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// ======================= AniList (GraphQL, no key) =======================

// AniList provider.
type AniList struct{}

func (AniList) Key() string             { return "anilist" }
func (AniList) Name() string            { return "AniList" }
func (AniList) Types() []core.MediaType { return []core.MediaType{core.Anime, core.Manga} }
func (AniList) KeySetting() string      { return "" }
func (AniList) KeyRequired() bool       { return false }

// AniListGQL posts a GraphQL query (token optional).
func AniListGQL(ctx context.Context, query string, vars map[string]any, token string, out any) error {
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	data, err := Do(ctx, "POST", "https://graphql.anilist.co", mustJSON(map[string]any{"query": query, "variables": vars}), h)
	if err != nil && data == nil {
		return err
	}
	if jerr := json.Unmarshal(data, &resp); jerr != nil {
		if err != nil {
			return err
		}
		return jerr
	}
	if len(resp.Errors) > 0 {
		return fmt.Errorf("AniList: %s", resp.Errors[0].Message)
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(resp.Data, out)
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

type alDate struct{ Year, Month, Day int }

func (d alDate) String() string {
	if d.Year == 0 {
		return ""
	}
	if d.Month == 0 {
		return fmt.Sprintf("%04d", d.Year)
	}
	if d.Day == 0 {
		return fmt.Sprintf("%04d-%02d-01", d.Year, d.Month)
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

type alTitle struct{ Romaji, English, Native, UserPreferred string }

type alName struct{ Full, Native, First, Last string }

func (n alName) person(role, image, url string) core.Person {
	return core.Person{Name: n.Full, Native: n.Native, First: n.First, Last: n.Last, Role: role, Image: image, URL: url}
}

type alMedia struct {
	ID          int     `json:"id"`
	IDMal       int     `json:"idMal"`
	Type        string  `json:"type"`
	Format      string  `json:"format"`
	Status      string  `json:"status"`
	Title       alTitle `json:"title"`
	Synonyms    []string
	Description string
	StartDate   alDate `json:"startDate"`
	EndDate     alDate `json:"endDate"`
	Episodes    int
	Duration    int
	Chapters    int
	Volumes     int
	CoverImage  struct {
		ExtraLarge, Large, Medium string
	} `json:"coverImage"`
	BannerImage string `json:"bannerImage"`
	Genres      []string
	Tags        []struct {
		Name           string
		Rank           int
		IsMediaSpoiler bool `json:"isMediaSpoiler"`
		IsAdult        bool `json:"isAdult"`
	}
	AverageScore    int `json:"averageScore"`
	MeanScore       int `json:"meanScore"`
	Popularity      int
	IsAdult         bool   `json:"isAdult"`
	CountryOfOrigin string `json:"countryOfOrigin"`
	SiteURL         string `json:"siteUrl"`
	Season          string
	SeasonYear      int `json:"seasonYear"`
	Studios         struct {
		Edges []struct {
			IsMain bool `json:"isMain"`
			Node   struct{ Name string }
		}
	}
	Staff struct {
		Edges []struct {
			Role string
			Node struct {
				Name    alName
				Image   struct{ Medium string }
				SiteURL string `json:"siteUrl"`
			}
		}
	}
	Characters struct {
		Edges []struct {
			Role string
			Node struct {
				Name    alName
				Image   struct{ Medium string }
				SiteURL string `json:"siteUrl"`
			}
			VoiceActors []struct {
				Name    alName
				Image   struct{ Medium string }
				SiteURL string `json:"siteUrl"`
			} `json:"voiceActors"`
		}
	}
	NextAiringEpisode *struct {
		AiringAt int64 `json:"airingAt"`
		Episode  int
	} `json:"nextAiringEpisode"`
	ExternalLinks []struct{ Site, URL string } `json:"externalLinks"`
	Trailer       *struct{ ID, Site string }
}

const alSearchFields = `id idMal type format status title{romaji english native} coverImage{large extraLarge} startDate{year} episodes chapters isAdult averageScore description(asHtml:false)`

func (AniList) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	typ := "ANIME"
	if t == core.Manga {
		typ = "MANGA"
	}
	adultArg := ", isAdult: false"
	if adult {
		adultArg = ""
	}
	query := `query($q:String,$t:MediaType){Page(perPage:25){media(search:$q,type:$t,sort:SEARCH_MATCH` + adultArg + `){` + alSearchFields + `}}}`
	var out struct {
		Page struct{ Media []alMedia }
	}
	if err := AniListGQL(ctx, query, map[string]any{"q": q, "t": typ}, "", &out); err != nil {
		return nil, err
	}
	var res []Result
	for _, m := range out.Page.Media {
		res = append(res, Result{
			ID: strconv.Itoa(m.ID), Title: firstNonEmpty(m.Title.English, m.Title.Romaji), AltTitle: firstNonEmpty(m.Title.Romaji, m.Title.Native),
			Year: m.StartDate.Year, Cover: firstNonEmpty(m.CoverImage.ExtraLarge, m.CoverImage.Large), Description: CleanText(m.Description),
			Rating: float64(m.AverageScore), Format: m.Format, Units: m.Episodes + m.Chapters, IsAdult: m.IsAdult,
			URL: fmt.Sprintf("https://anilist.co/%s/%d", strings.ToLower(typ), m.ID),
		})
	}
	return res, nil
}

const alFields = `
id idMal type format status title{romaji english native} synonyms description(asHtml:false)
startDate{year month day} endDate{year month day} season seasonYear episodes duration chapters volumes
coverImage{extraLarge large} bannerImage genres tags{name rank isMediaSpoiler isAdult} averageScore meanScore popularity isAdult countryOfOrigin siteUrl
studios{edges{isMain node{name}}}
staff(perPage:16,sort:RELEVANCE){edges{role node{name{full native first last} image{medium} siteUrl}}}
characters(perPage:18,sort:[ROLE,RELEVANCE]){edges{role node{name{full native first last} image{medium} siteUrl} voiceActors(language:JAPANESE,sort:RELEVANCE){name{full native first last} image{medium} siteUrl}}}
nextAiringEpisode{airingAt episode}
externalLinks{site url}
`

const alFullQuery = `query($id:Int,$mal:Int,$t:MediaType){Media(id:$id,idMal:$mal,type:$t){` + alFields + `}}`

func (a AniList) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	vars := map[string]any{}
	if strings.HasPrefix(id, "mal:") {
		n, _ := strconv.Atoi(strings.TrimPrefix(id, "mal:"))
		vars["mal"] = n
		if t == core.Manga {
			vars["t"] = "MANGA"
		} else {
			vars["t"] = "ANIME"
		}
	} else {
		n, err := strconv.Atoi(id)
		if err != nil {
			return nil, fmt.Errorf("invalid AniList id %q", id)
		}
		vars["id"] = n
	}
	var out struct{ Media alMedia }
	if err := AniListGQL(ctx, alFullQuery, vars, "", &out); err != nil {
		return nil, err
	}
	return alToMedia(out.Media), nil
}

// AniListBatch fetches full metadata for many titles at once (25 per request),
// by AniList id and/or MAL id. Results are keyed "anilist:<id>" and "mal:<id>".
func AniListBatch(ctx context.Context, t core.MediaType, anilistIDs, malIDs []int) (map[string]*core.Media, error) {
	typ := "ANIME"
	if t == core.Manga {
		typ = "MANGA"
	}
	out := map[string]*core.Media{}
	run := func(arg string, ids []int) error {
		for i := 0; i < len(ids); i += 25 {
			chunk := ids[i:min(i+25, len(ids))]
			q := `query($ids:[Int],$t:MediaType){Page(perPage:25){media(` + arg + `:$ids,type:$t){` + alFields + `}}}`
			var res struct {
				Page struct{ Media []alMedia }
			}
			if err := AniListGQL(ctx, q, map[string]any{"ids": chunk, "t": typ}, "", &res); err != nil {
				return err
			}
			for _, m := range res.Page.Media {
				md := alToMedia(m)
				md.Description = CleanText(md.Description)
				md.MetaUpdatedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
				out["anilist:"+strconv.Itoa(m.ID)] = md
				if m.IDMal > 0 {
					out["mal:"+strconv.Itoa(m.IDMal)] = md
				}
			}
		}
		return nil
	}
	if err := run("id_in", anilistIDs); err != nil {
		return out, err
	}
	return out, run("idMal_in", malIDs)
}

func alToMedia(m alMedia) *core.Media {
	t := core.Anime
	if m.Type == "MANGA" {
		t = core.Manga
	}
	url := m.SiteURL
	if url == "" {
		url = fmt.Sprintf("https://anilist.co/%s/%d", strings.ToLower(m.Type), m.ID)
	}
	md := &core.Media{
		Type: t, Title: firstNonEmpty(m.Title.English, m.Title.Romaji, m.Title.Native), OriginalTitle: firstNonEmpty(m.Title.Native, m.Title.Romaji),
		Description: m.Description, ReleaseDate: core.NormDate(m.StartDate.String()), EndDate: core.NormDate(m.EndDate.String()), Year: m.StartDate.Year,
		CoverURL: firstNonEmpty(m.CoverImage.ExtraLarge, m.CoverImage.Large), BackdropURL: m.BannerImage, Genres: m.Genres, IsAdult: m.IsAdult,
		Country: m.CountryOfOrigin, Format: strings.ReplaceAll(m.Format, "_", " "), AirStatus: alStatus(m.Status),
		Extra: map[string]string{"title_romaji": m.Title.Romaji, "title_english": m.Title.English, "title_native": m.Title.Native},
	}
	if m.Season != "" {
		md.Extra["season"] = fmt.Sprintf("%s %d", strings.Title(strings.ToLower(m.Season)), m.SeasonYear)
	}
	md.AltTitles = append([]string{}, m.Synonyms...)
	if m.Title.Romaji != "" && m.Title.Romaji != md.Title {
		md.AltTitles = append([]string{m.Title.Romaji}, md.AltTitles...)
	}
	if t == core.Anime {
		md.TotalUnits, md.Runtime = m.Episodes, m.Duration
		if m.Format == "MOVIE" && m.Episodes == 0 {
			md.TotalUnits = 1
		}
	} else {
		md.TotalUnits, md.Volumes = m.Chapters, m.Volumes
	}
	for _, tg := range m.Tags {
		if !tg.IsMediaSpoiler && tg.Rank >= 60 && len(md.Tags) < 15 {
			md.Tags = append(md.Tags, tg.Name)
		}
	}
	for _, s := range m.Studios.Edges {
		if s.IsMain || t == core.Manga {
			md.Studios = append(md.Studios, s.Node.Name)
		}
	}
	for _, s := range m.Staff.Edges {
		p := s.Node.Name.person(s.Role, s.Node.Image.Medium, s.Node.SiteURL)
		md.Staff = append(md.Staff, p)
		if t == core.Manga && (strings.Contains(s.Role, "Story") || strings.Contains(s.Role, "Art")) && len(md.Creators) < 3 {
			md.Creators = append(md.Creators, p)
		}
	}
	if t == core.Anime {
		for _, s := range m.Staff.Edges {
			if strings.Contains(s.Role, "Director") && !strings.Contains(s.Role, "Assistant") && !strings.Contains(s.Role, "Episode") && len(md.Creators) < 2 {
				md.Creators = append(md.Creators, s.Node.Name.person(s.Role, s.Node.Image.Medium, s.Node.SiteURL))
			}
		}
	}
	for _, c := range m.Characters.Edges {
		p := core.Person{Character: c.Node.Name.Full, Role: strings.Title(strings.ToLower(c.Role)), Image: c.Node.Image.Medium, URL: c.Node.SiteURL}
		if len(c.VoiceActors) > 0 {
			va := c.VoiceActors[0].Name
			p.Name, p.Native, p.First, p.Last = va.Full, va.Native, va.First, va.Last
			p.URL = c.VoiceActors[0].SiteURL
		} else {
			p.Name, p.Native, p.First, p.Last = c.Node.Name.Full, c.Node.Name.Native, c.Node.Name.First, c.Node.Name.Last
			p.Character = ""
		}
		md.Cast = append(md.Cast, p)
	}
	if m.NextAiringEpisode != nil && m.NextAiringEpisode.AiringAt > 0 {
		md.NextAirAt = unixRFC(m.NextAiringEpisode.AiringAt)
		md.NextEpisode = m.NextAiringEpisode.Episode
	}
	md.AddID("anilist", strconv.Itoa(m.ID), url)
	if m.IDMal > 0 {
		md.AddID("mal", strconv.Itoa(m.IDMal), fmt.Sprintf("https://myanimelist.net/%s/%d", strings.ToLower(m.Type), m.IDMal))
	}
	for _, l := range m.ExternalLinks {
		if l.Site == "Official Site" && md.Extra["homepage"] == "" {
			md.Extra["homepage"] = l.URL
		}
	}
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "staff", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "AniList", url)
	}
	md.SetRating("AniList", float64(firstPos(m.AverageScore, m.MeanScore)), m.Popularity, url)
	return md
}

func firstPos(v ...int) int {
	for _, x := range v {
		if x > 0 {
			return x
		}
	}
	return 0
}

func alStatus(s string) string {
	switch s {
	case "FINISHED":
		return "Finished"
	case "RELEASING":
		return "Releasing"
	case "NOT_YET_RELEASED":
		return "Not yet released"
	case "CANCELLED":
		return "Cancelled"
	case "HIATUS":
		return "Hiatus"
	}
	return s
}

// ======================= MyAnimeList via Jikan (no key) =======================

// Jikan provider (unofficial MyAnimeList API).
type Jikan struct{}

func (Jikan) Key() string             { return "jikan" }
func (Jikan) Name() string            { return "MyAnimeList" }
func (Jikan) Types() []core.MediaType { return []core.MediaType{core.Anime, core.Manga} }
func (Jikan) KeySetting() string      { return "" }
func (Jikan) KeyRequired() bool       { return false }

// Notice explains the terms situation in Admin → Providers.
func (Jikan) Notice() string {
	return "Jikan is an unofficial, open-source MyAnimeList API used by many anime trackers and apps. Account sync uses MAL's official API instead."
}

type jikanItem struct {
	MalID    int    `json:"mal_id"`
	URL      string `json:"url"`
	Title    string `json:"title"`
	TitleEn  string `json:"title_english"`
	TitleJa  string `json:"title_japanese"`
	Titles   []struct{ Type, Title string }
	Synonyms []string `json:"title_synonyms"`
	Type     string   `json:"type"`
	Images   struct {
		JPG struct {
			ImageURL      string `json:"image_url"`
			LargeImageURL string `json:"large_image_url"`
		} `json:"jpg"`
		WebP struct {
			LargeImageURL string `json:"large_image_url"`
		} `json:"webp"`
	} `json:"images"`
	Synopsis   string  `json:"synopsis"`
	Background string  `json:"background"`
	Score      float64 `json:"score"`
	ScoredBy   int     `json:"scored_by"`
	Episodes   int     `json:"episodes"`
	Chapters   int     `json:"chapters"`
	Volumes    int     `json:"volumes"`
	Duration   string  `json:"duration"`
	Rating     string  `json:"rating"`
	Status     string  `json:"status"`
	Year       int     `json:"year"`
	Aired      struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"aired"`
	Published struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"published"`
	Genres         []struct{ Name string } `json:"genres"`
	ExplicitGenres []struct{ Name string } `json:"explicit_genres"`
	Themes         []struct{ Name string } `json:"themes"`
	Demographics   []struct{ Name string } `json:"demographics"`
	Studios        []struct{ Name string } `json:"studios"`
	Authors        []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"authors"`
	Serializations []struct{ Name string } `json:"serializations"`
	Trailer        struct {
		EmbedURL string `json:"embed_url"`
		Images   struct {
			MaximumImageURL string `json:"maximum_image_url"`
		} `json:"images"`
	} `json:"trailer"`
}

func (j jikanItem) adult() bool {
	if strings.HasPrefix(j.Rating, "Rx") {
		return true
	}
	for _, g := range j.Genres {
		if g.Name == "Hentai" || g.Name == "Erotica" {
			return true
		}
	}
	for _, g := range j.ExplicitGenres {
		if g.Name == "Hentai" || g.Name == "Erotica" {
			return true
		}
	}
	return false
}

func jikanKind(t core.MediaType) string {
	if t == core.Manga {
		return "manga"
	}
	return "anime"
}

func (Jikan) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	u := fmt.Sprintf("https://api.jikan.moe/v4/%s?q=%s&limit=20&order_by=popularity", jikanKind(t), Q(q))
	if !adult {
		u += "&sfw=true"
	}
	u = strings.Replace(u, "&order_by=popularity", "", 1) // keep relevance ordering
	var out struct{ Data []jikanItem }
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, it := range out.Data {
		y := it.Year
		if y == 0 {
			y = core.YearOf(firstNonEmpty(it.Aired.From, it.Published.From))
		}
		res = append(res, Result{
			ID: strconv.Itoa(it.MalID), Title: firstNonEmpty(it.TitleEn, it.Title), AltTitle: it.Title, Year: y,
			Cover: firstNonEmpty(it.Images.JPG.LargeImageURL, it.Images.JPG.ImageURL), Description: it.Synopsis,
			Rating: it.Score * 10, Format: it.Type, Units: it.Episodes + it.Chapters, IsAdult: it.adult(), URL: it.URL,
		})
	}
	return res, nil
}

func (Jikan) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	kind := jikanKind(t)
	var out struct{ Data jikanItem }
	if err := GetJSON(ctx, fmt.Sprintf("https://api.jikan.moe/v4/%s/%s/full", kind, Q(id)), &out, nil); err != nil {
		return nil, err
	}
	it := out.Data
	md := &core.Media{Type: t, Title: firstNonEmpty(it.TitleEn, it.Title), OriginalTitle: firstNonEmpty(it.TitleJa, it.Title), Description: it.Synopsis,
		CoverURL: firstNonEmpty(it.Images.JPG.LargeImageURL, it.Images.WebP.LargeImageURL, it.Images.JPG.ImageURL), Format: it.Type, AirStatus: malStatus(it.Status),
		IsAdult: it.adult(), Extra: map[string]string{"title_romaji": it.Title, "title_english": it.TitleEn, "title_native": it.TitleJa}}
	if it.Title != md.Title {
		md.AltTitles = append(md.AltTitles, it.Title)
	}
	md.AltTitles = append(md.AltTitles, it.Synonyms...)
	if it.Background != "" {
		md.Extra["background"] = it.Background
	}
	if it.Rating != "" {
		md.Extra["age_rating"] = it.Rating
		md.SetAge(it.Rating, "MyAnimeList", it.URL)
	}
	if t == core.Anime {
		md.ReleaseDate, md.EndDate = core.NormDate(it.Aired.From), core.NormDate(it.Aired.To)
		md.TotalUnits, md.Runtime = it.Episodes, ParseRuntime(it.Duration)
		if it.Type == "Movie" && md.TotalUnits == 0 {
			md.TotalUnits = 1
		}
		for _, s := range it.Studios {
			md.Studios = append(md.Studios, s.Name)
		}
	} else {
		md.ReleaseDate, md.EndDate = core.NormDate(it.Published.From), core.NormDate(it.Published.To)
		md.TotalUnits, md.Volumes = it.Chapters, it.Volumes
		for _, a := range it.Authors {
			md.Creators = append(md.Creators, core.Person{Name: flipName(a.Name), Role: "Author", URL: a.URL})
		}
		for _, s := range it.Serializations {
			md.Studios = append(md.Studios, s.Name)
		}
	}
	md.Year = it.Year
	for _, g := range append(append(it.Genres, it.ExplicitGenres...), it.Demographics...) {
		md.Genres = append(md.Genres, g.Name)
	}
	for _, g := range it.Themes {
		md.Tags = append(md.Tags, g.Name)
	}
	if it.Trailer.EmbedURL != "" {
		md.Extra["trailer"] = it.Trailer.EmbedURL
	}
	md.AddID("mal", strconv.Itoa(it.MalID), it.URL)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "MyAnimeList", it.URL)
	}
	md.SetRating("MyAnimeList", it.Score*10, it.ScoredBy, it.URL)

	// characters & voice actors (anime) — best effort
	if t == core.Anime {
		var ch struct {
			Data []struct {
				Character struct {
					Name   string `json:"name"`
					URL    string `json:"url"`
					Images struct {
						JPG struct {
							ImageURL string `json:"image_url"`
						} `json:"jpg"`
					} `json:"images"`
				} `json:"character"`
				Role        string `json:"role"`
				VoiceActors []struct {
					Language string `json:"language"`
					Person   struct {
						Name   string `json:"name"`
						URL    string `json:"url"`
						Images struct {
							JPG struct {
								ImageURL string `json:"image_url"`
							} `json:"jpg"`
						} `json:"images"`
					} `json:"person"`
				} `json:"voice_actors"`
			}
		}
		if GetJSON(ctx, fmt.Sprintf("https://api.jikan.moe/v4/anime/%s/characters", Q(id)), &ch, nil) == nil {
			for i, c := range ch.Data {
				if i >= 18 {
					break
				}
				p := core.Person{Name: flipName(c.Character.Name), Role: c.Role, Image: c.Character.Images.JPG.ImageURL, URL: c.Character.URL}
				for _, va := range c.VoiceActors {
					if va.Language == "Japanese" {
						p.Character = p.Name
						p.Name = flipName(va.Person.Name)
						p.URL = va.Person.URL
						break
					}
				}
				md.Cast = append(md.Cast, p)
			}
			if len(md.Cast) > 0 {
				md.SetSource("cast", "MyAnimeList", it.URL+"/characters")
			}
		}
	}
	return md, nil
}

// flipName turns "Oda, Eiichiro" into "Eiichiro Oda".
func flipName(s string) string {
	if i := strings.Index(s, ", "); i > 0 && strings.Count(s, ",") == 1 {
		return s[i+2:] + " " + s[:i]
	}
	return s
}

func malStatus(s string) string {
	switch s {
	case "Currently Airing", "Publishing":
		return "Releasing"
	case "Finished Airing", "Finished":
		return "Finished"
	case "Not yet aired", "Not yet published":
		return "Not yet released"
	}
	return s
}

// ======================= Kitsu (no key) =======================

// Kitsu provider.
type Kitsu struct{}

func (Kitsu) Key() string             { return "kitsu" }
func (Kitsu) Name() string            { return "Kitsu" }
func (Kitsu) Types() []core.MediaType { return []core.MediaType{core.Anime, core.Manga} }
func (Kitsu) KeySetting() string      { return "" }
func (Kitsu) KeyRequired() bool       { return false }

type kitsuItem struct {
	ID         string `json:"id"`
	Attributes struct {
		Slug              string                                    `json:"slug"`
		Synopsis          string                                    `json:"synopsis"`
		CanonicalTitle    string                                    `json:"canonicalTitle"`
		Titles            map[string]string                         `json:"titles"`
		AbbreviatedTitles []string                                  `json:"abbreviatedTitles"`
		AverageRating     string                                    `json:"averageRating"`
		UserCount         int                                       `json:"userCount"`
		StartDate         string                                    `json:"startDate"`
		EndDate           string                                    `json:"endDate"`
		Subtype           string                                    `json:"subtype"`
		Status            string                                    `json:"status"`
		PosterImage       *struct{ Large, Original, Medium string } `json:"posterImage"`
		CoverImage        *struct{ Large, Original string }         `json:"coverImage"`
		EpisodeCount      int                                       `json:"episodeCount"`
		EpisodeLength     int                                       `json:"episodeLength"`
		ChapterCount      int                                       `json:"chapterCount"`
		VolumeCount       int                                       `json:"volumeCount"`
		NSFW              bool                                      `json:"nsfw"`
		AgeRating         string                                    `json:"ageRating"`
	} `json:"attributes"`
}

func (Kitsu) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	kind := jikanKind(t)
	var out struct{ Data []kitsuItem }
	if err := GetJSON(ctx, fmt.Sprintf("https://kitsu.io/api/edge/%s?filter[text]=%s&page[limit]=20", kind, Q(q)), &out, map[string]string{"Accept": "application/vnd.api+json"}); err != nil {
		return nil, err
	}
	var res []Result
	for _, it := range out.Data {
		a := it.Attributes
		r := Result{ID: it.ID, Title: firstNonEmpty(a.Titles["en"], a.Titles["en_jp"], a.CanonicalTitle), AltTitle: firstNonEmpty(a.Titles["en_jp"], a.Titles["ja_jp"]),
			Year: core.YearOf(a.StartDate), Description: a.Synopsis, Format: a.Subtype, Units: a.EpisodeCount + a.ChapterCount, IsAdult: a.NSFW,
			URL: fmt.Sprintf("https://kitsu.app/%s/%s", kind, a.Slug)}
		if a.PosterImage != nil {
			r.Cover = firstNonEmpty(a.PosterImage.Large, a.PosterImage.Original)
		}
		if f, err := strconv.ParseFloat(a.AverageRating, 64); err == nil {
			r.Rating = f
		}
		res = append(res, r)
	}
	return res, nil
}

func (Kitsu) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	kind := jikanKind(t)
	var out struct {
		Data     kitsuItem `json:"data"`
		Included []struct {
			Type       string `json:"type"`
			Attributes struct {
				Name  string `json:"name"`
				Title string `json:"title"`
				Slug  string `json:"slug"`
			} `json:"attributes"`
		} `json:"included"`
	}
	if err := GetJSON(ctx, fmt.Sprintf("https://kitsu.io/api/edge/%s/%s?include=categories", kind, Q(id)), &out, map[string]string{"Accept": "application/vnd.api+json"}); err != nil {
		return nil, err
	}
	a := out.Data.Attributes
	url := fmt.Sprintf("https://kitsu.app/%s/%s", kind, a.Slug)
	md := &core.Media{Type: t, Title: firstNonEmpty(a.Titles["en"], a.Titles["en_jp"], a.CanonicalTitle), OriginalTitle: a.Titles["ja_jp"], Description: a.Synopsis,
		ReleaseDate: core.NormDate(a.StartDate), EndDate: core.NormDate(a.EndDate), Format: a.Subtype, IsAdult: a.NSFW, AltTitles: a.AbbreviatedTitles,
		AirStatus: map[string]string{"current": "Releasing", "finished": "Finished", "upcoming": "Not yet released"}[a.Status]}
	if a.PosterImage != nil {
		md.CoverURL = firstNonEmpty(a.PosterImage.Original, a.PosterImage.Large)
	}
	if a.CoverImage != nil {
		md.BackdropURL = firstNonEmpty(a.CoverImage.Original, a.CoverImage.Large)
	}
	if t == core.Anime {
		md.TotalUnits, md.Runtime = a.EpisodeCount, a.EpisodeLength
	} else {
		md.TotalUnits, md.Volumes = a.ChapterCount, a.VolumeCount
	}
	for _, inc := range out.Included {
		if inc.Type == "categories" && len(md.Genres) < 12 {
			md.Genres = append(md.Genres, inc.Attributes.Title)
		}
	}
	md.SetAge(a.AgeRating, "Kitsu", url)
	md.AddID("kitsu", out.Data.ID, url)
	for _, f := range []string{"title", "description", "cover", "backdrop", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "Kitsu", url)
	}
	if f, err := strconv.ParseFloat(a.AverageRating, 64); err == nil {
		md.SetRating("Kitsu", f, a.UserCount, url)
	}
	return md, nil
}

// ======================= MangaDex (no key) =======================

// MangaDex provider.
type MangaDex struct{}

func (MangaDex) Key() string             { return "mangadex" }
func (MangaDex) Name() string            { return "MangaDex" }
func (MangaDex) Types() []core.MediaType { return []core.MediaType{core.Manga, core.Comic} }
func (MangaDex) KeySetting() string      { return "" }
func (MangaDex) KeyRequired() bool       { return false }

type mdManga struct {
	ID         string `json:"id"`
	Attributes struct {
		Title            map[string]string   `json:"title"`
		AltTitles        []map[string]string `json:"altTitles"`
		Description      map[string]string   `json:"description"`
		Year             int                 `json:"year"`
		Status           string              `json:"status"`
		ContentRating    string              `json:"contentRating"`
		LastChapter      string              `json:"lastChapter"`
		LastVolume       string              `json:"lastVolume"`
		OriginalLanguage string              `json:"originalLanguage"`
		Tags             []struct {
			Attributes struct {
				Name  map[string]string `json:"name"`
				Group string            `json:"group"`
			} `json:"attributes"`
		} `json:"tags"`
		Links map[string]string `json:"links"`
	} `json:"attributes"`
	Relationships []struct {
		ID         string          `json:"id"`
		Type       string          `json:"type"`
		Attributes json.RawMessage `json:"attributes"`
	} `json:"relationships"`
}

func (m mdManga) cover() string {
	for _, r := range m.Relationships {
		if r.Type == "cover_art" {
			var a struct {
				FileName string `json:"fileName"`
			}
			json.Unmarshal(r.Attributes, &a)
			if a.FileName != "" {
				return fmt.Sprintf("https://uploads.mangadex.org/covers/%s/%s.512.jpg", m.ID, a.FileName)
			}
		}
	}
	return ""
}

func (m mdManga) title() (string, string) {
	t := firstNonEmpty(m.Attributes.Title["en"])
	orig := ""
	for _, alt := range m.Attributes.AltTitles {
		if v := alt["en"]; v != "" && t == "" {
			t = v
		}
		if v := alt[m.Attributes.OriginalLanguage]; v != "" && orig == "" {
			orig = v
		}
	}
	for _, v := range m.Attributes.Title {
		if t == "" {
			t = v
		}
		if orig == "" {
			orig = v
		}
	}
	return t, orig
}

func (MangaDex) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	u := "https://api.mangadex.org/manga?limit=20&includes[]=cover_art&order[relevance]=desc&title=" + Q(q) + "&contentRating[]=safe&contentRating[]=suggestive"
	if adult {
		u += "&contentRating[]=erotica&contentRating[]=pornographic"
	}
	var out struct{ Data []mdManga }
	if err := GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, m := range out.Data {
		ti, orig := m.title()
		res = append(res, Result{ID: m.ID, Title: ti, AltTitle: orig, Year: m.Attributes.Year, Cover: m.cover(), Description: m.Attributes.Description["en"],
			IsAdult: m.Attributes.ContentRating == "erotica" || m.Attributes.ContentRating == "pornographic", URL: "https://mangadex.org/title/" + m.ID,
			Units: atoiSafe(m.Attributes.LastChapter)})
	}
	return res, nil
}

func (MangaDex) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var out struct{ Data mdManga }
	if err := GetJSON(ctx, "https://api.mangadex.org/manga/"+Q(id)+"?includes[]=cover_art&includes[]=author&includes[]=artist", &out, nil); err != nil {
		return nil, err
	}
	m := out.Data
	url := "https://mangadex.org/title/" + m.ID
	ti, orig := m.title()
	md := &core.Media{Type: t, Title: ti, OriginalTitle: orig, Description: m.Attributes.Description["en"], Year: m.Attributes.Year, CoverURL: m.cover(),
		IsAdult: m.Attributes.ContentRating == "erotica" || m.Attributes.ContentRating == "pornographic", TotalUnits: atoiSafe(m.Attributes.LastChapter),
		Volumes: atoiSafe(m.Attributes.LastVolume), Language: m.Attributes.OriginalLanguage,
		AirStatus: map[string]string{"ongoing": "Releasing", "completed": "Finished", "hiatus": "Hiatus", "cancelled": "Cancelled"}[m.Attributes.Status]}
	for _, tg := range m.Attributes.Tags {
		if tg.Attributes.Group == "genre" {
			md.Genres = append(md.Genres, tg.Attributes.Name["en"])
		} else if tg.Attributes.Group == "theme" {
			md.Tags = append(md.Tags, tg.Attributes.Name["en"])
		}
	}
	for _, r := range m.Relationships {
		if r.Type == "author" || r.Type == "artist" {
			var a struct {
				Name string `json:"name"`
			}
			json.Unmarshal(r.Attributes, &a)
			if a.Name != "" {
				md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: strings.Title(r.Type), URL: "https://mangadex.org/author/" + r.ID})
			}
		}
	}
	md.SetAge(m.Attributes.ContentRating, "MangaDex", url)
	md.AddID("mangadex", m.ID, url)
	if v := m.Attributes.Links["al"]; v != "" {
		md.AddID("anilist", v, "https://anilist.co/manga/"+v)
	}
	if v := m.Attributes.Links["mal"]; v != "" {
		md.AddID("mal", v, "https://myanimelist.net/manga/"+v)
	}
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		md.SetSource(f, "MangaDex", url)
	}
	var st struct {
		Statistics map[string]struct {
			Rating struct {
				Bayesian float64 `json:"bayesian"`
			} `json:"rating"`
			Follows int `json:"follows"`
		} `json:"statistics"`
	}
	if GetJSON(ctx, "https://api.mangadex.org/statistics/manga/"+Q(id), &st, nil) == nil {
		if s, ok := st.Statistics[m.ID]; ok {
			md.SetRating("MangaDex", s.Rating.Bayesian*10, s.Follows, url)
		}
	}
	return md, nil
}
