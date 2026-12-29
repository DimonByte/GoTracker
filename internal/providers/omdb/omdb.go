// Package omdb is the OMDb data provider: films and shows by their IMDb id, with
// IMDb, Rotten Tomatoes and Metacritic scores. Needs a free API key (1,000
// requests a day). Its content is licensed CC BY-NC 4.0 and its terms allow
// personal, non-commercial use only. Its poster service is for patrons, so no
// pictures are taken from it.
//
// Capabilities: metadata (search + details), API key, no sign-in.
// Libraries: Movies, TV Shows.
package omdb

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// OMDb provider.
type OMDb struct{}

func (OMDb) Key() string             { return "omdb" }
func (OMDb) Name() string            { return "OMDb" }
func (OMDb) Types() []core.MediaType { return []core.MediaType{core.Movie, core.TV} }
func (OMDb) KeySetting() string      { return "omdb_api_key" }
func (OMDb) KeyRequired() bool       { return true }

// DefaultOff: its terms are for personal use, so an admin agrees to them first.
func (OMDb) DefaultOff() bool { return true }

// Notice says what its terms allow, next to its switch.
// i18n: text
func (OMDb) Notice() string {
	return "OMDb's terms allow personal, non-commercial use only: leave it off on a server run for a business or the public. It adds no posters, since those are for its patrons."
}

// Caps: an official API with a key, for all that it has a notice.
func (OMDb) Caps() meta.Caps { return meta.Caps{APIKey: true} }

// ask sends one request. OMDb answers 200 with Response "False" when it fails.
func ask(ctx context.Context, query string, v interface{ failed() string }) error {
	k := meta.Setting(ctx, "omdb_api_key")
	if k == "" {
		return meta.ErrNeedsKey
	}
	if err := meta.GetJSON(ctx, "https://www.omdbapi.com/?"+query+"&apikey="+meta.Q(k), v, nil); err != nil {
		return err
	}
	if e := v.failed(); e != "" {
		return errors.New("OMDb: " + e)
	}
	return nil
}

type status struct {
	Response string
	Error    string
}

func (s status) failed() string {
	if s.Response == "False" {
		return meta.FirstNonEmpty(s.Error, "no answer")
	}
	return ""
}

type found struct {
	status
	Search []struct {
		Title, Year string
		ImdbID      string `json:"imdbID"`
	}
}

// failed: finding nothing isn't an error.
func (f found) failed() string {
	if strings.Contains(f.Error, "not found") {
		return ""
	}
	return f.status.failed()
}

type title struct {
	status
	Title, Year, Rated, Released, Runtime, Genre, Director, Writer, Actors, Plot, Language, Country string
	ImdbRating                                                                                      string `json:"imdbRating"`
	ImdbVotes                                                                                       string `json:"imdbVotes"`
	ImdbID                                                                                          string `json:"imdbID"`
	TotalSeasons                                                                                    string `json:"totalSeasons"`
	Type                                                                                            string
	Ratings                                                                                         []struct{ Source, Value string }
}

func kind(t core.MediaType) string {
	if t == core.TV {
		return "series"
	}
	return "movie"
}

// Search finds films or shows by title.
func (OMDb) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out found
	if err := ask(ctx, "type="+kind(t)+"&s="+meta.Q(q), &out); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, x := range out.Search {
		res = append(res, meta.Result{ID: x.ImdbID, Title: x.Title, Year: number(x.Year), URL: link(x.ImdbID)})
	}
	return res, nil
}

// Get fetches one title by its IMDb id.
func (OMDb) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	if !isIMDb(id) {
		return nil, fmt.Errorf("invalid IMDb id %q", id)
	}
	var x title
	if err := ask(ctx, "plot=full&i="+meta.Q(id), &x); err != nil {
		return nil, err
	}
	if x.Type != "" && x.Type != kind(t) {
		return nil, fmt.Errorf("OMDb: %s is another kind of title", id)
	}
	page := link(id)
	md := &core.Media{Type: t, Title: known(x.Title), Year: number(x.Year), Description: known(x.Plot),
		Genres: list(x.Genre), Runtime: number(x.Runtime), Country: first(x.Country), Language: first(x.Language), TotalSeasons: number(x.TotalSeasons)}
	if d, err := time.Parse("02 Jan 2006", x.Released); err == nil {
		md.ReleaseDate = d.Format("2006-01-02")
	}
	for _, c := range []struct{ names, role string }{{x.Director, "Director"}, {x.Writer, "Writer"}} {
		for _, n := range list(c.names) {
			md.Creators = append(md.Creators, core.Person{Name: n, Role: c.role})
		}
	}
	for _, n := range list(x.Actors) {
		md.Cast = append(md.Cast, core.Person{Name: n})
	}
	if r := known(x.Rated); r != "" && r != "Not Rated" && r != "Unrated" {
		md.SetAge(r, "OMDb", page)
	}
	md.AddID("imdb", id, page)
	for _, f := range []string{"title", "description", "genres", "year", "runtime"} {
		md.SetSource(f, "OMDb", page)
	}
	if v, err := strconv.ParseFloat(x.ImdbRating, 64); err == nil {
		md.SetRating("IMDb", v*10, number(strings.ReplaceAll(x.ImdbVotes, ",", "")), page)
	}
	for _, r := range x.Ratings {
		switch r.Source {
		case "Rotten Tomatoes", "Metacritic": // "91%", "74/100"
			if n := number(r.Value); n > 0 {
				md.SetRating(r.Source, float64(n), 0, page)
			}
		}
	}
	return md, nil
}

func link(id string) string { return "https://www.imdb.com/title/" + id + "/" }

func isIMDb(id string) bool {
	return strings.HasPrefix(id, "tt") && len(id) > 2 && strings.Trim(id[2:], "0123456789") == ""
}

// known drops OMDb's "N/A".
func known(s string) string {
	if s == "N/A" {
		return ""
	}
	return s
}

// number reads the digits a text starts with ("142 min", "2008–2013").
func number(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	n, _ := strconv.Atoi(s[:i])
	return n
}

func list(s string) []string {
	if known(s) == "" {
		return nil
	}
	return strings.Split(s, ", ")
}

func first(s string) string {
	if l := list(s); len(l) > 0 {
		return l[0]
	}
	return ""
}

func init() { meta.Register(&OMDb{}) }
