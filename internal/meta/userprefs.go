package meta

import (
	"context"
	"sort"
	"strings"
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

// allowed reports whether a source may be used for this request or scan.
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

// Source is a lookup that only adds to metadata (ratings, age ratings) and
// isn't a full search provider.
type Source struct{ Key, Name string }

// ExtraSources lists the rating/age-rating lookups used for a type besides the
// search providers, so they can be switched off per user or per scan.
func ExtraSources(t string) []Source {
	switch t {
	case "anime", "manga":
		return []Source{{"shikimori", "Shikimori"}, {"arm", "ARM id mapping"}}
	case "movie", "tv":
		return []Source{{"wikidata", "Wikidata"}}
	case "":
		return []Source{{"shikimori", "Shikimori"}, {"arm", "ARM id mapping"}, {"wikidata", "Wikidata"}}
	}
	return nil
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
