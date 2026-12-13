package imports

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// InstalledGame is a game found in a Steam library or the Epic Games Launcher.
type InstalledGame struct {
	Store     string // "Steam" or "Epic"
	ID        string // Steam app id, or Epic app name
	Name      string
	InstallTo string // the game's folder
}

// DefaultSteamDir is where Steam is usually installed on this system.
func DefaultSteamDir() string {
	switch runtime.GOOS {
	case "windows":
		return `C:\Program Files (x86)\Steam`
	case "darwin":
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, "Library", "Application Support", "Steam")
		}
	default:
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, ".steam", "steam")
		}
	}
	return ""
}

// DefaultEpicDir is the Epic Games Launcher's manifest folder (Windows only).
func DefaultEpicDir() string {
	if runtime.GOOS == "windows" {
		return `C:\ProgramData\Epic\EpicGamesLauncher\Data\Manifests`
	}
	return ""
}

var (
	vdfPath   = regexp.MustCompile(`"path"\s+"((?:[^"\\]|\\.)*)"`)
	acfField  = regexp.MustCompile(`"(appid|name|installdir)"\s+"((?:[^"\\]|\\.)*)"`)
	steamSkip = regexp.MustCompile(`(?i)^(steamworks common redistributables|proton |steam linux runtime|steamvr|spacewar)`)
)

