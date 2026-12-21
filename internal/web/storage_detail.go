package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Admin → Storage: open a part to see what in it takes the most space, and
// clear one item at a time.

type storageItem struct {
	ID    string `json:"id"`    // what to clear (a title's id, a file name, a folder)
	Label string `json:"label"` // shown
	Sub   string `json:"sub,omitempty"`
	Link  string `json:"link,omitempty"`
	Bytes int64  `json:"bytes"`
	Size  string `json:"size"`
	Clear string `json:"clear,omitempty"` // the button's words ("" = can't be cleared here)
}

const storageTop = 60

// titleRows lists (media id, title, type, bytes) from q, biggest first.
func titleRows(ctx context.Context, db *sql.DB, q string) []storageItem {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []storageItem
	for rows.Next() {
		var id, n int64
		var title, typ string
		if rows.Scan(&id, &title, &typ, &n) != nil || n <= 0 {
			continue
		}
		out = append(out, storageItem{ID: strconv.FormatInt(id, 10), Label: title, Sub: core.MediaType(typ).Info().Name, Bytes: n, Link: "/library/all?q=" + urlq(title)})
	}
	return out
}

func filesIn(dir string) []storageItem {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []storageItem
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, storageItem{ID: e.Name(), Label: e.Name(), Sub: fi.ModTime().Format("2006-01-02 15:04"), Bytes: fi.Size()})
		}
	}
	return out
}

