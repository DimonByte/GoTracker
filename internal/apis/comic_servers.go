package apis

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// Komga and Kavita: servers people keep their comics, manga and books on. Both
// are read only; nothing is changed on them.

// serverType guesses what a comic server's library holds from its name: neither
// says whether comics are manga in a way that can be relied on.
func serverType(name string, fallback core.MediaType) core.MediaType {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "manga"), strings.Contains(n, "manhwa"), strings.Contains(n, "manhua"), strings.Contains(n, "webtoon"):
		return core.Manga
	case strings.Contains(n, "novel"), strings.Contains(n, "book"):
		if !strings.Contains(n, "comic") {
			return core.Book
		}
	case strings.Contains(n, "comic"):
		return core.Comic
	}
	return fallback
}

// readState turns "read so many of so many" into a status. The books of a
// series that is still coming out can all be read without it being finished.
func readState(read, reading, total int, ended bool) core.Status {
	switch {
	case total > 0 && read >= total && ended:
		return core.Completed
	case read > 0 || reading > 0:
		return core.Current
	}
	return core.Planned
}

// linkIDs adds the ids found in a series' web links.
func linkIDs(it *imports.Item, links []string) {
	for _, l := range links {
		u, err := url.Parse(strings.TrimSpace(l))
		if err != nil {
			continue
		}
		p := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(p) < 2 {
			continue
		}
		num := p[1] != "" && strings.Trim(p[1], "0123456789") == ""
		switch host := strings.TrimPrefix(u.Hostname(), "www."); {
		case host == "anilist.co" && p[0] == "manga" && num:
			it.AddID("anilist", p[1], l)
		case host == "myanimelist.net" && p[0] == "manga" && num:
			it.AddID("mal", p[1], l)
		case host == "mangadex.org" && p[0] == "title":
			it.AddID("mangadex", p[1], l)
		}
	}
}

// KomgaPull brings in every series on a Komga server with how far it was read.
// key is an API key (Komga 1.15 or newer), or "email:password".
func KomgaPull(ctx context.Context, server, key string, job *core.Job) ([]imports.Item, error) {
	base, err := serverURL(server)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, errors.New("an API key is needed (Komga → My account → API keys)")
	}
	h := map[string]string{"X-API-Key": key}
	if strings.Contains(key, "@") && strings.Contains(key, ":") {
		h = map[string]string{"Authorization": "Basic " + basicAuth(key)}
	}
	var libs []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := meta.GetJSON(ctx, base+"/api/v1/libraries", &libs, h); err != nil {
		return nil, fmt.Errorf("could not reach Komga at %s: %w", base, err)
	}
	types := map[string]core.MediaType{}
	for _, l := range libs {
		types[l.ID] = serverType(l.Name, core.Comic)
	}
	var out []imports.Item
	for page := 0; ctx.Err() == nil; page++ {
		var res struct {
			Last    bool `json:"last"`
			Content []struct {
				LibraryID       string `json:"libraryId"`
				Name            string `json:"name"`
				BooksCount      int    `json:"booksCount"`
				BooksRead       int    `json:"booksReadCount"`
				BooksInProgress int    `json:"booksInProgressCount"`
				Deleted         bool   `json:"deleted"`
				Metadata        struct {
					Title     string   `json:"title"`
					Status    string   `json:"status"`
					Summary   string   `json:"summary"`
					Publisher string   `json:"publisher"`
					Genres    []string `json:"genres"`
					Direction string   `json:"readingDirection"`
					Total     int      `json:"totalBookCount"`
					Links     []struct {
						URL string `json:"url"`
					} `json:"links"`
				} `json:"metadata"`
				Books struct {
					ReleaseDate string `json:"releaseDate"`
					Summary     string `json:"summary"`
					Authors     []struct {
						Name string `json:"name"`
						Role string `json:"role"`
					} `json:"authors"`
				} `json:"booksMetadata"`
			} `json:"content"`
		}
		if err := meta.GetJSON(ctx, base+"/api/v1/series?deleted=false&size=200&page="+strconv.Itoa(page), &res, h); err != nil {
			return nil, err
		}
		for _, s := range res.Content {
			if s.Deleted {
				continue
			}
			m, total := s.Metadata, max(s.Metadata.Total, s.BooksCount)
			t := types[s.LibraryID]
			if t == "" || t == core.Comic && m.Direction == "RIGHT_TO_LEFT" {
				t = core.Manga // read from the right: manga, whatever the library is called
			}
			it := imports.Item{Type: t, Title: firstNonEmpty(m.Title, s.Name), Description: firstNonEmpty(m.Summary, s.Books.Summary), Genres: m.Genres,
				Publisher: m.Publisher, Year: core.YearOf(s.Books.ReleaseDate), Owned: true, OwnedFormat: "Digital",
				Status: readState(s.BooksRead, s.BooksInProgress, total, m.Status == "ENDED" || total == 1)}
			for _, a := range s.Books.Authors {
				if strings.EqualFold(a.Role, "writer") && len(it.Creators) < 5 {
					it.Creators = append(it.Creators, a.Name)
				}
			}
			var links []string
			for _, l := range m.Links {
				links = append(links, l.URL)
			}
			linkIDs(&it, links)
			if s.BooksRead > 0 {
				it.Notes = fmt.Sprintf("Read %d of %d books in Komga", s.BooksRead, s.BooksCount)
			}
			out = append(out, it)
		}
		if res.Last || len(res.Content) == 0 {
			break
		}
	}
	logf(job, "Komga: %d series", len(out))
	return out, nil
}

