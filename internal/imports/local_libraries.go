package imports

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// openReadOnly opens an SQLite file without modifying it.
func openReadOnly(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil { // #nosec G703 -- a library folder an admin set, or one pathAllowed has checked
		return nil, err
	}
	return sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro&_pragma=busy_timeout(5000)")
}

// dbRows reads a whole table/query into maps keyed by column name.
func dbRows(db *sql.DB, q string, args ...any) ([]map[string]any, error) {
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []map[string]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		m := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				m[c] = string(b)
			} else {
				m[c] = vals[i]
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func tableNames(db *sql.DB) map[string]bool {
	out := map[string]bool{}
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			continue
		}
		out[n] = true
	}
	return out
}

func vs(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "1"
		}
		return "0"
	}
	return fmt.Sprint(v)
}

func vi(v any) int {
	n, _ := strconv.Atoi(strings.SplitN(vs(v), ".", 2)[0])
	return n
}

func vf(v any) float64 {
	f, _ := strconv.ParseFloat(vs(v), 64)
	return f
}

// ======================= Yamtrack database =======================

// IsYamtrackDB reports whether data looks like a Yamtrack SQLite database.
func IsYamtrackDB(path string) bool {
	db, err := openReadOnly(path)
	if err != nil {
		return false
	}
	defer db.Close()
	t := tableNames(db)
	return t["app_item"]
}

// YamtrackUsers lists the usernames inside a Yamtrack database.
func YamtrackUsers(path string) ([]string, error) {
	db, err := openReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	for _, tbl := range []string{"users_user", "auth_user"} {
		if rows, err := dbRows(db, `SELECT username FROM `+tbl+` ORDER BY id`); err == nil {
			var out []string
			for _, r := range rows {
				out = append(out, vs(r["username"]))
			}
			return out, nil
		}
	}
	return nil, errors.New("no user table found")
}

// ParseYamtrackDB reads every tracked item for one Yamtrack user straight from its
// SQLite database (db.sqlite3). The schema is discovered at runtime, so it works
// across Yamtrack versions as long as the app_<type> / app_item layout is kept.
func ParseYamtrackDB(path, username string) ([]Item, error) {
	db, err := openReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tables := tableNames(db)
	if !tables["app_item"] {
		return nil, errors.New("not a Yamtrack database (no app_item table)")
	}
	// user
	userID := ""
	users, _ := YamtrackUsers(path)
	for _, tbl := range []string{"users_user", "auth_user"} {
		if !tables[tbl] {
			continue
		}
		var rows []map[string]any
		if username != "" {
			rows, _ = dbRows(db, `SELECT id FROM `+tbl+` WHERE username=? COLLATE NOCASE`, username)
		} else {
			rows, _ = dbRows(db, `SELECT id FROM `+tbl)
			if len(rows) > 1 {
				return nil, fmt.Errorf("this Yamtrack database has several users (%s) — enter which one to import", strings.Join(users, ", "))
			}
		}
		if len(rows) > 0 {
			userID = vs(rows[0]["id"])
		}
		break
	}
	if userID == "" {
		return nil, fmt.Errorf("Yamtrack user %q not found (users: %s)", username, strings.Join(users, ", "))
	}
	itemRows, err := dbRows(db, `SELECT * FROM app_item`)
	if err != nil {
		return nil, err
	}
	itemsByID := map[string]map[string]any{}
	for _, r := range itemRows {
		itemsByID[vs(r["id"])] = r
	}
	var out []Item
	// TV episodes → progress + history for the parent show
	tvEpisodes := map[string]map[string]string{} // tv row id -> "s|e" -> date
	seasonToTV := map[string]string{}
	if tables["app_season"] {
		if rows, err := dbRows(db, `SELECT * FROM app_season`); err == nil {
			for _, r := range rows {
				if tv := vs(r["related_tv_id"]); tv != "" {
					seasonToTV[vs(r["id"])] = tv
				}
			}
		}
	}
	if tables["app_episode"] {
		if rows, err := dbRows(db, `SELECT * FROM app_episode`); err == nil {
			for _, r := range rows {
				tv := seasonToTV[vs(r["related_season_id"])]
				if tv == "" {
					continue
				}
				it := itemsByID[vs(r["item_id"])]
				key := vs(it["season_number"]) + "|" + vs(it["episode_number"])
				if key == "|" {
					key = vs(r["id"])
				}
				if tvEpisodes[tv] == nil {
					tvEpisodes[tv] = map[string]string{}
				}
				tvEpisodes[tv][key] = core.NormDate(firstNonEmpty(vs(r["end_date"]), vs(r["watch_date"]), vs(r["created_at"])))
			}
		}
	}
	kinds := map[string]core.MediaType{"anime": core.Anime, "manga": core.Manga, "movie": core.Movie, "tv": core.TV, "game": core.Game,
		"book": core.Book, "comic": core.Comic, "boardgame": core.BoardGame}
	names := make([]string, 0, len(kinds))
	for k := range kinds {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, kind := range names {
		tbl := "app_" + kind
		if !tables[tbl] {
			continue
		}
		rows, err := dbRows(db, `SELECT * FROM `+tbl+` WHERE user_id=?`, userID)
		if err != nil {
			continue
		}
		for _, r := range rows {
			itm := itemsByID[vs(r["item_id"])]
			if itm == nil {
				continue
			}
			typ := kinds[kind]
			it := Item{Type: typ, Title: vs(itm["title"]), Status: mapYamStatus(vs(r["status"])), Notes: vs(r["notes"]),
				Progress: vi(r["progress"]), Repeats: vi(r["repeats"]), StartDate: core.NormDate(vs(r["start_date"])), EndDate: core.NormDate(vs(r["end_date"])),
				AddedAt: vs(r["created_at"])}
			if img := vs(itm["image"]); strings.HasPrefix(img, "http") {
				it.Cover = img
			}
			if s := vf(r["score"]); s > 0 {
				it.Score = ScorePtr(s * 10)
			}
			if p, id := yamProvider(vs(itm["source"]), typ, vs(itm["media_id"])); p != "" {
				it.AddID(p, id, "")
			}
			if typ == core.TV {
				if eps := tvEpisodes[vs(r["id"])]; len(eps) > 0 {
					it.Progress = len(eps)
					days := map[string]int{}
					for _, d := range eps {
						if d != "" {
							days[d]++
						}
					}
					for d, n := range days {
						it.Activity = append(it.Activity, core.Activity{Day: d, Kind: "import", Amount: n})
					}
				}
			}
			if typ == core.Movie && it.Status == core.Completed && it.Progress == 0 {
				it.Progress = 1
			}
			if it.Status == "" {
				it.Status = core.Planned
			}
			out = append(out, it)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no tracked items found for that user")
	}
	return out, nil
}

// ======================= Calibre library =======================

// IsCalibreLibrary reports whether dir contains a Calibre metadata.db.
func IsCalibreLibrary(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "metadata.db"))
	return err == nil
}

