// Package musicbrainz is the MusicBrainz data provider (with cover art from
// the Cover Art Archive): albums and releases. No key needed.
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Music.
package musicbrainz

import (
	"context"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strings"
)

// ======================= MusicBrainz + Cover Art Archive (no key) =======================

// MusicBrainz provider.
type MusicBrainz struct{}

func (MusicBrainz) Key() string             { return "musicbrainz" }
func (MusicBrainz) Name() string            { return "MusicBrainz" }
func (MusicBrainz) Types() []core.MediaType { return []core.MediaType{core.Music} }
func (MusicBrainz) KeySetting() string      { return "" }
func (MusicBrainz) KeyRequired() bool       { return false }

type mbArtistCredit []struct {
	Name   string `json:"name"`
	Artist struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"artist"`
}

func (a mbArtistCredit) String() string {
	var n []string
	for _, x := range a {
		n = append(n, x.Name)
	}
	return strings.Join(n, ", ")
}

func (MusicBrainz) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		ReleaseGroups []struct {
			ID               string         `json:"id"`
			Title            string         `json:"title"`
			PrimaryType      string         `json:"primary-type"`
			FirstReleaseDate string         `json:"first-release-date"`
			ArtistCredit     mbArtistCredit `json:"artist-credit"`
		} `json:"release-groups"`
	}
	if err := meta.GetJSON(ctx, "https://musicbrainz.org/ws/2/release-group/?fmt=json&limit=20&query="+meta.Q(q), &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, rg := range out.ReleaseGroups {
		res = append(res, meta.Result{ID: rg.ID, Title: rg.Title, Creator: rg.ArtistCredit.String(), Year: core.YearOf(rg.FirstReleaseDate), Format: rg.PrimaryType,
			Cover: "https://coverartarchive.org/release-group/" + rg.ID + "/front-250", URL: "https://musicbrainz.org/release-group/" + rg.ID})
	}
	return res, nil
}

func (MusicBrainz) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var rg struct {
		ID               string         `json:"id"`
		Title            string         `json:"title"`
		PrimaryType      string         `json:"primary-type"`
		FirstReleaseDate string         `json:"first-release-date"`
		ArtistCredit     mbArtistCredit `json:"artist-credit"`
		Genres           []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"genres"`
		Rating struct {
			Value      float64 `json:"value"`
			VotesCount int     `json:"votes-count"`
		} `json:"rating"`
		Releases []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"releases"`
	}
	if err := meta.GetJSON(ctx, "https://musicbrainz.org/ws/2/release-group/"+meta.Q(id)+"?fmt=json&inc=artist-credits+genres+ratings+releases", &rg, nil); err != nil {
		return nil, err
	}
	page := "https://musicbrainz.org/release-group/" + rg.ID
	md := &core.Media{Type: core.Music, Title: rg.Title, ReleaseDate: core.NormDate(rg.FirstReleaseDate), Format: rg.PrimaryType,
		CoverURL: "https://coverartarchive.org/release-group/" + rg.ID + "/front-1200", Extra: map[string]string{"cover_fallback": "https://coverartarchive.org/release-group/" + rg.ID + "/front-500"}}
	for _, a := range rg.ArtistCredit {
		md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: "Artist", URL: "https://musicbrainz.org/artist/" + a.Artist.ID})
	}
	for _, g := range rg.Genres {
		if len(md.Genres) < 8 {
			md.Genres = append(md.Genres, strings.Title(g.Name))
		}
	}
	// tracklist from first official release
	for _, r := range rg.Releases {
		if r.Status != "" && r.Status != "Official" {
			continue
		}
		var rel struct {
			Media []struct {
				Tracks []struct {
					Title  string `json:"title"`
					Length int    `json:"length"`
				} `json:"tracks"`
			} `json:"media"`
			LabelInfo []struct {
				Label struct {
					Name string `json:"name"`
				} `json:"label"`
			} `json:"label-info"`
		}
		if meta.GetJSON(ctx, "https://musicbrainz.org/ws/2/release/"+meta.Q(r.ID)+"?fmt=json&inc=recordings+labels", &rel, nil) == nil {
			total := 0
			for _, m := range rel.Media {
				for _, tr := range m.Tracks {
					md.TotalUnits++
					total += tr.Length
					if len(md.Staff) < 40 {
						md.Staff = append(md.Staff, core.Person{Name: tr.Title, Role: meta.FmtMs(tr.Length)})
					}
				}
			}
			if md.TotalUnits > 0 && total > 0 {
				md.Runtime = max(1, (total/md.TotalUnits+30000)/60000)
				md.Extra["length"] = core.FormatMinutes((total + 30000) / 60000)
				md.Extra["staff_label"] = "Tracks"
			}
			for _, l := range rel.LabelInfo {
				if l.Label.Name != "" && len(md.Studios) < 2 {
					md.Studios = append(md.Studios, l.Label.Name)
				}
			}
		}
		break
	}
	md.AddID("musicbrainz", rg.ID, page)
	for _, f := range []string{"title", "genres", "year", "total", "runtime"} {
		md.SetSource(f, "MusicBrainz", page)
	}
	md.SetSource("cover", "Cover Art Archive", "https://coverartarchive.org/release-group/"+rg.ID)
	md.SetRating("MusicBrainz", rg.Rating.Value*20, rg.Rating.VotesCount, page)
	return md, nil
}

func init() { meta.Register(&MusicBrainz{}) }
