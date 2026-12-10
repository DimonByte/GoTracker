package imports_test

import (
	"testing"

	"gotracker/internal/imports"
)

func TestGoTrackerExtrasRoundTrip(t *testing.T) {
	files := []imports.File{
		{Name: "entries.csv", Data: []byte("type,title,ids,status,media_json\nmovie,Heat,imdb:tt0113277,completed,\n")},
		{Name: "plays.csv", Data: []byte("type,ids,title,played_at,unit,cycle,source\nmovie,imdb:tt0113277,Heat,2026-12-01T20:30:00Z,0,2,manual\n")},
		{Name: "rewatches.csv", Data: []byte("type,ids,title,cycle,started,finished,score,note\nmovie,imdb:tt0113277,Heat,2,2026-11-01,2026-11-02,80,again\n")},
		{Name: "season_scores.csv", Data: []byte("type,ids,title,season,score,note,rated_at\nmovie,imdb:tt0113277,Heat,1,70,,\n")},
		{Name: "comments.csv", Data: []byte("type,ids,title,season,episode,spoiler,body,created_at\nmovie,imdb:tt0113277,Heat,-1,-1,1,The ending,2026-12-01T00:00:00Z\n")},
		{Name: "lists.csv", Data: []byte("name,description,public\nCrime,,1\nMine,,0\n")},
	}
	items, err := imports.ParseGoTracker(files)
	if err != nil || len(items) != 1 {
		t.Fatalf("parse: %v (%d items)", err, len(items))
	}
	x := items[0].Extras
	if x == nil {
		t.Fatal("no extras attached to the entry")
	}
	if len(x.Plays) != 1 || x.Plays[0].Cycle != 2 || x.Plays[0].Source != "manual" {
		t.Errorf("plays: %+v", x.Plays)
	}
	if len(x.Rewatches) != 1 || x.Rewatches[0].Score == nil || *x.Rewatches[0].Score != 80 || x.Rewatches[0].Note != "again" {
		t.Errorf("rewatches: %+v", x.Rewatches)
	}
	if x.Seasons[1] != 70 {
		t.Errorf("season scores: %v", x.Seasons)
	}
	if len(x.Comments) != 1 || !x.Comments[0].Spoiler || x.Comments[0].Season != -1 {
		t.Errorf("comments: %+v", x.Comments)
	}
	if pub := imports.ParseGoTrackerPublicLists(files); !pub["Crime"] || pub["Mine"] {
		t.Errorf("public lists: %v", pub)
	}
}
