package meta

import (
	"testing"
	"time"
)

func TestHourly(t *testing.T) {
	const host = "comicvine.gamespot.com"
	now := time.Now()
	for i := range hourMax[host] {
		if err := hourly(host, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(i, err)
		}
	}
	if hourly(host, now.Add(30*time.Minute)) == nil {
		t.Error("one too many went out")
	}
	if err := hourly(host, now.Add(time.Hour)); err != nil {
		t.Error("the first one is an hour ago:", err)
	}
	if hourly("example.com", now) != nil {
		t.Error("another site was stopped")
	}
}
