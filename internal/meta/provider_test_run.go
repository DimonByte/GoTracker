package meta

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gotracker/internal/core"
)

// testQueries are well-known titles used to check that a provider answers.
var testQueries = map[core.MediaType]string{
	core.Anime: "Cowboy Bebop", core.Manga: "Berserk", core.Movie: "Inception", core.TV: "Breaking Bad",
	core.Book: "Dune", core.Comic: "Batman", core.Game: "Portal 2", core.VN: "Steins;Gate", core.Mod: "Sodium",
	core.BoardGame: "Catan", core.Music: "Abbey Road", core.Podcast: "Serial",
}

// TestResult is the outcome of checking one provider or source.
type TestResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Results int    `json:"results"`
	Ms      int64  `json:"ms"`
}

// TestProvider checks that a provider (or rating source) can be reached and
// answers a simple request, using the keys in ctx (the user's, or the server's).
func (r *Registry) TestProvider(ctx context.Context, key string) TestResult {
	return r.TestProviderPath(ctx, key, "")
}

// TestProviderPath is TestProvider with, for providers that read this
// computer, the folder or file to try (blank = the saved one).
func (r *Registry) TestProviderPath(ctx context.Context, key, path string) TestResult {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	t0 := time.Now()
	res := TestResult{}
	finish := func(err error, n int, what string) TestResult {
		res.Ms = time.Since(t0).Milliseconds()
		res.Results = n
		if err != nil {
			res.Message = err.Error()
			if errors.Is(err, ErrNeedsKey) {
				res.Message = "needs an API key — enter it and save first"
			}
			return res
		}
		res.OK = true
		res.Message = what
		return res
	}
	if p, ok := r.Get(key).(interface {
		SelfTest(context.Context, string) (string, int, error)
	}); ok && p != nil {
		msg, n, err := p.SelfTest(ctx, path)
		return finish(err, n, msg)
	}
	if Offline() {
		return finish(errors.New("online services are off"), 0, "")
	}
	switch key {
	case "shikimori":
		var out struct {
			ID int `json:"id"`
		}
		err := GetJSON(ctx, "https://shikimori.io/api/animes/1", &out, nil)
		if err == nil && out.ID != 1 {
			err = errors.New("unexpected answer")
		}
		return finish(err, 1, "answered (Cowboy Bebop)")
	case "arm":
		var out struct {
			AniDB int `json:"anidb"`
		}
		err := GetJSON(ctx, "https://arm.haglund.dev/api/v2/ids?source=myanimelist&id=1", &out, nil)
		if err == nil && out.AniDB == 0 {
			err = errors.New("unexpected answer")
		}
		return finish(err, 1, "mapped Cowboy Bebop's ids")
	case "animethemes":
		// its database's own name for Cowboy Bebop, by the anime's MyAnimeList id
		var out struct {
			Data struct {
				Found []struct {
					Name string `json:"name"`
				} `json:"findAnimeByExternalSite"`
			} `json:"data"`
		}
		err := PostJSON(ctx, "https://graphql.animethemes.moe/", map[string]any{"query": `{findAnimeByExternalSite(site: MAL, id: 1){name}}`}, &out, map[string]string{"Content-Type": "application/json", "Accept": "application/json"})
		if err == nil && len(out.Data.Found) == 0 {
			err = errors.New("unexpected answer")
		}
		return finish(err, 1, "found Cowboy Bebop's theme songs")
	case "wikidata":
		label := wikidataAge(ctx, "tt1375666") // Inception
		if label == "" {
			return finish(errors.New("no answer from query.wikidata.org"), 0, "")
		}
		return finish(nil, 1, "found Inception's film rating ("+label+")")
	}
	p := r.Get(key)
	if p == nil {
		return finish(errors.New("unknown provider"), 0, "")
	}
	if p.KeyRequired() && settingCtx(ctx, p.KeySetting()) == "" {
		return finish(ErrNeedsKey, 0, "")
	}
	if key == "anidb" { // no search: fetch a known title instead
		m, err := p.Get(ctx, "23", core.Anime) // Cowboy Bebop
		if err != nil {
			return finish(err, 0, "")
		}
		return finish(nil, 1, "fetched "+m.Title)
	}
	t := core.Anime
	if ts := p.Types(); len(ts) > 0 {
		t = ts[0]
	}
	q := testQueries[t]
	out, err := p.Search(ctx, q, t, false)
	if err != nil {
		return finish(err, 0, "")
	}
	if len(out) == 0 {
		return finish(fmt.Errorf("answered, but found nothing for %q", q), 0, "")
	}
	return finish(nil, len(out), fmt.Sprintf("found %d results for %q", len(out), q))
}
