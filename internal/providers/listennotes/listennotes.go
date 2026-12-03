// Package listennotes is the Listen Notes data provider: podcasts. Needs a
// free API key.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Podcasts.
package listennotes

import (
	"context"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"time"
)

// ======================= Listen Notes (free API key) =======================

// ListenNotes podcast directory (used by Ryot). Key: listennotes.com/api.
type ListenNotes struct{}

func (ListenNotes) Key() string             { return "listennotes" }
func (ListenNotes) Name() string            { return "Listen Notes" }
func (ListenNotes) Types() []core.MediaType { return []core.MediaType{core.Podcast} }
func (ListenNotes) KeySetting() string      { return "listennotes_key" }
func (ListenNotes) KeyRequired() bool       { return true }

func lnHeaders(ctx context.Context) (map[string]string, error) {
	k := meta.Setting(ctx, "listennotes_key")
	if k == "" {
		return nil, meta.ErrNeedsKey
	}
	return map[string]string{"X-ListenAPI-Key": k}, nil
}

func (ListenNotes) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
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
	if err := meta.GetJSON(ctx, "https://listen-api.listennotes.com/api/v2/search?type=podcast&safe_mode="+safe+"&q="+meta.Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, p := range out.Results {
		res = append(res, meta.Result{ID: p.ID, Title: p.Title, Creator: p.Publisher, Description: meta.CleanText(p.Desc), Cover: p.Thumbnail, Units: p.Episodes, IsAdult: p.Explicit, URL: p.URL})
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
	if err := meta.GetJSON(ctx, "https://listen-api.listennotes.com/api/v2/podcasts/"+url.PathEscape(id)+"?sort=recent_first", &p, h); err != nil {
		return nil, err
	}
	md := &core.Media{Type: core.Podcast, Title: p.Title, Description: meta.CleanText(p.Description), CoverURL: p.Image, TotalUnits: p.Episodes,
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

func init() { meta.Register(&ListenNotes{}) }
