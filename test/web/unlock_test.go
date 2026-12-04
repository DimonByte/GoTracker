package web_test

import (
	"errors"
	. "gotracker/internal/web"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestUnlockServer(t *testing.T) {
	unlocked := false
	h := UnlockServer("/data", func(p string) error {
		if p != "right passphrase" {
			return errors.New("wrong passphrase")
		}
		unlocked = true
		return nil
	})
	sw := &SwapHandler{}
	sw.Set(h)
	post := func(pass string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/", strings.NewReader(url.Values{"passphrase": {pass}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		sw.ServeHTTP(rec, req)
		return rec
	}
	// every path shows the unlock page while locked
	rec := httptest.NewRecorder()
	sw.ServeHTTP(rec, httptest.NewRequest("GET", "/library/anime", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "database is encrypted") {
		t.Fatalf("locked page: %d", rec.Code)
	}
	if rec := post("nope"); !strings.Contains(rec.Body.String(), "wrong passphrase") || unlocked {
		t.Fatal("wrong passphrase not reported")
	}
	if rec := post("right passphrase"); rec.Code != http.StatusSeeOther || !unlocked {
		t.Fatalf("unlock: %d", rec.Code)
	}
	sw.Set(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("app")) }))
	rec = httptest.NewRecorder()
	sw.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Body.String() != "app" {
		t.Fatal("swap to the app failed")
	}
}
