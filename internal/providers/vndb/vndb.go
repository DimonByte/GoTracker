// Package vndb is the Visual Novel Database data provider. No key needed.
//
// Capabilities: metadata (search + details), no API key, no sign-in; your
// VNDB list can be imported (Data → Sync).
// Libraries: Visual novels, Games.
package vndb

import (
	"context"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strings"
)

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
	err := meta.PostJSON(ctx, "https://api.vndb.org/kana/vn", map[string]any{"filters": filters, "fields": fields, "results": results, "sort": "searchrank"}, &out, nil)
	if err != nil && strings.Contains(err.Error(), "searchrank") {
		err = meta.PostJSON(ctx, "https://api.vndb.org/kana/vn", map[string]any{"filters": filters, "fields": fields, "results": results}, &out, nil)
	}
	return out.Results, err
}

func (VNDB) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	items, err := vndbQuery(ctx, []any{"search", "=", q}, "id,title,alttitle,released,rating,image.url,image.sexual,description,developers.name,tags.category,tags.rating", 20)
	if err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, v := range items {
		r := meta.Result{ID: v.ID, Title: v.Title, AltTitle: v.AltTitle, Year: core.YearOf(v.Released), Rating: v.Rating, Description: meta.CleanText(v.Description),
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
		if seen[va.Character.ID] {
			continue
		}
		seen[va.Character.ID] = true
		p := core.Person{Name: va.Staff.Name, Character: va.Character.Name, URL: "https://vndb.org/" + va.Staff.ID}
		if va.Character.Image != nil {
			p.Image = va.Character.Image.URL
		}
		if md.AllCast = append(md.AllCast, p); len(md.Cast) < 18 {
			md.Cast = append(md.Cast, p)
		}
	}
	for _, s := range v.Staff {
		p := core.Person{Name: s.Name, Role: strings.Title(s.Role), URL: "https://vndb.org/" + s.ID}
		if md.AllStaff = append(md.AllStaff, p); len(md.Staff) < 16 {
			md.Staff = append(md.Staff, p)
		}
	}
	md.AddID("vndb", v.ID, page)
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "staff", "genres", "year"} {
		md.SetSource(f, "VNDB", page)
	}
	md.SetRating("VNDB", v.Rating, v.VoteCount, page)
	return md, nil
}

func init() { meta.Register(&VNDB{}) }
