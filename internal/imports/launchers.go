package imports

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
)

// Games installed through the launchers that need no folder from the user:
// Ubisoft Connect and GOG write what they install in the Windows registry,
// Amazon Games and the itch app keep a small database, and Xbox / Game Pass
// games are in an XboxGames folder. Everything is read, nothing is changed.

// ScanLaunchers lists what those launchers installed on this computer. A
// launcher that isn't there gives nothing; errors name the one that failed.
func ScanLaunchers() ([]InstalledGame, []string) {
	var out []InstalledGame
	var errs []string
	add := func(name string, g []InstalledGame, err error) {
		if err != nil {
			errs = append(errs, name+": "+err.Error())
		}
		out = append(out, g...)
	}
	add("GOG", registryGOG(), nil)
	add("Ubisoft Connect", registryUbisoft(), nil)
	if f := filepath.Join(os.Getenv("LOCALAPPDATA"), "Amazon Games", "Data", "Games", "Sql", "GameInstallInfo.sqlite"); os.Getenv("LOCALAPPDATA") != "" && fileExists(f) {
		g, err := ScanAmazon(f)
		add("Amazon Games", g, err)
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		if f := filepath.Join(cfg, "itch", "db", "butler.db"); fileExists(f) {
			g, err := ScanItch(f)
			add("itch.io", g, err)
		}
	}
	for _, d := range fixedDrives() {
		add("Xbox", ScanXbox(filepath.Join(d, "XboxGames")), nil)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, errs
}

func fileExists(p string) bool {
	fi, err := os.Stat(p) // #nosec G304 G703 -- a launcher's fixed place in the user's profile
	return err == nil && !fi.IsDir()
}

// ScanAmazon reads the Amazon Games app's list of installed games.
func ScanAmazon(dbFile string) ([]InstalledGame, error) {
	db, err := openReadOnly(dbFile)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := dbRows(db, `SELECT Id, ProductTitle, InstallDirectory FROM DbSet WHERE Installed = 1`)
	if err != nil {
		return nil, err
	}
	var out []InstalledGame
	for _, r := range rows {
		id, name, dir := fmt.Sprint(r["Id"]), fmt.Sprint(r["ProductTitle"]), fmt.Sprint(r["InstallDirectory"])
		if r["Id"] == nil || r["ProductTitle"] == nil || name == "" {
			continue
		}
		if r["InstallDirectory"] == nil {
			dir = ""
		}
		out = append(out, InstalledGame{Store: "Amazon", ID: id, Name: name, InstallTo: cleanDir(dir)})
	}
	return out, nil
}

// ScanItch reads the itch app's list of installed games ("caves").
func ScanItch(dbFile string) ([]InstalledGame, error) {
	db, err := openReadOnly(dbFile)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := dbRows(db, `SELECT c.id AS id, g.title AS title, l.path AS root, c.install_folder_name AS folder
		FROM caves c JOIN games g ON g.id = c.game_id LEFT JOIN install_locations l ON l.id = c.install_location_id
		WHERE coalesce(g.classification,'game') = 'game'`)
	if err != nil {
		return nil, err
	}
	var out []InstalledGame
	for _, r := range rows {
		if r["id"] == nil || r["title"] == nil {
			continue
		}
		g := InstalledGame{Store: "itch.io", ID: fmt.Sprint(r["id"]), Name: fmt.Sprint(r["title"])}
		if r["root"] != nil && r["folder"] != nil {
			if f := fmt.Sprint(r["folder"]); f != "" && !strings.Contains(f, "..") {
				g.InstallTo = filepath.Join(fmt.Sprint(r["root"]), f)
			}
		}
		out = append(out, g)
	}
	return out, nil
}

func cleanDir(d string) string {
	if strings.TrimSpace(d) == "" {
		return ""
	}
	return filepath.Clean(d)
}

// ScanXbox lists the games in an XboxGames folder (Xbox app, PC Game Pass).
func ScanXbox(root string) []InstalledGame {
	dirs, err := os.ReadDir(root) // #nosec G304 -- <drive>:\XboxGames
	if err != nil {
		return nil
	}
	var out []InstalledGame
	for _, d := range dirs {
		dir := filepath.Join(root, d.Name())
		if x, ok := ReadXboxGame(dir); ok {
			if x.Name == "" {
				x.Name = d.Name()
			}
			out = append(out, InstalledGame{Store: "Xbox", ID: x.AppID, Name: x.Name, InstallTo: dir})
		}
	}
	return out
}

// XboxGame is what a game's MicrosoftGame.config says.
type XboxGame struct{ Name, AppID string }

// ReadXboxGame reads the config of an Xbox / Game Pass game in dir. AppID is
// how Windows starts it (shell:AppsFolder\<AppID>): the game's own .exe
// refuses to run outside its package.
func ReadXboxGame(dir string) (XboxGame, bool) {
	b, err := os.ReadFile(filepath.Join(dir, "Content", "MicrosoftGame.config")) // #nosec G304 -- in the game's folder (checked by the caller)
	if err != nil {
		if b, err = os.ReadFile(filepath.Join(dir, "MicrosoftGame.config")); err != nil { // #nosec G304 -- as above
			return XboxGame{}, false
		}
	}
	var c struct {
		Identity struct {
			Name      string `xml:"Name,attr"`
			Publisher string `xml:"Publisher,attr"`
		} `xml:"Identity"`
		Exes []struct {
			ID string `xml:"Id,attr"`
		} `xml:"ExecutableList>Executable"`
		Visuals struct {
			Name string `xml:"DefaultDisplayName,attr"`
		} `xml:"ShellVisuals"`
	}
	if xml.Unmarshal(b, &c) != nil || c.Identity.Name == "" || c.Identity.Publisher == "" {
		return XboxGame{}, false
	}
	app := "Game"
	if len(c.Exes) > 0 && c.Exes[0].ID != "" {
		app = c.Exes[0].ID
	}
	g := XboxGame{Name: c.Visuals.Name, AppID: c.Identity.Name + "_" + PublisherID(c.Identity.Publisher) + "!" + app}
	if strings.HasPrefix(g.Name, "ms-resource:") {
		g.Name = ""
	}
	for _, r := range g.AppID { // it goes to a program as an argument: names only
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-!", r)) {
			return XboxGame{}, false
		}
	}
	return g, true
}

