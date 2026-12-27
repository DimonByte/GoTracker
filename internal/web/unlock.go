package web

import (
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"
)

// UnlockServer is what GoTracker serves while an encrypted database is still locked:
// a single passphrase page. unlock is called with the passphrase; when it succeeds
// the caller swaps in the full server.
func UnlockServer(dataDir string, unlock func(pass string) error) http.Handler {
	m := http.NewServeMux()
	static, _ := fs.Sub(staticFS, "static")
	m.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(static))))
	var mu sync.Mutex
	fails := 0
	var lockedUntil time.Time
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		guardBody(w, r, bodySmall)
		secHeaders(w)
		msg := ""
		if r.Method == http.MethodPost {
			mu.Lock()
			wait := time.Until(lockedUntil)
			mu.Unlock()
			if wait > 0 {
				msg = "Too many wrong attempts — wait a few seconds and try again."
			} else if err := unlock(r.FormValue("passphrase")); err != nil {
				mu.Lock()
				fails++
				if fails >= 5 {
					lockedUntil = time.Now().Add(time.Duration(fails) * 2 * time.Second)
				}
				mu.Unlock()
				msg = err.Error()
			} else {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = unlockTpl.Execute(w, map[string]string{"Msg": msg, "Dir": dataDir, "Version": Version})
	})
	return m
}

func secHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:")
}

var unlockTpl = template.Must(template.New("unlock").Funcs(template.FuncMap{"lower": strings.ToLower}).Parse(`<!doctype html>
<html lang="en" data-theme="midnight"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Unlock · GoTracker</title><link rel="stylesheet" href="/static/app.css"><link rel="icon" href="/static/icon.svg"></head>
<body class="bare"><main class="auth-wrap"><div class="auth-card stack">
  <div class="brand big"><img src="/static/logo.svg" alt="" class="brand-logo"><span>GoTracker</span></div>
  <h2>The database is encrypted</h2>
  <p class="muted">Enter the database passphrase to unlock your library. It stays in memory only while GoTracker runs.</p>
  {{with .Msg}}<div class="flash err">{{.}}</div>{{end}}
  <form method="post" class="stack">
    <label>Database passphrase<input type="password" name="passphrase" autofocus required autocomplete="current-password"></label>
    <button class="btn primary">Unlock</button>
  </form>
  <p class="muted small">Data folder: <code>{{.Dir}}</code><br>Tip: to unlock automatically (e.g. as a service), set the <code>GOTRACKER_DB_PASSPHRASE</code> environment variable.</p>
  <p class="muted small">GoTracker {{.Version}}</p>
</div></main></body></html>`))

// SwapHandler lets main switch from the unlock page to the full app without
// re-binding the port.
type SwapHandler struct {
	mu sync.RWMutex
	h  http.Handler
}

// Set replaces the active handler.
func (s *SwapHandler) Set(h http.Handler) {
	s.mu.Lock()
	s.h = h
	s.mu.Unlock()
}

func (s *SwapHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	h := s.h
	s.mu.RUnlock()
	h.ServeHTTP(w, r)
}
