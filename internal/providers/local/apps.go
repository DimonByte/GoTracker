package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/imports"
)

// Calibre, Playnite, and the games installed through Steam, Epic and GOG:
// what their import pages read, offered as search results.

func init() {
	register(&prov{key: "calibrelocal", name: "Calibre (this computer)", types: []core.MediaType{core.Book, core.Comic, core.Manga, core.Fanfic},
		setting: "calibre_library", pick: "folder", def: defaultCalibre, load: loadCalibre, noun: "books",
		example: map[string]string{"windows": `C:\Users\you\Calibre Library  (the folder with metadata.db in it)`, "": "~/Calibre Library  (the folder with metadata.db in it)"},
		about:   "Your Calibre library: titles, authors, tags, series, descriptions, ratings and covers."})
	register(&prov{key: "playnitelocal", name: "Playnite (export file)", types: []core.MediaType{core.Game},
		setting: "playnite_export", pick: "file", load: loadPlaynite, noun: "games",
		example: map[string]string{"windows": `C:\Users\you\Documents\playnite-export.json`, "": "~/playnite-export.json"},
		about:   "The playnite-export.json made in Playnite (see Data Providers → From a folder on this computer)."})
	register(&prov{key: "installedgames", name: "Installed games (Steam, Epic, GOG)", types: []core.MediaType{core.Game},
		setting: "installed_games_dirs", pick: "folder", def: func() string { return "auto" }, load: loadInstalled, noun: "installed games",
		example: map[string]string{"windows": `steam=C:\Program Files (x86)\Steam;epic=C:\ProgramData\Epic\EpicGamesLauncher\Data\Manifests;gog=C:\Program Files (x86)\GOG Galaxy\Games`, "darwin": "steam=~/Library/Application Support/Steam", "": "steam=~/.steam/steam"},
		about:   "Games installed on this computer through Steam, the Epic Games Launcher and GOG Galaxy."})
}

// itemMedia turns what an importer read into metadata.
func itemMedia(it imports.Item) core.Media {
	m := core.Media{Type: it.Type, Title: it.Title, OriginalTitle: it.OriginalTitle, Year: it.Year, Description: it.Description,
		Genres: uniq(it.Genres), Tags: uniq(it.Tags), Platforms: it.Platforms, AgeRating: it.AgeRating, TotalUnits: it.Total, Runtime: it.Runtime,
		IsAdult: it.IsAdult, AgeMin: -1}
	if m.Type == "" {
		m.Type = core.Book
	}
	for _, c := range it.Creators {
		m.Creators = append(m.Creators, person(c, ""))
	}
	if it.Publisher != "" {
		m.Studios = []string{it.Publisher}
	}
	for _, id := range it.IDs {
		m.AddID(id.Provider, id.ID, id.URL)
	}
	for _, l := range it.Lists {
		if s, ok := strings.CutPrefix(l, "Series: "); ok {
			if m.Extra == nil {
				m.Extra = map[string]string{}
			}
			m.Extra["series"] = s
		}
	}
	if it.Cover != "" && m.CoverURL == "" && strings.HasPrefix(it.Cover, "https://") {
		m.CoverURL = it.Cover
	}
	return m
}

func defaultCalibre() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	for _, d := range []string{filepath.Join(h, "Calibre Library"), filepath.Join(h, "Documents", "Calibre Library")} {
		if imports.IsCalibreLibrary(d) {
			return d
		}
	}
	return ""
}

func loadCalibre(_ context.Context, dir string) ([]*item, error) {
	if dir == "" {
		return nil, errors.New("Calibre: no library folder set, and none in the usual place")
	}
	var out []*item
	for _, d := range strings.Split(dir, ";") { // several libraries: separated by ;
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		items, err := imports.ParseCalibre(d)
		if err != nil {
			return out, err
		}
		for _, it := range items {
			id := it.ExtID("calibre")
			if id == "" {
				continue
			}
			x := &item{id: strings.NewReplacer("@", "-", " ", "_").Replace(id), m: itemMedia(it), path: it.LocalPath, cover: fileCover(it.CoverFile)}
			out = append(out, x)
		}
	}
	return out, nil
}

func loadPlaynite(_ context.Context, file string) ([]*item, error) {
	if file == "" {
		return nil, errors.New("Playnite: no export file set")
	}
	b, err := os.ReadFile(file) // #nosec G304 -- the Playnite export an admin pointed GoTracker at
	if err != nil {
		return nil, err
	}
	items, err := imports.Parse("playnite", []imports.File{{Name: filepath.Base(file), Data: b}}, core.Game)
	if err != nil {
		return nil, err
	}
	var out []*item
	for _, it := range items {
		id := it.ExtID("playnite")
		if id == "" {
			id = pathID(it.Title)
		}
		x := &item{id: id, m: itemMedia(it), path: it.LocalPath, cover: fileCover(it.CoverFile)}
		x.m.Type = core.Game
		out = append(out, x)
	}
	return out, nil
}

// loadInstalled lists the games Steam, Epic and GOG installed. cfg is "auto"
// (their usual folders) or "steam=…;epic=…;gog=…".
func loadInstalled(_ context.Context, cfg string) ([]*item, error) {
	dirs := map[string]string{"steam": imports.DefaultSteamDir(), "epic": imports.DefaultEpicDir(), "gog": imports.DefaultGOGDir()}
	if cfg != "" && cfg != "auto" {
		for _, part := range strings.Split(cfg, ";") {
			if k, v, ok := strings.Cut(part, "="); ok {
				dirs[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
			} else if v := strings.TrimSpace(part); v != "" {
				dirs["steam"] = v // a plain folder is Steam's
			}
		}
	}
	var games []imports.InstalledGame
	var errs []string
	if d := dirs["steam"]; d != "" {
		if g, err := imports.ScanSteam(d); err == nil {
			games = append(games, g...)
		} else {
			errs = append(errs, err.Error())
		}
	}
	if d := dirs["epic"]; d != "" {
		if g, err := imports.ScanEpic(d); err == nil {
			games = append(games, g...)
		} else {
			errs = append(errs, err.Error())
		}
	}
	if d := dirs["gog"]; d != "" {
		if g, err := imports.ScanGOG(d); err == nil {
			games = append(games, g...)
		} else {
			errs = append(errs, err.Error())
		}
	}
	var out []*item
	for _, g := range games {
		m := core.Media{Type: core.Game, Title: g.Name, Format: g.Store, Platforms: []string{"PC"}, AgeMin: -1}
		x := &item{id: strings.ToLower(g.Store) + "-" + pathID(g.ID+g.Name), m: m, path: g.InstallTo}
		if g.Store == "Steam" && g.ID != "" {
			x.m.AddID("steam", g.ID, "https://store.steampowered.com/app/"+g.ID+"/")
			// Steam keeps the library pictures of installed games on this computer
			for _, name := range []string{g.ID + "_library_600x900.jpg", g.ID + "/library_600x900.jpg", g.ID + "_header.jpg", g.ID + "/header.jpg"} {
				if c := fileCover(filepath.Join(dirs["steam"], "appcache", "librarycache", filepath.FromSlash(name))); c != nil {
					x.cover = c
					break
				}
			}
		}
		out = append(out, x)
	}
	if len(out) == 0 && len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "; "))
	}
	return out, nil
}