// PublisherID is the 13-letter form of a package's publisher that Windows
// puts in package names: the first 8 bytes of a SHA-256, in base 32.
func PublisherID(publisher string) string {
	var u []byte
	for _, c := range utf16.Encode([]rune(publisher)) {
		u = binary.LittleEndian.AppendUint16(u, c)
	}
	sum := sha256.Sum256(u)
	n := binary.BigEndian.Uint64(sum[:8])
	const abc = "0123456789abcdefghjkmnpqrstvwxyz"
	out := make([]byte, 13)
	for i := range 12 {
		out[i] = abc[n>>(59-5*i)&31]
	}
	out[12] = abc[n<<1&31] // the last 4 bits, padded with a zero
	return string(out)
}

// gogInfo is a goggame-<id>.info file, found in every GOG game's folder.
type gogInfo struct {
	GameID    string `json:"gameId"`
	RootID    string `json:"rootGameId"`
	Name      string `json:"name"`
	PlayTasks []struct {
		Primary  bool   `json:"isPrimary"`
		Type     string `json:"type"`
		Category string `json:"category"`
		Path     string `json:"path"`
	} `json:"playTasks"`
}

// readGOG reads the game's own info file in dir (not one of its DLCs').
func readGOG(dir string) (gogInfo, bool) {
	infos, _ := filepath.Glob(filepath.Join(dir, "goggame-*.info"))
	for _, f := range infos {
		b, err := os.ReadFile(f) // #nosec G304 G703 -- inside the game's folder (checked by the caller)
		if err != nil {
			continue
		}
		var i gogInfo
		if json.Unmarshal(b, &i) != nil || i.Name == "" || i.RootID != "" && i.RootID != i.GameID {
			continue // DLCs carry their parent's rootGameId
		}
		return i, true
	}
	return gogInfo{}, false
}

// GOGProgram is the program GOG itself starts for the game in dir ("" when
// this isn't a GOG game or its info file names none).
func GOGProgram(dir string) string {
	i, ok := readGOG(dir)
	if !ok {
		return ""
	}
	for _, primary := range []bool{true, false} {
		for _, t := range i.PlayTasks {
			if t.Primary != primary || t.Path == "" || t.Type != "" && t.Type != "FileTask" || !primary && t.Category != "game" {
				continue
			}
			rel := filepath.FromSlash(strings.ReplaceAll(t.Path, `\`, "/"))
			if !filepath.IsLocal(rel) {
				continue
			}
			if p := filepath.Join(dir, rel); fileExists(p) {
				return p
			}
		}
	}
	return ""
}
