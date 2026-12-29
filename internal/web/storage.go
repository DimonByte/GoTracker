package web

import (
	"context"
	"fmt"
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

// Admin → Storage: what takes up space, in the database and in the data
// folder, with a way to clear the parts that can be fetched again.

type storagePart struct {
	Key, Label, Note string
	Bytes            int64
	Size             string
	Files            int
	Clear            string // what ticking it clears ("" = can't be cleared here)
	Partial          bool
}

var (
	storageAllMu sync.Mutex
	storageAll   struct {
		at    time.Time
		parts []storagePart
	}
)

func dirSize(ctx context.Context, root string, deadline time.Time) (int64, int, bool) {
	var total int64
	n, partial := 0, false
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil || time.Now().After(deadline) {
			partial = true
			return filepath.SkipAll
		}
		if !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
				n++
			}
		}
		return nil
	})
	return total, n, partial
}

func fileSize(p string) int64 {
	if fi, err := os.Stat(p); err == nil { // #nosec G703 -- paths inside the data folder
		return fi.Size()
	}
	return 0
}

// storageParts measures everything (kept for two minutes).
// i18n: text
func (s *Server) storageParts(ctx context.Context, fresh bool) []storagePart {
	storageAllMu.Lock()
	if !fresh && storageAll.parts != nil && time.Since(storageAll.at) < 2*time.Minute {
		p := storageAll.parts
		storageAllMu.Unlock()
		return p
	}
	storageAllMu.Unlock()
	db := s.Store.DB
	var meta, people, eps int64
	_ = db.QueryRowContext(ctx, `SELECT coalesce(sum(length(title)+length(description)+length(alt_titles)+length(genres)+length(tags)+length(extra)
		+length(ratings)+length(sources)+length(creators)+length(seasons)+length(studios)),0) FROM media`).Scan(&meta)
	_ = db.QueryRowContext(ctx, `SELECT coalesce(sum(length(cast_json)+length(staff)),0) FROM media`).Scan(&people)
	_ = db.QueryRowContext(ctx, `SELECT coalesce(sum(length(title)+length(synopsis)+length(thumb)+length(thumb_alt)),0) FROM media_episodes`).Scan(&eps)
	dbPath := filepath.Join(s.Store.DataDir, "gotracker.db")
	dbBytes := fileSize(dbPath) + fileSize(dbPath+"-wal")
	if s.Store.Encrypted() {
		dbBytes = fileSize(dbPath + ".enc")
	}
	rest := dbBytes - meta - people - eps
	if rest < 0 {
		rest = 0
	}
	deadline := time.Now().Add(20 * time.Second)
	imgB, imgN, imgP := dirSize(ctx, s.Store.ImagesDir(), deadline)
	cacheB, cacheN, cacheP := dirSize(ctx, s.cacheDir(), deadline)
	// picture strips live in the cache folder but are their own part
	stripB, stripN, stripP := dirSize(ctx, filepath.Join(s.cacheDir(), "strips"), deadline)
	cacheB, cacheN = max(0, cacheB-stripB), max(0, cacheN-stripN)
	shotB, shotN, shotP := dirSize(ctx, filepath.Join(s.Store.DataDir, "users"), deadline)
	backB, backN, backP := dirSize(ctx, s.Store.BackupsDir(), deadline)
	logB := fileSize(filepath.Join(s.Store.DataDir, core.ErrLogName)) + fileSize(filepath.Join(s.Store.DataDir, core.ErrLogName+".1"))
	// local files linked to entries (everyone's), counted once per folder
	var localB int64
	localN, localP := 0, false
	if rows, err := db.QueryContext(ctx, `SELECT DISTINCT local_path FROM entries WHERE local_path<>''`); err == nil {
		var paths []string
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil {
				paths = append(paths, p)
			}
		}
		_ = rows.Close()
		sort.Strings(paths)
		ldl := time.Now().Add(20 * time.Second)
		last := ""
		for _, p := range paths {
			if last != "" && strings.HasPrefix(p, last+string(filepath.Separator)) {
				continue // inside a folder already counted
			}
			last = p
			b, n, part := dirSize(ctx, p, ldl)
			localB += b
			localN += n
			if part {
				localP = true
				break
			}
		}
	}
	parts := []storagePart{
		{Key: "meta", Label: "Metadata text", Bytes: meta, Note: "Titles, descriptions, genres, tags, ratings and the rest of what the metadata sites give, in the database"},
		{Key: "people", Label: "Cast, characters & crew", Bytes: people, Clear: "people", Note: "Names, roles and picture links of everyone in each title, in the database. Filled in again when the metadata is refreshed"},
		{Key: "episodes", Label: "Episode lists", Bytes: eps, Clear: "episodes", Note: "Episode and chapter titles, synopses and thumbnail links, in the database. Fetched again when an entry is opened or refreshed"},
		{Key: "dbrest", Label: "Your tracking & the rest of the database", Bytes: rest, Note: "Entries, history, lists, settings, indexes and free pages (compacting reclaims those)"},
		{Key: "images", Label: "Covers & backgrounds", Bytes: imgB, Files: imgN, Partial: imgP, Clear: "covers", Note: "Downloaded covers and backgrounds, and pictures you uploaded (uploads are never cleared here)"},
		{Key: "cache", Label: "Cached pictures", Bytes: cacheB, Files: cacheN, Partial: cacheP, Clear: "cache", Note: cacheClearNote(s.keepLibraryCache())},
		{Key: "strips", Label: "Picture strips", Bytes: stripB, Files: stripN, Partial: stripP, Clear: "strips", Note: "Small pictures along each video for the seek bar's preview (Admin → Streaming). Made again in the background when they're gone"},
		{Key: "shots", Label: "Screenshots", Bytes: shotB, Files: shotN, Partial: shotP, Note: "Everyone's screenshots from the video player (each person manages their own on the Screenshots page)"},
		{Key: "backups", Label: "Backups", Bytes: backB, Files: backN, Partial: backP, Clear: "backups", Note: "Database backups. Clearing keeps the newest one"},
		{Key: "logs", Label: "Error log", Bytes: logB, Clear: "logs", Note: "err.log in the data folder"},
		{Key: "local", Label: "Local files linked to entries", Bytes: localB, Files: localN, Partial: localP, Note: "Your own videos, books and games that entries link to. GoTracker never deletes these"},
	}
	for i := range parts {
		parts[i].Size = humanBytes(parts[i].Bytes)
	}
	storageAllMu.Lock()
	storageAll.at, storageAll.parts = time.Now(), parts
	storageAllMu.Unlock()
	return parts
}

