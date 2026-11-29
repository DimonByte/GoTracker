package meta

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// ======================= MyAnimeList (official API v2) =======================
//
// Uses MAL's own API with a free client ID (myanimelist.net/apiconfig), the same
// ID used for MAL sync — like Yamtrack and Ryot do. (GoTracker used the
// unofficial Jikan scraper before 1.2; that was replaced to stay within MAL's terms.)

// MAL provider.
type MAL struct{}

func (MAL) Key() string             { return "mal" }
func (MAL) Name() string            { return "MyAnimeList" }
func (MAL) Types() []core.MediaType { return []core.MediaType{core.Anime, core.Manga} }
func (MAL) KeySetting() string      { return "mal_client_id" }
func (MAL) KeyRequired() bool       { return true }

const malAnimeFields = "id,title,main_picture,alternative_titles,start_date,end_date,synopsis,background,mean,num_scoring_users,nsfw,media_type,status,genres,num_episodes,average_episode_duration,rating,studios,start_season,opening_themes,ending_themes"
const malMangaFields = "id,title,main_picture,alternative_titles,start_date,end_date,synopsis,background,mean,num_scoring_users,nsfw,media_type,status,genres,num_volumes,num_chapters,authors{first_name,last_name},serialization{name}"

type malNode struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	MainPicture struct {
		Medium string `json:"medium"`
		Large  string `json:"large"`
	} `json:"main_picture"`
	Alt struct {
		Synonyms []string `json:"synonyms"`
		En       string   `json:"en"`
		Ja       string   `json:"ja"`
	} `json:"alternative_titles"`
	Start      string  `json:"start_date"`
	End        string  `json:"end_date"`
	Synopsis   string  `json:"synopsis"`
	Background string  `json:"background"`
	Mean       float64 `json:"mean"`
	Scorers    int     `json:"num_scoring_users"`
	NSFW       string  `json:"nsfw"`
	MediaType  string  `json:"media_type"`
	Status     string  `json:"status"`
	Genres     []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Episodes int    `json:"num_episodes"`
	Duration int    `json:"average_episode_duration"` // seconds
	Rating   string `json:"rating"`
	Studios  []struct {
		Name string `json:"name"`
	} `json:"studios"`
	Volumes  int `json:"num_volumes"`
	Chapters int `json:"num_chapters"`
	Authors  []struct {
		Node struct {
			First string `json:"first_name"`
			Last  string `json:"last_name"`
		} `json:"node"`
		Role string `json:"role"`
	} `json:"authors"`
	Serialization []struct {
		Node struct {
			Name string `json:"name"`
		} `json:"node"`
	} `json:"serialization"`
	Openings []struct {
		Text string `json:"text"`
	} `json:"opening_themes"`
	Endings []struct {
		Text string `json:"text"`
	} `json:"ending_themes"`
}

// themes returns the opening and ending theme songs, one per line.
func (n malNode) themes() (op, ed string) {
	var o, e []string
	for _, x := range n.Openings {
		o = append(o, strings.TrimSpace(x.Text))
	}
	for _, x := range n.Endings {
		e = append(e, strings.TrimSpace(x.Text))
	}
	return strings.Join(o, "\n"), strings.Join(e, "\n")
}

func malHeaders(ctx context.Context) (map[string]string, error) {
	id := settingCtx(ctx, "mal_client_id")
	if id == "" {
		return nil, ErrNeedsKey
	}
	return map[string]string{"X-MAL-CLIENT-ID": id}, nil
}

func malKind(t core.MediaType) (string, string) {
	if t == core.Manga {
		return "manga", malMangaFields
	}
	return "anime", malAnimeFields
}

// malAge turns MAL's rating codes into the labels GoTracker's age parser knows.
func malAge(r string) string {
	switch r {
	case "g":
		return "G - All Ages"
	case "pg":
		return "PG - Children"
	case "pg_13":
		return "PG-13 - Teens 13 or older"
	case "r":
		return "R - 17+ (violence & profanity)"
	case "r+":
		return "R+ - Mild Nudity"
	case "rx":
		return "Rx - Hentai"
	}
	return ""
}

func (n malNode) adult() bool {
	if n.Rating == "rx" || n.NSFW == "black" {
		return true
	}
	for _, g := range n.Genres {
		if g.Name == "Hentai" || g.Name == "Erotica" {
			return true
		}
	}
	return false
}

func (n malNode) url(kind string) string {
	return fmt.Sprintf("https://myanimelist.net/%s/%d", kind, n.ID)
}

func malMediaType(s string) string {
	switch s {
	case "tv":
		return "TV"
	case "ova", "ona":
		return strings.ToUpper(s)
	case "movie", "special", "music", "manga", "novel", "manhwa", "manhua", "doujinshi":
		return strings.Title(strings.ReplaceAll(s, "_", " ")) //nolint:staticcheck
	case "light_novel":
		return "Light Novel"
	case "one_shot":
		return "One-shot"
	}
	return s
}

func malStatusOf(s string) string {
	switch s {
	case "currently_airing", "currently_publishing":
		return "Releasing"
	case "finished_airing", "finished":
		return "Finished"
	case "not_yet_aired", "not_yet_published":
		return "Not yet released"
	case "on_hiatus":
		return "Hiatus"
	}
	return s
}

