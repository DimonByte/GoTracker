package meta

import (
	"context"
	"crypto/sha1" // #nosec G505 -- used for file names only
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gotracker/internal/core"
)

// Result is one search hit.
type Result struct {
	Provider     string         `json:"provider"`
	ProviderName string         `json:"provider_name"`
	ID           string         `json:"id"`
	Type         core.MediaType `json:"type"`
	Title        string         `json:"title"`
	AltTitle     string         `json:"alt_title,omitempty"`
	Year         int            `json:"year,omitempty"`
	Cover        string         `json:"cover,omitempty"`
	Description  string         `json:"description,omitempty"`
	Rating       float64        `json:"rating,omitempty"` // 0-100
	Format       string         `json:"format,omitempty"`
	Units        int            `json:"units,omitempty"`
	Creator      string         `json:"creator,omitempty"`
	IsAdult      bool           `json:"is_adult,omitempty"`
	URL          string         `json:"url,omitempty"`
	// LocalEntryID is set by the web layer when the item is already tracked.
	LocalEntryID int64 `json:"local_entry_id,omitempty"`
}

// Provider is a metadata source.
type Provider interface {
	Key() string
	Name() string
	Types() []core.MediaType
	// KeySetting is the settings key of an optional/required API key ("" if none).
	KeySetting() string
	KeyRequired() bool
	Search(ctx context.Context, q string, t core.MediaType, adult bool) ([]Result, error)
	Get(ctx context.Context, id string, t core.MediaType) (*core.Media, error)
}

// Registry holds all providers and their configuration.
type Registry struct {
	providers []Provider
	byKey     map[string]Provider
	Setting   func(key string) string
}

// reg is the registry in use. Lookups running in the background read it.
var reg atomic.Pointer[Registry]

// NewRegistry creates the registry with every built-in provider.
func NewRegistry(setting func(string) string) *Registry {
	r := &Registry{byKey: map[string]Provider{}, Setting: setting}
	// every data provider lives in its own folder (internal/providers/<name>)
	// and registers itself; see internal/providers/providers.go
	all := map[string]Provider{}
	var extra []Provider
	for _, p := range registeredProviders() {
		if all[p.Key()] == nil {
			all[p.Key()] = p
			if !inOrder(p.Key()) {
				extra = append(extra, p)
			}
		}
	}
	// the usual order (it decides which site is tried first), then any others
	for _, k := range providerOrder {
		if p := all[k]; p != nil {
			r.providers = append(r.providers, p)
			r.byKey[k] = p
		}
	}
	for _, p := range extra {
		r.providers = append(r.providers, p)
		r.byKey[p.Key()] = p
	}
	reg.Store(r) // once it is complete
	return r
}

// providerOrder is the order data providers are listed and tried in.
var providerOrder = []string{
	"anilist", "mal", "kitsu", "mangadex",
	"tvmaze", "tmdb", "wikidata",
	"openlibrary", "googlebooks", "comicvine",
	"steam", "vndb", "modrinth", "bgg",
	"itunes", "musicbrainz", "podcasts", "mangaupdates",
	"igdb", "tvdb", "hardcover",
	"audible", "giantbomb", "listennotes", "metron", "spotify", "anidb",
	"jikan", "rawg", "omdb", "bangumi",
}

func inOrder(key string) bool {
	for _, k := range providerOrder {
		if k == key {
			return true
		}
	}
	return false
}

func setting(key string) string {
	r := reg.Load()
	if r == nil || r.Setting == nil {
		return ""
	}
	return r.Setting(key)
}

// Get returns a provider by key.
func (r *Registry) Get(key string) Provider {
	switch key {
	case "imdb", "cinemeta":
		// no direct IMDb source (IMDb's terms forbid automated access; Cinemeta was
		// removed in 1.2): IMDb ids are resolved through TMDB (or TVmaze for shows)
		key = "tmdb"
	}
	return r.byKey[key]
}

// All returns every provider.
func (r *Registry) All() []Provider { return r.providers }

// Enabled reports whether a provider can be used (key present if required).
func (r *Registry) Enabled(ctx context.Context, p Provider) bool {
	if !allowed(ctx, p.Key()) {
		return false
	}
	if p.KeyRequired() && strings.TrimSpace(settingCtx(ctx, p.KeySetting())) == "" {
		return false
	}
	return r.SiteOn(p.Key())
}

// Notice returns a short warning shown next to providers that use unofficial endpoints.
func Notice(p Provider) string {
	if n, ok := p.(interface{ Notice() string }); ok {
		return n.Notice()
	}
	return ""
}

