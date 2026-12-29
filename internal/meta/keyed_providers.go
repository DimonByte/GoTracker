package meta

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Optional providers that need your own (free) credentials.
// Each one is disabled until the keys are filled in under Data Providers → Global metadata.

// CachedToken keeps sign-in tokens (OAuth client credentials) until they
// expire, per set of credentials.
type CachedToken struct {
	mu     sync.Mutex
	tokens map[string]tokenEntry // by credentials: each user may bring their own key
}

type tokenEntry struct {
	token   string
	expires time.Time
}

// Get returns the cached token for key, or fetches a new one.
func (c *CachedToken) Get(key string, fetch func() (string, time.Duration, error)) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t, ok := c.tokens[key]; ok && t.token != "" && time.Now().Before(t.expires) {
		return t.token, nil
	}
	tok, ttl, err := fetch()
	if err != nil {
		return "", err
	}
	if c.tokens == nil {
		c.tokens = map[string]tokenEntry{}
	}
	c.tokens[key] = tokenEntry{tok, time.Now().Add(ttl - time.Minute)}
	return tok, nil
}

var tvdbToken CachedToken

func TVDBHeaders(ctx context.Context) (map[string]string, error) {
	key, pin := settingCtx(ctx, "tvdb_api_key"), settingCtx(ctx, "tvdb_pin")
	if key == "" {
		return nil, ErrNeedsKey
	}
	tok, err := tvdbToken.Get(key+pin, func() (string, time.Duration, error) {
		body := map[string]string{"apikey": key}
		if pin != "" {
			body["pin"] = pin
		}
		var out struct {
			Data struct {
				Token string `json:"token"`
			} `json:"data"`
		}
		if err := PostJSON(ctx, "https://api4.thetvdb.com/v4/login", body, &out, nil); err != nil {
			return "", 0, fmt.Errorf("TheTVDB login failed: %w", err)
		}
		if out.Data.Token == "" {
			return "", 0, errors.New("TheTVDB did not return a token — check the API key / PIN")
		}
		return out.Data.Token, 25 * 24 * time.Hour, nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]string{"Authorization": "Bearer " + tok}, nil
}