func vdfUnescape(s string) string { return strings.ReplaceAll(s, `\\`, `\`) }

// ScanSteam lists installed Steam games: every library folder named in
// steamapps/libraryfolders.vdf (and Steam's own folder), read from the
// appmanifest_*.acf files Steam keeps for each installed app.
func ScanSteam(steamDir string) ([]InstalledGame, error) {
	if steamDir == "" {
		return nil, errors.New("no Steam folder set")
	}
	// the steamapps folder itself (…\Steam\steamapps) is fine too
	steamDir = filepath.Clean(steamDir)
	if strings.EqualFold(filepath.Base(steamDir), "steamapps") {
		steamDir = filepath.Dir(steamDir)
	}
	libs := []string{steamDir}
	if b, err := os.ReadFile(filepath.Join(steamDir, "steamapps", "libraryfolders.vdf")); err == nil { // #nosec G304 G703 -- a folder the user chose and was allowed to use
		for _, m := range vdfPath.FindAllStringSubmatch(string(b), -1) {
			libs = append(libs, vdfUnescape(m[1]))
		}
	} else if _, err := os.Stat(filepath.Join(steamDir, "steamapps")); err != nil {
		return nil, errors.New("no Steam library found in " + steamDir + " (it should contain a steamapps folder)")
	}
	seen := map[string]bool{}
	var out []InstalledGame
	for _, lib := range libs {
		lib = filepath.Clean(lib)
		if seen[strings.ToLower(lib)] {
			continue
		}
		seen[strings.ToLower(lib)] = true
		files, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, f := range files {
			b, err := os.ReadFile(f) // #nosec G304 G703 -- appmanifest files inside the Steam library the user chose (checked by the caller)
			if err != nil {
				continue
			}
			g := InstalledGame{Store: "Steam"}
			dir := ""
			for _, m := range acfField.FindAllStringSubmatch(string(b), -1) {
				switch m[1] {
				case "appid":
					if g.ID == "" {
						g.ID = m[2]
					}
				case "name":
					if g.Name == "" {
						g.Name = vdfUnescape(m[2])
					}
				case "installdir":
					if dir == "" {
						dir = vdfUnescape(m[2])
					}
				}
			}
			if g.ID == "" || g.Name == "" || g.ID == "228980" || steamSkip.MatchString(g.Name) {
				continue
			}
			if dir != "" && !strings.Contains(dir, "..") {
				g.InstallTo = filepath.Join(lib, "steamapps", "common", dir)
			}
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// ScanEpic lists games installed through the Epic Games Launcher, from the
// *.item manifests it keeps (one JSON file per installed app).
func ScanEpic(manifestDir string) ([]InstalledGame, error) {
	if manifestDir == "" {
		return nil, errors.New("no Epic manifests folder set")
	}
	files, err := filepath.Glob(filepath.Join(manifestDir, "*.item"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		if _, err := os.Stat(manifestDir); err != nil {
			return nil, errors.New("folder not found: " + manifestDir)
		}
	}
	var out []InstalledGame
	for _, f := range files {
		b, err := os.ReadFile(f) // #nosec G304 G703 -- manifests inside the folder the user chose (checked by the caller)
		if err != nil {
			continue
		}
		var m struct {
			DisplayName     string   `json:"DisplayName"`
			InstallLocation string   `json:"InstallLocation"`
			AppName         string   `json:"AppName"`
			Categories      []string `json:"AppCategories"`
			Incomplete      bool     `json:"bIsIncompleteInstall"`
		}
		if json.Unmarshal(b, &m) != nil || m.DisplayName == "" || m.Incomplete {
			continue
		}
		game := len(m.Categories) == 0
		for _, c := range m.Categories {
			if c == "games" {
				game = true
			}
		}
		if !game { // plugins, engines, launchers
			continue
		}
		out = append(out, InstalledGame{Store: "Epic", ID: m.AppName, Name: m.DisplayName, InstallTo: filepath.Clean(m.InstallLocation)})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// DefaultGOGDir is where GOG Galaxy installs games (Windows only).
func DefaultGOGDir() string {
	if runtime.GOOS == "windows" {
		return `C:\Program Files (x86)\GOG Galaxy\Games`
	}
	return ""
}

// ScanGOG lists games installed by GOG Galaxy (or GOG's offline installers):
// every game folder carries a goggame-<id>.info file naming it.
func ScanGOG(gamesDir string) ([]InstalledGame, error) {
	if gamesDir == "" {
		return nil, errors.New("no GOG games folder set")
	}
	dirs, err := os.ReadDir(gamesDir) // #nosec G304 -- a folder the user chose (checked by the caller)
	if err != nil {
		return nil, errors.New("folder not found: " + gamesDir)
	}
	var out []InstalledGame
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(gamesDir, d.Name())
		infos, _ := filepath.Glob(filepath.Join(dir, "goggame-*.info"))
		for _, f := range infos {
			b, err := os.ReadFile(f) // #nosec G304 G703 -- inside the folder the user chose
			if err != nil {
				continue
			}
			var info struct {
				GameID string `json:"gameId"`
				RootID string `json:"rootGameId"`
				Name   string `json:"name"`
			}
			if json.Unmarshal(b, &info) != nil || info.Name == "" || info.RootID != "" && info.RootID != info.GameID {
				continue // DLCs carry their parent's rootGameId
			}
			out = append(out, InstalledGame{Store: "GOG", ID: info.GameID, Name: info.Name, InstallTo: dir})
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// DefaultHeroicDir is where the Heroic Games Launcher keeps its store cache
// (your Epic and GOG libraries, installed or not), "" when it isn't there.
func DefaultHeroicDir() string {
	var dirs []string
	if cfg, err := os.UserConfigDir(); err == nil {
		dirs = append(dirs, filepath.Join(cfg, "heroic", "store_cache"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".var", "app", "com.heroicgameslauncher.hgl", "config", "heroic", "store_cache"))
	}
	for _, d := range dirs {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	return ""
}

// ScanHeroic lists the Epic and GOG games you own, from the Heroic Games
// Launcher's own files on this computer (no account sign-in, nothing sent
// anywhere): store_cache/legendary_library.json and gog_library.json.
func ScanHeroic(dir string) ([]InstalledGame, error) {
	type game struct {
		AppName     string `json:"app_name"`
		Title       string `json:"title"`
		IsInstalled bool   `json:"is_installed"`
		IsDLC       bool   `json:"is_dlc"`
		Install     struct {
			InstallPath string `json:"install_path"`
		} `json:"install"`
	}
	var out []InstalledGame
	read := func(file, store string) error {
		b, err := os.ReadFile(filepath.Join(dir, file)) // #nosec G304 -- the launcher's own cache in a folder the user chose
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		var lib struct {
			Library []game `json:"library"`
			Games   []game `json:"games"`
		}
		if err := json.Unmarshal(b, &lib); err != nil {
			return errors.New(file + ": " + err.Error())
		}
		for _, g := range append(lib.Library, lib.Games...) {
			if g.AppName == "" || g.Title == "" || g.IsDLC {
				continue
			}
			ig := InstalledGame{Store: store, ID: g.AppName, Name: g.Title}
			if g.IsInstalled {
				ig.InstallTo = g.Install.InstallPath
			}
			out = append(out, ig)
		}
		return nil
	}
	if err := read("legendary_library.json", "Epic"); err != nil {
		return nil, err
	}
	if err := read("gog_library.json", "GOG"); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}
