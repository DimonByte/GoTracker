package web

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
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
	Files                          int  // local files counted
	Partial                        bool // stopped counting local files (too many / too slow)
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
	var st libStorage
	db := s.Store.DB
	_ = db.QueryRowContext(ctx, `SELECT coalesce(sum(length(m.title)+length(m.description)+length(m.cast_json)+length(m.staff)+length(m.extra)+length(m.ratings)+length(m.sources)
		+length(m.alt_titles)+length(m.genres)+length(m.tags)+length(m.creators)+length(m.seasons)),0)
		FROM media m WHERE m.type=? AND m.id IN (SELECT media_id FROM entries WHERE user_id=?)`, t, u.ID).Scan(&st.Metadata)
	var eps int64
	_ = db.QueryRowContext(ctx, `SELECT coalesce(sum(length(x.title)+length(x.synopsis)+length(x.thumb)+length(x.thumb_alt)),0)
		FROM media_episodes x WHERE x.media_id IN (SELECT e.media_id FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND m.type=?)`, u.ID, t).Scan(&eps)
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
			for _, f := range []string{cl, bl} {
				if f != "" {
					if fi, err := os.Stat(filepath.Join(s.Store.ImagesDir(), filepath.FromSlash(f))); err == nil {
						st.Images += fi.Size()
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
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, HasLocal: true, Limit: 100000})
	deadline := time.Now().Add(15 * time.Second)
	seen := map[string]bool{}
	for _, e := range entries {
		p := e.LocalPath
		if p == "" || seen[p] || !s.pathAllowed(u, p) {
			continue
		}
		seen[p] = true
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