// storageDetail: GET /admin/storage/detail?key=… — the biggest items of one part.
func (s *Server) storageDetail(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	db := s.Store.DB
	key := r.URL.Query().Get("key")
	var items []storageItem
	clear, note := "", ""
	partial := false
	switch key {
	case "meta":
		items = titleRows(ctx, db, `SELECT id, title, type, length(title)+length(description)+length(alt_titles)+length(genres)+length(tags)+length(extra)
			+length(ratings)+length(sources)+length(creators)+length(seasons)+length(studios) AS n FROM media ORDER BY n DESC LIMIT 200`)
		clear = "Trim"
		note = "Trim clears the title's description and extra details (links, notes from the sites); its name, genres, tags and your tracking stay. A metadata refresh fills them in again."
	case "people":
		items = titleRows(ctx, db, `SELECT id, title, type, length(cast_json)+length(staff) AS n FROM media ORDER BY n DESC LIMIT 200`)
		clear = "Clear"
	case "episodes":
		items = titleRows(ctx, db, `SELECT m.id, m.title, m.type, sum(length(x.title)+length(x.synopsis)+length(x.thumb)+length(x.thumb_alt)) AS n
			FROM media_episodes x JOIN media m ON m.id=x.media_id GROUP BY m.id ORDER BY n DESC LIMIT 200`)
		clear = "Clear"
	case "images":
		rows, err := db.QueryContext(ctx, `SELECT id, title, type, cover_local, backdrop_local FROM media WHERE cover_local<>'' OR backdrop_local<>''`)
		if err == nil {
			for rows.Next() {
				var id int64
				var title, typ, c, b string
				if rows.Scan(&id, &title, &typ, &c, &b) != nil {
					continue
				}
				var n int64
				for _, f := range []string{c, b} {
					if f == "" {
						continue
					}
					if p, err := core.SafeJoin(s.Store.ImagesDir(), f); err == nil {
						n += fileSize(p)
					}
				}
				if n > 0 {
					items = append(items, storageItem{ID: strconv.FormatInt(id, 10), Label: title, Sub: core.MediaType(typ).Info().Name, Bytes: n, Link: "/library/all?q=" + urlq(title)})
				}
			}
			_ = rows.Close()
		}
		clear = "Delete"
		note = "Deletes the title's downloaded cover and background; it shows the site's pictures until they're downloaded again. Pictures someone uploaded stay."
	case "cache":
		var all []storageItem
		labels := cacheLabels(ctx, db)
		dl := time.Now().Add(20 * time.Second)
		_ = filepath.WalkDir(s.cacheDir(), func(p string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() && d.Name() == "strips" && p != s.cacheDir() {
				return filepath.SkipDir // listed under Picture strips
			}
			if err != nil || d.IsDir() {
				return nil
			}
			if time.Now().After(dl) {
				partial = true
				return filepath.SkipAll
			}
			if fi, err := d.Info(); err == nil {
				rel, _ := filepath.Rel(s.cacheDir(), p)
				it := storageItem{ID: filepath.ToSlash(rel), Label: "Not linked from a title (search result or removed title)", Sub: d.Name() + " · " + fi.ModTime().Format("2006-01-02"), Bytes: fi.Size()}
				// x-<key>.<ext>: say what the picture shows
				if k := strings.TrimPrefix(strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())), "x-"); k != "" {
					if l, ok := labels[k]; ok {
						it.Label = l.Title + " — " + l.What
						it.Link = "/library/all?q=" + urlq(l.Title)
					}
				}
				all = append(all, it)
			}
			return nil
		})
		items = all
		clear = "Delete"
		note = "Each cached picture shows the title it belongs to and what it is (cover, character, episode…); its file name is underneath. A deleted picture is downloaded again when it's shown."
	case "shots":
		ents, _ := os.ReadDir(filepath.Join(s.Store.DataDir, "users"))
		dl := time.Now().Add(15 * time.Second)
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			n, files, part := dirSize(ctx, filepath.Join(s.Store.DataDir, "users", e.Name()), dl)
			partial = partial || part
			if n > 0 {
				items = append(items, storageItem{ID: e.Name(), Label: e.Name(), Sub: strconv.Itoa(files) + " files", Bytes: n})
			}
		}
		note = "Each person deletes their own screenshots on their Screenshots page."
	case "backups":
		items = filesIn(s.Store.BackupsDir())
		clear = "Delete"
	case "logs":
		for _, n := range []string{core.ErrLogName, core.ErrLogName + ".1"} {
			if b := fileSize(filepath.Join(s.Store.DataDir, n)); b > 0 {
				items = append(items, storageItem{ID: n, Label: n, Bytes: b})
			}
		}
		clear = "Clear"
	case "local":
		rows, err := db.QueryContext(ctx, `SELECT e.local_path, group_concat(DISTINCT m.title), min(m.type) FROM entries e JOIN media m ON m.id=e.media_id WHERE e.local_path<>'' GROUP BY e.local_path`)
		if err == nil {
			type lp struct{ path, titles, typ string }
			var xs []lp
			for rows.Next() {
				var x lp
				if rows.Scan(&x.path, &x.titles, &x.typ) == nil {
					xs = append(xs, x)
				}
			}
			_ = rows.Close()
			dl := time.Now().Add(25 * time.Second)
			for _, x := range xs {
				n, files, part := dirSize(ctx, x.path, dl)
				if part {
					partial = true
					break
				}
				items = append(items, storageItem{ID: x.path, Label: x.titles, Sub: x.path + " · " + strconv.Itoa(files) + " files", Bytes: n, Link: "/library/all?q=" + urlq(strings.Split(x.titles, ",")[0])})
			}
		}
		clear = "Unlink"
		note = "Unlink only removes the link from the entries: GoTracker never deletes your own files."
	case "strips":
		base := filepath.Join(s.cacheDir(), "strips")
		ds, _ := os.ReadDir(base)
		dl := time.Now().Add(20 * time.Second)
		for _, d := range ds {
			if !d.IsDir() {
				continue
			}
			if time.Now().After(dl) {
				partial = true
				break
			}
			dir := filepath.Join(base, d.Name())
			b, n, _ := dirSize(ctx, dir, dl)
			it := storageItem{ID: d.Name(), Label: "A video (made before names were kept)", Sub: strconv.Itoa(n) + " files", Bytes: b}
			var info stripInfo
			if raw, err := os.ReadFile(filepath.Join(dir, "strips.json")); err == nil && json.Unmarshal(raw, &info) == nil && info.Src != "" { // #nosec G304 -- inside the cache folder
				it.Label, it.Sub = filepath.Base(info.Src), filepath.Dir(info.Src)+" · "+it.Sub
			}
			items = append(items, it)
		}
		clear = "Delete"
		note = "Deletes the pictures along that video's seek bar; they're made again the next time it's played or scanned."
	default:
		writeJSON(w, 404, map[string]string{"error": "nothing to show for that part"})
		return
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Bytes > items[j].Bytes })
	total := len(items)
	if len(items) > storageTop {
		items = items[:storageTop]
	}
	for i := range items {
		items[i].Size = humanBytes(items[i].Bytes)
		items[i].Clear = clear
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total, "partial": partial, "note": note})
}