// ParseCalibre reads a Calibre library folder (metadata.db + book folders).
// Books become owned entries linked to their local file, so they can be opened
// in GoTracker's reader or in Calibre/another app.
func ParseCalibre(dir string) ([]Item, error) {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	db, err := openReadOnly(filepath.Join(dir, "metadata.db"))
	if err != nil {
		return nil, fmt.Errorf("no Calibre library here (metadata.db not found): %w", err)
	}
	defer db.Close()
	books, err := dbRows(db, `SELECT id, title, pubdate, path, has_cover, timestamp FROM books`)
	if err != nil {
		return nil, fmt.Errorf("reading Calibre database: %w", err)
	}
	multi := func(q string) map[string][]string {
		out := map[string][]string{}
		rows, err := dbRows(db, q)
		if err != nil {
			return out
		}
		for _, r := range rows {
			out[vs(r["book"])] = append(out[vs(r["book"])], vs(r["v"]))
		}
		return out
	}
	authors := multi(`SELECT l.book AS book, a.name AS v FROM books_authors_link l JOIN authors a ON a.id=l.author ORDER BY l.id`)
	tags := multi(`SELECT l.book AS book, t.name AS v FROM books_tags_link l JOIN tags t ON t.id=l.tag`)
	ratings := multi(`SELECT l.book AS book, r.rating AS v FROM books_ratings_link l JOIN ratings r ON r.id=l.rating`)
	comments := multi(`SELECT book, text AS v FROM comments`)
	publishers := multi(`SELECT l.book AS book, p.name AS v FROM books_publishers_link l JOIN publishers p ON p.id=l.publisher`)
	series := multi(`SELECT l.book AS book, s.name AS v FROM books_series_link l JOIN series s ON s.id=l.series`)
	formats := map[string][][2]string{}
	if rows, err := dbRows(db, `SELECT book, format, name FROM data`); err == nil {
		for _, r := range rows {
			formats[vs(r["book"])] = append(formats[vs(r["book"])], [2]string{strings.ToLower(vs(r["format"])), vs(r["name"])})
		}
	}
	idents := map[string]map[string]string{}
	if rows, err := dbRows(db, `SELECT book, type, val FROM identifiers`); err == nil {
		for _, r := range rows {
			b := vs(r["book"])
			if idents[b] == nil {
				idents[b] = map[string]string{}
			}
			idents[b][vs(r["type"])] = vs(r["val"])
		}
	}
	// "read" custom column (common setup: a Yes/No column named read / #read)
	read := map[string]bool{}
	if rows, err := dbRows(db, `SELECT id, label, datatype FROM custom_columns`); err == nil {
		for _, c := range rows {
			if lbl := strings.ToLower(vs(c["label"])); (lbl == "read" || lbl == "isread" || lbl == "finished") && vs(c["datatype"]) == "bool" {
				if rr, err := dbRows(db, `SELECT book, value FROM custom_column_`+vs(c["id"])); err == nil {
					for _, x := range rr {
						read[vs(x["book"])] = vs(x["value"]) == "1"
					}
				}
			}
		}
	}
	pref := map[string]int{"epub": 0, "kepub": 1, "azw3": 2, "mobi": 3, "pdf": 4, "cbz": 5, "cbr": 6, "cb7": 7, "fb2": 8, "txt": 9}
	var out []Item
	for _, b := range books {
		id := vs(b["id"])
		rel := filepath.FromSlash(vs(b["path"]))
		it := Item{Type: core.Book, Title: vs(b["title"]), Creators: authors[id], Owned: true, Status: core.Planned,
			Year: core.YearOf(vs(b["pubdate"])), AddedAt: core.NormDate(vs(b["timestamp"]))}
		if it.Year < 1000 || it.Year == 101 {
			it.Year = 0
		}
		if read[id] {
			it.Status = core.Completed
		}
		for _, t := range tags[id] {
			lt := strings.ToLower(t)
			switch {
			case lt == "manga" || lt == "manhwa" || lt == "manhua":
				it.Type = core.Manga
			case lt == "comic" || lt == "comics" || lt == "graphic novel":
				it.Type = core.Comic
			case lt == "fanfiction" || lt == "fanfic" || lt == "fan fiction" || strings.Contains(lt, "archiveofourown") || lt == "ao3" || strings.Contains(lt, "fanfiction.net"):
				it.Type = core.Fanfic
			case lt == "read" || lt == "finished":
				it.Status = core.Completed
			case lt == "reading" || lt == "currently-reading":
				it.Status = core.Current
			}
		}
		it.Genres = tags[id]
		if r := ratings[id]; len(r) > 0 {
			it.Score = ScorePtr(vf(r[0]) * 10) // Calibre stores 0-10 (2 per star)
		}
		if c := comments[id]; len(c) > 0 {
			it.Description = c[0]
		}
		if p := publishers[id]; len(p) > 0 {
			it.Publisher = p[0]
		}
		if s := series[id]; len(s) > 0 {
			it.Lists = []string{"Series: " + s[0]}
		}
		if fs := formats[id]; len(fs) > 0 {
			sort.Slice(fs, func(i, j int) bool { return prefOr(pref, fs[i][0]) < prefOr(pref, fs[j][0]) })
			it.LocalPath = filepath.Join(dir, rel, fs[0][1]+"."+fs[0][0])
			it.OwnedFormat = "eBook (" + strings.ToUpper(fs[0][0]) + ")"
			if fs[0][0] == "cbz" || fs[0][0] == "cbr" {
				if it.Type == core.Book {
					it.Type = core.Comic
				}
			}
		}
		if vs(b["has_cover"]) == "1" {
			it.CoverFile = filepath.Join(dir, rel, "cover.jpg")
		}
		for k, v := range idents[id] {
			switch k {
			case "isbn":
				it.AddID("isbn", v, "")
			case "goodreads":
				it.AddID("goodreads", v, "https://www.goodreads.com/book/show/"+v)
			case "google":
				it.AddID("googlebooks", v, "https://books.google.com/books?id="+v)
			case "openlibrary":
				it.AddID("openlibrary", v, "https://openlibrary.org/works/"+v)
			}
		}
		it.AddID("calibre", vs(b["id"])+"@"+filepath.Base(dir), "")
		out = append(out, it)
	}
	return out, nil
}

func prefOr(m map[string]int, k string) int {
	if v, ok := m[k]; ok {
		return v
	}
	return 99
}