// storageJSON: GET /admin/storage.json — the breakdown for the Storage tab.
func (s *Server) storageJSON(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	parts := s.storageParts(ctx, r.URL.Query().Get("fresh") == "1")
	var total, gt int64
	for _, p := range parts {
		total += p.Bytes
		if p.Key != "local" {
			gt += p.Bytes
		}
	}
	writeJSON(w, 200, map[string]any{"parts": parts, "total": humanBytes(total), "gotracker": humanBytes(gt)})
}

// storageClear: POST /admin/storage/clear — clears the ticked parts.
// i18n: text
func (s *Server) storageClear(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	want := map[string]bool{}
	for _, v := range r.Form["clear"] {
		want[v] = true
	}
	if len(want) == 0 && r.FormValue("vacuum") != "on" {
		redirectMsg(w, r, "/admin#storage", "", "Tick what to clear")
		return
	}
	db := s.Store.DB
	var done []string
	if want["cache"] {
		keep := s.keepLibraryCache()
		n := s.emptyCache(r.Context(), keep)
		if keep {
			done = append(done, fmt.Sprintf("%d cached pictures (those of titles in a library kept)", n))
		} else {
			done = append(done, fmt.Sprintf("%d cached pictures", n))
		}
	}
	if want["strips"] {
		n := 0
		if ds, err := os.ReadDir(filepath.Join(s.cacheDir(), "strips")); err == nil {
			for _, d := range ds {
				if d.IsDir() && os.RemoveAll(filepath.Join(s.cacheDir(), "strips", d.Name())) == nil {
					n++
				}
			}
		}
		done = append(done, fmt.Sprintf("picture strips of %d videos", n))
	}
	if want["covers"] {
		n := s.clearDownloadedCovers()
		done = append(done, fmt.Sprintf("%d downloaded covers & backgrounds", n))
	}
	if want["people"] {
		if _, err := db.Exec(`UPDATE media SET cast_json='[]', staff='[]' WHERE cast_json<>'[]' OR staff<>'[]'`); err == nil {
			done = append(done, "cast, characters & crew")
		}
		s.resetPeople()
	}
	if want["episodes"] {
		if _, err := db.Exec(`DELETE FROM media_episodes`); err == nil {
			done = append(done, "episode lists")
		}
	}
	if want["backups"] {
		n := s.clearOldBackups()
		done = append(done, fmt.Sprintf("%d old backups", n))
	}
	if want["logs"] {
		p := filepath.Join(s.Store.DataDir, core.ErrLogName)
		_ = os.Truncate(p, 0) // #nosec G703 -- the data folder's own log
		_ = os.Remove(p + ".1")
		done = append(done, "the error log")
	}
	if r.FormValue("vacuum") == "on" {
		if _, err := db.Exec(`VACUUM`); err == nil {
			done = append(done, "compacted the database")
		}
	}
	storageAllMu.Lock()
	storageAll.parts = nil
	storageAllMu.Unlock()
	storageMu.Lock()
	storageCache = map[string]storageCacheEntry{}
	storageMu.Unlock()
	core.Logf("Storage: cleared %s", strings.Join(done, ", "))
	redirectMsg(w, r, "/admin#storage", "Cleared: "+strings.Join(done, ", "), "")
}

