package apis

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// MyAnimeList (public list JSON)

// MALPull reads a public MyAnimeList list via the list page's JSON endpoint (no key).
func MALPull(ctx context.Context, username string, job *core.Job) ([]imports.Item, error) {
	if username == "" {
		return nil, errors.New("MyAnimeList username required")
	}
	var out []imports.Item
	for _, kind := range []string{"anime", "manga"} {
		n := 0
		for offset := 0; offset < 20000; offset += 300 {
			var rows []map[string]any
			u := fmt.Sprintf("https://myanimelist.net/%slist/%s/load.json?status=7&offset=%d", kind, url.PathEscape(username), offset)
			if err := meta.GetJSON(ctx, u, &rows, nil); err != nil {
				var he *meta.HTTPError
				if errors.As(err, &he) && he.Status == 400 && offset == 0 && kind == "manga" {
					break
				}
				if offset == 0 && kind == "anime" {
					return nil, fmt.Errorf("could not read MAL list (is it public?): %w", err)
				}
				break
			}
			for _, r := range rows {
				out = append(out, malRow(kind, r))
				n++
			}
			if len(rows) < 300 {
				break
			}
		}
		logf(job, "MyAnimeList %s: %d entries", kind, n)
	}
	return out, nil
}

func anyStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "1"
		}
	}
	return ""
}

func anyInt(v any) int { n, _ := strconv.Atoi(strings.SplitN(anyStr(v), ".", 2)[0]); return n }

func malDate(s string) string {
	// MAL uses the user's date format (often MM-DD-YY)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if d := core.NormDate(s); d != "" {
		return d
	}
	if t, err := time.Parse("01-02-06", s); err == nil {
		return t.Format("2006-01-02")
	}
	if t, err := time.Parse("02-01-06", s); err == nil {
		return t.Format("2006-01-02")
	}
	return ""
}

func malRow(kind string, r map[string]any) imports.Item {
	it := imports.Item{Score: imports.ScorePtr(float64(anyInt(r["score"])) * 10), Notes: anyStr(r["tags"]), IsAdult: false}
	statusMap := map[int]core.Status{1: core.Current, 2: core.Completed, 3: core.Paused, 4: core.Dropped, 6: core.Planned}
	it.Status = statusMap[anyInt(r["status"])]
	if it.Status == "" {
		it.Status = core.Planned
	}
	if kind == "anime" {
		it.Type = core.Anime
		it.Title = firstNonEmpty(anyStr(r["anime_title_eng"]), anyStr(r["anime_title"]))
		it.OriginalTitle = anyStr(r["anime_title"])
		it.Progress, it.Total = anyInt(r["num_watched_episodes"]), anyInt(r["anime_num_episodes"])
		id := anyStr(r["anime_id"])
		it.AddID("mal", id, "https://myanimelist.net/anime/"+id)
		it.Cover = anyStr(r["anime_image_path"])
		if anyStr(r["is_rewatching"]) == "1" {
			it.Status = core.Repeating
		}
		it.StartDate, it.EndDate = malDate(anyStr(r["start_date_string"])), malDate(anyStr(r["finish_date_string"]))
	} else {
		it.Type = core.Manga
		it.Title = firstNonEmpty(anyStr(r["manga_english"]), anyStr(r["manga_title"]))
		it.OriginalTitle = anyStr(r["manga_title"])
		it.Progress, it.Total = anyInt(r["num_read_chapters"]), anyInt(r["manga_num_chapters"])
		id := anyStr(r["manga_id"])
		it.AddID("mal", id, "https://myanimelist.net/manga/"+id)
		it.Cover = anyStr(r["manga_image_path"])
		if anyStr(r["is_rereading"]) == "1" {
			it.Status = core.Repeating
		}
		it.StartDate, it.EndDate = malDate(anyStr(r["start_date_string"])), malDate(anyStr(r["finish_date_string"]))
	}
	// image path is a small thumbnail; strip resize part for a larger one
	it.Cover = regexp.MustCompile(`/r/\d+x\d+`).ReplaceAllString(it.Cover, "")
	if i := strings.Index(it.Cover, "?"); i > 0 {
		it.Cover = it.Cover[:i]
	}
	if it.Status == core.Completed && it.Progress == 0 {
		it.Progress = it.Total
	}
	return it
}