// ForType returns enabled providers for a type, in preferred order.
func (r *Registry) ForType(ctx context.Context, t core.MediaType) []Provider {
	if src := t.Sources(); len(src) > 0 { // a custom library with its own choice of sites, in that order
		var out []Provider
		for _, k := range src {
			for _, p := range r.providers {
				if p.Key() == k && r.Enabled(ctx, p) {
					out = append(out, p)
				}
			}
		}
		return out
	}
	if like := t.Info().Like; like != "" { // a custom library searches like the library it's modelled on
		t = like
	}
	var out []Provider
	for _, p := range r.providers {
		if !r.Enabled(ctx, p) {
			continue
		}
		for _, pt := range p.Types() {
			if pt == t {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// SearchGroup is the result of one provider in a multi-provider search.
type SearchGroup struct {
	Provider Provider
	Results  []Result
	Err      string
}

// SearchAll queries providers for a type in parallel.
func (r *Registry) SearchAll(ctx context.Context, q string, t core.MediaType, adult bool, only string) []SearchGroup {
	core.Logf("Searching %s metadata sites for %q…", t.Info().Name, q)
	ps := r.ForType(ctx, t)
	if only != "" && len(ps) == 0 || only != "" && !containsProvider(ps, only) {
		// "show all providers": a source made for another type (e.g. VNDB from Game Mods)
		ps = r.AllEnabled(ctx)
	}
	if only != "" {
		var f []Provider
		for _, p := range ps {
			if p.Key() == only {
				f = append(f, p)
			}
		}
		ps = f
	}
	out := make([]SearchGroup, len(ps))
	var wg sync.WaitGroup
	for i, p := range ps {
		wg.Add(1)
		go func(i int, p Provider) {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			res, err := p.Search(c, q, nativeType(p, t), adult)
			g := SearchGroup{Provider: p}
			if err != nil {
				g.Err = err.Error()
				if !errors.Is(err, context.Canceled) && !errors.Is(err, ErrNeedsKey) {
					log.Printf("search on %s failed: %s", p.Name(), core.LogSafe(err.Error()))
				}
			}
			for _, x := range res {
				if !adult && x.IsAdult {
					continue
				}
				x.Provider, x.ProviderName = p.Key(), p.Name()
				x.Type = t // added to the library you're searching in, whatever the source
				g.Results = append(g.Results, x)
			}
			// Exact title matches first, otherwise keep the provider's ranking.
			nq := core.NormTitle(q)
			sort.SliceStable(g.Results, func(a, b int) bool {
				ea := core.NormTitle(g.Results[a].Title) == nq || core.NormTitle(g.Results[a].AltTitle) == nq
				eb := core.NormTitle(g.Results[b].Title) == nq || core.NormTitle(g.Results[b].AltTitle) == nq
				return ea && !eb
			})
			out[i] = g
		}(i, p)
	}
	wg.Wait()
	return out
}

// Fetch loads full metadata from a provider and stamps fetch time.
func (r *Registry) Fetch(ctx context.Context, provider, id string, t core.MediaType) (*core.Media, error) {
	if (provider == "imdb" || provider == "cinemeta") && t == core.TV {
		// shows: TVmaze knows IMDb ids and needs no key
		if tid, err := TVMazeLookup(ctx, "imdb", id); err == nil {
			provider, id = "tvmaze", tid
		}
	}
	p := r.Get(provider)
	if provider == "jikan" && (p == nil || !r.Enabled(ctx, p)) {
		// Jikan is off (it is by default): its ids are MyAnimeList ids, so the
		// official MyAnimeList API can fetch them when it has a client id
		p = r.Get("mal")
	}
	if p == nil {
		return nil, errors.New("unknown provider " + provider)
	}
	if !r.Enabled(ctx, p) {
		return nil, ErrNeedsKey
	}
	core.Logf("Getting metadata from %s (id %s)…", p.Name(), id)
	m, err := p.Get(ctx, id, nativeType(p, t))
	if err != nil {
		core.Logf("Metadata from %s failed: %v", p.Name(), err)
		return nil, err
	}
	core.Logf("Got metadata for %q from %s", m.Title, p.Name())
	if m.Type == "" || !supports(p, t) {
		m.Type = t
	}
	m.Description = CleanText(m.Description)
	m.MetaUpdatedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
	r.Enrich(ctx, m)
	return m, nil
}

// idProviders maps external-id provider keys to the metadata provider that can fetch them.
var idProviders = map[string]string{
	"anilist": "anilist", "mal": "mal", "kitsu": "kitsu", "mangadex": "mangadex",
	"tvmaze": "tvmaze", "imdb": "tmdb", "tmdb": "tmdb",
	"openlibrary": "openlibrary", "googlebooks": "googlebooks", "comicvine": "comicvine",
	"steam": "steam", "vndb": "vndb", "modrinth": "modrinth", "bgg": "bgg",
	"itunes": "itunes", "musicbrainz": "musicbrainz", "podcast": "podcasts", "mangaupdates": "mangaupdates",
	"igdb": "igdb", "tvdb": "tvdb", "hardcover": "hardcover",
	"audible": "audible", "giantbomb": "giantbomb", "listennotes": "listennotes", "metron": "metron", "spotify": "spotify", "anidb": "anidb",
	"jikan": "jikan", "rawg": "rawg", "bangumi": "bangumi",
}

// FetchByIDs tries to fetch metadata using any external id on m (exact matches only).
func (r *Registry) FetchByIDs(ctx context.Context, m *core.Media) (*core.Media, error) {
	ids := append([]core.ExternalID(nil), m.IDs...)
	// preference: richer providers first
	pref := map[string]int{"anilist": 0, "tvmaze": 1, "imdb": 2, "tmdb": 1, "mal": 3, "steam": 0, "vndb": 0, "openlibrary": 1, "googlebooks": 2}
	sort.SliceStable(ids, func(i, j int) bool { return prefOf(pref, ids[i].Provider) < prefOf(pref, ids[j].Provider) })
	var lastErr error = errors.New("no usable external id")
	// AniList is the richest anime/manga source and can look up by MAL id.
	if mal := m.ExtID("mal"); mal != "" && m.ExtID("anilist") == "" && (m.Type == core.Anime || m.Type == core.Manga) {
		if res, err := r.Fetch(ctx, "anilist", "mal:"+mal, m.Type); err == nil {
			return res, nil
		}
	}
	for _, e := range ids {
		pk := idProviders[e.Provider]
		if pk == "" {
			continue
		}
		if p := r.Get(pk); p == nil || !r.Enabled(ctx, p) || !supports(p, m.Type) {
			continue
		}
		id := e.ID
		// AniList can be queried with a MAL id.
		res, err := r.Fetch(ctx, pk, id, m.Type)
		if err == nil {
			return res, nil
		}
		lastErr = err
	}
	// cross lookups
	if m.Type == core.TV {
		for _, k := range []string{"imdb", "tvdb"} {
			if v := m.ExtID(k); v != "" {
				if id, err := TVMazeLookup(ctx, k, v); err == nil {
					return r.Fetch(ctx, "tvmaze", id, m.Type)
				}
			}
		}
	}
	return nil, lastErr
}

func prefOf(p map[string]int, k string) int {
	if v, ok := p[k]; ok {
		return v
	}
	return 5
}

func supports(p Provider, t core.MediaType) bool {
	for _, x := range p.Types() {
		if x == t {
			return true
		}
	}
	return false
}

// BestMatch searches providers for a title and returns the best candidates.
func (r *Registry) BestMatch(ctx context.Context, title string, year int, t core.MediaType, adult bool) []Result {
	groups := r.SearchAll(ctx, title, t, adult, "")
	var all []Result
	nt := core.NormTitle(title)
	for _, g := range groups {
		for i, res := range g.Results {
			if i >= 5 {
				break
			}
			all = append(all, res)
		}
	}
	score := func(x Result) int {
		s := 0
		xt := core.NormTitle(x.Title)
		if xt == nt {
			s += 100
		} else if strings.Contains(xt, nt) || strings.Contains(nt, xt) {
			s += 40
		}
		if core.NormTitle(x.AltTitle) == nt {
			s += 80
		}
		if year > 0 && x.Year > 0 {
			switch d := x.Year - year; {
			case d == 0:
				s += 50
			case d >= -1 && d <= 1:
				s += 20
			default:
				s -= 40
			}
		}
		if x.Cover != "" {
			s += 5
		}
		return s
	}
	sort.SliceStable(all, func(i, j int) bool { return score(all[i]) > score(all[j]) })
	if len(all) > 8 {
		all = all[:8]
	}
	return all
}

// MatchScore reports how confident a result is for a title (0-100+).
func MatchScore(title string, year int, x Result) int {
	nt := core.NormTitle(title)
	s := 0
	if core.NormTitle(x.Title) == nt || core.NormTitle(x.AltTitle) == nt {
		s += 70
	}
	if year > 0 && x.Year == year {
		s += 30
	} else if year == 0 {
		s += 10
	}
	return s
}

// ---------- images ----------

// DownloadImage saves an image to dir and returns the file name ("" on failure).
func DownloadImage(ctx context.Context, rawURL, dir, prefix string) (string, error) {
	defer Begin("pictures", hostOf(rawURL))()
	if rawURL == "" {
		return "", errors.New("no url")
	}
	if strings.HasPrefix(rawURL, "/img/") {
		name := strings.TrimPrefix(rawURL, "/img/")
		if _, err := core.SafeJoin(dir, name); err != nil {
			return "", err
		}
		return name, nil
	}
	// http(s) only; private/local addresses are refused here and again when connecting
	if err := CheckURL(rawURL); err != nil {
		return "", err
	}
	if !PictureOn(ctx, rawURL) {
		return "", ErrOff
	}
	ctx = context.WithValue(ctx, pictureKey{}, true)
	release, err := hold(ctx, hostOf(rawURL))
	if err != nil {
		return "", err
	}
	defer release()
	if err := wait(ctx, hostOf(rawURL)); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", UserAgent)
	if strings.Contains(rawURL, "mangadex.org") {
		req.Header.Set("Referer", "https://mangadex.org/")
	}
	resp, err := HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", &HTTPError{resp.StatusCode, rawURL, ""}
	}
	ct := resp.Header.Get("Content-Type")
	ext := ".jpg"
	switch {
	case strings.Contains(ct, "png"):
		ext = ".png"
	case strings.Contains(ct, "webp"):
		ext = ".webp"
	case strings.Contains(ct, "gif"):
		ext = ".gif"
	case strings.Contains(ct, "avif"):
		ext = ".avif"
	case strings.Contains(ct, "svg"):
		return "", errors.New("svg images are not stored")
	case ct != "" && !strings.HasPrefix(ct, "image/") && !strings.Contains(ct, "octet-stream"):
		return "", errors.New("not an image: " + ct)
	}
	h := sha1.Sum([]byte(rawURL)) // #nosec G401 -- stable file name for a URL, not security
	name := prefix + "-" + hex.EncodeToString(h[:6]) + ext
	tmp, err := os.CreateTemp(dir, "dl-*")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, 25<<20))
	_ = tmp.Close()
	if err != nil || n < 100 {
		_ = os.Remove(tmp.Name())
		if err == nil {
			err = errors.New("image too small")
		}
		return "", err
	}
	rel := core.ImageRel(name)
	dst, err := core.SafeJoin(dir, rel)
	if err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	_ = os.MkdirAll(filepath.Dir(dst), 0o750)
	if err := os.Rename(tmp.Name(), dst); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	if CompressionOn() {
		_, _ = CompressFile(dst, prefix)
	}
	return rel, nil
}

// CacheImages downloads cover and backdrop for m into dir (best effort).
func CacheImages(ctx context.Context, m *core.Media, dir string) {
	if m.CoverURL != "" && m.CoverLocal == "" {
		if n, err := DownloadImage(ctx, m.CoverURL, dir, "c"); err == nil {
			m.CoverLocal = n
		} else if alt := m.Extra["cover_fallback"]; alt != "" {
			if n, err := DownloadImage(ctx, alt, dir, "c"); err == nil {
				m.CoverLocal = n
				m.CoverURL = alt
			}
		}
	}
	if m.BackdropURL != "" && m.BackdropLocal == "" {
		if n, err := DownloadImage(ctx, m.BackdropURL, dir, "b"); err == nil {
			m.BackdropLocal = n
		}
	}
}

// AllEnabled returns every enabled provider (for "show all providers").
func (r *Registry) AllEnabled(ctx context.Context) []Provider {
	var out []Provider
	for _, p := range r.providers {
		if r.Enabled(ctx, p) {
			out = append(out, p)
		}
	}
	return out
}

func containsProvider(ps []Provider, key string) bool {
	for _, p := range ps {
		if p.Key() == key {
			return true
		}
	}
	return false
}

// nativeType is the type to ask a provider for: t when it supports it, otherwise
// its own main type (searching VNDB from the Game Mods tab asks for visual novels).
func nativeType(p Provider, t core.MediaType) core.MediaType {
	if supports(p, t) || len(p.Types()) == 0 {
		return t
	}
	if like := t.Info().Like; like != "" && supports(p, like) { // a custom library: search as the library it's like
		return like
	}
	return p.Types()[0]
}
