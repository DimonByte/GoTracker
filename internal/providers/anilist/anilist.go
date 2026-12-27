// Package anilist is the AniList data provider (GraphQL): anime and manga,
// with characters, staff, relations, recommendations and score
// distributions. No key needed. Batch looks up many titles in one request
// (used by imports). Sign-in and two-way sync live in internal/APIs; the
// GraphQL call itself (meta.AniListGQL) stays in meta, which episode lists
// also use.
//
// Capabilities: metadata (search + details), no API key.
// Libraries: Anime, Manga.
package anilist

import (
	"context"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strconv"
	"strings"
	"time"
)

// ======================= AniList (GraphQL, no key) =======================

// AniList provider.
type AniList struct{}

func (AniList) Key() string             { return "anilist" }
func (AniList) Name() string            { return "AniList" }
func (AniList) Types() []core.MediaType { return []core.MediaType{core.Anime, core.Manga} }
func (AniList) KeySetting() string      { return "" }
func (AniList) KeyRequired() bool       { return false }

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
	Staff             alStaff
	Characters        alChars
	NextAiringEpisode *struct {
		AiringAt int64 `json:"airingAt"`
		Episode  int
	} `json:"nextAiringEpisode"`
	ExternalLinks []struct{ Site, URL, Type string } `json:"externalLinks"`
	Trailer       *struct{ ID, Site string }
	Stats         struct {
		ScoreDistribution []struct{ Score, Amount int } `json:"scoreDistribution"`
	}
	Recommendations struct {
		Nodes []struct {
			Rating              int
			MediaRecommendation *struct {
				ID         int
				Type       string
				Title      struct{ Romaji, English string }
				CoverImage struct{ Large string } `json:"coverImage"`
				StartDate  struct{ Year int }     `json:"startDate"`
				IsAdult    bool                   `json:"isAdult"`
			} `json:"mediaRecommendation"`
		}
	}
	Relations struct {
		Edges []struct {
			RelationType string `json:"relationType"`
			Node         *struct {
				ID         int
				Type       string
				Format     string
				Title      struct{ Romaji, English string }
				CoverImage struct{ Large string } `json:"coverImage"`
				StartDate  struct{ Year int }     `json:"startDate"`
				IsAdult    bool                   `json:"isAdult"`
			} `json:"node"`
		}
	}
}

type alStaff struct {
	PageInfo struct {
		HasNextPage bool `json:"hasNextPage"`
	} `json:"pageInfo"`
	Edges []struct {
		Role string
		Node struct {
			Name    alName
			Image   struct{ Medium string }
			SiteURL string `json:"siteUrl"`
		}
	}
}

type alChars struct {
	PageInfo struct {
		HasNextPage bool `json:"hasNextPage"`
	} `json:"pageInfo"`
	Edges []struct {
		Role string
		Node struct {
			Name    alName
			Image   struct{ Medium string }
			SiteURL string `json:"siteUrl"`
		}
		VoiceActors []struct {
			Name     alName
			Language string `json:"languageV2"`
			Image    struct{ Medium string }
			SiteURL  string `json:"siteUrl"`
		} `json:"voiceActors"`
	}
}

const alSearchFields = `id idMal type format status title{romaji english native} coverImage{large extraLarge} startDate{year} episodes chapters isAdult averageScore description(asHtml:false)`

func (AniList) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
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
	if err := meta.AniListGQL(ctx, query, map[string]any{"q": q, "t": typ}, "", &out); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, m := range out.Page.Media {
		res = append(res, meta.Result{
			ID: strconv.Itoa(m.ID), Title: meta.FirstNonEmpty(m.Title.English, m.Title.Romaji), AltTitle: meta.FirstNonEmpty(m.Title.Romaji, m.Title.Native),
			Year: m.StartDate.Year, Cover: meta.FirstNonEmpty(m.CoverImage.ExtraLarge, m.CoverImage.Large), Description: meta.CleanText(m.Description),
			Rating: float64(m.AverageScore), Format: m.Format, Units: m.Episodes + m.Chapters, IsAdult: m.IsAdult,
			URL: fmt.Sprintf("https://anilist.co/%s/%d", strings.ToLower(typ), m.ID),
		})
	}
	return res, nil
}

const (
	alStaffFields = `edges{role node{name{full native first last} image{medium} siteUrl}}`
	alCharFields  = `edges{role node{name{full native first last} image{medium} siteUrl} voiceActors(sort:RELEVANCE){languageV2 name{full native first last} image{medium} siteUrl}}`
)

