// Package bgg is the BoardGameGeek data provider (its XML API): board
// games. An optional token avoids rate limits.
//
// Capabilities: metadata (search + details), optional token, no sign-in.
// Libraries: Board games.
package bgg

import (
	"context"
	"encoding/xml"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strconv"
)

// ======================= BoardGameGeek (XML API; token optional) =======================

// BGG provider.
type BGG struct{}

func (BGG) Key() string             { return "bgg" }
func (BGG) Name() string            { return "BoardGameGeek" }
func (BGG) Types() []core.MediaType { return []core.MediaType{core.BoardGame} }
func (BGG) KeySetting() string      { return "bgg_token" }
func (BGG) KeyRequired() bool       { return false }

func bggHeaders(ctx context.Context) map[string]string {
	h := map[string]string{"Accept": "application/xml"}
	if tok := meta.Setting(ctx, "bgg_token"); tok != "" {
		h["Authorization"] = "Bearer " + tok
	}
	return h
}

type bggVal struct {
	Value string `xml:"value,attr"`
}

func (BGG) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	data, err := meta.Do(ctx, "GET", "https://boardgamegeek.com/xmlapi2/search?type=boardgame,boardgameexpansion&query="+meta.Q(q), nil, bggHeaders(ctx))
	if err != nil {
		if he, ok := err.(*meta.HTTPError); ok && (he.Status == 401 || he.Status == 403) {
			return nil, fmt.Errorf("BoardGameGeek now requires an application token — add one in Data Providers")
		}
		return nil, err
	}
	var out struct {
		Items []struct {
			ID    string `xml:"id,attr"`
			Type  string `xml:"type,attr"`
			Names []struct {
				Type  string `xml:"type,attr"`
				Value string `xml:"value,attr"`
			} `xml:"name"`
			Year bggVal `xml:"yearpublished"`
		} `xml:"item"`
	}
	if err := xml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	var res []meta.Result
	for i, it := range out.Items {
		if i >= 25 {
			break
		}
		r := meta.Result{ID: it.ID, Year: meta.Atoi(it.Year.Value), Format: it.Type, URL: "https://boardgamegeek.com/boardgame/" + it.ID}
		for _, n := range it.Names {
			if n.Type == "primary" || r.Title == "" {
				r.Title = n.Value
			}
		}
		res = append(res, r)
	}
	return res, nil
}

func (BGG) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	data, err := meta.Do(ctx, "GET", "https://boardgamegeek.com/xmlapi2/thing?stats=1&id="+meta.Q(id), nil, bggHeaders(ctx))
	if err != nil {
		return nil, err
	}
	var out struct {
		Items []struct {
			ID        string `xml:"id,attr"`
			Type      string `xml:"type,attr"`
			Thumbnail string `xml:"thumbnail"`
			Image     string `xml:"image"`
			Names     []struct {
				Type  string `xml:"type,attr"`
				Value string `xml:"value,attr"`
			} `xml:"name"`
			Description string `xml:"description"`
			Year        bggVal `xml:"yearpublished"`
			MinPlayers  bggVal `xml:"minplayers"`
			MaxPlayers  bggVal `xml:"maxplayers"`
			PlayingTime bggVal `xml:"playingtime"`
			MinAge      bggVal `xml:"minage"`
			Links       []struct {
				Type  string `xml:"type,attr"`
				ID    string `xml:"id,attr"`
				Value string `xml:"value,attr"`
			} `xml:"link"`
			Stats struct {
				Ratings struct {
					UsersRated bggVal `xml:"usersrated"`
					Average    bggVal `xml:"average"`
					Weight     bggVal `xml:"averageweight"`
				} `xml:"ratings"`
			} `xml:"statistics"`
		} `xml:"item"`
	}
	if err := xml.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if len(out.Items) == 0 {
		return nil, fmt.Errorf("BGG item %s not found", id)
	}
	it := out.Items[0]
	page := "https://boardgamegeek.com/boardgame/" + it.ID
	md := &core.Media{Type: core.BoardGame, Description: it.Description, CoverURL: it.Image, Year: meta.Atoi(it.Year.Value), Runtime: meta.Atoi(it.PlayingTime.Value),
		Format: it.Type, Extra: map[string]string{}}
	for _, n := range it.Names {
		if n.Type == "primary" {
			md.Title = n.Value
		} else if len(md.AltTitles) < 6 {
			md.AltTitles = append(md.AltTitles, n.Value)
		}
	}
	if it.MinPlayers.Value != "" {
		md.Extra["players"] = it.MinPlayers.Value + "–" + it.MaxPlayers.Value
	}
	if it.MinAge.Value != "" && it.MinAge.Value != "0" {
		md.Extra["min_age"] = it.MinAge.Value + "+"
		md.SetAge(it.MinAge.Value, "BoardGameGeek", page)
	}
	if w := it.Stats.Ratings.Weight.Value; w != "" && w != "0" {
		md.Extra["weight"] = w + " / 5"
	}
	for _, l := range it.Links {
		switch l.Type {
		case "boardgamecategory", "boardgamemechanic":
			if l.Type == "boardgamecategory" {
				md.Genres = append(md.Genres, l.Value)
			} else if len(md.Tags) < 10 {
				md.Tags = append(md.Tags, l.Value)
			}
		case "boardgamedesigner":
			md.Creators = append(md.Creators, core.Person{Name: l.Value, Role: "Designer", URL: "https://boardgamegeek.com/boardgamedesigner/" + l.ID})
		case "boardgameartist":
			if len(md.Staff) < 10 {
				md.Staff = append(md.Staff, core.Person{Name: l.Value, Role: "Artist", URL: "https://boardgamegeek.com/boardgameartist/" + l.ID})
			}
		case "boardgamepublisher":
			if len(md.Studios) < 3 {
				md.Studios = append(md.Studios, l.Value)
			}
		}
	}
	md.AddID("bgg", it.ID, page)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "runtime"} {
		md.SetSource(f, "BoardGameGeek", page)
	}
	if f, err := strconv.ParseFloat(it.Stats.Ratings.Average.Value, 64); err == nil {
		md.SetRating("BoardGameGeek", f*10, meta.Atoi(it.Stats.Ratings.UsersRated.Value), page)
	}
	return md, nil
}

// keep encoding/json referenced for future fields

func init() { meta.Register(&BGG{}) }
