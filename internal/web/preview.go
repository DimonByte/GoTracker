package web

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Online search preview: look at a title from a metadata site before adding
// it. Nothing is saved; adding it afterwards reuses what was fetched.

type previewItem struct {
	at time.Time
	m  *core.Media
}

var (
	previewMu    sync.Mutex
	previewCache = map[string]previewItem{}
)

func previewKey(provider, id string) string { return provider + "|" + id }

// previewGet returns a recently previewed title (a copy), or nil.
func previewGet(provider, id string) *core.Media {
	previewMu.Lock()
	defer previewMu.Unlock()
	it, ok := previewCache[previewKey(provider, id)]
	if !ok || time.Since(it.at) > 30*time.Minute {
		return nil
	}
	c := *it.m
	return &c
}

func previewPut(provider, id string, m *core.Media) {
	previewMu.Lock()
	defer previewMu.Unlock()
	if len(previewCache) > 200 {
		previewCache = map[string]previewItem{}
	}
	c := *m
	previewCache[previewKey(provider, id)] = previewItem{time.Now(), &c}
}

// previewPage: GET /preview?provider=&id=&type= — the title's details, not added.
func (s *Server) previewPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	provider, id := q.Get("provider"), q.Get("id")
	t := core.MediaType(q.Get("type"))
	if provider == "" || id == "" || !t.Valid() {
		http.NotFound(w, r)
		return
	}
	// already tracked: go straight to the entry
	if m, err := s.Store.FindMediaByExternal(providerIDKey(provider), id); err == nil {
		if e, err := s.entryOf(u, m.ID); err == nil {
			redirect(w, r, fmt.Sprintf("/entry/%d", e.ID))
			return
		}
	}
	if m, err := s.Store.FindMediaByExternal(providerIDKey(provider), id); err == nil && u.Limits.Hides(m) {
		redirectMsg(w, r, "/", "", sentence(errTooOld))
		return
	}
	m := previewGet(provider, id)
	name := provider
	if pr := s.Reg.Get(provider); pr != nil {
		name = pr.Name()
	}
	if s.slowFirst(w, r, "Preview", string(t), "eye", "Loading the details from "+name+"…", m != nil || incognito(r)) {
		return
	}
	errMsg := ""
	if m == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		fm, err := s.Reg.Fetch(ctx, provider, id, t)
		cancel()
		if err != nil {
			errMsg = "Could not load this title: " + err.Error()
		} else {
			m = fm
			if !incognito(r) {
				previewPut(provider, id, m)
			}
		}
	}
	if u.Limits.Hides(m) {
		m, errMsg = nil, sentence(errTooOld)
	}
	data := map[string]any{"Media": m, "Provider": provider, "ID": id, "Err": errMsg}
	if pr := s.Reg.Get(provider); pr != nil {
		data["ProviderName"] = pr.Name()
	}
	if m != nil && m.Extra != nil {
		if v := meta.YouTubeEmbed(m.Extra["trailer"]); v != "" {
			data["Trailer"] = template.URL(v) // #nosec G203 -- built from a checked 11-character YouTube id
		}
	}
	title := "Preview"
	if m != nil {
		title = m.Title
	}
	p := s.pageNamed(r, title, string(t), data)
	p.Type = t
	s.render(w, "preview", p)
}