// clearDownloadedCovers deletes the covers and backgrounds downloaded from
// the metadata sites (the titles show the sites' pictures until they're
// downloaded again). Pictures you uploaded, and screenshots, stay.
func (s *Server) clearDownloadedCovers() int {
	db := s.Store.DB
	keep := map[string]bool{}
	for _, q := range []string{`SELECT custom_cover FROM entries WHERE custom_cover<>''`, `SELECT custom_backdrop FROM entries WHERE custom_backdrop<>''`, `SELECT image FROM shots WHERE image<>''`} {
		if rows, err := db.Query(q); err == nil {
			for rows.Next() {
				var f string
				if rows.Scan(&f) == nil {
					keep[f] = true
				}
			}
			_ = rows.Close()
		}
	}
	var files []string
	if rows, err := db.Query(`SELECT cover_local, backdrop_local FROM media WHERE cover_local<>'' OR backdrop_local<>''`); err == nil {
		for rows.Next() {
			var c, b string
			if rows.Scan(&c, &b) == nil {
				for _, f := range []string{c, b} {
					if f != "" && !keep[f] {
						files = append(files, f)
					}
				}
			}
		}
		_ = rows.Close()
	}
	n := 0
	for _, f := range files {
		p, err := core.SafeJoin(s.Store.ImagesDir(), f)
		if err != nil {
			continue
		}
		if os.Remove(p) == nil { // #nosec G703 -- joined safely inside the images folder
			n++
		}
	}
	_, _ = db.Exec(`UPDATE media SET cover_local='', backdrop_local='' WHERE cover_local<>'' OR backdrop_local<>''`)
	return n
}

// clearOldBackups deletes every backup but the newest.
func (s *Server) clearOldBackups() int {
	dir := s.Store.BackupsDir()
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	type bf struct {
		name string
		at   time.Time
	}
	var xs []bf
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if fi, err := e.Info(); err == nil {
			xs = append(xs, bf{e.Name(), fi.ModTime()})
		}
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].at.After(xs[j].at) })
	n := 0
	for i, x := range xs {
		if i == 0 {
			continue
		}
		if os.Remove(filepath.Join(dir, x.name)) == nil { // #nosec G703 -- names listed from the backups folder
			n++
		}
	}
	return n
}
