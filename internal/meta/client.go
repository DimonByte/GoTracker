// Package meta talks to metadata providers (AniList, MyAnimeList, TVmaze, TMDB,
// Open Library, Steam, VNDB, MusicBrainz, iTunes ...).
// Every provider works without an API key unless noted as optional.
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// UserAgent identifies GoTracker to providers (MusicBrainz etc. require one).
// UserAgent identifies GoTracker to providers. MusicBrainz, Wikidata, Modrinth and
// Shikimori require a descriptive agent with a way to reach the maintainer.
var UserAgent = "GoTracker/1.x (self-hosted personal media tracker; +https://github.com/DimonByte/GoTracker)"

// HTTP is the shared client.
// It refuses private/local addresses and honours offline mode (see netguard.go).
var HTTP = newClient()

var (
	limMu    sync.Mutex
	limNext  = map[string]time.Time{}
	limDelay = map[string]time.Duration{
		"api.anidb.net":          2500 * time.Millisecond, // AniDB: no more than one request every 2 s
		"archiveofourown.org":    5 * time.Second,         // AO3: no API; one page every 5 s, only when you ask
		"arm.haglund.dev":        500 * time.Millisecond,
		"api.tvmaze.com":         500 * time.Millisecond, // TVmaze: 20 calls every 10 s
		"musicbrainz.org":        1100 * time.Millisecond,
		"graphql.anilist.co":     2100 * time.Millisecond, // AniList: 90/min (30/min while degraded)
		"api.vndb.org":           250 * time.Millisecond,
		"boardgamegeek.com":      1500 * time.Millisecond,
		"comicvine.gamespot.com": 1000 * time.Millisecond,
		"kitsu.io":               200 * time.Millisecond,
		"api.mangadex.org":       250 * time.Millisecond,
		"myanimelist.net":        1500 * time.Millisecond,
		"store.steampowered.com": 1500 * time.Millisecond, // ~200 requests / 5 min
		"itunes.apple.com":       3000 * time.Millisecond, // Apple: ~20/min
		"query.wikidata.org":     1000 * time.Millisecond,
		// every Wikimedia site together (Wikidata, Wikipedia, Commons): their
		// robot policy's limits are for all of them at once — under 5 requests
		// a second, one at a time (see hold)
		"wikimedia":            300 * time.Millisecond,
		"api.mangaupdates.com": 500 * time.Millisecond,
		"shikimori.io":         250 * time.Millisecond, // 5/s
		"api.igdb.com":         300 * time.Millisecond, // IGDB: 4/s
		"api4.thetvdb.com":     250 * time.Millisecond,
		"api.hardcover.app":    1000 * time.Millisecond, // 60/min
		"api.myanimelist.net":  1000 * time.Millisecond,
		// Jikan: at most 3 a second and 60 a minute; one a second keeps under both
		"api.jikan.moe": 1000 * time.Millisecond,
		// Tenrai (Jikan's fallback): 4 a second and 120 a minute per address
		"api.tenrai.org": 1000 * time.Millisecond,
		// niconico's Snapshot Search API: one request at a time, never in
		// parallel, with a pause between them
		"snapshot.search.nicovideo.jp": 2 * time.Second,
	}
	// Sites that ask apps to back off when they're busy: a "too many requests"
	// or "unavailable" answer isn't retried, and the site is left alone for
	// this long (niconico asks for at least 5 minutes after a 503).
	busyBackoff = map[string]time.Duration{
		"archiveofourown.org":          10 * time.Minute,
		"api.jikan.moe":                time.Minute, // its limits count per minute
		"api.tenrai.org":               time.Minute, // many 429s in a row get an address blocked for a day
		"snapshot.search.nicovideo.jp": 5 * time.Minute,
	}
)

// ErrBusy is returned for a site that asked GoTracker to back off.
type ErrBusy struct {
	Host  string
	Until time.Time
}

func (e *ErrBusy) Error() string {
	return fmt.Sprintf("%s is busy or turning away apps right now; GoTracker will try again after %s", e.Host, e.Until.Format("15:04"))
}

