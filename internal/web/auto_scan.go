package web

import (
	"context"
	"net/http"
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
		if !st.AutoScanGames && len(st.AutoScanTypes) == 0 {
			continue
		}
		last, _ := time.Parse(time.RFC3339, st.LastAutoScan)
		due := startup && st.AutoScanStartup || st.AutoScanHours > 0 && time.Since(last) >= time.Duration(st.AutoScanHours)*time.Hour
		if !due {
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
		if st.AutoScanGames {
			if n := s.autoAddGames(ctx, u, j); n > 0 {
				s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "import", Source: "local", Detail: "Automatic scan: added installed games"})
			}
		}
		for _, t := range st.AutoScanTypes {
			if mt := core.MediaType(t); mt.Valid() && len(s.mediaRoots()) > 0 {
				s.autoAddMedia(ctx, u, mt, j)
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
		st.AutoScanHours = formInt(r, "auto_scan_hours")
		st.AutoScanGames = r.FormValue("auto_scan_games") == "on"
		st.AutoScanTypes = nil
		for _, t := range r.Form["auto_scan_types"] {
			if core.MediaType(t).Valid() {
				st.AutoScanTypes = append(st.AutoScanTypes, t)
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
