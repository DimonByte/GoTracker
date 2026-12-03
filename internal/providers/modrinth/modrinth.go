// Package modrinth is the Modrinth data provider: game mods and modpacks.
// No key needed.
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Mods.
package modrinth

import (
	"context"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strconv"
)

// ======================= Modrinth (game mods, no key) =======================

// Modrinth provider.
type Modrinth struct{}

func (Modrinth) Key() string             { return "modrinth" }
func (Modrinth) Name() string            { return "Modrinth" }
func (Modrinth) Types() []core.MediaType { return []core.MediaType{core.Mod} }
func (Modrinth) KeySetting() string      { return "" }
func (Modrinth) KeyRequired() bool       { return false }

func (Modrinth) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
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
	if err := meta.GetJSON(ctx, "https://api.modrinth.com/v2/search?limit=20&query="+meta.Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, h := range out.Hits {
		res = append(res, meta.Result{ID: h.ProjectID, Title: h.Title, Description: h.Description, Cover: h.IconURL, Creator: h.Author, Format: h.ProjectType,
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
	if err := meta.GetJSON(ctx, "https://api.modrinth.com/v2/project/"+meta.Q(id), &p, nil); err != nil {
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

func init() { meta.Register(&Modrinth{}) }
