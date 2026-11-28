package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Enrich adds community ratings (and age ratings) from other sites using the
// external ids already known for m. It never overwrites the main metadata.
// All lookups run in parallel with short timeouts; failures are ignored.
func (r *Registry) Enrich(ctx context.Context, m *core.Media) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	has := func(p string) bool {
		mu.Lock()
		defer mu.Unlock()
		_, ok := m.Ratings[p]
		return ok
	}
	run := func(f func(c context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			f(c)
		}()
	}
	set := func(fn func()) { mu.Lock(); fn(); mu.Unlock() }

	switch m.Type {
	case core.Anime, core.Manga:
		kind := "anime"
		if m.Type == core.Manga {
			kind = "manga"
		}
		mal := m.ExtID("mal")
		if mal == "" {
			break
		}
		if !has("MyAnimeList") {
			run(func(c context.Context) {
				var out struct {
					Data struct {
						Score    float64 `json:"score"`
						ScoredBy int     `json:"scored_by"`
						Rating   string  `json:"rating"`
						URL      string  `json:"url"`
					} `json:"data"`
				}
				if GetJSON(c, fmt.Sprintf("https://api.jikan.moe/v4/%s/%s", kind, mal), &out, nil) == nil {
					set(func() {
						m.SetRating("MyAnimeList", out.Data.Score*10, out.Data.ScoredBy, out.Data.URL)
						m.SetAge(out.Data.Rating, "MyAnimeList", out.Data.URL)
					})
				}
			})
		}
		if !has("Kitsu") || m.AgeRating == "" {
			run(func(c context.Context) {
				var out struct {
					Included []struct {
						ID         string `json:"id"`
						Attributes struct {
							Slug          string `json:"slug"`
							AverageRating string `json:"averageRating"`
							UserCount     int    `json:"userCount"`
							AgeRating     string `json:"ageRating"`
						} `json:"attributes"`
					} `json:"included"`
				}
				u := "https://kitsu.io/api/edge/mappings?filter[externalSite]=myanimelist/" + kind + "&filter[externalId]=" + url.QueryEscape(mal) + "&include=item"
				if GetJSON(c, u, &out, map[string]string{"Accept": "application/vnd.api+json"}) == nil && len(out.Included) > 0 {
					it := out.Included[0]
					page := "https://kitsu.io/" + kind + "/" + it.Attributes.Slug
					set(func() {
						if f, err := strconv.ParseFloat(it.Attributes.AverageRating, 64); err == nil {
							m.SetRating("Kitsu", f, it.Attributes.UserCount, page)
						}
						m.SetAge(it.Attributes.AgeRating, "Kitsu", page)
						if m.ExtID("kitsu") == "" {
							m.AddID("kitsu", it.ID, page)
						}
					})
				}
			})
		}
		if !has("Shikimori") {
			run(func(c context.Context) {
				var out struct {
					Score  string `json:"score"`
					URL    string `json:"url"`
					Rating string `json:"rating"` // g, pg, pg_13, r, r_plus, rx
				}
				if GetJSON(c, "https://shikimori.io/api/"+kind+"s/"+url.PathEscape(mal), &out, nil) == nil {
					if f, err := strconv.ParseFloat(out.Score, 64); err == nil && f > 0 {
						set(func() {
							m.SetRating("Shikimori", f*10, 0, "https://shikimori.io"+out.URL)
							m.SetAge(strings.NewReplacer("pg_13", "PG-13", "r_plus", "R+", "_", "-").Replace(out.Rating), "Shikimori", "https://shikimori.io"+out.URL)
						})
					}
				}
			})
		}
		if !has("AniList") {
			run(func(c context.Context) {
				if al, err := (AniList{}).Get(c, "mal:"+mal, m.Type); err == nil {
					set(func() {
						for k, v := range al.Ratings {
							if _, ok := m.Ratings[k]; !ok {
								m.SetRating(k, v.Score, v.Count, v.URL)
							}
						}
						if m.ExtID("anilist") == "" {
							if id := al.ExtID("anilist"); id != "" {
								m.AddID("anilist", id, "https://anilist.co/"+kind+"/"+id)
							}
						}
					})
				}
			})
		}
	case core.Movie, core.TV:
		imdb := m.ExtID("imdb")
		if imdb == "" {
			break
		}
		if !has("IMDb") {
			run(func(c context.Context) {
				if cm, err := (Cinemeta{}).Get(c, imdb, m.Type); err == nil {
					if rt, ok := cm.Ratings["IMDb"]; ok {
						set(func() { m.SetRating("IMDb", rt.Score, rt.Count, rt.URL) })
					}
				}
			})
		}
		if m.Type == core.TV && !has("TVmaze") {
			run(func(c context.Context) {
				var s tvmShow
				if GetJSON(c, "https://api.tvmaze.com/lookup/shows?imdb="+url.QueryEscape(imdb), &s, nil) == nil && s.ID > 0 {
					set(func() {
						m.SetRating("TVmaze", s.Rating.Average*10, 0, s.URL)
						if m.ExtID("tvmaze") == "" {
							m.AddID("tvmaze", strconv.Itoa(s.ID), s.URL)
						}
					})
				}
			})
		}
		if m.AgeRating == "" {
			run(func(c context.Context) {
				if label := wikidataAge(c, imdb); label != "" {
					set(func() { m.SetAge(label, "Wikidata", "https://www.imdb.com/title/"+imdb+"/parentalguide") })
				}
			})
		}
		if tm := m.ExtID("tmdb"); tm != "" && !has("TMDB") && setting("tmdb_api_key") != "" {
			run(func(c context.Context) {
				if t, err := (TMDB{}).Get(c, tm, m.Type); err == nil {
					set(func() {
						if rt, ok := t.Ratings["TMDB"]; ok {
							m.SetRating("TMDB", rt.Score, rt.Count, rt.URL)
						}
						if t.AgeRating != "" {
							m.SetAge(t.AgeRating, "TMDB", "")
						}
					})
				}
			})
		}
	case core.Book, core.Comic:
		isbn := m.ExtID("isbn")
		if isbn == "" {
			break
		}
		if !has("Open Library") {
			run(func(c context.Context) {
				var ed struct {
					Works []struct {
						Key string `json:"key"`
					} `json:"works"`
				}
				if GetJSON(c, "https://openlibrary.org/isbn/"+url.PathEscape(isbn)+".json", &ed, nil) != nil || len(ed.Works) == 0 {
					return
				}
				var rt struct {
					Summary struct {
						Average float64 `json:"average"`
						Count   int     `json:"count"`
					} `json:"summary"`
				}
				if GetJSON(c, "https://openlibrary.org"+ed.Works[0].Key+"/ratings.json", &rt, nil) == nil {
					set(func() {
						m.SetRating("Open Library", rt.Summary.Average*20, rt.Summary.Count, "https://openlibrary.org"+ed.Works[0].Key)
					})
				}
			})
		}
		if !has("Google Books") {
			run(func(c context.Context) {
				var out struct{ Items []gbVolume }
				if GetJSON(c, "https://www.googleapis.com/books/v1/volumes?q=isbn:"+url.QueryEscape(isbn)+gbKey(), &out, nil) == nil && len(out.Items) > 0 {
					vi := out.Items[0].VolumeInfo
					set(func() {
						m.SetRating("Google Books", vi.AverageRating*20, vi.RatingsCount, firstNonEmpty(vi.CanonicalLink, vi.InfoLink))
						if vi.MaturityRating == "MATURE" {
							m.SetAge("MATURE", "Google Books", vi.InfoLink)
						}
					})
				}
			})
		}
	}
	wg.Wait()
}

