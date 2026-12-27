// Package tvmaze is the TVmaze data provider: TV shows, with episodes and
// air times. No key needed. The show record (meta.TvmShow) and id lookups
// stay in meta because episode lists and age ratings use them too.
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: TV.
package tvmaze

import (
	"context"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strconv"
)

// ======================= TVmaze (no key) =======================

// TVMaze provider.
type TVMaze struct{}

func (TVMaze) Key() string             { return "tvmaze" }
func (TVMaze) Name() string            { return "TVmaze" }
func (TVMaze) Types() []core.MediaType { return []core.MediaType{core.TV} }
func (TVMaze) KeySetting() string      { return "" }
func (TVMaze) KeyRequired() bool       { return false }

func (TVMaze) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out []struct {
		Show meta.TvmShow `json:"show"`
	}
	if err := meta.GetJSON(ctx, "https://api.tvmaze.com/search/shows?q="+meta.Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, s := range out {
		r := meta.Result{ID: strconv.Itoa(s.Show.ID), Title: s.Show.Name, Year: core.YearOf(s.Show.Premiered), Description: meta.CleanText(s.Show.Summary),
			Rating: s.Show.Rating.Average * 10, Format: s.Show.Type, URL: s.Show.URL}
		if s.Show.Image != nil {
			r.Cover = meta.FirstNonEmpty(s.Show.Image.Original, s.Show.Image.Medium)
		}
		if s.Show.Network != nil {
			r.Creator = s.Show.Network.Name
		} else if s.Show.WebChannel != nil {
			r.Creator = s.Show.WebChannel.Name
		}
		res = append(res, r)
	}
	return res, nil
}

func (TVMaze) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var s meta.TvmShow
	if err := meta.GetJSON(ctx, "https://api.tvmaze.com/shows/"+meta.Q(id)+"?embed[]=cast&embed[]=crew&embed[]=episodes&embed[]=nextepisode&embed[]=images", &s, nil); err != nil {
		return nil, err
	}
	md := &core.Media{Type: core.TV, Title: s.Name, Description: s.Summary, ReleaseDate: core.NormDate(s.Premiered), EndDate: core.NormDate(s.Ended),
		Genres: s.Genres, Language: s.Language, Format: s.Type, Runtime: meta.FirstPos(s.AverageRuntime, s.Runtime), AirStatus: s.Status, Extra: map[string]string{}}
	if s.Status == "Running" {
		md.AirStatus = "Releasing"
	}
	if s.OfficialSite != "" {
		md.Extra["homepage"] = s.OfficialSite
	}
	if s.Image != nil {
		md.CoverURL = meta.FirstNonEmpty(s.Image.Original, s.Image.Medium)
	}
	if s.Network != nil {
		md.Studios = append(md.Studios, s.Network.Name)
		if s.Network.Country != nil {
			md.Country = s.Network.Country.Code
		}
	}
	if s.WebChannel != nil {
		md.Studios = append(md.Studios, s.WebChannel.Name)
	}
	perSeason := map[int]int{}
	firstAir := map[int]string{}
	var order []int
	for _, e := range s.Embedded.Episodes {
		if e.Type == "significant_special" || e.Number == 0 {
			continue
		}
		md.TotalUnits++
		if _, ok := perSeason[e.Season]; !ok {
			order = append(order, e.Season)
			firstAir[e.Season] = e.Airdate
		}
		perSeason[e.Season]++
	}
	for _, n := range order {
		md.Seasons = append(md.Seasons, core.Season{Number: n, Episodes: perSeason[n], AirDate: firstAir[n]})
	}
	md.TotalSeasons = len(order)
	if ne := s.Embedded.NextEpisode; ne != nil && ne.Airstamp != "" {
		md.NextAirAt = ne.Airstamp
		md.NextEpisode = ne.Number
		md.Extra["next_episode_label"] = fmt.Sprintf("S%02dE%02d", ne.Season, ne.Number)
	}
	for _, img := range s.Embedded.Images {
		if img.Type == "background" {
			if r, ok := img.Resolutions["original"]; ok {
				md.BackdropURL = r.URL
				if img.Main {
					break
				}
			}
		}
	}
	for i, c := range s.Embedded.Cast {
		p := core.Person{Name: c.Person.Name, Character: c.Character.Name, URL: c.Person.URL}
		switch {
		case c.Character.Image != nil && c.Person.Image != nil: // both faces: the character's, and the (voice) actor's
			p.Image, p.ActorImage = c.Character.Image.Medium, c.Person.Image.Medium
		case c.Person.Image != nil:
			p.Image = c.Person.Image.Medium
		case c.Character.Image != nil:
			p.Image = c.Character.Image.Medium
		}
		if md.AllCast = append(md.AllCast, p); i < 18 {
			md.Cast = append(md.Cast, p)
		}
	}
	for _, c := range s.Embedded.Crew {
		p := core.Person{Name: c.Person.Name, Role: c.Type, URL: c.Person.URL}
		if c.Person.Image != nil {
			p.Image = c.Person.Image.Medium
		}
		if c.Type == "Creator" || c.Type == "Developer" {
			md.Creators = append(md.Creators, p)
		} else if md.AllStaff = append(md.AllStaff, p); len(md.Staff) < 16 {
			md.Staff = append(md.Staff, p)
		}
	}
	md.AddID("tvmaze", strconv.Itoa(s.ID), s.URL)
	if s.Externals.IMDb != "" {
		md.AddID("imdb", s.Externals.IMDb, "https://www.imdb.com/title/"+s.Externals.IMDb+"/")
	}
	if s.Externals.TheTVDB > 0 {
		md.AddID("tvdb", strconv.Itoa(s.Externals.TheTVDB), fmt.Sprintf("https://thetvdb.com/?tab=series&id=%d", s.Externals.TheTVDB))
	}
	for _, f := range []string{"title", "description", "cover", "backdrop", "cast", "staff", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "TVmaze", s.URL)
	}
	md.SetRating("TVmaze", s.Rating.Average*10, 0, s.URL)
	return md, nil
}

func init() { meta.Register(&TVMaze{}) }
