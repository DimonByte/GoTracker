package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
)

// cacheLabel says what a cached picture shows, found from the links kept in each title's metadata.
type cacheLabel struct {
	What  string // "Frieren (character)", "Cover", "Episode 3 · The Journey's End"
	Title string // the tracked title it belongs to
}

// cacheLabels maps cache keys (see cacheKey) to what the picture is. Pictures
// that aren't linked from any title (search results, removed titles) aren't in it.
func cacheLabels(ctx context.Context, db *sql.DB) map[string]cacheLabel {
	out := map[string]cacheLabel{}
	add := func(u, what, title string) {
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			if _, ok := out[cacheKey(u)]; !ok {
				out[cacheKey(u)] = cacheLabel{What: what, Title: title}
			}
		}
	}
	rows, err := db.QueryContext(ctx, `SELECT title, cover_url, backdrop_url, cast_json, staff, seasons, extra FROM media`)
	if err == nil {
		for rows.Next() {
			var title, cover, back, cast, staff, seasons, extra string
			if rows.Scan(&title, &cover, &back, &cast, &staff, &seasons, &extra) != nil {
				continue
			}
			add(cover, "Cover", title)
			add(back, "Background", title)
			for _, js := range []string{cast, staff, seasons, extra} {
				var v any
				if json.Unmarshal([]byte(js), &v) == nil {
					walkLinks(v, "", func(u, name string) {
						what := "Picture"
						if name != "" {
							what = name
						}
						add(u, what, title)
					})
				}
			}
		}
		_ = rows.Close()
	}
	rows, err = db.QueryContext(ctx, `SELECT m.title, x.abs, x.title, x.thumb FROM media_episodes x JOIN media m ON m.id=x.media_id WHERE x.thumb<>''`)
	if err == nil {
		for rows.Next() {
			var title, ep, thumb string
			var n int
			if rows.Scan(&title, &n, &ep, &thumb) != nil {
				continue
			}
			what := "Episode " + strconv.Itoa(n)
			if ep != "" {
				what += " · " + ep
			}
			add(thumb, what, title)
		}
		_ = rows.Close()
	}
	return out
}

// walkLinks calls fn for every link in v, with the name of the thing it belongs
// to (the nearest object's "name", "title" or "character").
func walkLinks(v any, name string, fn func(u, name string)) {
	switch t := v.(type) {
	case map[string]any:
		for _, k := range []string{"name", "title", "character", "Name", "Title", "Character"} {
			if s, ok := t[k].(string); ok && s != "" {
				name = s
				break
			}
		}
		for _, x := range t {
			walkLinks(x, name, fn)
		}
	case []any:
		for _, x := range t {
			walkLinks(x, name, fn)
		}
	case string:
		fn(t, name)
	}
}
