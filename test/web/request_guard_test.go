package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// Behind a proxy on the same computer every visitor comes from 127.0.0.1:
// none of them may start programs here.
func TestOpenExternallyRefusedThroughProxy(t *testing.T) {
	c, st, u := newClient(t)
	file := filepath.Join(t.TempDir(), "film.mkv")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// a "player" that doesn't exist: a request let through gets a 400, and nothing starts
	set := u.Settings
	set.PlayerApp = filepath.Join(t.TempDir(), "no-such-player.exe")
	if err := st.SaveUserSettings(u.ID, set); err != nil {
		t.Fatal(err)
	}
	m := &core.Media{Type: core.Movie, Title: "Proxy Test"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, LocalPath: file}
	_ = st.UpdateEntry(e)
	post := func(host, header string) int {
		req := httptest.NewRequest("POST", "/entry/"+itoa(e.ID)+"/open", strings.NewReader(url.Values{"csrf": {c.csrf}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr, req.Host = "127.0.0.1:5000", host
		if header != "" {
			req.Header.Set(header, "203.0.113.9")
		}
		req.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
		w := httptest.NewRecorder()
		c.srv.ServeHTTP(w, req)
		return w.Code
	}
	if got := post("localhost:8080", ""); got != 400 {
		t.Errorf("at the computer itself: %d, want 400 (the player isn't there)", got)
	}
	if got := post("localhost:8080", "X-Forwarded-For"); got != 403 {
		t.Errorf("through a proxy: %d, want 403", got)
	}
	if got := post("tracker.example.com", ""); got != 403 {
		t.Errorf("through a proxy that adds no header: %d, want 403", got)
	}
}

// The sign-in page takes no big uploads from strangers.
func TestSignedOutBodyLimit(t *testing.T) {
	c, _, _ := newClient(t)
	body := strings.NewReader("username=rounder&password=password123&x=" + strings.Repeat("a", 2<<20))
	req := httptest.NewRequest("POST", "/login", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.srv.ServeHTTP(httptest.NewRecorder(), req)
	if body.Len() == 0 {
		t.Fatal("the whole 2 MB body was read")
	}
}

// Every inline script carries the page's own nonce, and no template goes back
// to onclick="…" (the browser would ignore it).
func TestInlineScriptsCarryNonce(t *testing.T) {
	c, _, _ := newClient(t)
	seen := map[string]bool{}
	for _, path := range []string{"/", "/tv", "/settings", "/admin", "/rank", "/export/print", "/seasonal"} {
		w := c.do("GET", path, nil)
		csp := w.Header().Get("Content-Security-Policy")
		m := regexp.MustCompile(`script-src 'self' 'nonce-([\w-]+)';`).FindStringSubmatch(csp)
		if m == nil {
			t.Fatalf("%s: no nonce in %q", path, csp)
		}
		if seen[m[1]] {
			t.Errorf("%s: the nonce was used before", path)
		}
		seen[m[1]] = true
		for _, tag := range regexp.MustCompile(`<script[^>]*>`).FindAllString(w.Body.String(), -1) {
			if !strings.Contains(tag, "src=") && !strings.Contains(tag, "application/json") && !strings.Contains(tag, `nonce="`+m[1]+`"`) {
				t.Errorf("%s: %s would be blocked", path, tag)
			}
		}
	}
	files, _ := filepath.Glob("../../internal/web/templates/*.html")
	if len(files) == 0 {
		t.Fatal("no templates found")
	}
	inline := regexp.MustCompile(`\son(click|change|submit|input|load|error|key\w+|focus|blur|mouse\w+)\s*=\s*["']`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := inline.Find(b); m != nil {
			t.Errorf("%s: inline handler %s", filepath.Base(f), m)
		}
	}
}
