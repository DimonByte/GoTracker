// Package bangumi is the Bangumi (bgm.tv) data provider: anime, manga and light
// novels, games and visual novels, with scores from its large Chinese community.
// Its developer agreement (bgm.tv/about/copyright) invites apps built on the API;
// title details are CC BY-SA and credited on each title.
// Titles are kept in their original language; the summary is in Chinese.
//
// Capabilities: metadata (search + details), no key, no sign-in.
// Libraries: Anime, Manga, Books, Games, Visual Novels.
package bangumi

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Bangumi provider.
type Bangumi struct{}

func (Bangumi) Key() string  { return "bangumi" }
func (Bangumi) Name() string { return "Bangumi" }
func (Bangumi) Types() []core.MediaType {
	return []core.MediaType{core.Anime, core.Manga, core.Book, core.Game, core.VN}
}
func (Bangumi) KeySetting() string { return "" }
func (Bangumi) KeyRequired() bool  { return false }

// DefaultOff: most of its text is Chinese, so an admin chooses to use it.
func (Bangumi) DefaultOff() bool { return true }

const api = "https://api.bgm.tv/v0"

// Bangumi's kinds of subject.
const (
	kindBook  = 1
	kindAnime = 2
	kindGame  = 4
)

func kind(t core.MediaType) int {
	switch t {
	case core.Anime:
		return kindAnime
	case core.Game, core.VN:
		return kindGame
	}
	return kindBook
}

type subject struct {
	ID       int    `json:"id"`
	Type     int    `json:"type"`
	Name     string `json:"name"`
	NameCN   string `json:"name_cn"`
	Date     string `json:"date"`
	Platform string `json:"platform"` // TV, 漫画 (manga), 小说 (novel), 游戏 (game)…
	Summary  string `json:"summary"`
	NSFW     bool   `json:"nsfw"`
	Eps      int    `json:"eps"`
	Volumes  int    `json:"volumes"`
	Images   struct {
		Large  string `json:"large"`
		Common string `json:"common"`
	} `json:"images"`
	Rating struct {
		Score float64 `json:"score"`
		Total int     `json:"total"`
	} `json:"rating"`
	MetaTags []string `json:"meta_tags"`
	Infobox  []struct {
		Key   string `json:"key"`
		Value any    `json:"value"` // text, or a list of {"v": text}
	} `json:"infobox"`
}

func page(id int) string { return "https://bgm.tv/subject/" + strconv.Itoa(id) }

// formats names the kinds of release Bangumi writes in Chinese.
var formats = map[string]string{"漫画": "Manga", "小说": "Novel", "画集": "Art book", "游戏": "Game", "剧场版": "Movie", "扩展包": "Expansion"}

func format(p string) string {
	if f := formats[p]; f != "" {
		return f
	}
	return p
}

// fits keeps manga out of a search for books and novels out of one for manga:
// Bangumi files both under "book".
func fits(s subject, t core.MediaType) bool {
	switch t {
	case core.Manga:
		return s.Platform != "小说" && s.Platform != "画集"
	case core.Book:
		return s.Platform != "漫画"
	}
	return true
}

// Search asks Bangumi's subject search.
func (Bangumi) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Data []subject `json:"data"`
	}
	ask := map[string]any{"keyword": q, "filter": map[string]any{"type": []int{kind(t)}}}
	if err := meta.PostJSON(ctx, api+"/search/subjects?limit=20", ask, &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, s := range out.Data {
		if !fits(s, t) || s.NSFW && !adult {
			continue
		}
		res = append(res, meta.Result{ID: strconv.Itoa(s.ID), Title: meta.FirstNonEmpty(s.Name, s.NameCN), AltTitle: s.NameCN,
			Year: core.YearOf(s.Date), Cover: meta.FirstNonEmpty(s.Images.Common, s.Images.Large), Description: s.Summary,
			Rating: s.Rating.Score * 10, Format: format(s.Platform), Units: s.Eps, IsAdult: s.NSFW, URL: page(s.ID)})
	}
	return res, nil
}

// Get fetches one subject.
func (Bangumi) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	if _, err := strconv.Atoi(id); err != nil {
		return nil, fmt.Errorf("invalid Bangumi id %q", id)
	}
	var s subject
	if err := meta.GetJSON(ctx, api+"/subjects/"+id, &s, nil); err != nil {
		return nil, err
	}
	if s.Type != 0 && s.Type != kind(t) {
		return nil, fmt.Errorf("bangumi: %s is another kind of title", id)
	}
	url := page(s.ID)
	md := &core.Media{Type: t, Title: meta.FirstNonEmpty(s.Name, s.NameCN), OriginalTitle: s.Name, Description: strings.ReplaceAll(s.Summary, "\r\n", "\n"),
		ReleaseDate: core.NormDate(s.Date), Year: core.YearOf(s.Date), CoverURL: s.Images.Large, Format: format(s.Platform), IsAdult: s.NSFW,
		TotalUnits: s.Eps, Volumes: s.Volumes}
	if t == core.Game || t == core.VN {
		md.TotalUnits = 0
	}
	if s.NameCN != "" && s.NameCN != s.Name {
		md.AltTitles = append(md.AltTitles, s.NameCN)
	}
	for _, x := range s.Infobox {
		vals := texts(x.Value)
		switch x.Key {
		case "别名":
			md.AltTitles = append(md.AltTitles, vals...)
		case "作者", "原作":
			if t != core.Anime {
				for _, v := range vals {
					md.Creators = append(md.Creators, core.Person{Name: v, Role: "Author"})
				}
			}
		case "导演":
			for _, v := range vals {
				md.Creators = append(md.Creators, core.Person{Name: v, Role: "Director"})
			}
		case "动画制作", "开发", "出版社":
			md.Studios = append(md.Studios, vals...)
		case "平台":
			md.Platforms = append(md.Platforms, vals...)
		}
	}
	md.Tags = append(md.Tags, s.MetaTags...)
	md.AddID("bangumi", id, url)
	for _, f := range []string{"title", "description", "cover", "year", "total", "studios"} {
		md.SetSource(f, "Bangumi", url)
	}
	if s.Rating.Total > 0 {
		md.SetRating("Bangumi", s.Rating.Score*10, s.Rating.Total, url)
	}
	return md, nil
}

// texts reads an infobox value: one text, or a list of them.
func texts(v any) []string {
	var out []string
	add := func(x any) {
		if s, ok := x.(string); ok {
			if s = strings.TrimSpace(s); s != "" && len(out) < 12 {
				out = append(out, s)
			}
		}
	}
	add(v)
	if list, ok := v.([]any); ok {
		for _, x := range list {
			if m, ok := x.(map[string]any); ok {
				add(m["v"])
			}
		}
	}
	return out
}

func init() { meta.Register(&Bangumi{}) }
