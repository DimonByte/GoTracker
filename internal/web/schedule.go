package web

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/intro"
	"gotracker/internal/meta"
)

// Scheduled jobs (Tools → Scheduled jobs): everything GoTracker does on a
// timer, in one place — how often, when it last ran, and "Run now". Your own
// scans and syncs for everyone; the server's jobs (backups, clean-up,
// checks…) for admins.

type schedJob struct {
	Key     string // for "Run now"
	Icon    string
	Name    string
	What    string
	Often   string // how often, in words
	Last    string // RFC 3339, or ""
	Off     bool   // switched off
	CanRun  bool
	Setting string // the form part below it ("" = none)
	Note    string
}

// i18n: text
func (s *Server) schedulePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	hours := func(h int, never string) string {
		switch {
		case h <= 0:
			return never
		case h == 1:
			return "Every hour"
		case h == 24:
			return "Every day"
		case h == 168:
			return "Every week"
		case h%24 == 0:
			return "Every " + strconv.Itoa(h/24) + " days"
		}
		return "Every " + strconv.Itoa(h) + " hours"
	}
	scanOften := hours(st.AutoScanHours, "Only when GoTracker starts")
	if !st.AutoScanStartup && st.AutoScanHours <= 0 {
		scanOften = "Off"
	}
	syncOften := hours(st.AutoSyncHours, "Only when GoTracker starts")
	if !st.AutoSyncStartup && st.AutoSyncHours <= 0 {
		syncOften = "Off"
	}
	lastSync := ""
	accounts := s.Store.SyncAccounts(u.ID)
	for _, a := range accounts {
		if a.LastSync > lastSync {
			lastSync = a.LastSync
		}
	}
	mine := []schedJob{
		{Key: "scan", Icon: "scan", Name: "Automatic scan", What: "Adds new installed games and new folders in the media folders, takes episode pictures and makes scrubbing previews",
			Often: scanOften, Last: st.LastAutoScan, Off: scanOften == "Off" || !st.AutoScansSomething(), CanRun: true, Setting: "scan"},
		{Key: "sync", Icon: "sync", Name: "Sync linked accounts", What: "AniList, Plex, Steam… and the Calibre / Playnite libraries you remembered",
			Often: syncOften, Last: lastSync, Off: syncOften == "Off", CanRun: len(accounts) > 0, Setting: "sync",
			Note: map[bool]string{true: "", false: "No accounts linked yet: Data Providers → My sync & accounts"}[len(accounts) > 0]},
	}
	// the media folders the automatic scan can look in (before folders could be
	// picked, libraries were: then every folder was scanned)
	type schedFolder struct {
		Path, Type string
		On         bool
	}
	var folders []schedFolder
	picked := map[string]bool{}
	for _, p := range st.AutoScanRoots {
		picked[p] = true
	}
	for _, f := range s.mediaFolderRows() {
		folders = append(folders, schedFolder{Path: f.Path, Type: f.Type, On: picked[f.Path] || (len(st.AutoScanRoots) == 0 && len(st.AutoScanTypes) > 0)})
	}
	every := st.AutoScanHours
	if every < 0 {
		every = -every
	}
	if every == 0 {
		every = 24
	}
	data := map[string]any{"Mine": mine, "S": st, "Folders": folders, "ScanEvery": every}
	if u.IsAdmin {
		bh, _ := strconv.Atoi(s.Store.GetSetting("auto_backup_hours"))
		cd := s.compressDays()
		upd := "Every 6 hours"
		updOff := s.Store.GetSetting("update_check") == "0"
		updMu.Lock()
		updLast := ""
		if !updCache.Checked.IsZero() {
			updLast = updCache.Checked.UTC().Format(time.RFC3339)
		}
		updMu.Unlock()
		watch := s.Store.GetSetting("watch_folders") == "1"
		server := []schedJob{
			{Key: "backup", Icon: "db", Name: "Back up the database", What: "A copy in the backups folder (a backup is also made before updates and big changes)",
				Often: hours(bh, "Off"), Last: s.Store.GetSetting("last_auto_backup"), Off: bh <= 0, CanRun: true, Setting: "backup"},
			{Key: "cleanup", Icon: "trash", Name: "Clean up", What: "Titles no one tracks any more, downloaded pictures and cached pictures nothing uses",
				Often: "Every day", Last: s.Store.GetSetting("last_cleanup"), Off: s.Store.GetSetting("auto_cleanup") == "0", CanRun: true, Setting: "cleanup"},
			{Key: "datacheck", Icon: "check", Name: "Check the data", What: "Damaged pictures, garbled text and database problems",
				Often: "Every week", Last: s.Store.GetSetting("last_data_check"), Off: s.Store.GetSetting("data_check_weekly") == "0", CanRun: true, Setting: "datacheck"},
			{Key: "compress", Icon: "photo", Name: "Compress images", What: "Covers, backgrounds and cached pictures already saved, made smaller",
				Often: hours(cd*24, "Off"), Last: s.Store.GetSetting("last_image_compress"), Off: cd == 0, CanRun: true, Setting: "compress"},
			{Key: "intros", Icon: "search", Name: "Find intros and end credits", What: "For episodes not listened to yet (needs FFmpeg)",
				Often: "Every 6 hours", Last: s.Store.GetSetting("intro_sweep"), Off: intro.FFmpeg() == "", CanRun: intro.FFmpeg() != ""},
			{Key: "airing", Icon: "upcoming", Name: "Refresh airing titles", What: "Next episode dates and episode counts of titles still coming out",
				Often: "Every 20 minutes", Last: s.Store.GetSetting("last_airing_refresh"), Off: meta.Offline(), CanRun: !meta.Offline(), Note: map[bool]string{true: "Paused while offline", false: ""}[meta.Offline()]},
			{Key: "update", Icon: "download", Name: "Check for a new GoTracker", What: "Asks GitHub for the latest release",
				Often: upd, Last: updLast, Off: updOff || meta.Offline(), CanRun: !meta.Offline(), Setting: "update"},
			{Key: "", Icon: "eye", Name: "Watch the media folders", What: "New files are noticed as they arrive (every 30 seconds)",
				Often: map[bool]string{true: "All the time", false: "Off"}[watch], Off: !watch, Note: "Set under Data Providers → Media folders"},
			{Key: "", Icon: "radar", Name: "Release radar", What: "Followed studios and people: anything new",
				Often: "Every 12 hours each", Off: meta.Offline()},
		}
		data["Server"] = server
		data["BackupHours"] = bh
		data["CompressSched"] = cd > 0
		data["CompressDays"] = s.compressDaysShown()
		data["AutoCleanup"] = s.Store.GetSetting("auto_cleanup") != "0"
		data["DataCheckWeekly"] = s.Store.GetSetting("data_check_weekly") != "0"
		data["UpdateAuto"] = !updOff
	}
	s.render(w, "schedule", s.page(r, "Scheduled jobs", "schedule", data))
}

