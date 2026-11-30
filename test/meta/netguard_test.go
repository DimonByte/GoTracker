package meta_test

import (
	. "gotracker/internal/meta"
	"context"
	"errors"
	"testing"
)

func TestOfflineBlocksRequests(t *testing.T) {
	SetOffline(true)
	defer SetOffline(false)
	_, err := Do(context.Background(), "GET", "https://example.com/", nil, nil)
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("request went out in offline mode: %v", err)
	}
	if CheckURL("http://127.0.0.1/x") == nil || CheckURL("file:///etc/passwd") == nil || CheckURL("https://example.com/a.jpg") != nil {
		t.Fatal("CheckURL")
	}
}

// Every request is checked before it is made: http(s) only, a named host,
// no user:password, nothing on this computer or the local network unless the
// caller was allowed (media servers).
func TestDoRefusesUnsafeLinks(t *testing.T) {
	for _, u := range []string{"file:///etc/passwd", "gopher://example.com/", "http://localhost:8085/admin", "http://127.0.0.1/x",
		"http://[::1]/x", "http://192.168.1.10:32400/", "https://user:pass@example.com/", "http:///nohost"} {
		if _, err := Do(context.Background(), "GET", u, nil, nil); err == nil {
			t.Errorf("Do(%q) was allowed", u)
		}
	}
}
