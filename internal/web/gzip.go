package web

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"
)

// Response compression for pages, CSS, JS and JSON. Images, media files, ranges and
// downloads are left alone (already compressed, or need byte ranges).

var gzPool = sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed); return w }}

type gzipResponse struct {
	http.ResponseWriter
	gz      *gzip.Writer
	decided bool
	use     bool
}

func gzipWriter(w http.ResponseWriter, r *http.Request) (*gzipResponse, bool) {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" || r.Method == http.MethodHead {
		return nil, false
	}
	p := r.URL.Path
	if strings.HasPrefix(p, "/media/") || strings.HasPrefix(p, "/party/") || strings.HasPrefix(p, "/img/") || p == "/cache" || strings.HasPrefix(p, "/export/") || strings.Contains(p, "/download") ||
		strings.HasPrefix(p, "/admin/db/") || strings.HasPrefix(p, "/play/") && strings.Contains(p, "/zip/") {
		return nil, false
	}
	return &gzipResponse{ResponseWriter: w}, true
}

// compressible decides once, on the first write, from the content type.
func (g *gzipResponse) decide() {
	if g.decided {
		return
	}
	g.decided = true
	h := g.Header()
	if h.Get("Content-Encoding") != "" || h.Get("Content-Range") != "" {
		return
	}
	ct := h.Get("Content-Type")
	if ct == "" {
		return
	}
	for _, t := range []string{"text/", "application/json", "application/javascript", "image/svg+xml"} {
		if strings.HasPrefix(ct, t) {
			g.use = true
			break
		}
	}
	if g.use {
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		gz := gzPool.Get().(*gzip.Writer)
		gz.Reset(g.ResponseWriter)
		g.gz = gz
	}
}

func (g *gzipResponse) WriteHeader(code int) {
	if code != http.StatusNoContent && code != http.StatusNotModified && code >= 200 {
		g.decide()
	} else {
		g.decided = true
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponse) Write(b []byte) (int, error) {
	if !g.decided {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.decide()
	}
	if g.gz != nil {
		return g.gz.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

// Flush keeps streaming pages (job logs, the restart page) working.
func (g *gzipResponse) Flush() {
	if g.gz != nil {
		_ = g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponse) Close() {
	if g.gz != nil {
		_ = g.gz.Close()
		gzPool.Put(g.gz)
		g.gz = nil
	}
}

// Unwrap lets http.ResponseController reach the real writer.
func (g *gzipResponse) Unwrap() http.ResponseWriter { return g.ResponseWriter }
