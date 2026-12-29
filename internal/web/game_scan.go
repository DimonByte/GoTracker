package web

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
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
	Other   string // the other store you already own it from
	CanLink bool   // its folder may be linked under Local files
}

// gameDirs returns the user's own Steam, Epic and GOG folders, else the ones in
// the Media folders list, else the usual places.
func (s *Server) gameDirs(u *core.User) (steam, epic, gog string) {
	or := func(own, app string) string {
		if own != "" {
			return own
		}
		return s.appFolder(app)
	}
	steam, epic, gog = or(u.Settings.SteamDir, "steam"), or(u.Settings.EpicDir, "epic"), or(u.Settings.GOGDir, "gog")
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
		return "", fmt.Errorf("%s is outside the media folders an admin allowed (Data Providers → Media folders)", abs)
	}
	return abs, nil
}

// gameScanPage shows the Steam / Epic folders and, after a scan, what is installed.
func (s *Server) gameScanPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	steam, epic, gog := s.gameDirs(u)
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
	u.Settings = st
	found, _ := s.findInstalledGames(u)
	if n := s.linkInstalled(u, found); n > 0 {
		redirectMsg(w, r, "/import/games?scan=1", fmt.Sprintf("%d %s you already had can now be started from GoTracker", n, plural(n, "game", "games")), "")
		return
	}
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
		if !ok || storeIDs[store] == "" {
			continue
		}
		picks = append(picks, gamePick{store, id, r.FormValue("name_" + k), r.FormValue("dir_" + k)})
	}
	if len(picks) == 0 {
		redirectMsg(w, r, "/import/games?scan=1", "", "Tick the games to add first")
		return
	}
	job := s.Jobs.Start(u.ID, "Add installed games", func(ctx context.Context, j *core.Job) error {
		before := s.scannedNow(u)
		defer s.scannedNext(u, j, before)
		added := s.addInstalledGames(ctx, u, picks, status, j)
		j.Logf("Added %d of %d games.", added, len(picks))
		return nil
	})
	redirect(w, r, "/jobs/"+job.ID)
}

// findInstalledGames scans the user's Steam, Epic and GOG folders and marks
// what is already in the library.
func (s *Server) findInstalledGames(u *core.User) ([]foundGame, []string) {
	steam, epic, gog := s.gameDirs(u)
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
	// launchers that need no folder: GOG and Ubisoft (registry), Amazon, itch,
	// Xbox. They read this computer's own records, so only for an admin.
	if u.IsAdmin {
		seen := map[string]bool{}
		for _, g := range found {
			seen[g.Key] = true
		}
		games, lerrs := imports.ScanLaunchers()
		errs = append(errs, lerrs...)
		for _, g := range games {
			if k := g.Store + ":" + g.ID; !seen[k] {
				seen[k] = true
				found = append(found, foundGame{InstalledGame: g, Key: k, CanLink: g.InstallTo != ""})
			}
		}
	}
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
	links := map[string]int64{}
	for _, l := range s.Store.EntryLinks(u.ID, 0) {
		links[l.Key] = l.EntryID
	}
	for i, g := range found {
		if id := links[core.ScanGameKey(g.Store, g.ID)]; id > 0 { // linked to another entry
			found[i].EntryID = id
			continue
		}
		if p := storeIDs[g.Store]; p != "xbox" {
			if m, err := s.Store.FindMediaByExternal(p, g.ID); err == nil && m != nil {
				if e, err := s.Store.GetEntryByMedia(u.ID, m.ID); err == nil && e != nil {
					found[i].EntryID = e.ID
					continue
				}
			}
		}
		found[i].EntryID = byTitle[core.NormTitle(g.Name)]
	}
	byID := map[int64]*core.Entry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	for i, g := range found {
		if e := byID[g.EntryID]; e != nil {
			if own := core.StoreOf(e); own != "" && own != storeIDs[g.Store] {
				found[i].Other = core.GameStoreByKey(own).Name
			}
		}
	}
	// games you told scans to leave alone, unless they're in the library after all
	ig := s.scanIgnores(u)
	return slices.DeleteFunc(found, func(g foundGame) bool { return g.EntryID == 0 && ig.game(g.InstalledGame) }), errs
}