// scheduleSave: POST /schedule/save — one job's timing (job=…). Your own
// scans and syncs go through autoScanSave (/data/autoscan).
func (s *Server) scheduleSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if !u.IsAdmin {
		http.Error(w, "admins only", http.StatusForbidden)
		return
	}
	on := func(name string) string { return boolSetting(r.FormValue(name) == "on") }
	switch r.FormValue("job") {
	case "backup":
		h, err := strconv.Atoi(strings.TrimSpace(r.FormValue("auto_backup_hours")))
		if err != nil || h < 0 || h > 8760 {
			redirectMsg(w, r, "/schedule#backup", "", "Hours between backups: a number from 0 to 8760")
			return
		}
		_ = s.Store.SetSetting("auto_backup_hours", strconv.Itoa(h))
	case "cleanup":
		_ = s.Store.SetSetting("auto_cleanup", on("auto_cleanup"))
	case "datacheck":
		_ = s.Store.SetSetting("data_check_weekly", on("data_check_weekly"))
	case "compress":
		_ = s.Store.SetSetting("image_compress_sched", map[bool]string{true: "1", false: "0"}[r.FormValue("image_compress_sched") == "on"])
		if d, err := strconv.Atoi(r.FormValue("image_compress_days")); err == nil {
			_ = s.Store.SetSetting("image_compress_days", strconv.Itoa(clamp(d, 1, 30)))
		}
	case "update":
		_ = s.Store.SetSetting("update_check", on("update_check"))
	default:
		http.NotFound(w, r)
		return
	}
	redirectMsg(w, r, "/schedule#"+r.FormValue("job"), "Saved", "")
}

