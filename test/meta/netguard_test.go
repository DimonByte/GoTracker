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
