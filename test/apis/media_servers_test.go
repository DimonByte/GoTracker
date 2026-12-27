package apis_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	. "gotracker/internal/apis"
	"gotracker/internal/core"
	"gotracker/internal/meta"
)

func serve(t *testing.T, routes map[string]any) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		best := ""
		for prefix := range routes { // the longest matching path wins
			if strings.HasPrefix(r.URL.Path, prefix) && len(prefix) > len(best) {
				best = prefix
			}
		}
		if best == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(routes[best])
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLocalServersAreRefusedWithoutPermission(t *testing.T) {
	srv := serve(t, map[string]any{"/library/sections": map[string]any{}})
	if _, err := PlexPull(context.Background(), srv.URL, "tok", nil); err == nil {
		t.Fatal("a local address was reached without meta.AllowLocal")
	}
}

func TestPlexPull(t *testing.T) {
	srv := serve(t, map[string]any{
		"/library/sections/1/all": map[string]any{"MediaContainer": map[string]any{"Metadata": []map[string]any{
			{"title": "Arrival", "type": "movie", "year": 2016, "viewCount": 2, "lastViewedAt": 1700000000, "userRating": 9, "guid": "plex://movie/5d776", "Guid": []map[string]string{{"id": "imdb://tt2543164"}}},
			{"title": "Never Played", "type": "movie", "year": 2020},
		}}},
		"/library/sections/2/all": map[string]any{"MediaContainer": map[string]any{"Metadata": []map[string]any{
			{"title": "Dark", "type": "show", "year": 2017, "leafCount": 26, "viewedLeafCount": 10, "guid": "plex://show/5d9c0", "Guid": []map[string]string{{"id": "tvdb://334824"}}},
		}}},
		"/library/sections": map[string]any{"MediaContainer": map[string]any{"Directory": []map[string]string{{"key": "1", "type": "movie", "title": "Films"}, {"key": "2", "type": "show", "title": "TV"}}}},
	})
	items, err := PlexPull(meta.AllowLocal(context.Background()), srv.URL, "tok", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 watched titles, got %d", len(items))
	}
	for _, it := range items {
		switch it.Title {
		case "Arrival":
			if it.Status != core.Completed || it.Repeats != 1 || it.Score == nil || *it.Score != 90 || it.ExtID("imdb") != "tt2543164" {
				t.Fatalf("Arrival: %+v", it)
			}
		case "Dark":
			if it.Type != core.TV || it.Status != core.Current || it.Progress != 10 || it.Total != 26 {
				t.Fatalf("Dark: %+v", it)
			}
		}
	}
}

func TestJellyfinPull(t *testing.T) {
	srv := serve(t, map[string]any{
		"/Users/u2/Items": map[string]any{"Items": []map[string]any{
			{"Name": "Arrival", "Type": "Movie", "ProductionYear": 2016, "ProviderIds": map[string]string{"Tmdb": "329865"}, "UserData": map[string]any{"Played": true, "PlayCount": 1, "LastPlayedDate": "2024-02-03T10:00:00Z"}},
			{"Name": "Dark", "Type": "Series", "RecursiveItemCount": 26, "UserData": map[string]any{"UnplayedItemCount": 20}},
		}},
		"/Users": []map[string]string{{"Id": "u1", "Name": "Admin"}, {"Id": "u2", "Name": "Alice"}},
	})
	items, err := JellyfinPull(meta.AllowLocal(context.Background()), srv.URL+" alice", "key", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].EndDate != "2024-02-03" || items[0].ExtID("tmdb") != "movie:329865" || items[1].Progress != 6 {
		t.Fatalf("%+v", items)
	}
}

func TestKodiPull(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Method string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		res := map[string]any{}
		switch req.Method {
		case "VideoLibrary.GetMovies":
			res["movies"] = []map[string]any{{"title": "Arrival", "year": 2016, "playcount": 1, "lastplayed": "2024-01-01 20:00:00", "uniqueid": map[string]string{"imdb": "tt2543164"}}}
		case "VideoLibrary.GetTVShows":
			res["tvshows"] = []map[string]any{{"title": "Dark", "year": 2017, "episode": 26, "watchedepisodes": 26}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": res})
	}))
	t.Cleanup(srv.Close)
	items, err := KodiPull(meta.AllowLocal(context.Background()), srv.URL, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Status != core.Completed || items[1].Status != core.Completed || items[0].ExtID("imdb") != "tt2543164" {
		t.Fatalf("%+v", items)
	}
}

func TestAudiobookshelfPull(t *testing.T) {
	srv := serve(t, map[string]any{
		"/api/me": map[string]any{"mediaProgress": []map[string]any{{"libraryItemId": "b1", "progress": 0.4, "isFinished": false, "startedAt": 1700000000000}}},
		"/api/libraries/l1/items": map[string]any{"total": 2, "results": []map[string]any{
			{"id": "b1", "media": map[string]any{"duration": 36000, "metadata": map[string]any{"title": "Dune", "authorName": "Frank Herbert", "publishedYear": "1965", "asin": "B002V1OF70"}}},
			{"id": "b2", "media": map[string]any{"metadata": map[string]any{"title": "Unstarted"}}},
		}},
		"/api/libraries": map[string]any{"libraries": []map[string]string{{"id": "l1", "name": "Audiobooks", "mediaType": "book"}, {"id": "p1", "name": "Pods", "mediaType": "podcast"}}},
	})
	items, err := AudiobookshelfPull(meta.AllowLocal(context.Background()), srv.URL, "tok", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Status != core.Current || items[0].Year != 1965 || items[0].Runtime != 600 || items[1].Status != core.Planned || items[0].OwnedFormat != "Audiobook" {
		t.Fatalf("%+v", items)
	}
}

// Plex's watchlist rows carry "guid" (text) and "Guid" (a list) side by side;
// Go's JSON reader matches names in any case, so both must be named.
func TestPlexGuidIsReadBesideItsOwnID(t *testing.T) {
	srv := serve(t, map[string]any{
		"/library/sections/1/all": map[string]any{"MediaContainer": map[string]any{"Metadata": []map[string]any{
			{"title": "Arrival", "type": "movie", "year": 2016, "viewCount": 1, "Guid": []map[string]string{{"id": "tmdb://329865"}}, "guid": "plex://movie/5d776"},
		}}},
		"/library/sections": map[string]any{"MediaContainer": map[string]any{"Directory": []map[string]string{{"key": "1", "type": "movie", "title": "Films"}}}},
	})
	items, err := PlexPull(meta.AllowLocal(context.Background()), srv.URL, "tok", nil)
	if err != nil || len(items) != 1 || items[0].ExtID("tmdb") != "movie:329865" {
		t.Fatalf("%v %+v", err, items)
	}
}

func TestTraktSignInIsRenewed(t *testing.T) {
	srv := serve(t, map[string]any{"/oauth/token": map[string]string{"access_token": "new", "refresh_token": "next"}})
	old := TraktBase
	TraktBase = srv.URL
	t.Cleanup(func() { TraktBase = old })
	tok, next, err := TraktRefresh(meta.AllowLocal(context.Background()), "id", "secret", "r1")
	if err != nil || tok != "new" || next != "next" {
		t.Fatal(tok, next, err)
	}
	if _, _, err := TraktRefresh(context.Background(), "id", "secret", ""); err == nil {
		t.Fatal("no refresh token should ask to sign in again")
	}
	if !SignInExpired(&meta.HTTPError{Status: 401}) || SignInExpired(&meta.HTTPError{Status: 500}) || SignInExpired(nil) {
		t.Fatal("only a 401 means the sign-in ran out")
	}
}
