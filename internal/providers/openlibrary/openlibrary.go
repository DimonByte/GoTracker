// Package openlibrary is the Open Library data provider (Internet Archive):
// books, with editions, subjects and covers. No key needed.
//
// Capabilities: metadata (search + details), no API key, no sign-in.
// Libraries: Books, Comics.
package openlibrary

import (
	"context"
	"encoding/json"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/meta"
	"strings"
)

// ======================= Open Library (no key) =======================

// OpenLibrary provider.
type OpenLibrary struct{}

func (OpenLibrary) Key() string             { return "openlibrary" }
func (OpenLibrary) Name() string            { return "Open Library" }
func (OpenLibrary) Types() []core.MediaType { return []core.MediaType{core.Book, core.Comic} }
func (OpenLibrary) KeySetting() string      { return "" }
func (OpenLibrary) KeyRequired() bool       { return false }

func (OpenLibrary) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]meta.Result, error) {
	var out struct {
		Docs []struct {
			Key            string   `json:"key"`
			Title          string   `json:"title"`
			Subtitle       string   `json:"subtitle"`
			AuthorName     []string `json:"author_name"`
			FirstPublish   int      `json:"first_publish_year"`
			CoverI         int      `json:"cover_i"`
			Pages          int      `json:"number_of_pages_median"`
			RatingsAverage float64  `json:"ratings_average"`
		} `json:"docs"`
	}
	u := "https://openlibrary.org/search.json?limit=20&fields=key,title,subtitle,author_name,first_publish_year,cover_i,number_of_pages_median,ratings_average&q=" + meta.Q(q)
	if t == core.Comic {
		u += "&subject=comics"
	}
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []meta.Result
	for _, d := range out.Docs {
		r := meta.Result{ID: strings.TrimPrefix(d.Key, "/works/"), Title: d.Title, Year: d.FirstPublish, Units: d.Pages, Rating: d.RatingsAverage * 20,
			URL: "https://openlibrary.org" + d.Key, AltTitle: d.Subtitle}
		if len(d.AuthorName) > 0 {
			r.Creator = strings.Join(d.AuthorName, ", ")
		}
		if d.CoverI > 0 {
			r.Cover = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", d.CoverI)
		}
		res = append(res, r)
	}
	return res, nil
}

func olText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct{ Value string }
	_ = json.Unmarshal(raw, &o)
	return o.Value
}

