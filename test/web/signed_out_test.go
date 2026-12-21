package web_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Signed out, nothing of the library can be opened by typing its address:
// pictures, videos, strips, exports, sounds and the API all need a sign-in.
func TestSignedOutGetsNothing(t *testing.T) {
	c, _, _ := newClient(t)
	for _, u := range []string{"/img/covers/1/c.jpg", "/img/backdrops/83/b.jpg", "/media/1/0", "/media/1/0/strips", "/media/1/0/strips/1",
		"/media/1/0/thumb?frame=1", "/cache?u=x", "/export/json", "/sounds/tv-back", "/play/1/intro?f=0", "/entry/1", "/library/anime",
		"/settings/intros.json", "/schedule", "/api/v1/entries"} {
		w := httptest.NewRecorder()
		c.srv.ServeHTTP(w, httptest.NewRequest("GET", u, nil))
		if w.Code == http.StatusOK {
			t.Errorf("%s: open without signing in", u)
		}
	}
}
