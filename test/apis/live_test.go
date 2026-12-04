package apis_test

import (
	"context"
	. "gotracker/internal/apis"
	"os"
	"testing"
	"time"
)

func TestLiveAniListPull(t *testing.T) {
	if os.Getenv("GOTRACKER_LIVE") == "" {
		t.Skip("live")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	t0 := time.Now()
	items, err := AniListPull(ctx, os.Getenv("AL_USER"), "", nil)
	t.Logf("%d items in %s err=%v", len(items), time.Since(t0), err)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLiveKitsuPull(t *testing.T) {
	if os.Getenv("GOTRACKER_LIVE") == "" {
		t.Skip("live")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	items, err := KitsuPull(ctx, os.Getenv("KITSU_USER"), nil)
	mal := 0
	for _, it := range items {
		for _, id := range it.IDs {
			if id.Provider == "mal" {
				mal++
			}
		}
	}
	t.Logf("%d items, %d with MAL ids, err=%v", len(items), mal, err)
}
