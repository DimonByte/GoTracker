package meta

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"gotracker/internal/core"
)

// Data providers that live in their own folder (internal/providers/<name>)
// register themselves here from an init function; NewRegistry adds them after
// the built-in ones. See internal/providers/providers.go.

var (
	regMu      sync.Mutex
	registered []Provider
)

// Register adds a provider. Call it from the provider package's init().
func Register(p Provider) {
	regMu.Lock()
	defer regMu.Unlock()
	for _, q := range registered {
		if q.Key() == p.Key() {
			return
		}
	}
	registered = append(registered, p)
}

func registeredProviders() []Provider {
	regMu.Lock()
	defer regMu.Unlock()
	return append([]Provider(nil), registered...)
}

// Setting returns a provider setting (an API key, a client id) for this
// request: the user's own value when they set one, otherwise the server's.
func Setting(ctx context.Context, key string) string { return settingCtx(ctx, key) }

// FirstNonEmpty returns the first non-blank string.
func FirstNonEmpty(v ...string) string { return firstNonEmpty(v...) }

// Atoi parses the leading number of s ("12", "12.5", "12 chapters"); 0 if none.
func Atoi(s string) int { return atoiSafe(s) }

// Caps says what a data provider can do. Shown on the Data Providers page.
type Caps struct {
	Metadata  bool // search and details for adding titles
	SignIn    bool // sign in with your account (OAuth)
	APIKey    bool // takes an API key / client id
	KeyFree   bool // works without any key
	Scrape    bool // reads public web pages or an unofficial API
	Import    bool // imports your list or history
	Sync      bool // can send changes back
	Libraries []core.MediaType
}

// Labels lists the capabilities as short words.
// i18n: text
func (c Caps) Labels() []string {
	var out []string
	for _, x := range []struct {
		on   bool
		name string
	}{{c.Metadata, "Metadata"}, {c.SignIn, "Sign in"}, {c.APIKey, "API key"}, {c.KeyFree, "No key needed"}, {c.Scrape, "Unofficial"}, {c.Import, "Import"}, {c.Sync, "Two-way sync"}} {
		if x.on {
			out = append(out, x.name)
		}
	}
	return out
}

// CapsOf returns what p can do. Providers may describe themselves with a
// Caps() method; built-in ones are filled in from what they declare.
func CapsOf(p Provider) Caps {
	if c, ok := p.(interface{ Caps() Caps }); ok {
		c := c.Caps()
		c.Metadata = true
		if len(c.Libraries) == 0 {
			c.Libraries = p.Types()
		}
		return c
	}
	c := Caps{Metadata: true, Libraries: p.Types(), APIKey: p.KeySetting() != "", KeyFree: !p.KeyRequired(), Scrape: Notice(p) != ""}
	switch p.Key() {
	case "anilist":
		c.SignIn, c.Import, c.Sync = true, true, true
	case "mal":
		c.Import, c.Sync = true, true
	case "kitsu", "vndb", "openlibrary", "steam":
		c.Import = true
	}
	return c
}

// TypeNames turns media types into display names ("Anime, Manga").
func TypeNames(ts []core.MediaType) string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Info().Name)
	}
	return strings.Join(out, ", ")
}

// getFrom asks one provider (by key) for a title's details; an error when
// that provider isn't available.
func (r *Registry) getFrom(ctx context.Context, key, id string, t core.MediaType) (*core.Media, error) {
	p := r.byKey[key]
	if p == nil {
		return nil, fmt.Errorf("%s isn't available", key)
	}
	return p.Get(ctx, id, t)
}

// malRating asks MyAnimeList (when it's available) for the score, age rating
// and theme songs.
func (r *Registry) malRating(ctx context.Context, id string, t core.MediaType) (MALInfo, error) {
	p, ok := r.byKey["mal"].(interface {
		RatingInfo(ctx context.Context, id string, t core.MediaType) (MALInfo, error)
	})
	if !ok {
		return MALInfo{}, fmt.Errorf("MyAnimeList isn't available")
	}
	return p.RatingInfo(ctx, id, t)
}

var reYouTubeID = regexp.MustCompile(`^[\w-]{11}$`)

// YouTubeEmbed turns a YouTube video id (as AniList, Kitsu and TMDB give it)
// into the address of YouTube's own embedded player; "" for anything else.
func YouTubeEmbed(id string) string {
	if !reYouTubeID.MatchString(id) {
		return ""
	}
	return "https://www.youtube-nocookie.com/embed/" + id
}
