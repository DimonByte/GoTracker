package web_test

import (
	"gotracker/internal/core"
	. "gotracker/internal/web"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type tclient struct {
	t    *testing.T
	srv  http.Handler
	tok  string
	csrf string
}

func (c *tclient) do(method, path string, form url.Values) *httptest.ResponseRecorder {
	var req *http.Request
	if form != nil {
		form.Set("csrf", c.csrf)
		req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
	w := httptest.NewRecorder()
	c.srv.ServeHTTP(w, req)
	return w
}

func newClient(t *testing.T) (*tclient, *core.Store, *core.User) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("rounder", "password123", true)
	tok, _ := st.CreateSession(u.ID, "test")
	c := &tclient{t: t, srv: srv, tok: tok}
	m := regexp.MustCompile(`data-csrf="([^"]+)"`).FindStringSubmatch(c.do("GET", "/", nil).Body.String())
	if m == nil {
		t.Fatal("no CSRF token")
	}
	c.csrf = m[1]
	return c, st, u
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
