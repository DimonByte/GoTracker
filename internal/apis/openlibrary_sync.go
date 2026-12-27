package apis

import (
	"context"
	"errors"
	"fmt"
	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
	"net/url"
	"strings"
)

// OpenLibraryPull reads a public Open Library reading log.
func OpenLibraryPull(ctx context.Context, username string, job *core.Job) ([]imports.Item, error) {
	if username == "" {
		return nil, errors.New("Open Library username required")
	}
	shelves := map[string]core.Status{"want-to-read": core.Planned, "currently-reading": core.Current, "already-read": core.Completed}
	var out []imports.Item
	for shelf, st := range shelves {
		for page := 1; page < 200; page++ {
			var res struct {
				Entries []struct {
					Work struct {
						Title       string   `json:"title"`
						Key         string   `json:"key"`
						AuthorNames []string `json:"author_names"`
						FirstYear   int      `json:"first_publish_year"`
						CoverID     int      `json:"cover_id"`
					} `json:"work"`
					LoggedDate string `json:"logged_date"`
				} `json:"reading_log_entries"`
			}
			u := fmt.Sprintf("https://openlibrary.org/people/%s/books/%s.json?page=%d", url.PathEscape(username), shelf, page)
			if err := meta.GetJSON(ctx, u, &res, nil); err != nil {
				if page == 1 && shelf == "want-to-read" {
					return nil, fmt.Errorf("could not read Open Library reading log (is it public?): %w", err)
				}
				logf(job, "Open Library: the %s shelf stopped at page %d: %v", shelf, page, err)
				break
			}
			for _, e := range res.Entries {
				it := imports.Item{Type: core.Book, Title: e.Work.Title, Year: e.Work.FirstYear, Creators: e.Work.AuthorNames, Status: st,
					AddedAt: core.NormDate(strings.ReplaceAll(strings.Split(e.LoggedDate, ",")[0], "/", "-"))}
				if st == core.Completed {
					it.EndDate = it.AddedAt
				}
				if e.Work.CoverID > 0 {
					it.Cover = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", e.Work.CoverID)
				}
				id := strings.TrimPrefix(e.Work.Key, "/works/")
				it.AddID("openlibrary", id, "https://openlibrary.org"+e.Work.Key)
				out = append(out, it)
			}
			if len(res.Entries) < 100 {
				break
			}
		}
	}
	logf(job, "Open Library: %d books", len(out))
	return out, nil
}
