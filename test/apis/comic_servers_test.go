package apis_test

import (
	"context"
	"testing"

	. "gotracker/internal/apis"
	"gotracker/internal/core"
	"gotracker/internal/meta"
)

func TestKomgaPull(t *testing.T) {
	series := func(lib, name, status, dir string, total, read int, link string) map[string]any {
		return map[string]any{"libraryId": lib, "name": name, "booksCount": total, "booksReadCount": read,
			"metadata":      map[string]any{"title": name, "status": status, "readingDirection": dir, "links": []map[string]string{{"url": link}}},
			"booksMetadata": map[string]any{"releaseDate": "2009-04-01", "authors": []map[string]string{{"name": "A. Writer", "role": "writer"}, {"name": "A. Letterer", "role": "letterer"}}}}
	}
	srv := serve(t, map[string]any{
		"/api/v1/libraries": []map[string]string{{"id": "a", "name": "Manga"}, {"id": "b", "name": "Shelf"}},
		"/api/v1/series": map[string]any{"last": true, "content": []any{
			series("a", "Harbour", "ENDED", "", 10, 10, "https://anilist.co/manga/30002/harbour"),
			series("b", "Lamp", "ONGOING", "", 5, 5, ""),
			series("b", "Tide", "ENDED", "RIGHT_TO_LEFT", 4, 0, "https://example.com/manga/5"),
		}},
	})
	if _, err := KomgaPull(context.Background(), srv.URL, "k", nil); err == nil {
		t.Fatal("a local address was reached without meta.AllowLocal")
	}
	items, err := KomgaPull(meta.AllowLocal(context.Background()), srv.URL, "k", nil)
	if err != nil || len(items) != 3 {
		t.Fatal(err, items)
	}
	if h := items[0]; h.Type != core.Manga || h.Status != core.Completed || h.ExtID("anilist") != "30002" || h.Year != 2009 || len(h.Creators) != 1 || h.Notes != "Read 10 of 10 books in Komga" {
		t.Errorf("%+v", h)
	}
	if l := items[1]; l.Type != core.Comic || l.Status != core.Current {
		t.Errorf("a series still coming out was called finished: %+v", l)
	}
	if d := items[2]; d.Type != core.Manga || d.Status != core.Planned || len(d.IDs) != 0 {
		t.Errorf("%+v", d)
	}
}

func TestKavitaPull(t *testing.T) {
	srv := serve(t, map[string]any{
		"/api/Plugin/authenticate": map[string]string{"token": "jwt"},
		"/api/Library/libraries":   []map[string]any{{"id": 1, "name": "Manga", "type": 0}, {"id": 2, "name": "Books", "type": 2}, {"id": 3, "name": "Pictures", "type": 3}},
		"/api/Series/all-v2": []map[string]any{
			{"name": "Harbour", "libraryId": 1, "pages": 200, "pagesRead": 200, "aniListId": 30002, "malId": 2, "hasUserRated": true, "userRating": 4.5},
			{"name": "A Novel", "libraryId": 2, "pages": 300, "pagesRead": 300, "latestReadDate": "2026-03-04T10:00:00"},
			{"name": "Holiday", "libraryId": 3, "pages": 9, "pagesRead": 1},
		},
	})
	items, err := KavitaPull(meta.AllowLocal(context.Background()), srv.URL, "k", nil)
	if err != nil || len(items) != 2 {
		t.Fatal(err, items)
	}
	if h := items[0]; h.Type != core.Manga || h.Status != core.Current || h.ExtID("mal") != "2" || h.Score == nil || *h.Score != 90 {
		t.Errorf("%+v", h)
	}
	if n := items[1]; n.Type != core.Book || n.Status != core.Completed || n.EndDate != "2026-03-04" {
		t.Errorf("%+v", n)
	}
}
