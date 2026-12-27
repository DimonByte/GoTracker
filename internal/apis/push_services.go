package apis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// Pushing your changes to Trakt, Simkl and MDBList (all three take the same
// Trakt-style JSON), to a webhook, plus Simkl / MDBList / Plex watchlist pulls
// and handing Plex watchlist titles to Radarr / Sonarr.

// PushChange is one change to an entry, as the services see it.
type PushChange struct {
	Entry       *core.Entry
	OldStatus   core.Status
	OldProgress int
	OldScore    *float64
}

// syncIDs: the ids a Trakt-style service understands.
func syncIDs(m *core.Media) map[string]any {
	ids := map[string]any{}
	if v := m.ExtID("imdb"); strings.HasPrefix(v, "tt") {
		ids["imdb"] = v
	}
	num := func(v string) (int, bool) {
		if i := strings.LastIndex(v, ":"); i >= 0 {
			v = v[i+1:]
		}
		n, err := strconv.Atoi(v)
		return n, err == nil && n > 0
	}
	if n, ok := num(m.ExtID("tmdb")); ok {
		ids["tmdb"] = n
	}
	if n, ok := num(m.ExtID("tvdb")); ok {
		ids["tvdb"] = n
	}
	if n, ok := num(m.ExtID("trakt")); ok {
		ids["trakt"] = n
	}
	if n, ok := num(m.ExtID("simkl")); ok {
		ids["simkl"] = n
	}
	if n, ok := num(m.ExtID("mal")); ok && m.Type == core.Anime {
		ids["mal"] = n
	}
	return ids
}