// Kavita's kinds of library.
var kavitaTypes = map[int]core.MediaType{0: core.Manga, 1: core.Comic, 2: core.Book, 4: core.Book, 5: core.Comic}

// KavitaPull brings in every series on a Kavita server with how far it was read.
func KavitaPull(ctx context.Context, server, key string, job *core.Job) ([]imports.Item, error) {
	base, err := serverURL(server)
	if err != nil {
		return nil, err
	}
	if key == "" {
		return nil, errors.New("an API key is needed (Kavita → your name → Settings → API key)")
	}
	// the key is exchanged for a token, as Kavita's own add-ons do
	var who struct {
		Token string `json:"token"`
	}
	if err := meta.PostJSON(ctx, base+"/api/Plugin/authenticate?pluginName=GoTracker&apiKey="+url.QueryEscape(key), map[string]any{}, &who, nil); err != nil {
		return nil, fmt.Errorf("could not sign in to Kavita at %s: %w", base, err)
	}
	if who.Token == "" {
		return nil, errors.New("Kavita didn't accept that API key")
	}
	h := map[string]string{"Authorization": "Bearer " + who.Token}
	var libs []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
		Type int    `json:"type"`
	}
	if err := meta.GetJSON(ctx, base+"/api/Library/libraries", &libs, h); err != nil {
		return nil, err
	}
	types := map[int]core.MediaType{}
	for _, l := range libs {
		types[l.ID] = kavitaTypes[l.Type] // "" for a library of pictures: left out
	}
	var out []imports.Item
	const size = 200
	for page := 1; ctx.Err() == nil; page++ {
		var res []struct {
			Name          string  `json:"name"`
			OriginalName  string  `json:"originalName"`
			LocalizedName string  `json:"localizedName"`
			Pages         int     `json:"pages"`
			PagesRead     int     `json:"pagesRead"`
			UserRating    float64 `json:"userRating"`
			HasRated      bool    `json:"hasUserRated"`
			LastRead      string  `json:"latestReadDate"`
			LibraryID     int     `json:"libraryId"`
			AniList       int     `json:"aniListId"`
			MAL           int     `json:"malId"`
			ComicVine     string  `json:"comicVineId"`
		}
		filter := map[string]any{"id": 0, "name": "", "statements": []any{}, "combination": 1, "limitTo": 0, "entityType": 0,
			"sortOptions": map[string]any{"sortField": 1, "isAscending": true}}
		if err := meta.PostJSON(ctx, fmt.Sprintf("%s/api/Series/all-v2?PageNumber=%d&PageSize=%d", base, page, size), filter, &res, h); err != nil {
			return nil, err
		}
		for _, s := range res {
			t := types[s.LibraryID]
			if t == "" {
				continue
			}
			it := imports.Item{Type: t, Title: s.Name, Owned: true, OwnedFormat: "Digital", Status: core.Planned}
			if s.LocalizedName != "" && s.LocalizedName != s.Name {
				it.OriginalTitle = s.LocalizedName
			}
			switch {
			case s.Pages > 0 && s.PagesRead >= s.Pages && t == core.Book:
				it.Status = core.Completed
			case s.PagesRead > 0:
				it.Status = core.Current // a series can have more to come, so it isn't called finished
			}
			if d, err := time.Parse("2006-01-02", cutDate(s.LastRead)); err == nil && d.Year() > 1970 && it.Status == core.Completed {
				it.EndDate = d.Format("2006-01-02")
			}
			if s.HasRated {
				it.Score = imports.ScorePtr(s.UserRating * 20) // out of 5
			}
			if s.AniList > 0 && t != core.Book {
				it.AddID("anilist", strconv.Itoa(s.AniList), "https://anilist.co/manga/"+strconv.Itoa(s.AniList))
			}
			if s.MAL > 0 && t != core.Book {
				it.AddID("mal", strconv.Itoa(s.MAL), "https://myanimelist.net/manga/"+strconv.Itoa(s.MAL))
			}
			if s.PagesRead > 0 && s.Pages > 0 {
				it.Notes = fmt.Sprintf("Read %d%% in Kavita", min(100, s.PagesRead*100/s.Pages))
			}
			out = append(out, it)
		}
		if len(res) < size {
			break
		}
	}
	logf(job, "Kavita: %d series", len(out))
	return out, nil
}

func cutDate(s string) string { return s[:min(len(s), 10)] }
