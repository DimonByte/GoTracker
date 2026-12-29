// Package metron is the Metron data provider: comics, by issue and series.
// Needs a free Metron account.
//
// Capabilities: metadata (search + details), account, no sign-in.
// Libraries: Comics.
package metron

import (
	"context"
	"encoding/base64"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"net/url"
	"strconv"
)

// ======================= Metron (free account) =======================

// Metron comic database (used by Ryot). Uses your metron.cloud username and password.
type Metron struct{}

func (Metron) Key() string             { return "metron" }
func (Metron) Name() string            { return "Metron" }
func (Metron) Types() []core.MediaType { return []core.MediaType{core.Comic} }
func (Metron) KeySetting() string      { return "metron_username" }
func (Metron) KeyRequired() bool       { return true }

// ExtraKeys lists additional settings shown in Data Providers → Global metadata.
func (Metron) ExtraKeys() []string { return []string{"metron_password"} }

func metronHeaders(ctx context.Context) (map[string]string, error) {
	u, p := meta.Setting(ctx, "metron_username"), meta.Setting(ctx, "metron_password")
	if u == "" || p == "" {
		return nil, meta.ErrNeedsKey
	}
	return map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(u+":"+p))}, nil
}

func (Metron) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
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
	if err := meta.GetJSON(ctx, "https://metron.cloud/api/series/?name="+meta.Q(q), &out, h); err != nil {
		return nil, err
	}
	var res []meta.Result
	for i, s := range out.Results {
		if i >= 20 {
			break
		}
		r := meta.Result{ID: strconv.Itoa(s.ID), Title: s.Series, Year: s.Year, Units: s.Issues, URL: fmt.Sprintf("https://metron.cloud/series/%d/", s.ID)}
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
	if err := meta.GetJSON(ctx, "https://metron.cloud/api/series/"+url.PathEscape(id)+"/", &s, h); err != nil {
		return nil, err
	}
	page := s.URL
	if page == "" {
		page = fmt.Sprintf("https://metron.cloud/series/%d/", s.ID)
	}
	md := &core.Media{Type: core.Comic, Title: s.Name, Description: meta.CleanText(s.Desc), Year: s.YearBegan, TotalUnits: s.IssueCount, Format: s.SeriesType.Name}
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
	if meta.GetJSON(ctx, "https://metron.cloud/api/issue/?series_id="+url.QueryEscape(id), &issues, h) == nil {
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

func init() { meta.Register(&Metron{}) }