// syncBodies builds the history / ratings / watchlist bodies for a change.
// kind is "movies" or "shows"; nil when the title can't be pushed.
func syncBodies(c PushChange) (history, ratings, addWatch, removeWatch map[string]any) {
	e := c.Entry
	m := e.Media
	if m == nil {
		return
	}
	kind := ""
	switch m.Type {
	case core.Movie:
		kind = "movies"
	case core.TV, core.Anime:
		kind = "shows"
	default:
		return
	}
	ids := syncIDs(m)
	if len(ids) == 0 {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	item := func(extra map[string]any) map[string]any {
		o := map[string]any{"ids": ids, "title": m.Title}
		if m.Year > 0 {
			o["year"] = m.Year
		}
		for k, v := range extra {
			o[k] = v
		}
		return o
	}
	finished := e.Status == core.Completed && c.OldStatus != core.Completed
	switch {
	case kind == "movies" && finished:
		at := now
		if e.EndDate != "" {
			if d := e.EndDate + "T12:00:00Z"; d < now { // finished today: not later than now
				at = d
			}
		}
		history = map[string]any{kind: []any{item(map[string]any{"watched_at": at})}}
	case kind == "shows" && finished && c.OldProgress == 0:
		history = map[string]any{kind: []any{item(map[string]any{"watched_at": now})}} // the whole show
	case kind == "shows" && e.Progress > c.OldProgress:
		var seasons []any
		bySeason := map[int][]any{}
		var order []int
		for ep := c.OldProgress + 1; ep <= e.Progress && ep-c.OldProgress <= 200; ep++ {
			sn, en := m.SeasonOf(ep)
			if sn == 0 {
				sn = 1
			}
			if _, ok := bySeason[sn]; !ok {
				order = append(order, sn)
			}
			bySeason[sn] = append(bySeason[sn], map[string]any{"number": en, "watched_at": now})
		}
		for _, sn := range order {
			seasons = append(seasons, map[string]any{"number": sn, "episodes": bySeason[sn]})
		}
		history = map[string]any{kind: []any{item(map[string]any{"seasons": seasons})}}
	}
	if e.Score != nil && (c.OldScore == nil || *c.OldScore != *e.Score) && *e.Score > 0 {
		r := int(math.Round(*e.Score / 10))
		ratings = map[string]any{kind: []any{item(map[string]any{"rating": max(1, min(10, r)), "rated_at": now})}}
	}
	if e.Status == core.Planned && c.OldStatus != core.Planned {
		addWatch = map[string]any{kind: []any{item(nil)}}
	}
	if c.OldStatus == core.Planned && e.Status != core.Planned {
		removeWatch = map[string]any{kind: []any{item(nil)}}
	}
	return
}

// pushTo sends a change to a Trakt-style API.
func pushTo(ctx context.Context, c PushChange, base string, paths [4]string, headers map[string]string, query string) error {
	h, r, add, rm := syncBodies(c)
	var errs []error
	for i, body := range []map[string]any{h, r, add, rm} {
		if body == nil || paths[i] == "" {
			continue
		}
		if err := meta.PostJSON(ctx, base+paths[i]+query, body, nil, headers); err != nil {
			errs = append(errs, err)
			if SignInExpired(err) { // the rest would be refused too
				break
			}
		}
	}
	return errors.Join(errs...)
}

// TraktRefresh trades a refresh token for a new sign-in: Trakt's access
// tokens run out, and each refresh token works once.
func TraktRefresh(ctx context.Context, clientID, secret, refresh string) (token, next string, err error) {
	if clientID == "" || secret == "" || refresh == "" {
		return "", "", errors.New("sign in to Trakt again (Data Providers → My sync & accounts)")
	}
	body := map[string]string{"refresh_token": refresh, "client_id": clientID, "client_secret": secret,
		"redirect_uri": "urn:ietf:wg:oauth:2.0:oob", "grant_type": "refresh_token"}
	var res struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := meta.PostJSON(ctx, TraktBase+"/oauth/token", body, &res, map[string]string{"Content-Type": "application/json"}); err != nil {
		return "", "", fmt.Errorf("Trakt didn't renew the sign-in, so sign in again: %w", err)
	}
	if res.AccessToken == "" {
		return "", "", errors.New("Trakt didn't renew the sign-in, so sign in again")
	}
	return res.AccessToken, res.RefreshToken, nil
}

// SignInExpired reports whether a service refused the token itself (HTTP 401).
func SignInExpired(err error) bool {
	var he *meta.HTTPError
	return errors.As(err, &he) && he.Status == 401
}

// TraktPush sends a change to Trakt (an OAuth token from the device sign-in).
func TraktPush(ctx context.Context, clientID, token string, c PushChange) error {
	if clientID == "" || token == "" {
		return errors.New("not signed in to Trakt")
	}
	h := map[string]string{"trakt-api-key": clientID, "trakt-api-version": "2", "Authorization": "Bearer " + token, "Content-Type": "application/json"}
	return pushTo(ctx, c, TraktBase, [4]string{"/sync/history", "/sync/ratings", "/sync/watchlist", "/sync/watchlist/remove"}, h, "")
}

// SimklPush sends a change to Simkl.
func SimklPush(ctx context.Context, clientID, token string, c PushChange) error {
	if clientID == "" || token == "" {
		return errors.New("not signed in to Simkl")
	}
	h := map[string]string{"simkl-api-key": clientID, "Authorization": "Bearer " + token, "Content-Type": "application/json"}
	h2, r, add, _ := syncBodies(c)
	var errs []string
	for path, body := range map[string]map[string]any{"/sync/history": h2, "/sync/ratings": r} {
		if body != nil {
			if err := meta.PostJSON(ctx, "https://api.simkl.com"+path, body, nil, h); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}
	if add != nil { // Simkl's watchlist is the "plantowatch" list
		for _, list := range add {
			for _, it := range list.([]any) {
				it.(map[string]any)["to"] = "plantowatch"
			}
		}
		if err := meta.PostJSON(ctx, "https://api.simkl.com/sync/add-to-list", add, nil, h); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// MDBListPush sends a change to MDBList (API key from mdblist.com/preferences).
func MDBListPush(ctx context.Context, apiKey string, c PushChange) error {
	if apiKey == "" {
		return errors.New("no MDBList API key")
	}
	return pushTo(ctx, c, "https://api.mdblist.com", [4]string{"/sync/watched", "/sync/ratings", "/watchlist/items/add", "/watchlist/items/remove"},
		map[string]string{"Content-Type": "application/json"}, "?apikey="+url.QueryEscape(apiKey))
}

// WebhookPush POSTs the change as JSON to a URL you choose (a personal
// webhook such as Bingebase's, Home Assistant, n8n…).
func WebhookPush(ctx context.Context, target string, c PushChange) error {
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("the webhook address must start with https://")
	}
	e := c.Entry
	m := e.Media
	ids := map[string]string{}
	for _, x := range m.IDs {
		ids[x.Provider] = x.ID
	}
	body := map[string]any{
		"event": "entry.updated", "source": "gotracker", "at": time.Now().UTC().Format(time.RFC3339),
		"title": m.Title, "type": m.Type, "year": m.Year, "ids": ids,
		"status": e.Status, "previous_status": c.OldStatus, "progress": e.Progress, "previous_progress": c.OldProgress, "total": m.TotalUnits,
		"score": e.Score, "start_date": e.StartDate, "end_date": e.EndDate, "repeats": e.Repeats,
	}
	if m.Type == core.TV && e.Progress > 0 {
		sn, en := m.SeasonOf(e.Progress)
		body["season"], body["episode"] = sn, en
	}
	return meta.PostJSON(ctx, u.String(), body, nil, map[string]string{"Content-Type": "application/json"})
}

// ---------- pulls ----------

type simklObj struct {
	Title string         `json:"title"`
	Year  int            `json:"year"`
	IDs   map[string]any `json:"ids"`
}

// SimklPull reads your whole Simkl library (needs the Simkl sign-in).
func SimklPull(ctx context.Context, clientID, token string, job *core.Job) ([]imports.Item, error) {
	if clientID == "" {
		return nil, errors.New("the admin needs to add a Simkl client ID in Data Providers (free at simkl.com/settings/developer)")
	}
	if token == "" {
		return nil, errors.New("sign in to Simkl first (the Connect button on the Simkl card)")
	}
	var all map[string][]struct {
		Status          string    `json:"status"`
		UserRating      float64   `json:"user_rating"`
		LastWatchedAt   string    `json:"last_watched_at"`
		AddedAt         string    `json:"added_to_watchlist_at"`
		WatchedEpisodes int       `json:"watched_episodes_count"`
		TotalEpisodes   int       `json:"total_episodes_count"`
		Movie           *simklObj `json:"movie"`
		Show            *simklObj `json:"show"`
	}
	h := map[string]string{"simkl-api-key": clientID, "Authorization": "Bearer " + token}
	if err := meta.GetJSON(ctx, "https://api.simkl.com/sync/all-items/?extended=full&episode_watched_at=yes", &all, h); err != nil {
		return nil, fmt.Errorf("simkl: %w", err)
	}
	status := map[string]core.Status{"completed": core.Completed, "watching": core.Current, "plantowatch": core.Planned, "hold": core.Paused, "notinteresting": core.Dropped, "dropped": core.Dropped}
	var out []imports.Item
	for group, rows := range all {
		t := core.TV
		switch group {
		case "movies":
			t = core.Movie
		case "anime":
			t = core.Anime
		}
		for _, r := range rows {
			src := r.Movie
			if src == nil {
				src = r.Show
			}
			if src == nil || src.Title == "" {
				continue
			}
			title, year, rawIDs := src.Title, src.Year, src.IDs
			it := imports.Item{Type: t, Title: title, Year: year, Status: status[r.Status], Progress: r.WatchedEpisodes, Total: r.TotalEpisodes}
			if it.Status == "" {
				it.Status = core.Planned
			}
			for k, v := range rawIDs {
				s := fmt.Sprint(v)
				if f, ok := v.(float64); ok {
					s = strconv.Itoa(int(f))
				}
				switch k {
				case "imdb", "tvdb", "simkl", "mal", "anidb":
					it.IDs = append(it.IDs, core.ExternalID{Provider: k, ID: s})
				case "tmdb":
					if t == core.Movie {
						s = "movie:" + s
					} else {
						s = "tv:" + s
					}
					it.IDs = append(it.IDs, core.ExternalID{Provider: "tmdb", ID: s})
				}
			}
			if r.UserRating > 0 {
				v := r.UserRating * 10
				it.Score = &v
			}
			if it.Status == core.Completed && len(r.LastWatchedAt) >= 10 {
				it.EndDate = r.LastWatchedAt[:10]
			}
			if len(r.AddedAt) >= 10 {
				it.AddedAt = r.AddedAt[:10]
			}
			out = append(out, it)
		}
		logf(job, "Simkl %s: %d", group, len(rows))
	}
	return out, nil
}

// watchItem reads a loosely shaped watchlist row (MDBList, Plex).
type watchItem struct {
	Title       string         `json:"title"`
	Year        int            `json:"year"`
	ReleaseYear int            `json:"release_year"`
	Type        string         `json:"mediatype"`
	IDs         map[string]any `json:"ids"`
	IMDB        string         `json:"imdb_id"`
	TMDB        any            `json:"tmdb_id"`
	TVDB        any            `json:"tvdb_id"`
}

func (w watchItem) item(t core.MediaType) imports.Item {
	it := imports.Item{Type: t, Title: w.Title, Year: max(w.Year, w.ReleaseYear), Status: core.Planned}
	add := func(p string, v any) {
		if v == nil {
			return
		}
		s := fmt.Sprint(v)
		if f, ok := v.(float64); ok {
			s = strconv.Itoa(int(f))
		}
		if s == "" || s == "0" || s == "<nil>" {
			return
		}
		if p == "tmdb" {
			if t == core.Movie {
				s = "movie:" + s
			} else {
				s = "tv:" + s
			}
		}
		it.IDs = append(it.IDs, core.ExternalID{Provider: p, ID: s})
	}
	add("imdb", w.IMDB)
	add("tmdb", w.TMDB)
	add("tvdb", w.TVDB)
	for k, v := range w.IDs {
		if k == "imdb" || k == "tmdb" || k == "tvdb" {
			add(k, v)
		}
	}
	return it
}

// MDBListPull reads your MDBList watchlist into Planned.
func MDBListPull(ctx context.Context, apiKey string, job *core.Job) ([]imports.Item, error) {
	if apiKey == "" {
		return nil, errors.New("add your MDBList API key (mdblist.com/preferences)")
	}
	data, err := meta.Do(ctx, "GET", "https://api.mdblist.com/watchlist/items?apikey="+url.QueryEscape(apiKey), nil, nil)
	if err != nil {
		return nil, fmt.Errorf("mdblist: %w", err)
	}
	var groups map[string]json.RawMessage
	if err := json.Unmarshal(data, &groups); err != nil {
		return nil, fmt.Errorf("mdblist: %w", err)
	}
	var out []imports.Item
	for key, raw := range groups {
		t := core.Movie
		if strings.HasPrefix(key, "show") {
			t = core.TV
		} else if !strings.HasPrefix(key, "movie") {
			continue
		}
		var rows []watchItem
		if json.Unmarshal(raw, &rows) != nil {
			continue
		}
		for _, r := range rows {
			if r.Title != "" {
				out = append(out, r.item(t))
			}
		}
		logf(job, "MDBList watchlist %s: %d", key, len(rows))
	}
	return out, nil
}

// PlexWatchlistPull reads your Plex watchlist (plex.tv account token) into
// Planned, and hands new titles to Radarr / Sonarr when the admin set them up.
func PlexWatchlistPull(ctx context.Context, token string, setting func(string) string, job *core.Job) ([]imports.Item, error) {
	if token == "" {
		return nil, errors.New("needs your Plex token")
	}
	var res struct {
		MediaContainer struct {
			Metadata []struct {
				Title string `json:"title"`
				Type  string `json:"type"`
				Year  int    `json:"year"`
				// see PlexPull: "guid" (text) and "Guid" (a list) are two fields
				PlexID string `json:"guid"`
				Guid   []struct {
					ID string `json:"id"`
				} `json:"Guid"`
			} `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	h := map[string]string{"Accept": "application/json", "X-Plex-Token": token, "X-Plex-Client-Identifier": "gotracker", "X-Plex-Product": "GoTracker"}
	for start := 0; start < 5000; start += 100 {
		var page = res
		page.MediaContainer.Metadata = nil
		u := fmt.Sprintf("https://discover.provider.plex.tv/library/sections/watchlist/all?includeGuids=1&X-Plex-Container-Start=%d&X-Plex-Container-Size=100", start)
		if err := meta.GetJSON(ctx, u, &page, h); err != nil {
			return nil, fmt.Errorf("plex watchlist: %w", err)
		}
		res.MediaContainer.Metadata = append(res.MediaContainer.Metadata, page.MediaContainer.Metadata...)
		if len(page.MediaContainer.Metadata) < 100 {
			break
		}
	}
	var out []imports.Item
	for _, m := range res.MediaContainer.Metadata {
		t := core.Movie
		if m.Type == "show" {
			t = core.TV
		} else if m.Type != "movie" {
			continue
		}
		w := watchItem{Title: m.Title, Year: m.Year}
		for _, g := range m.Guid {
			p, v, ok := strings.Cut(g.ID, "://")
			if !ok {
				continue
			}
			switch p {
			case "imdb":
				w.IMDB = v
			case "tmdb":
				w.TMDB = v
			case "tvdb":
				w.TVDB = v
			}
		}
		out = append(out, w.item(t))
	}
	logf(job, "Plex watchlist: %d titles", len(out))
	if setting != nil {
		sendToArr(ctx, out, setting, job)
	}
	return out, nil
}

// ---------- Radarr / Sonarr ----------

func arrGet(ctx context.Context, base, key, path string, v any) error {
	return meta.GetJSON(ctx, strings.TrimRight(base, "/")+path, v, map[string]string{"X-Api-Key": key})
}

// sameTitle reports whether a Radarr / Sonarr search result is this title: a
// title without an id is only searched by name, and the first hit may be
// something else.
func sameTitle(obj map[string]any, it imports.Item) bool {
	title, _ := obj["title"].(string)
	year, _ := obj["year"].(float64)
	return core.NormTitle(title) == core.NormTitle(it.Title) && (it.Year == 0 || int(year) == it.Year)
}

// sendToArr adds watchlist movies to Radarr and shows to Sonarr (first
// quality profile and root folder, monitored, searching straight away).
func sendToArr(ctx context.Context, items []imports.Item, setting func(string) string, job *core.Job) {
	lctx := meta.AllowLocal(ctx) // Radarr / Sonarr usually live on the home network
	for _, arr := range []struct {
		name, urlKey, keyKey string
		t                    core.MediaType
		lookup, add          string
	}{
		{"Radarr", "radarr_url", "radarr_api_key", core.Movie, "/api/v3/movie/lookup?term=", "/api/v3/movie"},
		{"Sonarr", "sonarr_url", "sonarr_api_key", core.TV, "/api/v3/series/lookup?term=", "/api/v3/series"},
	} {
		base, key := strings.TrimRight(setting(arr.urlKey), "/"), setting(arr.keyKey)
		if base == "" || key == "" {
			continue
		}
		var profiles []struct {
			ID int `json:"id"`
		}
		var roots []struct {
			Path string `json:"path"`
		}
		if err := arrGet(lctx, base, key, "/api/v3/qualityprofile", &profiles); err != nil || len(profiles) == 0 {
			logf(job, "%s: can't read quality profiles (%v)", arr.name, err)
			continue
		}
		if err := arrGet(lctx, base, key, "/api/v3/rootfolder", &roots); err != nil || len(roots) == 0 {
			logf(job, "%s: can't read root folders (%v)", arr.name, err)
			continue
		}
		added := 0
		for _, it := range items {
			if it.Type != arr.t {
				continue
			}
			term := ""
			for _, id := range it.IDs {
				switch {
				case arr.t == core.Movie && id.Provider == "tmdb":
					term = "tmdb:" + strings.TrimPrefix(id.ID, "movie:")
				case arr.t == core.Movie && id.Provider == "imdb" && term == "":
					term = "imdb:" + id.ID
				case arr.t == core.TV && id.Provider == "tvdb":
					term = "tvdb:" + id.ID
				}
			}
			if term == "" {
				term = it.Title
			}
			var found []map[string]any
			if err := arrGet(lctx, base, key, arr.lookup+url.QueryEscape(term), &found); err != nil || len(found) == 0 {
				continue
			}
			obj := found[0]
			if term == it.Title && !sameTitle(obj, it) {
				logf(job, "%s: skipped %s (no id, and the search found another title)", arr.name, it.Title)
				continue
			}
			if id, _ := obj["id"].(float64); id > 0 {
				continue // already there
			}
			obj["qualityProfileId"], obj["rootFolderPath"], obj["monitored"] = profiles[0].ID, roots[0].Path, true
			if arr.t == core.Movie {
				obj["addOptions"] = map[string]any{"searchForMovie": true}
			} else {
				obj["seasonFolder"] = true
				obj["languageProfileId"] = 1 // Sonarr v3 needs one; v4 ignores it
				obj["addOptions"] = map[string]any{"searchForMissingEpisodes": true}
			}
			if err := meta.PostJSON(lctx, base+arr.add, obj, nil, map[string]string{"X-Api-Key": key, "Content-Type": "application/json"}); err != nil {
				logf(job, "%s: couldn't add %s: %v", arr.name, it.Title, err)
				continue
			}
			added++
		}
		logf(job, "%s: added %d from the Plex watchlist", arr.name, added)
	}
}
