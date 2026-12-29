package meta

import (
	"context"
	"encoding/json"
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
// Nothing is asked when these lookups are off, nor any site that is.
func (r *Registry) Enrich(ctx context.Context, m *core.Media) {
	if !LookupOn(ctx, "ratings") {
		return
	}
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
	// an age rating is "weak" when there is none, or it only came from a site
	// that rates loosely (Kitsu rates many teen titles PG): then sites that use
	// MyAnimeList's ratings are asked too, and the stricter rating wins.
	ageWeak := func() bool {
		mu.Lock()
		defer mu.Unlock()
		src := m.Sources["age"].Provider
		return m.AgeRating == "" || src == "" || src == "Kitsu"
	}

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
		// ARM (arm.haglund.dev, used by many trackers) maps a MAL id to AniDB,
		// TMDB and IMDb ids, so those sites can add their ratings too.
		if On(ctx, "arm") && (m.ExtID("anidb") == "" || m.ExtID("tmdb") == "") && m.Type == core.Anime {
			c, cancel := context.WithTimeout(ctx, 6*time.Second)
			armIDs(c, m, mal)
			cancel()
		}
		if (!has("MyAnimeList") || ageWeak() || m.Extra["op"] == "" && m.Type == core.Anime) && On(ctx, "mal") && settingCtx(ctx, "mal_client_id") != "" {
			run(func(c context.Context) {
				if mi, err := r.malRating(c, mal, m.Type); err == nil {
					set(func() {
						if mi.Score > 0 {
							m.SetRating("MyAnimeList", mi.Score, mi.Count, mi.Page)
						}
						if mi.Age != "" {
							m.SetAge(mi.Age, "MyAnimeList", mi.Page)
						}
						if mi.Opening != "" || mi.Ending != "" {
							if m.Extra == nil {
								m.Extra = map[string]string{}
							}
							m.Extra["op"], m.Extra["ed"] = mi.Opening, mi.Ending
							m.SetSource("themes", "MyAnimeList", mi.Page)
						}
					})
				}
			})
		}
		if (!has("Kitsu") || m.AgeRating == "") && On(ctx, "kitsu") {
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
		if (!has("Shikimori") || ageWeak()) && On(ctx, "shikimori") {
			run(func(c context.Context) {
				var out struct {
					Score  string `json:"score"`
					URL    string `json:"url"`
					Rating string `json:"rating"` // g, pg, pg_13, r, r_plus, rx (the same as MyAnimeList)
				}
				if GetJSON(c, "https://shikimori.io/api/"+kind+"s/"+url.PathEscape(mal), &out, nil) == nil {
					set(func() {
						if f, err := strconv.ParseFloat(out.Score, 64); err == nil && f > 0 {
							m.SetRating("Shikimori", f*10, 0, "https://shikimori.io"+out.URL)
						}
						if out.Rating != "" && out.Rating != "none" {
							m.SetAge(strings.NewReplacer("pg_13", "PG-13", "r_plus", "R+", "_", "-").Replace(out.Rating), "Shikimori", "https://shikimori.io"+out.URL)
						}
					})
				}
			})
		}
		if aid := m.ExtID("anidb"); aid != "" && (!has("AniDB") || ageWeak()) && On(ctx, "anidb") && settingCtx(ctx, "anidb_client") != "" {
			run(func(c context.Context) {
				if a, err := r.getFrom(c, "anidb", aid, m.Type); err == nil {
					set(func() {
						if rt, ok := a.Ratings["AniDB"]; ok {
							m.SetRating("AniDB", rt.Score, rt.Count, rt.URL)
						}
						if a.AgeRating != "" {
							m.SetAge(a.AgeRating, "AniDB", "https://anidb.net/anime/"+aid)
						}
					})
				}
			})
		}
		if tm := m.ExtID("tmdb"); tm != "" && m.Type == core.Anime && ageWeak() && On(ctx, "tmdb") && settingCtx(ctx, "tmdb_api_key") != "" {
			run(func(c context.Context) {
				kind := core.TV
				if strings.EqualFold(m.Format, "movie") {
					kind = core.Movie
				}
				if t, err := r.getFrom(c, "tmdb", tm, kind); err == nil && t.AgeRating != "" {
					set(func() { m.SetAge(t.AgeRating, "TMDB", "") })
				}
			})
		}
		// AniList is asked when its rating, its votes (score distribution) or
		// recommendations are missing: recommendations from another site mustn't
		// stop the votes from being fetched
		if (!has("AniList") || m.Extra["score_dist"] == "" || m.Extra["recs"] == "") && On(ctx, "anilist") {
			run(func(c context.Context) {
				if al, err := r.getFrom(c, "anilist", "mal:"+mal, m.Type); err == nil {
					set(func() {
						for k, v := range al.Ratings {
							if _, ok := m.Ratings[k]; !ok {
								m.SetRating(k, v.Score, v.Count, v.URL)
							}
						}
						// AniList's votes, links and recommendations
						for _, k := range []string{"score_dist", "links", "recs"} {
							if v := al.Extra[k]; v != "" && m.Extra[k] == "" {
								if m.Extra == nil {
									m.Extra = map[string]string{}
								}
								m.Extra[k] = v
								if src, ok := al.Sources[k]; ok {
									m.SetSource(k, src.Provider, src.URL)
								}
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
		if m.Type == core.TV && !has("TVmaze") && On(ctx, "tvmaze") {
			run(func(c context.Context) {
				var s TvmShow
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
		if m.AgeRating == "" && On(ctx, "wikidata") {
			run(func(c context.Context) {
				if label := wikidataAge(c, imdb); label != "" {
					set(func() { m.SetAge(label, "Wikidata", "https://www.imdb.com/title/"+imdb+"/parentalguide") })
				}
			})
		}
		if tm := m.ExtID("tmdb"); tm != "" && (!has("TMDB") || ageWeak()) && On(ctx, "tmdb") && settingCtx(ctx, "tmdb_api_key") != "" {
			run(func(c context.Context) {
				if t, err := r.getFrom(c, "tmdb", tm, m.Type); err == nil {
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
		// OMDb: the IMDb, Rotten Tomatoes and Metacritic scores in one request
		if !has("IMDb") && On(ctx, "omdb") && settingCtx(ctx, "omdb_api_key") != "" {
			run(func(c context.Context) {
				if o, err := r.getFrom(c, "omdb", imdb, m.Type); err == nil {
					set(func() {
						for k, rt := range o.Ratings {
							if _, ok := m.Ratings[k]; !ok {
								m.SetRating(k, rt.Score, rt.Count, rt.URL)
							}
						}
						if o.AgeRating != "" && m.AgeRating == "" {
							m.SetAge(o.AgeRating, "OMDb", "")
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
		if !has("Open Library") && On(ctx, "openlibrary") {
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
		if !has("Google Books") && On(ctx, "googlebooks") {
			run(func(c context.Context) {
				var out struct{ Items []GbVolume }
				if GetJSON(c, "https://www.googleapis.com/books/v1/volumes?q=isbn:"+url.QueryEscape(isbn)+GbKey(ctx), &out, nil) == nil && len(out.Items) > 0 {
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

// armIDs adds AniDB, TMDB and IMDb ids for an anime from the ARM mapping
// service (arm.haglund.dev), looked up by MyAnimeList id.
func armIDs(ctx context.Context, m *core.Media, mal string) {
	var out struct {
		AniDB    int    `json:"anidb"`
		TMDB     int    `json:"themoviedb"`
		IMDb     string `json:"imdb"`
		AniList  int    `json:"anilist"`
		Kitsu    int    `json:"kitsu"`
		Media    string `json:"media"`
		LiveChar int    `json:"livechart"`
	}
	if GetJSON(ctx, "https://arm.haglund.dev/api/v2/ids?source=myanimelist&id="+url.QueryEscape(mal), &out, nil) != nil {
		return
	}
	if out.AniDB > 0 && m.ExtID("anidb") == "" {
		id := strconv.Itoa(out.AniDB)
		m.AddID("anidb", id, "https://anidb.net/anime/"+id)
	}
	if out.TMDB > 0 && m.ExtID("tmdb") == "" {
		id := strconv.Itoa(out.TMDB)
		kind := "tv"
		if strings.EqualFold(out.Media, "movie") {
			kind = "movie"
		}
		m.AddID("tmdb", id, "https://www.themoviedb.org/"+kind+"/"+id)
	}
	if strings.HasPrefix(out.IMDb, "tt") && m.ExtID("imdb") == "" {
		m.AddID("imdb", out.IMDb, "https://www.imdb.com/title/"+out.IMDb+"/")
	}
	if out.Kitsu > 0 && m.ExtID("kitsu") == "" {
		id := strconv.Itoa(out.Kitsu)
		m.AddID("kitsu", id, "https://kitsu.io/anime/"+id)
	}
	if m.Format == "" && out.Media != "" {
		m.Format = strings.ToUpper(out.Media)
	}
}
