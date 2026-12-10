package web

import (
	"net"
	"net/http"
	"sync"
	"time"

	"gotracker/internal/meta"
)

// Install as an app (PWA): a manifest and a small service worker. The worker
// keeps only the program's own files (scripts, styles, icons, sounds) for
// offline starts; your pages and data are never stored by it.

const manifestJSON = `{
  "name": "GoTracker",
  "short_name": "GoTracker",
  "description": "Your media and inventory tracker",
  "start_url": "/",
  "scope": "/",
  "display": "standalone",
  "background_color": "#0c1224",
  "theme_color": "#0c1224",
  "icons": [{"src": "/static/icon.svg", "sizes": "any", "type": "image/svg+xml", "purpose": "any maskable"}]
}`

const serviceWorkerJS = `// GoTracker's service worker: the program's own files, for offline starts.
const CACHE = "gt-static-v1";
self.addEventListener("install", (e) => { self.skipWaiting(); });
self.addEventListener("activate", (e) => {
  e.waitUntil(caches.keys().then((ks) => Promise.all(ks.filter((k) => k !== CACHE).map((k) => caches.delete(k)))).then(() => self.clients.claim()));
});
self.addEventListener("fetch", (e) => {
  const u = new URL(e.request.url);
  if (e.request.method !== "GET" || u.origin !== location.origin) return;
  if (u.pathname.startsWith("/static/") || u.pathname.startsWith("/sounds/")) {
    // the network first (so updates show), the saved copy when it can't be reached
    e.respondWith(fetch(e.request).then((r) => {
      if (r.ok) { const c = r.clone(); caches.open(CACHE).then((cache) => cache.put(e.request, c)); }
      return r;
    }).catch(() => caches.match(e.request)));
    return;
  }
  if (e.request.mode === "navigate") {
    e.respondWith(fetch(e.request).catch(() => new Response(
      '<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>GoTracker</title>' +
      '<body style="font:16px system-ui;background:#0c1224;color:#e8ecf6;display:grid;place-items:center;height:100vh;margin:0;text-align:center">' +
      '<div><h1>GoTracker can\'t be reached</h1><p>The computer running it may be off, asleep or on another network.</p><button onclick="location.reload()">Try again</button></div>',
      { headers: { "Content-Type": "text/html; charset=utf-8" } })));
  }
});
`

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = w.Write([]byte(manifestJSON))
}

func (s *Server) serviceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/")
	_, _ = w.Write([]byte(serviceWorkerJS))
}

// ---------- who's connected (for the network menu) ----------

var clientSeen = struct {
	sync.Mutex
	at map[string]time.Time
}{at: map[string]time.Time{}}

// noteClient remembers the device a request came from (by address).
func noteClient(r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	clientSeen.Lock()
	clientSeen.at[host] = time.Now()
	if len(clientSeen.at) > 512 {
		for k, t := range clientSeen.at {
			if time.Since(t) > 10*time.Minute {
				delete(clientSeen.at, k)
			}
		}
	}
	clientSeen.Unlock()
}

// activeClients: devices seen in the last five minutes, and how many of them
// are other devices (not this computer).
func activeClients() (all, remote int) {
	clientSeen.Lock()
	defer clientSeen.Unlock()
	for h, t := range clientSeen.at {
		if time.Since(t) > 5*time.Minute {
			continue
		}
		all++
		if ip := net.ParseIP(h); ip == nil || !ip.IsLoopback() {
			remote++
		}
	}
	return
}

// hosting: the server listens on more than this computer.
func hosting() bool {
	host, _, err := net.SplitHostPort(ListenAddr)
	if err != nil {
		return false
	}
	if host == "" {
		return true
	}
	ip := net.ParseIP(host)
	return host != "localhost" && (ip == nil || !ip.IsLoopback())
}

// netStatus: GET /net/status — for the network menu in the top bar.
func (s *Server) netStatus(w http.ResponseWriter, r *http.Request) {
	all, remote := activeClients()
	mode := "local"
	switch {
	case meta.Offline():
		mode = "offline"
	case hosting():
		mode = "hosting"
	}
	writeJSON(w, 200, map[string]any{"mode": mode, "devices": all, "others": remote, "hosting": hosting(), "address": ListenAddr})
}