func (MAL) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	h, err := malHeaders(ctx)
	if err != nil {
		return nil, err
	}
	if len([]rune(strings.TrimSpace(q))) < 3 {
		return nil, errors.New("MyAnimeList needs at least 3 characters to search")
	}
	kind, fields := malKind(t)
	u := fmt.Sprintf("https://api.myanimelist.net/v2/%s?limit=20&q=%s&fields=%s&nsfw=%t", kind, url.QueryEscape(q), url.QueryEscape(fields), adult)
	var out struct {
		Data []struct {
			Node malNode `json:"node"`
		} `json:"data"`
	}
	if err := GetJSON(ctx, u, &out, h); err != nil {
		return nil, err
	}
	var res []Result
	for _, d := range out.Data {
		n := d.Node
		if n.adult() && !adult {
			continue
		}
		res = append(res, Result{ID: strconv.Itoa(n.ID), Title: firstNonEmpty(n.Alt.En, n.Title), AltTitle: n.Title, Year: core.YearOf(n.Start),
			Cover: firstNonEmpty(n.MainPicture.Large, n.MainPicture.Medium), Description: n.Synopsis, Rating: n.Mean * 10,
			Format: malMediaType(n.MediaType), Units: n.Episodes + n.Chapters, IsAdult: n.adult(), URL: n.url(kind)})
	}
	return res, nil
}

func (MAL) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := malHeaders(ctx)
	if err != nil {
		return nil, err
	}
	kind, fields := malKind(t)
	var n malNode
	if err := GetJSON(ctx, fmt.Sprintf("https://api.myanimelist.net/v2/%s/%s?fields=%s", kind, url.PathEscape(id), url.QueryEscape(fields)), &n, h); err != nil {
		return nil, err
	}
	if n.ID == 0 {
		return nil, errors.New("MyAnimeList: not found")
	}
	page := n.url(kind)
	md := &core.Media{Type: t, Title: firstNonEmpty(n.Alt.En, n.Title), OriginalTitle: firstNonEmpty(n.Alt.Ja, n.Title), Description: n.Synopsis,
		CoverURL: firstNonEmpty(n.MainPicture.Large, n.MainPicture.Medium), Format: malMediaType(n.MediaType), AirStatus: malStatusOf(n.Status),
		IsAdult: n.adult(), ReleaseDate: core.NormDate(n.Start), EndDate: core.NormDate(n.End), Year: core.YearOf(n.Start),
		Extra: map[string]string{"title_romaji": n.Title, "title_english": n.Alt.En, "title_native": n.Alt.Ja}}
	if n.Title != md.Title {
		md.AltTitles = append(md.AltTitles, n.Title)
	}
	md.AltTitles = append(md.AltTitles, n.Alt.Synonyms...)
	if n.Background != "" {
		md.Extra["background"] = n.Background
	}
	if age := malAge(n.Rating); age != "" {
		md.SetAge(age, "MyAnimeList", page)
	}
	for _, g := range n.Genres {
		md.Genres = append(md.Genres, g.Name)
	}
	if t == core.Manga {
		md.TotalUnits, md.Volumes = n.Chapters, n.Volumes
		for _, a := range n.Authors {
			md.Creators = append(md.Creators, core.Person{Name: strings.TrimSpace(a.Node.First + " " + a.Node.Last), Role: firstNonEmpty(a.Role, "Author")})
		}
		for _, s := range n.Serialization {
			md.Studios = append(md.Studios, s.Node.Name)
		}
	} else {
		md.TotalUnits = n.Episodes
		if n.Duration > 0 {
			md.Runtime = (n.Duration + 30) / 60
		}
		if n.MediaType == "movie" && md.TotalUnits == 0 {
			md.TotalUnits = 1
		}
		for _, s := range n.Studios {
			md.Studios = append(md.Studios, s.Name)
		}
	}
	if op, ed := n.themes(); op != "" || ed != "" {
		if md.Extra == nil {
			md.Extra = map[string]string{}
		}
		md.Extra["op"], md.Extra["ed"] = op, ed
		md.SetSource("themes", "MyAnimeList", page)
	}
	md.AddID("mal", strconv.Itoa(n.ID), page)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "MyAnimeList", page)
	}
	if n.Mean > 0 {
		md.SetRating("MyAnimeList", n.Mean*10, n.Scorers, page)
	}
	return md, nil
}

// malInfo is what rating enrichment takes from MyAnimeList.
type malInfo struct {
	Score           float64
	Count           int
	Age, Page       string
	Opening, Ending string
}

// malRating fetches the score, age rating and theme songs (for enrichment).
func malRating(ctx context.Context, id string, t core.MediaType) (malInfo, error) {
	h, err := malHeaders(ctx)
	if err != nil {
		return malInfo{}, err
	}
	kind, _ := malKind(t)
	var n malNode
	fields := "id,mean,num_scoring_users"
	if t != core.Manga {
		fields += ",rating,opening_themes,ending_themes"
	}
	if err := GetJSON(ctx, fmt.Sprintf("https://api.myanimelist.net/v2/%s/%s?fields=%s", kind, url.PathEscape(id), fields), &n, h); err != nil {
		return malInfo{}, err
	}
	op, ed := n.themes()
	return malInfo{n.Mean * 10, n.Scorers, malAge(n.Rating), n.url(kind), op, ed}, nil
}