const alFields = `
id idMal type format status title{romaji english native} synonyms description(asHtml:false)
startDate{year month day} endDate{year month day} season seasonYear episodes duration chapters volumes
coverImage{extraLarge large} bannerImage genres tags{name rank isMediaSpoiler isAdult} averageScore meanScore popularity isAdult countryOfOrigin siteUrl trailer{id site}
studios{edges{isMain node{name}}}
staff(perPage:16,sort:RELEVANCE){` + alStaffFields + `}
characters(perPage:18,sort:[ROLE,RELEVANCE]){` + alCharFields + `}
nextAiringEpisode{airingAt episode}
externalLinks{site url type}
stats{scoreDistribution{score amount}}
recommendations(perPage:10,sort:RATING_DESC){nodes{rating mediaRecommendation{id type title{romaji english} coverImage{large} startDate{year} isAdult}}}
relations{edges{relationType(version:2) node{id type format title{romaji english} coverImage{large} startDate{year} isAdult}}}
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
	if err := meta.AniListGQL(ctx, alFullQuery, vars, "", &out); err != nil {
		return nil, err
	}
	return alToMedia(out.Media), nil
}

// Batch fetches full metadata for many titles at once (25 per request),
// by AniList id and/or MAL id. Results are keyed "anilist:<id>" and "mal:<id>".
func Batch(ctx context.Context, t core.MediaType, anilistIDs, malIDs []int) (map[string]*core.Media, error) {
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
			if err := meta.AniListGQL(ctx, q, map[string]any{"ids": chunk, "t": typ}, "", &res); err != nil {
				return err
			}
			for _, m := range res.Page.Media {
				md := alToMedia(m)
				md.Description = meta.CleanText(md.Description)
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

// hasLanguage says whether anyone voices this title in a language.
func hasLanguage(m alMedia, lang string) bool {
	for _, c := range m.Characters.Edges {
		for _, va := range c.VoiceActors {
			if lang != "" && va.Language == lang {
				return true
			}
		}
	}
	return false
}

// staff converts the people who made it, in AniList's order.
func (m alMedia) staff() []core.Person {
	out := []core.Person{}
	for _, s := range m.Staff.Edges {
		out = append(out, s.Node.Name.person(s.Role, s.Node.Image.Medium, s.Node.SiteURL))
	}
	return out
}

// cast converts the characters, each with the actor of the language the title
// was made in, and everyone who voices them in any language.
func (m alMedia) cast() (cast []core.Person, voices []core.Voice) {
	cast = []core.Person{}
	orig := core.CountryLanguage(m.CountryOfOrigin)
	if !hasLanguage(m, orig) {
		orig = "Japanese"
	}
	voices = []core.Voice{}
	for _, c := range m.Characters.Edges {
		p := core.Person{Character: c.Node.Name.Full, Role: strings.Title(strings.ToLower(c.Role)), Image: c.Node.Image.Medium, URL: c.Node.SiteURL}
		// the actor in the language it was made in is the cast; the others go to Voices
		perLang, main := map[string]int{}, -1
		for i, va := range c.VoiceActors {
			if va.Name.Full == "" || va.Language == "" || perLang[va.Language] == 3 {
				continue
			}
			if perLang[va.Language]++; main < 0 && va.Language == orig {
				main = i
			}
			voices = append(voices, core.Voice{Character: c.Node.Name.Full, Lang: va.Language, Name: va.Name.Full, Native: va.Name.Native, First: va.Name.First, Last: va.Name.Last, Image: va.Image.Medium, URL: va.SiteURL})
		}
		if main >= 0 {
			va := c.VoiceActors[main]
			p.Name, p.Native, p.First, p.Last = va.Name.Full, va.Name.Native, va.Name.First, va.Name.Last
			p.URL = va.SiteURL
			p.ActorImage = va.Image.Medium
		} else {
			p.Name, p.Native, p.First, p.Last = c.Node.Name.Full, c.Node.Name.Native, c.Node.Name.First, c.Node.Name.Last
			p.Character = ""
		}
		cast = append(cast, p)
	}
	return cast, voices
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
		Type: t, Title: meta.FirstNonEmpty(m.Title.English, m.Title.Romaji, m.Title.Native), OriginalTitle: meta.FirstNonEmpty(m.Title.Native, m.Title.Romaji),
		Description: m.Description, ReleaseDate: core.NormDate(m.StartDate.String()), EndDate: core.NormDate(m.EndDate.String()), Year: m.StartDate.Year,
		CoverURL: meta.FirstNonEmpty(m.CoverImage.ExtraLarge, m.CoverImage.Large), BackdropURL: m.BannerImage, Genres: m.Genres, IsAdult: m.IsAdult,
		Country: m.CountryOfOrigin, Format: strings.ReplaceAll(m.Format, "_", " "), AirStatus: alStatus(m.Status),
		Extra: map[string]string{"title_romaji": m.Title.Romaji, "title_english": m.Title.English, "title_native": m.Title.Native},
	}
	if m.Trailer != nil && strings.EqualFold(m.Trailer.Site, "youtube") {
		if v := meta.YouTubeEmbed(m.Trailer.ID); v != "" {
			md.Extra["trailer"] = v
		}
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
	md.Staff = m.staff()
	for i, s := range m.Staff.Edges {
		p := md.Staff[i]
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
	md.Cast, md.Voices = m.cast()
	if m.NextAiringEpisode != nil && m.NextAiringEpisode.AiringAt > 0 {
		md.NextAirAt = meta.UnixRFC(m.NextAiringEpisode.AiringAt)
		md.NextEpisode = m.NextAiringEpisode.Episode
	}
	md.AddID("anilist", strconv.Itoa(m.ID), url)
	if m.IDMal > 0 {
		md.AddID("mal", strconv.Itoa(m.IDMal), fmt.Sprintf("https://myanimelist.net/%s/%d", strings.ToLower(m.Type), m.IDMal))
	}
	var links []map[string]string
	for _, l := range m.ExternalLinks {
		if l.Site == "Official Site" && md.Extra["homepage"] == "" {
			md.Extra["homepage"] = l.URL
		}
		if strings.HasPrefix(l.URL, "https://") || strings.HasPrefix(l.URL, "http://") {
			links = append(links, map[string]string{"site": l.Site, "url": l.URL, "type": strings.ToLower(l.Type)})
		}
	}
	if len(links) > 0 {
		md.Extra["links"] = string(meta.MustJSON(links))
		md.SetSource("links", "AniList", url)
	}
	if d := m.Stats.ScoreDistribution; len(d) > 0 {
		var dist []map[string]int
		for _, x := range d {
			dist = append(dist, map[string]int{"s": x.Score, "n": x.Amount})
		}
		md.Extra["score_dist"] = string(meta.MustJSON(dist))
		md.SetSource("score_dist", "AniList", url)
	}
	var recs []map[string]any
	for _, n := range m.Recommendations.Nodes {
		r := n.MediaRecommendation
		if r == nil || n.Rating <= 0 || len(recs) >= 8 {
			continue
		}
		rt := core.Anime
		if r.Type == "MANGA" {
			rt = core.Manga
		}
		recs = append(recs, map[string]any{"t": meta.FirstNonEmpty(r.Title.English, r.Title.Romaji), "c": r.CoverImage.Large, "p": "anilist", "id": strconv.Itoa(r.ID),
			"y": r.StartDate.Year, "type": string(rt), "adult": r.IsAdult, "votes": n.Rating})
	}
	if len(recs) > 0 {
		md.Extra["recs"] = string(meta.MustJSON(recs))
		md.SetSource("recs", "AniList", url)
	}
	// sequels, prequels, spin-offs… for the entry page's franchise map
	var rels []map[string]any
	for _, ed := range m.Relations.Edges {
		n := ed.Node
		if n == nil || ed.RelationType == "" || ed.RelationType == "CHARACTER" || ed.RelationType == "OTHER" || len(rels) >= 24 {
			continue
		}
		rt := core.Anime
		if n.Type == "MANGA" {
			rt = core.Manga
		}
		rels = append(rels, map[string]any{"t": meta.FirstNonEmpty(n.Title.English, n.Title.Romaji), "c": n.CoverImage.Large, "p": "anilist", "id": strconv.Itoa(n.ID),
			"y": n.StartDate.Year, "type": string(rt), "adult": n.IsAdult, "rel": ed.RelationType, "f": n.Format})
	}
	if len(rels) > 0 {
		md.Extra["rels"] = string(meta.MustJSON(rels))
		md.SetSource("rels", "AniList", url)
	}
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "staff", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "AniList", url)
	}
	md.SetRating("AniList", float64(meta.FirstPos(m.AverageScore, m.MeanScore)), m.Popularity, url)
	return md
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

func init() { meta.Register(&AniList{}) }
