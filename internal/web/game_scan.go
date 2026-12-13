package web

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// foundGame is one installed game on the scan page.
type foundGame struct {
	imports.InstalledGame
	Key     string // "Steam:620"
	EntryID int64  // already in the library
	CanLink bool   // its folder may be linked under Local files
}

// gameDirs returns the user's Steam and Epic folders (or the usual places).
func gameDirs(u *core.User) (steam, epic, gog string) {
	steam, epic, gog = u.Settings.SteamDir, u.Settings.EpicDir, u.Settings.GOGDir
	if gog == "" {
		gog = imports.DefaultGOGDir()
	}
	if steam == "" {
		steam = imports.DefaultSteamDir()
	}
	if epic == "" {
		epic = imports.DefaultEpicDir()
	}
	return steam, epic, gog
}

// usableDir checks a typed folder: absolute, clean, and (for non-admins)
// inside a media folder an admin allowed.
func (s *Server) usableDir(u *core.User, dir string) (string, error) {
	abs, err := core.CleanAbs(dir)
	if err != nil || strings.Contains(abs, "..") {
		return "", fmt.Errorf("enter a full folder path")
	}
	if !s.pathAllowed(u, abs) {
		return "", fmt.Errorf("%s is outside the media folders an admin allowed (Admin → Media)", abs)
	}
	return abs, nil
}

// gameScanPage shows the Steam / Epic folders and, after a scan, what is installed.
func (s *Server) gameScanPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	steam, epic, gog := gameDirs(u)
	data := map[string]any{"Steam": steam, "Epic": epic, "GOG": gog, "Scanned": r.URL.Query().Get("scan") == "1", "Statuses": core.Statuses}
	if r.URL.Query().Get("scan") == "1" {
		found, errs := s.findInstalledGames(u)
		data["Found"], data["Errors"] = found, errs
	}
	s.render(w, "importgames", s.page(r, "Installed games", "import", data))
}

// gameScanSave remembers this user's Steam / Epic folders, then scans.
func (s *Server) gameScanSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.SteamDir = strings.Trim(strings.TrimSpace(r.FormValue("steam_dir")), `"`)
	st.EpicDir = strings.Trim(strings.TrimSpace(r.FormValue("epic_dir")), `"`)
	if r.Form.Has("gog_dir") {
		st.GOGDir = strings.Trim(strings.TrimSpace(r.FormValue("gog_dir")), `"`)
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirect(w, r, "/import/games?scan=1")
}

// gameScanAdd adds the ticked games (owned, linked to their folder) in a job.
func (s *Server) gameScanAdd(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	status := core.Status(r.FormValue("status"))
	if !validStatus(status) {
		status = core.Planned
	}
	var picks []gamePick
	for _, k := range r.Form["pick"] {
		store, id, ok := strings.Cut(k, ":")
		if !ok || (store != "Steam" && store != "Epic" && store != "GOG") {
			continue
		}
		picks = append(picks, gamePick{store, id, r.FormValue("name_" + k), r.FormValue("dir_" + k)})
	}
	if len(picks) == 0 {
		redirectMsg(w, r, "/import/games?scan=1", "", "Tick the games to add first")
		return
	}
	job := s.Jobs.Start(u.ID, "Add installed games", func(ctx context.Context, j *core.Job) error {
		added := s.addInstalledGames(ctx, u, picks, status, j)
		j.Logf("Added %d of %d games.", added, len(picks))
		return nil
	})
	redirect(w, r, "/jobs/"+job.ID)
}

