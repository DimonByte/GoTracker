package meta

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"gotracker/internal/core"
)

// Outgoing-request safety.
//
// GoTracker fetches URLs that partly come from users (a cover URL typed into
// Edit metadata, image URLs from search results, the image cache proxy). To stop
// those being used to reach the computer itself or the local network (server-side
// request forgery), every connection is checked after DNS resolution: loopback,
// private, link-local, multicast and unspecified addresses are refused, and the
// connection is made to the exact address that was checked (no DNS rebinding).
// Set GOTRACKER_ALLOW_PRIVATE_FETCH=1 to allow private addresses (e.g. when the
// only way out is through a proxy on your LAN).

// ErrOffline is returned while offline mode is on.
var ErrOffline = errors.New("online services are off, so nothing is fetched from the internet")

var offline atomic.Bool

// SetOffline turns offline mode on or off (no request leaves the machine while on).
func SetOffline(on bool) {
	offline.Store(on)
	if on && HTTP != nil {
		HTTP.CloseIdleConnections() // pooled keep-alive connections must not be reused either
	}
}

// offlineRT refuses every request while offline mode is on — checked per
// request, so reused keep-alive connections are covered too.
type offlineRT struct{ base http.RoundTripper }

func (o offlineRT) RoundTrip(r *http.Request) (*http.Response, error) {
	if offline.Load() {
		if core.Debug() {
			core.Debugf("out %s %s%s: refused, offline mode", r.Method, r.URL.Host, r.URL.Path)
		}
		return nil, ErrOffline
	}
	if !core.Debug() {
		return o.base.RoundTrip(r)
	}
	// debug mode: the site and path only (the query can hold API keys)
	t := time.Now()
	res, err := o.base.RoundTrip(r)
	if err != nil {
		core.Debugf("out %s %s%s: %v (%s)", r.Method, r.URL.Host, r.URL.Path, err, time.Since(t).Round(time.Millisecond))
	} else {
		core.Debugf("out %s %s%s: %d (%s)", r.Method, r.URL.Host, r.URL.Path, res.StatusCode, time.Since(t).Round(time.Millisecond))
	}
	return res, err
}

// Offline reports whether offline mode is on.
func Offline() bool { return offline.Load() }

var allowPrivate = os.Getenv("GOTRACKER_ALLOW_PRIVATE_FETCH") == "1"

// publicIP is true for addresses on the public internet.
func publicIP(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified())
}

func guardedDial(ctx context.Context, network, addr string) (net.Conn, error) {
	if offline.Load() {
		return nil, ErrOffline
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	d := &net.Dialer{Timeout: dialWait(len(ips)), KeepAlive: 30 * time.Second}
	var lastErr error = fmt.Errorf("no usable address for %s", host)
	for _, ip := range ips {
		if !allowPrivate && !localOK(ctx) && !publicIP(ip.IP) {
			lastErr = fmt.Errorf("refusing to connect to %s (%s): private or local address", host, ip.IP)
			continue
		}
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// connectBudget is how long opening a connection to a site may take, over
// all its addresses. A site that doesn't answer in that time is down or
// blocked: failing here (well inside a search's 25 s) gives a clear "could
// not connect" and lets the site be skipped for a while, instead of every
// search waiting out its whole deadline on it.
const connectBudget = 10 * time.Second

// dialWait shares connectBudget between a site's addresses (often one IPv6
// and one IPv4), giving each at least 4 s so a dead IPv6 route can't use up
// the time the IPv4 one needs.
func dialWait(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	return max(connectBudget/time.Duration(n), 4*time.Second)
}

func newClient() *http.Client {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           guardedDial,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          50,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	return &http.Client{Timeout: 5 * time.Minute, Transport: offlineRT{tr},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if isPicture(req.Context()) && !PictureOn(req.Context(), req.URL.String()) {
				return ErrOff
			}
			return CheckURL(req.URL.String())
		}}
}

// CheckURL accepts only http(s) URLs with a host name (the address itself is
// checked when connecting).
func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return errors.New("only plain http(s) links can be fetched")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && !allowPrivate && !publicIP(ip) {
		return errors.New("refusing to fetch from a private or local address")
	}
	return nil
}

type localKey struct{}

// AllowLocal marks ctx as allowed to reach the local network: used for the
// media servers (Plex, Jellyfin, Kodi, Audiobookshelf) a user connects on
// purpose. Only the web layer sets it, after checking the user may do this.
func AllowLocal(ctx context.Context) context.Context {
	return context.WithValue(ctx, localKey{}, true)
}

func localOK(ctx context.Context) bool {
	v, _ := ctx.Value(localKey{}).(bool)
	return v
}

// checkRequestURL validates a link before any request is made and returns it
// rebuilt from its parsed parts: http(s) only, a host name, no user:password,
// and no private or local IP address unless ctx allows the local network.
func checkRequestURL(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return "", errors.New("only plain http(s) links can be fetched")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && !allowPrivate && !localOK(ctx) && !publicIP(ip) {
		return "", errors.New("refusing to fetch from a private or local address")
	}
	if h := strings.ToLower(u.Hostname()); (h == "localhost" || strings.HasSuffix(h, ".localhost")) && !allowPrivate && !localOK(ctx) {
		return "", errors.New("refusing to fetch from this computer")
	}
	return u.String(), nil
}