// wikidataAge looks up the MPA film rating for an IMDb id on Wikidata (no key).
func wikidataAge(ctx context.Context, imdb string) string {
	q := `SELECT ?l WHERE { ?f wdt:P345 "` + strings.ReplaceAll(imdb, `"`, ``) + `" . ?f wdt:P1657 ?r . ?r rdfs:label ?l . FILTER(LANG(?l)="en") } LIMIT 1`
	data, err := Do(ctx, "GET", "https://query.wikidata.org/sparql?format=json&query="+url.QueryEscape(q), nil, map[string]string{"Accept": "application/sparql-results+json"})
	if err != nil {
		return ""
	}
	var out struct {
		Results struct {
			Bindings []struct {
				L struct {
					Value string `json:"value"`
				} `json:"l"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if json.Unmarshal(data, &out) != nil || len(out.Results.Bindings) == 0 {
		return ""
	}
	return out.Results.Bindings[0].L.Value
}

// ======================= MangaUpdates (no key) =======================

// MangaUpdates provider (manga, manhwa, manhua, comics).
type MangaUpdates struct{}

func (MangaUpdates) Key() string             { return "mangaupdates" }
func (MangaUpdates) Name() string            { return "MangaUpdates" }
func (MangaUpdates) Types() []core.MediaType { return []core.MediaType{core.Manga, core.Comic} }
func (MangaUpdates) KeySetting() string      { return "" }
func (MangaUpdates) KeyRequired() bool       { return false }

type muSeries struct {
	SeriesID    int64  `json:"series_id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Image       struct {
		URL struct {
			Original string `json:"original"`
			Thumb    string `json:"thumb"`
		} `json:"url"`
	} `json:"image"`
	Type           string  `json:"type"`
	Year           string  `json:"year"`
	BayesianRating float64 `json:"bayesian_rating"`
	RatingVotes    int     `json:"rating_votes"`
	Genres         []struct {
		Genre string `json:"genre"`
	} `json:"genres"`
	Associated []struct {
		Title string `json:"title"`
	} `json:"associated"`
	Authors []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"authors"`
	Publishers []struct {
		PublisherName string `json:"publisher_name"`
		Type          string `json:"type"`
	} `json:"publishers"`
	LatestChapter int    `json:"latest_chapter"`
	Completed     bool   `json:"completed"`
	Status        string `json:"status"`
}

func (s muSeries) adult() bool {
	for _, g := range s.Genres {
		switch g.Genre {
		case "Hentai", "Adult", "Smut":
			return true
		}
	}
	return false
}

func (MangaUpdates) Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error) {
	var out struct {
		Results []struct {
			Record muSeries `json:"record"`
		} `json:"results"`
	}
	body := map[string]any{"search": q, "perpage": 20}
	if !adult {
		body["exclude_genre"] = []string{"Hentai", "Adult", "Smut"}
	}
	if err := PostJSON(ctx, "https://api.mangaupdates.com/v1/series/search", body, &out, nil); err != nil {
		return nil, err
	}
	var res []Result
	for _, r := range out.Results {
		s := r.Record
		res = append(res, Result{ID: strconv.FormatInt(s.SeriesID, 10), Title: s.Title, Year: atoiSafe(s.Year), Cover: firstNonEmpty(s.Image.URL.Original, s.Image.URL.Thumb),
			Description: CleanText(s.Description), Rating: s.BayesianRating * 10, Format: s.Type, IsAdult: s.adult(), URL: s.URL})
	}
	return res, nil
}

func (MangaUpdates) Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error) {
	var s muSeries
	if err := GetJSON(ctx, "https://api.mangaupdates.com/v1/series/"+url.PathEscape(id), &s, nil); err != nil {
		return nil, err
	}
	md := &core.Media{Type: t, Title: s.Title, Description: s.Description, CoverURL: s.Image.URL.Original, Year: atoiSafe(s.Year), Format: s.Type,
		TotalUnits: s.LatestChapter, IsAdult: s.adult()}
	if !s.Completed {
		md.AirStatus = "Releasing"
	} else {
		md.AirStatus = "Finished"
	}
	for _, a := range s.Associated {
		if len(md.AltTitles) < 8 {
			md.AltTitles = append(md.AltTitles, a.Title)
		}
	}
	for _, g := range s.Genres {
		md.Genres = append(md.Genres, g.Genre)
	}
	for _, a := range s.Authors {
		md.Creators = append(md.Creators, core.Person{Name: a.Name, Role: a.Type})
	}
	for _, p := range s.Publishers {
		if p.Type == "Original" && len(md.Studios) < 2 {
			md.Studios = append(md.Studios, p.PublisherName)
		}
	}
	if md.IsAdult {
		md.SetAge("18+", "MangaUpdates", s.URL)
	}
	md.AddID("mangaupdates", id, s.URL)
	for _, f := range []string{"title", "description", "cover", "genres", "year", "total"} {
		md.SetSource(f, "MangaUpdates", s.URL)
	}
	md.SetRating("MangaUpdates", s.BayesianRating*10, s.RatingVotes, s.URL)
	return md, nil
}
