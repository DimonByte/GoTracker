package jikan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// serve answers every request with status and body, counting the calls.
func serve(t *testing.T, status int, body string) (*httptest.Server, *int32) {
	var n int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s, &n
}

func withSources(t *testing.T, a, b string) {
	old := sources
	sources = []struct{ base, name string }{{a, "Jikan"}, {b, "Tenrai"}}
	restUntil.Store(0)
	t.Cleanup(func() { sources = old; restUntil.Store(0) })
}

const frieren = `{"data":{"mal_id":52991,"url":"https://myanimelist.net/anime/52991","title":"Sousou no Frieren","title_english":"Frieren","episodes":28}}`

// Jikan failing (a server error) sends the request to Tenrai, and the
// fields say where the data came from.
func TestFallsBackToTenrai(t *testing.T) {
	j, jn := serve(t, 500, `{"status":500}`)
	tr, tn := serve(t, 200, frieren)
	withSources(t, j.URL, tr.URL)
	m, err := Jikan{}.Get(meta.AllowLocal(context.Background()), "52991", core.Anime)
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "Frieren" || m.TotalUnits != 28 {
		t.Fatalf("got %q with %d episodes", m.Title, m.TotalUnits)
	}
	if got := m.Sources["title"].Provider; got != "MyAnimeList (Tenrai)" {
		t.Fatalf("source %q, want MyAnimeList (Tenrai)", got)
	}
	if atomic.LoadInt32(jn) == 0 || atomic.LoadInt32(tn) != 1 {
		t.Fatalf("calls: jikan %d, tenrai %d", *jn, *tn)
	}
}

// A "not found" from Jikan is an answer, not an outage: Tenrai isn't asked.
func TestNotFoundIsNotRetried(t *testing.T) {
	j, _ := serve(t, 404, `{"status":404}`)
	tr, tn := serve(t, 200, frieren)
	withSources(t, j.URL, tr.URL)
	if _, err := (Jikan{}).Get(meta.AllowLocal(context.Background()), "1", core.Anime); err == nil {
		t.Fatal("want the 404")
	}
	if atomic.LoadInt32(tn) != 0 {
		t.Fatalf("Tenrai was asked %d times after a 404", *tn)
	}
}

// Jikan hanging counts as down: Tenrai is asked, and Jikan is left alone for a while.
func TestHangingJikanIsSkipped(t *testing.T) {
	var jn int32
	stop := make(chan bool)
	j := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&jn, 1)
		select {
		case <-stop:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(stop); j.Close() })
	tr, tn := serve(t, 200, frieren)
	withSources(t, j.URL, tr.URL)
	old := firstWait
	firstWait = 300 * time.Millisecond
	t.Cleanup(func() { firstWait = old })
	for range 2 {
		if m, err := (Jikan{}).Get(meta.AllowLocal(context.Background()), "52991", core.Anime); err != nil || m.Title != "Frieren" {
			t.Fatalf("%v, %v", m, err)
		}
	}
	if atomic.LoadInt32(&jn) != 1 || atomic.LoadInt32(tn) != 2 {
		t.Fatalf("calls: jikan %d, tenrai %d", jn, *tn)
	}
}
