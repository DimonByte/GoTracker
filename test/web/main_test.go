package web_test

import (
	"errors"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"testing"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// web stands in for the internet: it is put in place once, before anything
// runs, because work in the background may be using the client at any time. A
// test that wants its own answers swaps them with useWeb.
type web struct {
	now atomic.Pointer[http.RoundTripper]
}

var theWeb web

func (w *web) RoundTrip(r *http.Request) (*http.Response, error) { return (*w.now.Load()).RoundTrip(r) }

// noInternet lets a test's own local servers through and nothing else.
type noInternet struct{ local http.RoundTripper }

func (n noInternet) RoundTrip(r *http.Request) (*http.Response, error) {
	if ip := net.ParseIP(r.URL.Hostname()); ip != nil && ip.IsLoopback() {
		return n.local.RoundTrip(r)
	}
	return nil, errors.New("tests don't use the internet")
}

func useWeb(t *testing.T, rt http.RoundTripper) {
	was := theWeb.now.Swap(&rt)
	t.Cleanup(func() { theWeb.now.Store(was) })
}

// Nearly every test makes an account. Hashing its password at full strength
// took most of the run, and over ten minutes with the race detector on.
func TestMain(m *testing.M) {
	core.CheapPasswordsForTests()
	var rt http.RoundTripper = noInternet{meta.HTTP.Transport}
	theWeb.now.Store(&rt)
	meta.HTTP.Transport = &theWeb
	os.Exit(m.Run())
}
