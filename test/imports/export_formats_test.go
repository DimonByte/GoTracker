package imports_test

import (
	. "gotracker/internal/imports"
	"bytes"
	"strings"
	"testing"

	"gotracker/internal/core"
)

// TestExportFormatsRoundTrip exports in other trackers' formats and reads the
// files back with GoTracker's own importers for those formats.
func TestExportFormatsRoundTrip(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("exp", "password123", true)
	add := func(m *core.Media, e core.Entry) {
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e.UserID, e.MediaID = u.ID, m.ID
		if err := st.UpdateEntry(&e); err != nil {
			t.Fatal(err)
		}
	}
	nine, eight := 90.0, 80.0
	a := &core.Media{Type: core.Anime, Title: "Cowboy Bebop & <Friends>", TotalUnits: 26}
	a.AddID("mal", "1", "")
	add(a, core.Entry{Status: core.Completed, Progress: 26, Score: &nine, EndDate: "2025-03-04", Tags: []string{"space"}})
	add(&core.Media{Type: core.Anime, Title: "No MAL id", TotalUnits: 12}, core.Entry{Status: core.Planned})
	mv := &core.Media{Type: core.Movie, Title: "Inception", Year: 2010}
	mv.AddID("imdb", "tt1375666", "")
	add(mv, core.Entry{Status: core.Completed, Score: &eight, EndDate: "2024-01-02", Review: "Great"})
	bk := &core.Media{Type: core.Book, Title: "Dune", Year: 1965, Creators: []core.Person{{Name: "Frank Herbert"}}}
	bk.AddID("isbn", "9780441013593", "")
	add(bk, core.Entry{Status: core.Completed, Score: &eight, EndDate: "2023-05-06"})

	var buf bytes.Buffer
	n, skipped, err := ExportMALXML(st, u, "anime", &buf)
	if err != nil || n != 1 || skipped != 1 {
		t.Fatalf("MAL export: n=%d skipped=%d err=%v", n, skipped, err)
	}
	items, err := ParseMALXML(buf.Bytes())
	if err != nil || len(items) != 1 {
		t.Fatalf("MAL re-import: %v items, err %v\n%s", len(items), err, buf.String())
	}
	if it := items[0]; it.Title != "Cowboy Bebop & <Friends>" || it.Status != core.Completed || it.Progress != 26 || it.Score == nil || *it.Score != 90 {
		t.Fatalf("MAL round trip lost data: %+v", it)
	}

	buf.Reset()
	if n, err := ExportLetterboxdCSV(st, u, false, &buf); err != nil || n != 1 {
		t.Fatalf("Letterboxd export: n=%d err=%v", n, err)
	}
	// Letterboxd's importer reads Title / Year / imdbID / Rating10 / WatchedDate columns
	tbl, err := ParseCSV(buf.Bytes())
	if err != nil || len(tbl.Rows) != 1 || tbl.Get(tbl.Rows[0], "Title") != "Inception" || tbl.Get(tbl.Rows[0], "imdbID") != "tt1375666" ||
		tbl.Get(tbl.Rows[0], "Rating10") != "8" || tbl.Get(tbl.Rows[0], "WatchedDate") != "2024-01-02" {
		t.Fatalf("Letterboxd export:\n%s", buf.String())
	}

	buf.Reset()
	if n, err := ExportGoodreadsCSV(st, u, &buf); err != nil || n != 1 {
		t.Fatalf("Goodreads export: n=%d err=%v", n, err)
	}
	items, err = Parse("goodreads", []File{{Name: "goodreads_library_export.csv", Data: buf.Bytes()}}, core.Book)
	if err != nil || len(items) != 1 || items[0].Title != "Dune" || items[0].Status != core.Completed {
		t.Fatalf("Goodreads re-import: %+v err %v\n%s", items, err, buf.String())
	}
	if !strings.Contains(buf.String(), "Frank Herbert") {
		t.Fatalf("author missing:\n%s", buf.String())
	}
}
