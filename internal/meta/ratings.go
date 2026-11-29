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
		if allowed(ctx, "arm") && (m.ExtID("anidb") == "" || m.ExtID("tmdb") == "") && m.Type == core.Anime {
			c, cancel := context.WithTimeout(ctx, 6*time.Second)
			armIDs(c, m, mal)
			cancel()
		}
		if (!has("MyAnimeList") || ageWeak() || m.Extra["op"] == "" && m.Type == core.Anime) && allowed(ctx, "mal") && settingCtx(ctx, "mal_client_id") != "" {
			run(func(c context.Context) {
				if mi, err := malRating(c, mal, m.Type); err == nil {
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
		if (!has("Kitsu") || m.AgeRating == "") && allowed(ctx, "kitsu") {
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
		if (!has("Shikimori") || ageWeak()) && allowed(ctx, "shikimori") {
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
		if aid := m.ExtID("anidb"); aid != "" && (!has("AniDB") || ageWeak()) && allowed(ctx, "anidb") && settingCtx(ctx, "anidb_client") != "" {
			run(func(c context.Context) {
				if a, err := (AniDB{}).Get(c, aid, m.Type); err == nil {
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
		if tm := m.ExtID("tmdb"); tm != "" && m.Type == core.Anime && ageWeak() && allowed(ctx, "tmdb") && settingCtx(ctx, "tmdb_api_key") != "" {
			run(func(c context.Context) {
				kind := core.TV
				if strings.EqualFold(m.Format, "movie") {
					kind = core.Movie
				}
				if t, err := (TMDB{}).Get(c, tm, kind); err == nil && t.AgeRating != "" {
					set(func() { m.SetAge(t.AgeRating, "TMDB", "") })
				}
			})
		}
		if (!has("AniList") || m.Extra["recs"] == "" && m.Extra["score_dist"] == "") && allowed(ctx, "anilist") {
			run(func(c context.Context) {
				if al, err := (AniList{}).Get(c, "mal:"+mal, m.Type); err == nil {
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
		if m.Type == core.TV && !has("TVmaze") && allowed(ctx, "tvmaze") {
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
		if m.AgeRating == "" && allowed(ctx, "wikidata") {
			run(func(c context.Context) {
				if label := wikidataAge(c, imdb); label != "" {
					set(func() { m.SetAge(label, "Wikidata", "https://www.imdb.com/title/"+imdb+"/parentalguide") })
				}
			})
		}
		if tm := m.ExtID("tmdb"); tm != "" && (!has("TMDB") || ageWeak()) && allowed(ctx, "tmdb") && settingCtx(ctx, "tmdb_api_key") != "" {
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
		if !has("Open Library") && allowed(ctx, "openlibrary") {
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
		if !has("Google Books") && allowed(ctx, "googlebooks") {
			run(func(c context.Context) {
				var out struct{ Items []gbVolume }
				if GetJSON(c, "https://www.googleapis.com/books/v1/volumes?q=isbn:"+url.QueryEscape(isbn)+gbKey(ctx), &out, nil) == nil && len(out.Items) > 0 {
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
