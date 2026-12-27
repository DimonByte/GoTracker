package meta

import (
	"context"
	"errors"
	"sort"
	"strings"

	"gotracker/internal/core"
)

type prefsKey struct{}

// UserPrefs are one user's own provider choices: API keys that replace the
// server-wide ones, providers they turned off for themselves, and — for a single
// metadata scan — the only sources to use.
type UserPrefs struct {
	Keys map[string]string
	Off  map[string]bool
	Only map[string]bool
}

// WithUser attaches a user's provider keys and switched-off providers to ctx.
func WithUser(ctx context.Context, keys map[string]string, off map[string]bool) context.Context {
	p := UserPrefs{Keys: keys, Off: off}
	if old := prefs(ctx); old != nil {
		p.Only = old.Only
	}
	return context.WithValue(ctx, prefsKey{}, &p)
}

// WithOnly limits lookups made with ctx to these sources (provider keys such as
// "mal", "kitsu", "shikimori"). An empty list means every source.
func WithOnly(ctx context.Context, only []string) context.Context {
	p := UserPrefs{}
	if old := prefs(ctx); old != nil {
		p = *old
	}
	p.Only = nil
	if len(only) > 0 {
		p.Only = map[string]bool{}
		for _, k := range only {
			p.Only[k] = true
		}
	}
	return context.WithValue(ctx, prefsKey{}, &p)
}

func prefs(ctx context.Context) *UserPrefs {
	if ctx == nil {
		return nil
	}
	p, _ := ctx.Value(prefsKey{}).(*UserPrefs)
	return p
}

// settingCtx returns the user's own value for a provider setting (an API key),
// falling back to the server-wide one an admin set.
func settingCtx(ctx context.Context, key string) string {
	if p := prefs(ctx); p != nil {
		if v := strings.TrimSpace(p.Keys[key]); v != "" {
			return v
		}
	}
	return setting(key)
}

// allowed reports whether a source may be used for this request or scan, as
// far as the user's own choices go. Ask On, which also knows the server's.
func allowed(ctx context.Context, key string) bool {
	if p := prefs(ctx); p != nil {
		if p.Off[key] {
			return false
		}
		if p.Only != nil && !p.Only[key] {
			return false
		}
	}
	return true
}

// ErrOff means a site is turned off, on this server or by this user.
var ErrOff = errors.New("this site is off (it can be turned on in Data Providers)")

// On reports whether a site may be contacted for this request: no admin
// turned it off for the server, the user didn't turn it off for themselves,
// and a scan that names its sources names this one. Every request to a site
// that doesn't go through the registry (which checks it) asks this first.
func On(ctx context.Context, key string) bool {
	r := reg.Load()
	return allowed(ctx, key) && (r == nil || r.SiteOn(key))
}

// SiteOn reports whether a site is on for the whole server. One no admin has
// chosen for is on, unless it is made to start off.
func (r *Registry) SiteOn(key string) bool {
	switch r.Setting("provider_disabled_" + key) {
	case "1":
		return false
	case "0":
		return true
	}
	d, ok := r.byKey[key].(interface{ DefaultOff() bool })
	return !ok || !d.DefaultOff()
}

// LookupOffKey is how a lookup's switch is kept beside the sites' ones.
func LookupOffKey(key string) string { return "look_" + key }

// LookupOn reports whether one of the lookups GoTracker makes by itself
// (Data Providers → Other lookups: "ratings", "voices"…) may run for this
// request. The sites it asks are still checked one by one with On.
func LookupOn(ctx context.Context, key string) bool {
	if p := prefs(ctx); p != nil && p.Off[LookupOffKey(key)] {
		return false
	}
	r := reg.Load()
	return r == nil || r.LookupOn(key)
}

// LookupOn reports whether a lookup is on for the whole server.
func (r *Registry) LookupOn(key string) bool {
	if key == "ratings" {
		return r.Setting("enrich_ratings") != "0"
	}
	return r.Setting("provider_disabled_"+LookupOffKey(key)) != "1"
}

// Source is a site that only adds something to titles and isn't a search
// provider. It has its own switches in Data Providers all the same.
type Source struct {
	Key, Name string
	Does      string // what it adds
	Types     []core.MediaType
	Scan      bool // the metadata scanner can ask it
}

// ExtraSources lists those sites.
func ExtraSources() []Source {
	return []Source{
		{"animethemes", "AnimeThemes", "Opening and ending videos", []core.MediaType{core.Anime}, false},
		{"arm", "ARM", "Matches a title's ids on other sites", []core.MediaType{core.Anime}, true},
		{"shikimori", "Shikimori", "Ratings and age ratings", []core.MediaType{core.Anime, core.Manga}, true},
	}
}

type localeKey struct{}

type locale struct{ lang, region string }

// WithLocale sets the metadata language ("en", "de", "ja"…) and region ("US",
// "GB"…) for lookups made with ctx. Empty values keep the defaults.
func WithLocale(ctx context.Context, lang, region string) context.Context {
	return context.WithValue(ctx, localeKey{}, locale{strings.ToLower(strings.TrimSpace(lang)), strings.ToUpper(strings.TrimSpace(region))})
}

// Lang is the metadata language for ctx ("en" by default).
func Lang(ctx context.Context) string {
	if l, ok := ctx.Value(localeKey{}).(locale); ok && l.lang != "" {
		return l.lang
	}
	return "en"
}

// PickLang picks the text in the metadata language from a map of
// translations keyed by language code ("en", "pt-br", "ja-ro"…): the user's
// language, then a regional form of it, then English, then any.
func PickLang(ctx context.Context, m map[string]string) string {
	l := Lang(ctx)
	if v := strings.TrimSpace(m[l]); v != "" {
		return v
	}
	for k, v := range m {
		if strings.HasPrefix(strings.ToLower(k), l+"-") && strings.TrimSpace(v) != "" {
			return v
		}
	}
	if v := strings.TrimSpace(m["en"]); v != "" {
		return v
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	return ""
}

// SteamLang is Steam's name for the metadata language ("german"…).
func SteamLang(ctx context.Context) string {
	if v, ok := map[string]string{"de": "german", "fr": "french", "es": "spanish", "it": "italian", "pt": "portuguese", "nl": "dutch",
		"sv": "swedish", "pl": "polish", "ru": "russian", "ja": "japanese", "ko": "koreana", "zh": "schinese", "tr": "turkish"}[Lang(ctx)]; ok {
		return v
	}
	return "english"
}

// Region is the country for ctx: age ratings, stores and release dates ("US" by default).
func Region(ctx context.Context) string {
	if l, ok := ctx.Value(localeKey{}).(locale); ok && len(l.region) == 2 {
		return l.region
	}
	return "US"
}

// ServerSetting is a server-wide setting (set by an admin), never a user's
// own value: for things like folder paths that must not be changed per user.
func ServerSetting(key string) string { return setting(key) }