// storeIDs: the outside id a store's games are saved with. Xbox games start
// from their folder and keep none ("xbox" is a different number, from sync).
var storeIDs = map[string]string{"Steam": "steam", "Epic": "epic", "GOG": "gog", "Ubisoft": "ubisoft", "Amazon": "amazon", "itch.io": "itch", "Xbox": "xbox"}

// linkInstalled gives entries you already have what they need to start: the
// launcher's id, the install folder and which store the copy is from. Only
// gaps are filled. Returns how many entries changed.
func (s *Server) linkInstalled(u *core.User, found []foundGame) int {
	n := 0
	for _, g := range found {
		if g.EntryID == 0 {
			continue
		}
		e, err := s.Store.GetEntry(u.ID, g.EntryID)
		if err != nil || e.Media == nil {
			continue
		}
		if own := core.StoreOf(e); own != "" && own != storeIDs[g.Store] {
			s.Store.AddStoreCopy(e, g.Store)
			continue // it starts from the store recorded first
		}
		changed := s.saveStoreID(e, g.Store, g.ID)
		if g.CanLink && e.LocalPath == "" {
			if dir, err := s.usableDir(u, g.InstallTo); err == nil {
				if fi, err := os.Stat(dir); err == nil && fi.IsDir() { // #nosec G304 G703 -- passed usableDir above
					e.LocalPath, changed = dir, true
				}
			}
		}
		if e.OwnedFormat == "" && changed {
			e.Owned, e.OwnedFormat = true, g.Store
		}
		if changed && s.Store.UpdateEntry(e) == nil {
			n++
		}
	}
	return n
}

// saveStoreID records the launcher's id on a game that has none.
func (s *Server) saveStoreID(e *core.Entry, store, id string) bool {
	key := storeIDs[store]
	if key == "" || key == "xbox" || id == "" || e.Media == nil || e.Media.ExtID(key) != "" {
		return false
	}
	m, err := s.Store.GetMedia(e.MediaID)
	if err != nil {
		return false
	}
	m.AddID(key, id, "")
	if s.Store.SaveMedia(m) != nil {
		return false
	}
	e.Media = m
	return true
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
		if s.localOnlyPath(p.dir) {
			// its media folder takes details from this computer only
			it := imports.Item{Type: core.Game, Title: p.name, LocalPath: p.dir}
			s.fillFromComputer(c, &it, j)
			m := it.Media
			if m == nil {
				m = &core.Media{Type: core.Game, Title: p.name, Manual: true}
			}
			if err = s.Store.SaveMedia(m); err == nil {
				e = &core.Entry{UserID: u.ID, MediaID: m.ID, Status: status, Media: m}
			}
		} else if p.store == "Steam" {
			e, err = s.AddFromProvider(c, u, "steam", p.id, core.Game, status)
		} else if res := s.Reg.BestMatch(c, p.name, 0, core.Game, adult); len(res) > 0 && meta.MatchScore(p.name, 0, res[0]) >= 70 {
			e, err = s.AddFromProvider(c, u, res[0].Provider, res[0].ID, core.Game, status)
		}
		if e == nil && err == nil || err != nil && p.store != "Steam" { // no match online: add it by name
			m := &core.Media{Type: core.Game, Title: p.name, Manual: true}
			m.SetSource("title", storeSource(p.store), "")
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
		s.saveStoreID(e, p.store, p.id) // so "Play now" can start it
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
		s.noteScanned(u, core.ScanGameKey(p.store, p.id), p.dir, e)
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
	if n := s.linkInstalled(u, found); n > 0 {
		j.Logf("%d games you already had are now linked to their launcher or folder", n)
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

// storeSource names where a game added by its name alone came from.
func storeSource(store string) string {
	if n, ok := map[string]string{"Epic": "Epic Games Launcher", "GOG": "GOG Galaxy", "Ubisoft": "Ubisoft Connect", "Amazon": "Amazon Games"}[store]; ok {
		return n
	}
	return store
}
