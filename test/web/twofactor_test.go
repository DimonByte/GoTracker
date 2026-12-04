package web_test

import (
	"compress/gzip"
	. "gotracker/internal/web"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
)

func TestTwoFactorLoginAndGzip(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("carol", "password123", true)
	secret, _ := st.StartTOTP(u.ID)
	if _, err := st.ConfirmTOTP(u.ID, core.TOTPCode(secret, time.Now().Add(-30*time.Second))); err != nil {
		t.Fatal(err)
	}

	do := func(method, path string, form url.Values, cookies []*http.Cookie) *httptest.ResponseRecorder {
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req := httptest.NewRequest(method, path, body)
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	// password alone must not create a session
	rec := do("POST", "/login", url.Values{"username": {"carol"}, "password": {"password123"}, "next": {"/"}}, nil)
	if loc := rec.Header().Get("Location"); loc != "/login/2fa" {
		t.Fatalf("after password: redirect to %q", loc)
	}
	var pend *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == CookieName && c.Value != "" {
			t.Fatal("session issued before the second factor")
		}
		if c.Name == TwoFACookie {
			pend = c
		}
	}
	if pend == nil {
		t.Fatal("no pending 2FA cookie")
	}
	if rec := do("GET", "/login/2fa", nil, []*http.Cookie{pend}); rec.Code != 200 {
		t.Fatalf("2fa page: %d", rec.Code)
	}
	// wrong code
	rec = do("POST", "/login/2fa", url.Values{"code": {"000000"}}, []*http.Cookie{pend})
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/login/2fa") {
		t.Fatalf("wrong code redirected to %q", loc)
	}
	// right code
	rec = do("POST", "/login/2fa", url.Values{"code": {core.TOTPCode(secret, time.Now())}}, []*http.Cookie{pend})
	var sess *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == CookieName && c.Value != "" {
			sess = c
		}
	}
	if sess == nil {
		t.Fatalf("no session after a correct code (status %d, location %q)", rec.Code, rec.Header().Get("Location"))
	}
	// the pending token is single use
	if rec := do("POST", "/login/2fa", url.Values{"code": {core.TOTPCode(secret, time.Now())}}, []*http.Cookie{pend}); rec.Header().Get("Location") != "/login" &&
		!strings.HasPrefix(rec.Header().Get("Location"), "/login?") {
		t.Fatalf("pending token reused: %q", rec.Header().Get("Location"))
	}

	// gzip: pages are compressed when the browser asks for it
	req := httptest.NewRequest("GET", "/settings", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.AddCookie(sess)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("settings page not compressed (%d)", w.Code)
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(zr)
	if !strings.Contains(string(html), "Two-factor login") {
		t.Fatal("decompressed page is missing content")
	}
}
