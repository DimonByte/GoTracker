package web

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// How much disk space one library takes: its metadata in the database,
// downloaded covers and backgrounds, cached pictures (cast, episode
// thumbnails…) and the local files linked to its entries.

type libStorage struct {
	Metadata, Images, Cache, Local int64
	Files                          int                     // local files counted
	Partial                        bool                    // stopped counting local files (too many / too slow)
	Titles                         map[int64]*titleStorage // by media id: what each title takes
}

// titleStorage is one title's share: its covers and its local files.
type titleStorage struct {
	MediaID, EntryID int64
	Title            string
	Images, Local    int64
	Files            int
	Path             string
}

type storageCacheEntry struct {
	at  time.Time
	val libStorage
}

var (
	storageMu    sync.Mutex
	storageCache = map[string]storageCacheEntry{}
)

func (s *Server) libraryStorage(ctx context.Context, u *core.User, t core.MediaType) libStorage {
	key := string(t) + "|" + itoa(u.ID)
	storageMu.Lock()
	if c, ok := storageCache[key]; ok && time.Since(c.at) < 10*time.Minute {
		storageMu.Unlock()
		return c.val
	}
	storageMu.Unlock()
	st := libStorage{Titles: map[int64]*titleStorage{}}
	db := s.Store.DB
	_ = db.QueryRowContext(ctx, `SELECT coalesce(sum(length(m.title)+length(m.description)+length(m.cast_json)+length(m.staff)+length(m.extra)+length(m.ratings)+length(m.sources)
		+length(m.alt_titles)+length(m.genres)+length(m.tags)+length(m.creators)+length(m.seasons)),0)
		FROM media m WHERE m.type=? AND m.id IN (SELECT media_id FROM entries WHERE user_id=?)`, t, u.ID).Scan(&st.Metadata)
	var eps int64
	_ = db.QueryRowContext(ctx, `SELECT coalesce(sum(length(x.title)+length(x.synopsis)+length(x.thumb)+length(x.thumb_alt)),0)
		FROM media_episodes x WHERE x.media_id IN (SELECT e.media_id FROM entries e JOIN media m ON m.id=e.media_id AND`+core.AgeOK+` WHERE e.user_id=? AND m.type=?)`, u.ID, t).Scan(&eps)
	st.Metadata += eps
	// images and cached pictures
	rows, err := db.QueryContext(ctx, `SELECT m.id, m.cover_local, m.backdrop_local, m.cover_url, m.backdrop_url, m.cast_json, m.staff, m.extra
		FROM media m WHERE m.type=? AND m.id IN (SELECT media_id FROM entries WHERE user_id=?)`, t, u.ID)
	keys := map[string]bool{}
	var mediaIDs []int64
	if err == nil {
		for rows.Next() {
			var id int64
			var cl, bl, cu, bu, cast, staff, extra string
			if rows.Scan(&id, &cl, &bl, &cu, &bu, &cast, &staff, &extra) != nil {
				continue
			}
			mediaIDs = append(mediaIDs, id)
			ts := &titleStorage{MediaID: id}
			st.Titles[id] = ts
			for _, f := range []string{cl, bl} {
				if f != "" {
					if fi, err := os.Stat(filepath.Join(s.Store.ImagesDir(), filepath.FromSlash(f))); err == nil {
						st.Images += fi.Size()
						ts.Images += fi.Size()
					}
				}
			}
			for _, txt := range []string{cu, bu, cast, staff, extra} {
				for _, u := range reURL.FindAllString(jsonEsc.Replace(txt), -1) {
					keys[cacheKey(u)] = true
				}
			}
		}
		_ = rows.Close()
	}
	for _, id := range mediaIDs {
		for _, ep := range s.Store.MediaEpisodes(id) {
			for _, u := range []string{ep.Thumb, ep.ThumbAlt} {
				if strings.HasPrefix(u, "http") {
					keys[cacheKey(u)] = true
				}
			}
		}
	}
	for k := range keys {
		if len(k) < 2 {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(s.cacheDir(), k[:2], "x-"+k+".*"))
		for _, p := range matches {
			if fi, err := os.Stat(p); err == nil {
				st.Cache += fi.Size()
			}
		}
	}
	// local files (at most ~15 seconds / 200,000 files)
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Limit: 100000})
	for _, e := range all {
		if e.Media == nil {
			continue
		}
		ts := st.Titles[e.Media.ID]
		if ts == nil {
			ts = &titleStorage{MediaID: e.Media.ID}
			st.Titles[e.Media.ID] = ts
		}
		ts.EntryID, ts.Title, ts.Path = e.ID, e.Media.Title, e.LocalPath
	}
	deadline := time.Now().Add(15 * time.Second)
	seen := map[string]bool{}
	type place struct {
		media int64
		path  string
	}
	var places []place
	mediaOf := map[int64]int64{}
	for _, e := range all {
		if e.Media != nil {
			places, mediaOf[e.ID] = append(places, place{e.Media.ID, e.LocalPath}), e.Media.ID
		}
	}
	for _, l := range s.Store.EntryLinks(u.ID, 0) { // and the folders linked to them
		if id := mediaOf[l.EntryID]; id > 0 {
			places = append(places, place{id, l.Path})
		}
	}
	for _, x := range places {
		p := x.path
		if p == "" || seen[p] || !s.pathAllowed(u, p) {
			continue
		}
		seen[p] = true
		ts := st.Titles[x.media]
		_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if time.Now().After(deadline) || st.Files > 200000 {
				st.Partial = true
				return filepath.SkipAll
			}
			if !d.IsDir() {
				if fi, err := d.Info(); err == nil {
					st.Local += fi.Size()
					st.Files++
					if ts != nil {
						ts.Local += fi.Size()
						ts.Files++
					}
				}
			}
			return nil
		})
		if st.Partial {
			break
		}
	}
	storageMu.Lock()
	storageCache[key] = storageCacheEntry{time.Now(), st}
	storageMu.Unlock()
	return st
}