// findInstalledGames scans the user's Steam, Epic and GOG folders and marks
// what is already in the library.
func (s *Server) findInstalledGames(u *core.User) ([]foundGame, []string) {
	steam, epic, gog := gameDirs(u)
	var found []foundGame
	var errs []string
	scan := func(store, dir string, fn func(string) ([]imports.InstalledGame, error)) {
		if dir == "" {
			return
		}
		d, err := s.usableDir(u, dir)
		if err != nil {
			errs = append(errs, store+": "+err.Error())
			return
		}
		games, err := fn(d)
		if err != nil {
			errs = append(errs, store+": "+err.Error())
			return
		}
		for _, g := range games {
			fg := foundGame{InstalledGame: g, Key: g.Store + ":" + g.ID}
			if g.InstallTo != "" && s.pathAllowed(u, g.InstallTo) {
				fg.CanLink = true
			}
			found = append(found, fg)
		}
	}
	scan("Steam", steam, imports.ScanSteam)
	scan("Epic", epic, imports.ScanEpic)
	scan("GOG", gog, imports.ScanGOG)
	// the Heroic Games Launcher's copy of your Epic and GOG libraries: owned
	// games too, not only installed ones (each game once)
	if hd := imports.DefaultHeroicDir(); hd != "" {
		seen := map[string]bool{}
		for _, g := range found {
			seen[g.Key] = true
			seen[g.Store+":"+core.NormTitle(g.Name)] = true
		}
		before := len(found)
		scan("Heroic", hd, imports.ScanHeroic)
		kept := found[:before]
		for _, g := range found[before:] {
			if !seen[g.Key] && !seen[g.Store+":"+core.NormTitle(g.Name)] {
				seen[g.Key] = true
				kept = append(kept, g)
			}
		}
		found = kept
	}
	// mark what's already in the library
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: core.Game})
	byTitle := map[string]int64{}
	for _, e := range entries {
		byTitle[core.NormTitle(e.Media.Title)] = e.ID
	}
	for i, g := range found {
		if g.Store == "Steam" {
			if m, err := s.Store.FindMediaByExternal("steam", g.ID); err == nil && m != nil {
				if e, err := s.Store.GetEntryByMedia(u.ID, m.ID); err == nil && e != nil {
					found[i].EntryID = e.ID
					continue
				}
			}
		}
		found[i].EntryID = byTitle[core.NormTitle(g.Name)]
	}
	return found, errs
}

// gamePick is an installed game to add.
type gamePick struct{ store, id, name, dir string }

// addInstalledGames adds installed games (owned, linked to their folder).
func (s *Server) addInstalledGames(ctx context.Context, u *core.User, picks []gamePick, status core.Status, j *core.Job) int {
	adult := u.Settings.ShowAdult
	j.SetProgress(0, len(picks))
	added := 0
	for _, p := range picks {
		if ctx.Err() != nil {
			break
		}
		j.Step()
		j.SetCurrent("Adding " + p.name)
		c, cancel := context.WithTimeout(ctx, 60*time.Second)
		var e *core.Entry
		var err error
		if p.store == "Steam" {
			e, err = s.AddFromProvider(c, u, "steam", p.id, core.Game, status)
		} else if res := s.Reg.BestMatch(c, p.name, 0, core.Game, adult); len(res) > 0 && meta.MatchScore(p.name, 0, res[0]) >= 70 {
			e, err = s.AddFromProvider(c, u, res[0].Provider, res[0].ID, core.Game, status)
		}
		if e == nil && err == nil || err != nil && p.store != "Steam" { // no match online: add it by name
			m := &core.Media{Type: core.Game, Title: p.name, Manual: true}
			m.SetSource("title", map[string]string{"Epic": "Epic Games Launcher", "GOG": "GOG Galaxy"}[p.store], "")
			if err = s.Store.SaveMedia(m); err == nil {
				e = &core.Entry{UserID: u.ID, MediaID: m.ID, Status: status, Media: m}
			}
		}
		cancel()
		if err != nil || e == nil {
			j.Logf("✗ %s: %v", p.name, err)
			continue
		}
		e.Owned, e.OwnedFormat = true, p.store
		if p.store == "Epic" && p.id != "" && e.Media != nil && e.Media.ExtID("epic") == "" { // so "Play now" can start it
			if m, merr := s.Store.GetMedia(e.MediaID); merr == nil {
				m.AddID("epic", p.id, "")
				if s.Store.SaveMedia(m) == nil {
					e.Media = m
				}
			}
		}
		if dir, derr := s.usableDir(u, p.dir); derr == nil {
			if _, serr := os.Stat(dir); serr == nil && e.LocalPath == "" {
				e.LocalPath = dir
			}
		}
		e.Source = "import:" + strings.ToLower(p.store)
		if err := s.Store.UpdateEntry(e); err != nil {
			j.Logf("✗ %s: %v", p.name, err)
			continue
		}
		added++
		j.Logf("✓ %s (%s)", p.name, p.store)
	}
	return added
}

// autoAddGames adds every newly installed game (Steam, Epic, GOG) the
// library doesn't have yet. Used by the automatic scans.
func (s *Server) autoAddGames(ctx context.Context, u *core.User, j *core.Job) int {
	found, errs := s.findInstalledGames(u)
	for _, e := range errs {
		j.Logf("%s", e)
	}
	var picks []gamePick
	for _, g := range found {
		if g.EntryID == 0 {
			picks = append(picks, gamePick{g.Store, g.ID, g.Name, g.InstallTo})
		}
	}
	j.Logf("Installed games: %d found, %d new", len(found), len(picks))
	if len(picks) == 0 {
		return 0
	}
	j.SetProgress(0, len(picks))
	return s.addInstalledGames(ctx, u, picks, core.Planned, j)
}