// scheduleRun: POST /schedule/run — runs one job now (job=…).
func (s *Server) scheduleRun(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	job := r.FormValue("job")
	admin := map[string]bool{"backup": true, "cleanup": true, "datacheck": true, "compress": true, "intros": true, "airing": true, "update": true}
	if admin[job] && !u.IsAdmin {
		http.Error(w, "admins only", http.StatusForbidden)
		return
	}
	back := "/schedule#" + job
	switch job {
	case "scan":
		redirect(w, r, "/jobs/"+s.startAutoScan(u).ID)
	case "sync":
		n := 0
		for _, a := range s.Store.SyncAccounts(u.ID) {
			s.startOnlineJob(u.ID, a.Provider, a.Username, a.Token, imports.Options{UserID: u.ID, Mode: "merge", FetchMeta: true, ImagesDir: s.Store.ImagesDir()}, false)
			n++
		}
		redirectMsg(w, r, back, "Syncing "+strconv.Itoa(n)+" "+plural(n, "account", "accounts")+": see What GoTracker is doing in the top bar", "")
	case "backup":
		s.runQuick(w, r, "Back up the database", back, s.backupNow)
	case "cleanup":
		s.runQuick(w, r, "Clean up unused data", back, s.cleanupNow)
	case "datacheck":
		_ = s.Store.SetSetting("last_data_check", time.Now().UTC().Format(time.RFC3339))
		redirect(w, r, "/jobs/"+s.runDataCheck(u.ID, "run by hand").ID)
	case "compress":
		j := s.Jobs.Start(u.ID, "Compress images", func(ctx context.Context, j *core.Job) error {
			files, saved := s.compressAll(ctx, func(msg string) { j.SetCurrent(msg) })
			j.Logf("Done: %d images made smaller, %s saved.", files, core.FormatBytes(saved))
			s.noteCompressed(files, saved)
			return nil
		})
		_ = s.Store.SetSetting("last_image_compress", time.Now().UTC().Format(time.RFC3339))
		redirect(w, r, "/jobs/"+j.ID)
	case "intros":
		_ = s.Store.SetSetting("intro_sweep", "")
		go s.introSweep()
		redirectMsg(w, r, back, "Finding intros and credits: it carries on in the background", "")
	case "airing":
		go s.refreshAiring(context.WithoutCancel(r.Context())) // outlives the request on purpose
		redirectMsg(w, r, back, "Refreshing airing titles in the background", "")
	case "update":
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		info := s.CheckUpdate(ctx, true)
		switch {
		case info.Err != "":
			redirectMsg(w, r, back, "", "Update check: "+info.Err)
		case info.Newer:
			redirectMsg(w, r, back, "GoTracker "+info.Latest+" is available (you have "+Version+").", "")
		default:
			redirectMsg(w, r, back, "You're up to date ("+Version+").", "")
		}
	default:
		http.NotFound(w, r)
	}
}

// backupNow makes a backup and says where it went, for runQuick.
func (s *Server) backupNow(context.Context) (string, error) {
	p, err := s.Store.Backup("manual")
	if err != nil {
		return "", err
	}
	return "Backup made: " + filepath.Base(p), nil
}

// cleanupNow cleans up and says what went, for runQuick.
func (s *Server) cleanupNow(context.Context) (string, error) {
	res, err := s.Cleanup(false)
	if err != nil {
		return "", fmt.Errorf("the clean-up stopped: %w", err)
	}
	_ = s.Store.SetSetting("last_cleanup", time.Now().UTC().Format(time.RFC3339))
	_ = s.Store.SetSetting("last_cleanup_result", res.String())
	return "Clean-up done: " + res.String(), nil
}
