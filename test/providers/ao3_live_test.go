package providers_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/providers/ao3"
)

// Live check against archiveofourown.org; runs only with GT_LIVE=1.
func TestAO3Live(t *testing.T) {
	if os.Getenv("GT_LIVE") == "" {
		t.Skip("set GT_LIVE=1")
	}
	start := time.Now()
	res, err := ao3.Provider{}.Search(context.Background(), "Bloom Into You", core.Fanfic, false)
	t.Logf("search: %d results, err %v, %s", len(res), err, time.Since(start))
	if err != nil || len(res) == 0 {
		t.Fatal("search failed")
	}
	start = time.Now()
	m, err := ao3.Provider{}.Get(context.Background(), res[0].ID, core.Fanfic)
	t.Logf("get %s: err %v, %s", res[0].ID, err, time.Since(start))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %d chapters, %d tags", m.Title, m.TotalUnits, len(m.Tags))
}
