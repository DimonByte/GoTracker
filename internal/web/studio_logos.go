package web

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	"gotracker/internal/providers/igdb"
	"gotracker/internal/providers/jikan"
	"gotracker/internal/providers/tmdb"
)

// Studio logos: looked up by the studio's exact name, once, in the
// background, from the data providers that are turned on (TMDB for films and
// TV, Jikan for anime studios, IGDB for game companies). A studio nobody has
// a logo for shows its initials, and is asked about again after a month.

type logoWant struct {
	name string
	typ  core.MediaType
	ctx  context.Context // the user's provider choices and keys
}

type logoBook struct {
	mu      sync.Mutex
	once    sync.Once
	known   map[string]core.StudioLogo
	pending map[string]bool
	ch      chan logoWant
}

func (s *Server) logosReady() {
	s.logos.once.Do(func() {
		s.logos.known = s.Store.StudioLogos()
		s.logos.pending = map[string]bool{}
		s.logos.ch = make(chan logoWant, 400)
		go s.logoWorker()
	})
}

// studioLogo is the kept logo of a studio ("" = none, or not looked up yet).
func (s *Server) studioLogo(name string) string {
	s.logosReady()
	s.logos.mu.Lock()
	defer s.logos.mu.Unlock()
	return s.logos.known[core.StudioLogoKey(name)].URL
}

// wantLogo asks for a studio's logo to be looked up if it hasn't been lately.
func (s *Server) wantLogo(r *http.Request, name string, t core.MediaType) {
	if strings.TrimSpace(name) == "" || meta.Offline() || incognito(r) || !meta.LookupOn(r.Context(), "logos") {
		return
	}
	s.logosReady()
	k := core.StudioLogoKey(name)
	s.logos.mu.Lock()
	defer s.logos.mu.Unlock()
	if s.logos.pending[k] {
		return
	}
	if l, ok := s.logos.known[k]; ok {
		at, _ := time.Parse(time.RFC3339, l.CheckedAt)
		if l.URL != "" || time.Since(at) < 30*24*time.Hour {
			return
		}
	}
	select {
	case s.logos.ch <- logoWant{name, t, context.WithoutCancel(r.Context())}:
		s.logos.pending[k] = true
	default: // plenty waiting already; the next visit asks again
	}
}

func (s *Server) logoWorker() {
	for w := range s.logos.ch {
		ctx, cancel := context.WithTimeout(w.ctx, 25*time.Second)
		l, asked, err := s.findLogo(ctx, w.name, w.typ)
		cancel()
		k := core.StudioLogoKey(w.name)
		s.logos.mu.Lock()
		delete(s.logos.pending, k)
		s.logos.mu.Unlock()
		if err != nil {
			debugf("studio logo %q: %v", w.name, err)
		}
		if !asked || err != nil && l.URL == "" {
			continue // nothing answered: try again another time
		}
		l.CheckedAt = core.Now()
		if err := s.Store.SetStudioLogo(w.name, l); err != nil {
			log.Printf("studio logo: %v", err)
			continue
		}
		s.logos.mu.Lock()
		s.logos.known[k] = l
		s.logos.mu.Unlock()
	}
}

// findLogo asks the providers that know this kind of studio, best first.
// asked says whether any of them is turned on.
func (s *Server) findLogo(ctx context.Context, name string, t core.MediaType) (l core.StudioLogo, asked bool, err error) {
	if like := t.Info().Like; like != "" {
		t = like
	}
	type src struct {
		key, name string
		find      func(context.Context, string) (string, error)
	}
	tm, jk, ig := src{"tmdb", "TMDB", tmdb.CompanyLogo}, src{"jikan", "MyAnimeList (Jikan)", jikan.StudioLogo}, src{"igdb", "IGDB", igdb.CompanyLogo}
	var from []src
	switch t {
	case core.Anime, core.Manga:
		from = []src{jk, tm}
	case core.Movie, core.TV:
		from = []src{tm}
	case core.Game, core.VN:
		from = []src{ig}
	}
	for _, f := range from {
		p := s.Reg.Get(f.key)
		if p == nil || !s.Reg.Enabled(ctx, p) {
			continue
		}
		asked = true
		u, e := f.find(ctx, name)
		if e != nil {
			err = e
			continue
		}
		if u != "" {
			return core.StudioLogo{URL: u, Source: f.name}, true, nil
		}
	}
	return l, asked, err
}

// studioLogosJSON: GET /studios/logos?n=…&n=… — the logos found so far, for a
// page that was opened before they were.
func (s *Server) studioLogosJSON(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{}
	names := r.URL.Query()["n"]
	for _, n := range names[:min(len(names), 200)] {
		if u := s.studioLogo(n); u != "" {
			out[n] = cacheImageURL(u)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- the Details panel's people ----------

// detailRow is one studio or person in an entry's Details, with a picture.
type detailRow struct {
	P     core.Person
	Role  string
	Photo string
}

// crewRoles are the staff worth a line in Details beside the creators.
var crewRoles = []string{"director", "original creator", "original story", "series composition", "script", "screenplay", "writer", "character design", "art director", "art", "music", "original music composer", "director of photography"}

// detailCrew: the creators, then the best-known crew roles, one person each,
// with the pictures the staff list has.
func detailCrew(m *core.Media) []detailRow {
	photo := map[string]string{}
	for _, p := range m.Staff {
		if p.Image != "" && photo[p.Name] == "" {
			photo[p.Name] = p.Image
		}
	}
	var out []detailRow
	seen := map[string]bool{}
	add := func(p core.Person, role string) {
		k := strings.ToLower(role)
		if seen[p.Name+"|"+k] {
			return
		}
		seen[p.Name+"|"+k], seen[k] = true, true
		img := p.Image
		if img == "" {
			img = photo[p.Name]
		}
		out = append(out, detailRow{P: p, Role: role, Photo: img})
	}
	plain := func(role string) string { // "Art Director (eps 1-12)"
		r, _, _ := strings.Cut(role, "(")
		return strings.TrimSpace(r)
	}
	for _, p := range m.Creators {
		if p.Role == "Developer" && slices.Contains(m.Studios, p.Name) {
			continue // already there as the studio
		}
		role := p.Role
		if role == "" {
			role = "Creator"
		}
		add(p, role)
	}
	if m.Extra["staff_label"] != "" {
		return out // tracks and the like, not people
	}
	for _, want := range crewRoles {
		if len(out) >= 8 {
			break
		}
		for _, p := range m.Staff {
			if r := plain(p.Role); strings.EqualFold(r, want) && !seen[strings.ToLower(r)] {
				add(p, r)
				break
			}
		}
	}
	return out
}

// initials: up to two letters of a studio's name, for the ones without a logo.
func initials(name string) string {
	out := ""
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		for _, r := range w {
			out += string(unicode.ToUpper(r))
			break
		}
		if len([]rune(out)) == 2 {
			break
		}
	}
	return out
}
