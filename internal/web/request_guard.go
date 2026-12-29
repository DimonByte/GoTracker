package web

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Checks made on every request before a handler sees it: whether it comes
// from this computer, how big and how slow its body may be, and the one-time
// value that lets the page's own inline scripts run.

// ---------- requests from this computer ----------

// proxyHeaders are added by reverse proxies and tunnels. One of them on a
// request means it was passed on, whatever address it arrives from.
var proxyHeaders = []string{"Forwarded", "Via", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto",
	"X-Forwarded-Server", "X-Real-Ip", "Cf-Connecting-Ip", "True-Client-Ip", "Tailscale-User-Login"}

// isLocalRequest: the browser runs on the computer GoTracker runs on. This
// guards starting programs, so the address alone isn't enough: behind a proxy
// on the same computer every visitor arrives from 127.0.0.1. The request must
// also carry no proxy header, and be addressed to localhost (a proxy that adds
// no headers still passes on the public name; so does a DNS-rebinding page).
func isLocalRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return false
	}
	for _, h := range proxyHeaders {
		if len(r.Header.Values(h)) > 0 {
			return false
		}
	}
	return loopbackHost(r.Host)
}

// loopbackHost: a Host header that names this computer itself.
func loopbackHost(hostport string) bool {
	h := hostport
	if name, _, err := net.SplitHostPort(hostport); err == nil {
		h = name
	}
	h = strings.ToLower(strings.TrimSuffix(strings.Trim(h, "[]"), "."))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// ---------- request bodies ----------

const (
	bodySmall   = 1 << 20   // the pages anyone can post to without signing in
	bodyDefault = 16 << 20  // ordinary forms
	bodyImages  = 64 << 20  // forms with a picture or two (25 MB each)
	bodyShots   = 256 << 20 // many screenshots at once
	bodyFiles   = 512 << 20 // import files and database backups
)

// bodyLimit is the most a request to path may send.
func bodyLimit(path string) int64 {
	switch path {
	case "/login", "/login/2fa", "/setup", "/register", "/logout":
		return bodySmall
	case "/import/file", "/admin/db/restore":
		return bodyFiles
	case "/shots":
		return bodyShots
	case "/compare/file", "/manual", "/people/edit", "/profile", "/settings/homebg":
		return bodyImages
	}
	if strings.HasPrefix(path, "/entry/") &&
		(strings.HasSuffix(path, "/upload") || strings.HasSuffix(path, "/edit") || strings.HasSuffix(path, "/inventory")) {
		return bodyImages
	}
	return bodyDefault
}

// How slowly a body may arrive: never silent for longer than bodyStall, and
// bodyGrace in total plus a second for every bodyMinRate bytes received.
var (
	bodyStall         = 30 * time.Second
	bodyGrace         = time.Minute
	bodyMinRate int64 = 4 << 10
)

var errSlowBody = errors.New("the upload was too slow")

// guardBody limits the size of a request's body and how long it may take.
// http.Server.ReadTimeout isn't used for this: it also runs while the answer
// is being sent, and would cut off a film after a few minutes.
func guardBody(w http.ResponseWriter, r *http.Request, limit int64) {
	if r.Body == nil || r.Body == http.NoBody {
		return
	}
	b := &slowBody{ReadCloser: r.Body, rc: http.NewResponseController(w)}
	_ = b.rc.SetReadDeadline(time.Now().Add(bodyStall)) // also for a body no handler reads
	r.Body = http.MaxBytesReader(w, b, limit)
}

type slowBody struct {
	io.ReadCloser
	rc    *http.ResponseController
	n     int64
	spent time.Duration // waiting for data (not the handler's own work)
}

func (b *slowBody) Read(p []byte) (int, error) {
	left := bodyGrace + time.Duration(b.n/bodyMinRate)*time.Second - b.spent
	if left <= 0 {
		return 0, errSlowBody
	}
	start := time.Now()
	_ = b.rc.SetReadDeadline(start.Add(min(left, bodyStall)))
	n, err := b.ReadCloser.Read(p)
	b.spent += time.Since(start)
	b.n += int64(n)
	if err == io.EOF {
		_ = b.rc.SetReadDeadline(time.Time{}) // all here: the answer may take as long as it likes
	}
	return n, err
}

// bodyTooBig: reading the body stopped at its size limit.
func bodyTooBig(r *http.Request) bool {
	if r.Body == nil {
		return false
	}
	var tooBig *http.MaxBytesError
	_, err := r.Body.Read(make([]byte, 1)) // MaxBytesReader repeats its error
	return errors.As(err, &tooBig)
}

// ---------- inline scripts ----------

type nonceKey struct{}

// withNonce gives a request the value its page's inline scripts must carry.
func withNonce(r *http.Request) (*http.Request, string) {
	n := core.RandomToken(16)
	return r.WithContext(context.WithValue(r.Context(), nonceKey{}, n)), n
}

func nonceOf(r *http.Request) string {
	n, _ := r.Context().Value(nonceKey{}).(string)
	return n
}