func (OpenLibrary) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	id = strings.TrimPrefix(strings.TrimPrefix(id, "/works/"), "/books/")
	var w struct {
		Key          string          `json:"key"`
		Title        string          `json:"title"`
		Subtitle     string          `json:"subtitle"`
		Description  json.RawMessage `json:"description"`
		Covers       []int           `json:"covers"`
		Subjects     []string        `json:"subjects"`
		FirstPublish string          `json:"first_publish_date"`
		Authors      []struct {
			Author struct {
				Key string `json:"key"`
			} `json:"author"`
		} `json:"authors"`
		Works []struct {
			Key string `json:"key"`
		} `json:"works"`
	}
	path := "/works/" + id
	if strings.HasSuffix(id, "M") { // edition id → resolve work
		var ed struct {
			Works []struct {
				Key string `json:"key"`
			} `json:"works"`
		}
		if err := meta.GetJSON(ctx, "https://openlibrary.org/books/"+meta.Q(id)+".json", &ed, nil); err == nil && len(ed.Works) > 0 {
			path = ed.Works[0].Key
			id = strings.TrimPrefix(path, "/works/")
		}
	}
	if err := meta.GetJSON(ctx, "https://openlibrary.org"+path+".json", &w, nil); err != nil {
		return nil, err
	}
	page := "https://openlibrary.org" + path
	md := &core.Media{Type: t, Title: w.Title, Description: olText(w.Description), ReleaseDate: core.NormDate(w.FirstPublish)}
	if w.Subtitle != "" {
		md.Extra = map[string]string{"subtitle": w.Subtitle}
	}
	for _, c := range w.Covers {
		if c > 0 {
			md.CoverURL = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", c)
			break
		}
	}
	if md.CoverURL == "" && strings.HasPrefix(path, "/works/") {
		var eds struct {
			Entries []struct {
				Covers []int `json:"covers"`
			} `json:"entries"`
		}
		if meta.GetJSON(ctx, "https://openlibrary.org"+path+"/editions.json?limit=20", &eds, nil) == nil {
		found:
			for _, e := range eds.Entries {
				for _, c := range e.Covers {
					if c > 0 {
						md.CoverURL = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", c)
						break found
					}
				}
			}
		}
	}
	for i, s := range w.Subjects {
		if i >= 10 {
			break
		}
		if !strings.Contains(s, ":") && len(s) < 40 {
			md.Genres = append(md.Genres, s)
		}
	}
	for i, a := range w.Authors {
		if i >= 4 {
			break
		}
		var au struct {
			Name string `json:"name"`
		}
		if meta.GetJSON(ctx, "https://openlibrary.org"+a.Author.Key+".json", &au, nil) == nil && au.Name != "" {
			olid := strings.TrimPrefix(a.Author.Key, "/authors/")
			md.Creators = append(md.Creators, core.Person{Name: au.Name, Role: "Author", URL: "https://openlibrary.org" + a.Author.Key,
				Image: "https://covers.openlibrary.org/a/olid/" + olid + "-M.jpg"})
		}
	}
	// search doc gives first publish year, page count and rating summary
	var sd struct {
		Docs []struct {
			FirstPublish int      `json:"first_publish_year"`
			Pages        int      `json:"number_of_pages_median"`
			ISBN         []string `json:"isbn"`
			Publisher    []string `json:"publisher"`
		} `json:"docs"`
	}
	if meta.GetJSON(ctx, "https://openlibrary.org/search.json?fields=first_publish_year,number_of_pages_median,isbn,publisher&q=key:"+meta.Q(path), &sd, nil) == nil && len(sd.Docs) > 0 {
		md.Year = sd.Docs[0].FirstPublish
		md.TotalUnits = sd.Docs[0].Pages
		if len(sd.Docs[0].Publisher) > 0 {
			md.Studios = sd.Docs[0].Publisher[:min(2, len(sd.Docs[0].Publisher))]
		}
		if len(sd.Docs[0].ISBN) > 0 {
			md.AddID("isbn", sd.Docs[0].ISBN[0], "")
		}
	}
	var rt struct {
		Summary struct {
			Average float64 `json:"average"`
			Count   int     `json:"count"`
		} `json:"summary"`
	}
	if meta.GetJSON(ctx, "https://openlibrary.org"+path+"/ratings.json", &rt, nil) == nil {
		md.SetRating("Open Library", rt.Summary.Average*20, rt.Summary.Count, page)
	}
	md.AddID("openlibrary", id, page)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		md.SetSource(f, "Open Library", page)
	}
	return md, nil
}

func init() { meta.Register(&OpenLibrary{}) }

// AuthorWork is a book by a followed author (the release radar).
type AuthorWork struct {
	Key, Title, Cover string
	Year              int
}

// AuthorWorks lists an author's newest books (Open Library search, newest first).
func AuthorWorks(ctx context.Context, author string) ([]AuthorWork, error) {
	u := "https://openlibrary.org/search.json?limit=15&sort=new&fields=key,title,author_name,first_publish_year,cover_i&author=" + meta.Q(author)
	var out struct {
		Docs []struct {
			Key              string   `json:"key"`
			Title            string   `json:"title"`
			AuthorName       []string `json:"author_name"`
			FirstPublishYear int      `json:"first_publish_year"`
			CoverI           int      `json:"cover_i"`
		} `json:"docs"`
	}
	if err := meta.GetJSON(ctx, u, &out, nil); err != nil {
		return nil, err
	}
	var res []AuthorWork
	for _, d := range out.Docs {
		match := false
		for _, a := range d.AuthorName {
			if strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(author)) {
				match = true
			}
		}
		if !match || d.Title == "" {
			continue
		}
		w := AuthorWork{Key: d.Key, Title: d.Title, Year: d.FirstPublishYear}
		if d.CoverI > 0 {
			w.Cover = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", d.CoverI)
		}
		res = append(res, w)
	}
	return res, nil
}

// ISBN looks a book up by its ISBN (10 or 13 digits): the edition id (for
// Get), its title and its physical format ("Paperback", "Hardcover"…).
func ISBN(ctx context.Context, isbn string) (edition, title, format string, err error) {
	var ed struct {
		Key            string `json:"key"`
		Title          string `json:"title"`
		PhysicalFormat string `json:"physical_format"`
	}
	if err = meta.GetJSON(ctx, "https://openlibrary.org/isbn/"+meta.Q(isbn)+".json", &ed, nil); err != nil {
		return "", "", "", err
	}
	return strings.TrimPrefix(ed.Key, "/books/"), ed.Title, ed.PhysicalFormat, nil
}