// limitGroup is the shared limit a host counts against, if any.
func limitGroup(host string) string {
	for _, d := range []string{"wikidata.org", "wikipedia.org", "wikimedia.org", "mediawiki.org"} {
		if host == d || strings.HasSuffix(host, "."+d) {
			return "wikimedia"
		}
	}
	return ""
}

// wikimediaSem: one Wikimedia request at a time (their limit for apps
// without an account is one Action API request in flight).
var wikimediaSem = make(chan struct{}, 1)

// hold waits for the host's turn when its group allows only one request at
// a time; the returned func gives the turn back.
func hold(ctx context.Context, host string) (func(), error) {
	if limitGroup(host) != "wikimedia" {
		return func() {}, nil
	}
	select {
	case wikimediaSem <- struct{}{}:
		return func() { <-wikimediaSem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// wait enforces a minimum spacing between requests to the same host, and
// to every host of a shared group.
func wait(ctx context.Context, host string) error {
	if g := limitGroup(host); g != "" {
		if err := waitKey(ctx, g); err != nil {
			return err
		}
		if _, own := limDelay[host]; !own {
			return nil
		}
	}
	return waitKey(ctx, host)
}

// Sites that count requests by the hour. Past that they answer with an error
// or block the key, so GoTracker stops by itself.
var (
	hourMax  = map[string]int{"comicvine.gamespot.com": 200} // for each kind of thing asked for; counted together here
	hourSeen = map[string][]time.Time{}
)

func hourly(host string, now time.Time) error {
	most := hourMax[host]
	if most == 0 {
		return nil
	}
	limMu.Lock()
	defer limMu.Unlock()
	seen := hourSeen[host]
	for len(seen) > 0 && now.Sub(seen[0]) >= time.Hour {
		seen = seen[1:]
	}
	if len(seen) >= most {
		hourSeen[host] = seen
		return fmt.Errorf("%s allows %d requests an hour; that many were made, so it's skipped until %s", host, most, seen[0].Add(time.Hour).Format("15:04"))
	}
	hourSeen[host] = append(seen, now)
	return nil
}

func waitKey(ctx context.Context, host string) error {
	d, ok := limDelay[host]
	if !ok {
		d = 120 * time.Millisecond
	}
	limMu.Lock()
	now := time.Now()
	next := limNext[host]
	if next.Before(now) {
		next = now
	}
	limNext[host] = next.Add(d)
	limMu.Unlock()
	if sleep := time.Until(next); sleep > 0 {
		select {
		case <-time.After(sleep):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// Hosts whose DNS lookup or connection failed are skipped briefly so a search across many
// providers doesn't wait on a blocked one. User-started jobs clear this list
// (ResetDown) so a retry always really retries.
var (
	downMu sync.Mutex
	down   = map[string]time.Time{}
	busy   = map[string]bool{} // down because the site asked GoTracker to back off
)

// markDown: the site couldn't be reached; skip it briefly.
func markDown(host string) {
	downMu.Lock()
	down[host] = time.Now().Add(45 * time.Second)
	delete(busy, host)
	downMu.Unlock()
}

// markBusy: the site asked GoTracker to back off for d.
func markBusy(host string, d time.Duration) {
	downMu.Lock()
	down[host] = time.Now().Add(d)
	busy[host] = true
	downMu.Unlock()
}

func isBusy(host string) bool {
	downMu.Lock()
	defer downMu.Unlock()
	return busy[host]
}

// downUntil is when a host that was marked down may be asked again.
func downUntil(host string) time.Time {
	downMu.Lock()
	defer downMu.Unlock()
	return down[host]
}

func isDown(host string) bool {
	downMu.Lock()
	defer downMu.Unlock()
	return time.Now().Before(down[host])
}

// ResetDown forgets which hosts were unreachable.
// Sites that asked GoTracker to back off stay left alone until their time is up.
func ResetDown() {
	downMu.Lock()
	for h := range down {
		if !busy[h] {
			delete(down, h)
		}
	}
	downMu.Unlock()
}

// DefaultTimeout applies to a request when the caller's context has no deadline.
const DefaultTimeout = 30 * time.Second

// HTTPError is a non-2xx response.
type HTTPError struct {
	Status int
	URL    string
	Body   string
}

func (e *HTTPError) Error() string {
	b := e.Body
	if len(b) > 200 {
		b = b[:200]
	}
	return fmt.Sprintf("HTTP %d from %s %s", e.Status, hostOf(e.URL), strings.TrimSpace(b))
}

func hostOf(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	return p.Host
}

// Do performs a request with rate limiting and retries on 429/5xx.
func Do(ctx context.Context, method, u string, body []byte, headers map[string]string) ([]byte, error) {
	// only plain http(s) links to a named host; local addresses only where the
	// caller was allowed them (media servers). The connection itself is checked
	// again after DNS (netguard.go), which also covers names that point inside.
	safe, err := checkRequestURL(ctx, u)
	if err != nil {
		return nil, err
	}
	u = safe
	host := hostOf(u)
	defer Begin("metadata", host)()
	if isDown(host) {
		if isBusy(host) {
			return nil, &ErrBusy{host, downUntil(host)}
		}
		return nil, fmt.Errorf("%s didn't answer a moment ago (offline, or blocked by DNS or a firewall?), so it's skipped until %s", host, downUntil(host).Format("15:04:05"))
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultTimeout)
		defer cancel()
	}
	release, err := hold(ctx, host)
	if err != nil {
		return nil, err
	}
	defer release()
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if err := hourly(host, time.Now()); err != nil {
			return nil, err
		}
		if err := wait(ctx, host); err != nil {
			return nil, err
		}
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, rd)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", UserAgent)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := HTTP.Do(req)
		if err != nil {
			err = redactErr(err)
			lastErr = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// DNS failures won't fix themselves within seconds: skip the host briefly.
			// Timeouts and refused connections are reported but not remembered.
			var ne net.Error
			var de *net.DNSError
			var oe *net.OpError
			if errors.As(err, &de) {
				markDown(host)
				return nil, fmt.Errorf("%s could not be resolved (DNS blocked or offline): %w", host, err)
			}
			if (errors.As(err, &ne) && ne.Timeout()) || (errors.As(err, &oe) && oe.Op == "dial") {
				markDown(host) // brief; every user-started job clears this (ResetDown)
				return nil, fmt.Errorf("could not connect to %s (offline or blocked?): %w", host, err)
			}
			if attempt >= 1 {
				return nil, err
			}
			time.Sleep(700 * time.Millisecond)
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		_ = resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if b, ok := busyBackoff[host]; ok && (resp.StatusCode == 429 || resp.StatusCode == 503) {
			markBusy(host, b) // asked to back off: no retry, and leave the site alone for a while
			return nil, &ErrBusy{host, time.Now().Add(b)}
		}
		if resp.StatusCode == 429 || resp.StatusCode >= 500 || resp.StatusCode == 202 && strings.Contains(host, "boardgamegeek") {
			lastErr = &HTTPError{resp.StatusCode, u, string(data)}
			d := time.Duration(attempt+1) * 1500 * time.Millisecond
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				var s int
				_, _ = fmt.Sscan(ra, &s)
				if s > 0 && s < 60 {
					d = time.Duration(s) * time.Second
				}
			}
			select {
			case <-time.After(d):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		}
		if resp.StatusCode >= 300 {
			return data, &HTTPError{resp.StatusCode, u, string(data)}
		}
		return data, nil
	}
	return nil, lastErr
}

// GetJSON GETs u and decodes JSON into v.
func GetJSON(ctx context.Context, u string, v any, headers map[string]string) error {
	data, err := Do(ctx, "GET", u, nil, headers)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// PostJSON POSTs payload as JSON and decodes the response.
func PostJSON(ctx context.Context, u string, payload any, v any, headers map[string]string) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	data, err := Do(ctx, "POST", u, b, headers)
	if err != nil {
		return err
	}
	if v == nil {
		return nil
	}
	return json.Unmarshal(data, v)
}

var (
	reTags   = regexp.MustCompile(`(?s)<[^>]*>`)
	reBr     = regexp.MustCompile(`(?i)<br\s*/?>|</p>\s*<p[^>]*>`)
	reSpaces = regexp.MustCompile(`\n{3,}`)
	reBB     = regexp.MustCompile(`\[/?(url|b|i|u|s|spoiler|quote|raw|code)[^\]]*\]`)
	reMalSrc = regexp.MustCompile(`(?s)\s*\[Written by MAL Rewrite\]\s*$`)
)

// CleanText converts HTML/BBCode descriptions into plain text with paragraphs.
func CleanText(s string) string {
	if s == "" {
		return ""
	}
	s = reBr.ReplaceAllString(s, "\n")
	s = reTags.ReplaceAllString(s, "")
	s = reBB.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = reMalSrc.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r", "")
	s = reSpaces.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// Q escapes a query string component.
func Q(s string) string { return url.QueryEscape(s) }

// ErrNeedsKey means the provider is not configured.
var ErrNeedsKey = errors.New("this provider needs an API key (add it in Data Providers)")

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// ParseRuntime parses "142 min", "1h 30m", "24 min per ep", "PT1H2M", "01:02:03" into minutes.
func ParseRuntime(s string) int {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0
	}
	if strings.HasPrefix(s, "pt") {
		var h, m, sec float64
		rest := s[2:]
		num := ""
		for _, r := range rest {
			switch {
			case r >= '0' && r <= '9' || r == '.':
				num += string(r)
			case r == 'h':
				_, _ = fmt.Sscan(num, &h)
				num = ""
			case r == 'm':
				_, _ = fmt.Sscan(num, &m)
				num = ""
			case r == 's':
				_, _ = fmt.Sscan(num, &sec)
				num = ""
			}
		}
		return int(h*60 + m + sec/60 + 0.5)
	}
	if strings.Count(s, ":") >= 1 && !strings.ContainsAny(s, "hm ") {
		parts := strings.Split(s, ":")
		var nums []int
		for _, p := range parts {
			nums = append(nums, atoiSafe(p))
		}
		switch len(nums) {
		case 3:
			return nums[0]*60 + nums[1] + (nums[2]+30)/60
		case 2:
			return nums[0] + (nums[1]+30)/60
		}
	}
	total := 0
	num := 0
	have := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			num = num*10 + int(c-'0')
			have = true
			continue
		}
		if have {
			rest := s[i:]
			rest = strings.TrimLeft(rest, " ")
			switch {
			case strings.HasPrefix(rest, "hr"), strings.HasPrefix(rest, "hour"), strings.HasPrefix(rest, "h"):
				total += num * 60
			case strings.HasPrefix(rest, "sec"):
				total += num / 60
			default:
				total += num
			}
			num, have = 0, false
		}
	}
	if have {
		total += num
	}
	return total
}

// secretParams are query parameters that carry API keys or tokens.
var secretParams = []string{"api_key", "apikey", "key", "token", "access_token", "client_secret", "secret", "password", "steamid"}

// RedactURL hides API keys and tokens in a URL so it can be shown or logged.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(url hidden)"
	}
	q := u.Query()
	changed := false
	for k := range q {
		for _, sp := range secretParams {
			if strings.EqualFold(k, sp) {
				q.Set(k, "REDACTED")
				changed = true
			}
		}
	}
	if u.User != nil {
		u.User = url.User("REDACTED")
		changed = true
	}
	if changed {
		u.RawQuery = q.Encode()
	}
	return u.String()
}

// redactErr keeps keys out of error messages: Go's request errors quote the
// whole URL, and those messages reach job logs, sync results and the Errors page.
func redactErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		ue.URL = RedactURL(ue.URL)
	}
	return err
}
