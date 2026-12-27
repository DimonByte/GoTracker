package web

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIsLocalRequest(t *testing.T) {
	for _, c := range []struct {
		name, addr, host, header string
		want                     bool
	}{
		{"this computer", "127.0.0.1:5000", "localhost:8080", "", true},
		{"this computer, IPv4", "127.0.0.1:5000", "127.0.0.1:8080", "", true},
		{"this computer, IPv6", "[::1]:5000", "[::1]:8080", "", true},
		{"another computer", "192.168.1.20:5000", "192.168.1.5:8080", "", false},
		{"another computer claiming localhost", "192.168.1.20:5000", "localhost", "", false},
		{"proxy, public name, no headers", "127.0.0.1:5000", "tracker.example.com", "", false},
		{"proxy, forged Host", "127.0.0.1:5000", "localhost", "X-Forwarded-For", false},
		{"nginx X-Real-IP only", "127.0.0.1:5000", "localhost", "X-Real-IP", false},
		{"RFC 7239 proxy", "127.0.0.1:5000", "localhost", "Forwarded", false},
		{"lookalike name", "127.0.0.1:5000", "localhost.example.com", "", false},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr, r.Host = c.addr, c.host
		if c.header != "" {
			r.Header.Set(c.header, "203.0.113.9")
		}
		if got := isLocalRequest(r); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func shortBodyTimes(t *testing.T) {
	stall, grace := bodyStall, bodyGrace
	bodyStall, bodyGrace = 200*time.Millisecond, 600*time.Millisecond
	t.Cleanup(func() { bodyStall, bodyGrace = stall, grace })
}

func guardServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		guardBody(w, r, 1000)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A body that stops arriving, or only trickles in, is given up on.
func TestSlowBodyStopped(t *testing.T) {
	shortBodyTimes(t)
	for _, every := range []time.Duration{0, 50 * time.Millisecond} {
		done := make(chan error, 1)
		srv := guardServer(t, func(_ http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)
			done <- err
		})
		c, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(c, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 900\r\n\r\na")
		stop := make(chan struct{})
		if every > 0 {
			go func() {
				for {
					select {
					case <-stop:
						return
					case <-time.After(every):
						_, _ = io.WriteString(c, "a")
					}
				}
			}()
		}
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("every %v: the slow body was accepted", every)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("every %v: still waiting for the body", every)
		}
		close(stop)
		_ = c.Close()
	}
}

// The time limit is for the body only: a long answer (a film) goes on, and
// the connection can be used again.
func TestSlowAnswerNotCutOff(t *testing.T) {
	shortBodyTimes(t)
	srv := guardServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		select {
		case <-r.Context().Done():
			t.Error("the request was cancelled while answering")
		case <-time.After(time.Second):
		}
		_, _ = io.WriteString(w, "done")
	})
	c, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	br := bufio.NewReader(c)
	for i := 0; i < 2; i++ {
		_, _ = io.WriteString(c, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 2\r\n\r\nhi")
		res, err := http.ReadResponse(br, nil)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := io.ReadAll(res.Body); string(b) != "done" {
			t.Fatalf("answer %d: %q", i, b)
		}
	}
}

func TestBodySizeLimit(t *testing.T) {
	r := httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("a", 1001)))
	guardBody(httptest.NewRecorder(), r, 1000)
	if _, err := io.ReadAll(r.Body); err == nil || !bodyTooBig(r) {
		t.Fatalf("1001 bytes passed a limit of 1000: %v", err)
	}
	for path, want := range map[string]int64{"/login": bodySmall, "/entry/5/upload": bodyImages, "/entry/5/quick": bodyDefault, "/import/file": bodyFiles, "/shots": bodyShots} {
		if got := bodyLimit(path); got != want {
			t.Errorf("%s: %d, want %d", path, got, want)
		}
	}
}