// libraryStorageJSON answers GET /library/{type}/storage.
func (s *Server) libraryStorageJSON(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.PathValue("type"))
	if !t.Valid() {
		writeJSON(w, 404, map[string]string{"error": "unknown library"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	st := s.libraryStorage(ctx, u, t)
	writeJSON(w, 200, map[string]any{"metadata": humanBytes(st.Metadata), "images": humanBytes(st.Images), "cache": humanBytes(st.Cache),
		"local": humanBytes(st.Local), "files": st.Files, "partial": st.Partial, "total": humanBytes(st.Metadata + st.Images + st.Cache + st.Local)})
}

// libraryStoragePage: GET /storage/{type} — what one library takes, and the
// titles that take the most.
func (s *Server) libraryStoragePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.PathValue("type"))
	if !t.Valid() {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if r.URL.Query().Get("fresh") == "1" {
		storageMu.Lock()
		delete(storageCache, string(t)+"|"+itoa(u.ID))
		storageMu.Unlock()
	}
	st := s.libraryStorage(ctx, u, t)
	var rows []*titleStorage
	for _, ts := range st.Titles {
		if ts.EntryID > 0 && ts.Images+ts.Local > 0 {
			rows = append(rows, ts)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i].Images+rows[i].Local, rows[j].Images+rows[j].Local
		if a != b {
			return a > b
		}
		return rows[i].Title < rows[j].Title
	})
	total := st.Metadata + st.Images + st.Cache + st.Local
	parts := []map[string]any{
		{"Label": "Local files", "Size": humanBytes(st.Local), "Pct": pctOf(st.Local, total), "Key": "local", "Note": "The files linked to entries (on your drives, not in GoTracker's data folder)"},
		{"Label": "Covers and backgrounds", "Size": humanBytes(st.Images), "Pct": pctOf(st.Images, total), "Key": "images", "Note": "Downloaded pictures of each title"},
		{"Label": "Image cache", "Size": humanBytes(st.Cache), "Pct": pctOf(st.Cache, total), "Key": "cache", "Note": "Cast photos, episode thumbnails and other cached pictures"},
		{"Label": "Metadata", "Size": humanBytes(st.Metadata), "Pct": pctOf(st.Metadata, total), "Key": "meta", "Note": "Descriptions, cast, episode lists in the database"},
	}
	data := map[string]any{"Type": t, "Info": t.Info(), "Total": humanBytes(total), "Parts": parts, "Rows": rows,
		"Files": st.Files, "Partial": st.Partial, "Admin": u.IsAdmin}
	s.render(w, "libstorage", s.page(r, t.Info().Name+" storage", string(t), data))
}

func pctOf(a, b int64) int {
	if b <= 0 {
		return 0
	}
	return int(a * 100 / b)
}
