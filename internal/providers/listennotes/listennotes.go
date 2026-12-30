// Package listennotes is the Listen Notes data provider: podcasts. Needs a
// free API key.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Podcasts.
package listennotes

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	"gotracker/internal/providers/itunes"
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

// Get finds the podcast behind a Listen Notes id. The Listen API's terms don't
// let the free and Pro plans keep what it says, except ids and publication
// dates, so the details that are stored come from Apple Podcasts and the
// podcast's own feed.
func (ListenNotes) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	h, err := lnHeaders(ctx)
	if err != nil {
		return nil, err
	}
	var p struct {
		ID       string `json:"id"`
		URL      string `json:"listennotes_url"`
		ITunes   int64  `json:"itunes_id"`
		Earliest int64  `json:"earliest_pub_date_ms"`
	}
	if err := meta.GetJSON(ctx, "https://listen-api.listennotes.com/api/v2/podcasts/"+url.PathEscape(id)+"?sort=recent_first", &p, h); err != nil {
		return nil, err
	}
	if p.ITunes == 0 {
		return nil, errors.New("this podcast isn't on Apple Podcasts, and Listen Notes doesn't let apps keep its own details. Add it by hand instead")
	}
	if !meta.On(ctx, "podcasts") {
		return nil, errors.New("Listen Notes doesn't let apps keep its details. Turn on Apple Podcasts under Data Providers: the details then come from there")
	}
	md, err := itunes.Podcasts{}.Get(ctx, strconv.FormatInt(p.ITunes, 10), t)
	if err != nil {
		return nil, err
	}
	if p.Earliest > 0 {
		d := time.UnixMilli(p.Earliest).UTC()
		md.ReleaseDate, md.Year = d.Format("2006-01-02"), d.Year()
	}
	md.AddID("listennotes", p.ID, p.URL)
	return md, nil
}

func init() { meta.Register(&ListenNotes{}) }
