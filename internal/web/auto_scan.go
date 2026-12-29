package web

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
)

// Automatic scans: newly installed Steam / Epic / GOG games and new folders
// in the media folders (books, music, films…) are added by themselves, when
// GoTracker starts and/or every few hours. Linked accounts (Calibre, Plex,
// AniList…) can also sync at startup, on top of their usual interval.

var schedulerStarted atomic.Bool

// autoScanPass runs each user's automatic scans when they are due.
func (s *Server) autoScanPass(ctx context.Context) {
	core.Logf("Automatic scan: checking which libraries are due…")
	startup := schedulerStarted.CompareAndSwap(false, true)
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		st := u.Settings
		if on, unlocked := s.Store.VaultState(u.ID); on && !unlocked {
			continue // its notes and tags couldn't be encrypted until the vault is unlocked
		}
		if startup && st.AutoSyncStartup {
			for _, a := range s.Store.SyncAccounts(u.ID) {
				s.startOnlineJob(u.ID, a.Provider, a.Username, a.Token, imports.Options{UserID: u.ID, Mode: "merge", FetchMeta: true, ImagesDir: s.Store.ImagesDir()}, false)
			}
		}
		if !st.AutoScansSomething() {
			continue
		}
		last, _ := time.Parse(time.RFC3339, st.LastAutoScan)
		every := time.Duration(st.AutoScanHours) * time.Hour
		overdue := st.AutoScanHours > 0 && time.Since(last) >= every
		// at startup an overdue scan was missed while GoTracker wasn't running:
		// run it only with "Run if a scheduled scan was missed", else the next
		// one is a whole interval from now
		if startup && overdue && !st.AutoScanStartup && !st.AutoScanCatchUp && !last.IsZero() {
			st.LastAutoScan = time.Now().UTC().Format(time.RFC3339)
			_ = s.Store.SaveUserSettings(u.ID, st)
			continue
		}
		if !(startup && st.AutoScanStartup || overdue) {
			continue
		}
		s.startAutoScan(u)
	}
}

// startAutoScan runs one user's automatic scans as a job.
func (s *Server) startAutoScan(u *core.User) *core.Job {
	forgetMediaLists()
	st := u.Settings
	st.LastAutoScan = time.Now().UTC().Format(time.RFC3339)
	_ = s.Store.SaveUserSettings(u.ID, st)
	return s.Jobs.Start(u.ID, "Automatic scan", func(ctx context.Context, j *core.Job) error {
		before := s.scannedNow(u)
		defer s.scannedNext(u, j, before)
		if st.AutoScanGames {
			if n := s.autoAddGames(ctx, u, j); n > 0 {
				s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "import", Source: "local", Detail: "Automatic scan: added installed games"})
			}
		}
		if len(st.AutoScanRoots) > 0 {
			s.autoScanFolders(ctx, u, st.AutoScanRoots, j)
		} else {
			for _, t := range st.AutoScanTypes { // chosen before media folders could be
				if mt := core.MediaType(t); mt.Valid() && len(s.mediaRoots()) > 0 {
					s.autoAddMedia(ctx, u, mt, j, nil)
				}
			}
		}
		if n := s.digitalCopyPass(u); n > 0 {
			j.Logf("Added a Digital copy to %d entries whose local files are complete", n)
		}
		s.artToFolders(ctx, u, j)
		s.episodeThumbPass(ctx, u, j)
		s.stripPass(ctx, u)
		return nil
	})
}

// autoScanSave stores the automatic scan settings (POST /data/autoscan); with
// run=1 it also runs the scans now.
func (s *Server) autoScanSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	st := u.Settings
	// part=scan (This computer → Scanning) and part=sync (My sync & accounts)
	// each save only their own half; no part saves both
	part := r.FormValue("part")
	back := "/data#autoscan"
	switch part {
	case "scan":
		back = "/schedule#scan"
	case "sync":
		back = "/schedule#sync"
	}
	if part == "meta" {
		st.SyncLocalMeta = r.FormValue("sync_local_meta") == "on"
	}
	if part != "sync" && part != "meta" {
		st.AutoScanStartup = r.FormValue("auto_scan_startup") == "on"
		h := formInt(r, "auto_scan_hours")
		if h <= 0 {
			h = 24
		}
		if r.FormValue("auto_scan_timer") != "on" {
			h = -h // off, the interval kept for next time
		}
		st.AutoScanHours = h
		st.AutoScanCatchUp = r.FormValue("auto_scan_catch_up") == "on"
		st.AutoScanGames = r.FormValue("auto_scan_games") == "on"
		if r.Form.Has("roots_form") {
			known := map[string]bool{}
			for _, p := range s.mediaRoots() {
				known[p] = true
			}
			st.AutoScanRoots, st.AutoScanTypes = nil, nil
			for _, p := range r.Form["auto_scan_roots"] {
				if p = filepath.Clean(p); known[p] {
					st.AutoScanRoots = append(st.AutoScanRoots, p)
				}
			}
		}
	}
	if part != "scan" && part != "meta" {
		st.AutoSyncStartup = r.FormValue("auto_sync_startup") == "on"
		if r.Form.Has("auto_sync_hours") {
			st.AutoSyncHours = formInt(r, "auto_sync_hours")
		}
		if part == "" {
			st.SyncLocalMeta = r.FormValue("sync_local_meta") == "on"
		}
	}
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	if r.FormValue("run") == "1" {
		u.Settings = st
		job := s.startAutoScan(u)
		redirect(w, r, "/jobs/"+job.ID)
		return
	}
	redirectMsg(w, r, back, "Saved", "")
}

// autoScanFolders adds the new items in the chosen media folders, each to
// the library its folder is set to, else the library of an entry with the
// same title, else a guess from the files.
func (s *Server) autoScanFolders(ctx context.Context, u *core.User, roots []string, j *core.Job) {
	var cands []scanCandidate
	for _, c := range s.scanMediaFolders(u, 2*time.Minute) {
		for _, r := range roots {
			if underFolder(c.Path, r) {
				cands = append(cands, c)
				break
			}
		}
	}
	if len(cands) == 0 {
		j.Logf("Media folders: nothing found in the %d chosen", len(roots))
		return
	}
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Limit: 100000, Sort: "title"})
	suggestLibraries(cands, all, "")
	byType := map[core.MediaType]map[string]bool{}
	for _, c := range cands {
		if byType[c.AddType] == nil {
			byType[c.AddType] = map[string]bool{}
		}
		byType[c.AddType][c.Path] = true
	}
	for _, ti := range core.AllTypes() {
		if only := byType[ti.Key]; len(only) > 0 {
			s.autoAddMedia(ctx, u, ti.Key, j, only)
		}
	}
}

// underFolder: p is the folder or inside it.
func underFolder(p, root string) bool {
	p, root = filepath.Clean(p), filepath.Clean(root)
	if strings.EqualFold(p, root) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(p), strings.ToLower(strings.TrimRight(root, `\/`)+string(filepath.Separator)))
}