// storageClearItem: POST /admin/storage/clear-item — key + id from the list above.
func (s *Server) storageClearItem(w http.ResponseWriter, r *http.Request) {
	db := s.Store.DB
	key, id := r.FormValue("key"), r.FormValue("id")
	mediaID, _ := strconv.ParseInt(id, 10, 64)
	fail := func(msg string) { writeJSON(w, 400, map[string]string{"error": msg}) }
	// a file name inside one folder (no paths)
	inDir := func(dir string) (string, bool) {
		if id == "" || id != filepath.Base(id) || strings.ContainsAny(id, `/\:`) || strings.HasPrefix(id, ".") {
			return "", false
		}
		p, err := core.SafeJoin(dir, id)
		return p, err == nil
	}
	msg := ""
	switch key {
	case "meta":
		if _, err := db.Exec(`UPDATE media SET description='', extra=CASE WHEN json_valid(extra) AND json_extract(extra,'$.trailer_custom') IS NOT NULL THEN json_object('trailer_custom', json_extract(extra,'$.trailer_custom')) ELSE '{}' END WHERE id=?`, mediaID); err != nil {
			fail(err.Error())
			return
		}
		msg = "Trimmed"
	case "people":
		_, _ = db.Exec(`UPDATE media SET cast_json='[]', staff='[]' WHERE id=?`, mediaID)
		s.resetPeople()
		msg = "Cast & crew cleared"
	case "episodes":
		_, _ = db.Exec(`DELETE FROM media_episodes WHERE media_id=?`, mediaID)
		msg = "Episode list cleared"
	case "images":
		var c, b string
		if db.QueryRow(`SELECT cover_local, backdrop_local FROM media WHERE id=?`, mediaID).Scan(&c, &b) != nil {
			fail("No such title")
			return
		}
		for _, f := range []string{c, b} {
			var used int
			_ = db.QueryRow(`SELECT count(*) FROM entries WHERE custom_cover=? OR custom_backdrop=?`, f, f).Scan(&used)
			if f == "" || used > 0 {
				continue
			}
			if p, err := core.SafeJoin(s.Store.ImagesDir(), f); err == nil {
				_ = os.Remove(p) // #nosec G703 -- joined safely inside the images folder
			}
		}
		_, _ = db.Exec(`UPDATE media SET cover_local='', backdrop_local='' WHERE id=?`, mediaID)
		msg = "Pictures deleted"
	case "cache":
		rel := filepath.FromSlash(id)
		if id == "" || strings.Contains(id, "..") || filepath.IsAbs(rel) {
			fail("Not a cached picture")
			return
		}
		p, err := core.SafeJoin(s.cacheDir(), rel)
		if err != nil {
			fail("Not a cached picture")
			return
		}
		_ = os.Remove(p) // #nosec G703 -- joined safely inside the cache folder
		msg = "Deleted"
	case "backups":
		p, ok := inDir(s.Store.BackupsDir())
		if !ok {
			fail("Not a backup")
			return
		}
		_ = os.Remove(p) // #nosec G703 -- a file name inside the backups folder
		msg = "Backup deleted"
	case "logs":
		if id != core.ErrLogName && id != core.ErrLogName+".1" {
			fail("Not a log")
			return
		}
		var logFile string
		if id == core.ErrLogName {
			logFile = core.ErrLogName
		} else {
			logFile = core.ErrLogName + ".1"
		}
		p := filepath.Join(s.Store.DataDir, logFile)
		if logFile == core.ErrLogName {
			_ = os.Truncate(p, 0) // #nosec G703 -- the data folder's own log
		} else {
			_ = os.Remove(p) // #nosec G703 -- the data folder's own old log
		}
		msg = "Cleared"
	case "local":
		res, err := db.Exec(`UPDATE entries SET local_path='' WHERE local_path=?`, id)
		if err != nil {
			fail(err.Error())
			return
		}
		n, _ := res.RowsAffected()
		msg = "Unlinked from " + strconv.FormatInt(n, 10) + " entries (the files weren't touched)"
	case "strips":
		if id == "" || strings.ContainsAny(id, `/\.`) {
			fail("Not a picture strip")
			return
		}
		_ = os.RemoveAll(filepath.Join(s.cacheDir(), "strips", id)) // #nosec G703 -- one folder name inside the cache's strips folder
		msg = "Deleted"
	default:
		fail("That part can't be cleared here")
		return
	}
	storageAllMu.Lock()
	storageAll.parts = nil
	storageAllMu.Unlock()
	storageMu.Lock()
	storageCache = map[string]storageCacheEntry{}
	storageMu.Unlock()
	core.Logf("Storage: %s (%s %s)", msg, key, id)
	writeJSON(w, 200, map[string]any{"ok": msg})
}
