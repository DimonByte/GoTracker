package imports

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Playnite: JSON from tools/playnite-export.ps1, or CSV from the "Library Exporter"
// extension. Installed games get their install folder as Local Files, covers and
// backgrounds are copied from Playnite's own files, and Steam games are linked to
// Steam so GoTracker can fetch full metadata.

const playniteSteamPlugin = "cb91dfc9-b977-43bf-8e70-55f46e410fab"

type playniteGame struct {
	ID               string   `json:"Id"`
	Name             string   `json:"Name"`
	Platforms        flexList `json:"Platforms"`
	Source           string   `json:"Source"`
	PluginID         string   `json:"PluginId"`
	GameID           string   `json:"GameId"`
	Playtime         flexNum  `json:"Playtime"`
	Added            string   `json:"Added"`
	LastActivity     string   `json:"LastActivity"`
	CompletionStatus string   `json:"CompletionStatus"`
	Favorite         bool     `json:"Favorite"`
	IsInstalled      bool     `json:"IsInstalled"`
	InstallDirectory string   `json:"InstallDirectory"`
	ReleaseYear      flexNum  `json:"ReleaseYear"`
	UserScore        flexNum  `json:"UserScore"`
	Genres           flexList `json:"Genres"`
	Developers       flexList `json:"Developers"`
	Publishers       flexList `json:"Publishers"`
	Tags             flexList `json:"Tags"`
	AgeRatings       flexList `json:"AgeRatings"`
	Description      string   `json:"Description"`
	Notes            string   `json:"Notes"`
	CoverImage       string   `json:"CoverImage"`
	BackgroundImage  string   `json:"BackgroundImage"`
}

// flexList accepts a JSON array, a single string or null (PowerShell collapses 1-item arrays).
type flexList []string

func (f *flexList) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if b[0] == '[' {
		var a []string
		if err := json.Unmarshal(b, &a); err == nil {
			*f = a
			return nil
		}
		var objs []struct{ Name string }
		if err := json.Unmarshal(b, &objs); err == nil {
			for _, o := range objs {
				*f = append(*f, o.Name)
			}
		}
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) == nil && s != "" {
		*f = splitList(s, ",;")
	}
	return nil
}

// flexNum accepts numbers, numeric strings or null.
type flexNum float64

func (f *flexNum) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err == nil {
		*f = flexNum(v)
	}
	return nil
}

func playniteStatus(s string) core.Status {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "beaten", "completed":
		return core.Completed
	case "playing", "played":
		return core.Current
	case "abandoned":
		return core.Dropped
	case "on hold", "onhold":
		return core.Paused
	case "plan to play", "not played", "":
		return core.Planned
	}
	if st := core.ParseStatus(s); st != "" {
		return st
	}
	return core.Planned
}

func (g playniteGame) item() Item {
	it := Item{Type: core.Game, Title: g.Name, Year: int(g.ReleaseYear), PlaytimeMin: int(g.Playtime) / 60, Favorite: g.Favorite, Owned: true,
		OwnedFormat: firstNonEmpty(g.Source, strings.Join(g.Platforms, ", ")), Platforms: g.Platforms, Genres: g.Genres,
		Creators: g.Developers, Tags: g.Tags, Description: g.Description, Notes: g.Notes, AddedAt: core.NormDate(g.Added),
		Status: playniteStatus(g.CompletionStatus), CoverFile: localFile(g.CoverImage), BackdropFile: localFile(g.BackgroundImage)}
	if strings.HasPrefix(g.CoverImage, "http") {
		it.Cover = g.CoverImage
	}
	if len(g.Publishers) > 0 {
		it.Publisher = g.Publishers[0]
	}
	if g.UserScore > 0 {
		it.Score = ScorePtr(float64(g.UserScore))
	}
	if g.IsInstalled && g.InstallDirectory != "" {
		it.LocalPath = g.InstallDirectory
	}
	if len(g.AgeRatings) > 0 {
		it.AgeRating = g.AgeRatings[0]
	}
	if d := core.NormDate(g.LastActivity); d != "" && it.PlaytimeMin > 0 {
		it.Activity = []core.Activity{{Day: d, Kind: "import", Amount: 1, Minutes: it.PlaytimeMin}}
	}
	if it.Status == core.Completed {
		it.EndDate = core.NormDate(g.LastActivity)
	}
	if g.ID != "" {
		it.AddID("playnite", g.ID, "playnite://playnite/showgame/"+g.ID)
	}
	if strings.EqualFold(g.PluginID, playniteSteamPlugin) && g.GameID != "" {
		it.AddID("steam", g.GameID, "https://store.steampowered.com/app/"+g.GameID+"/")
	}
	return it
}

func localFile(p string) string {
	if p == "" || strings.HasPrefix(p, "http") {
		return ""
	}
	return p
}

// IsPlayniteJSON reports whether data looks like a Playnite export.
func IsPlayniteJSON(data []byte) bool {
	head := string(data[:min(len(data), 6000)])
	return strings.Contains(head, `"CompletionStatus"`) && (strings.Contains(head, `"PluginId"`) || strings.Contains(head, `"InstallDirectory"`))
}

func parsePlaynite(files []File) ([]Item, error) {
	var out []Item
	for _, f := range files {
		n := strings.ToLower(f.Name)
		switch {
		case strings.HasSuffix(n, ".json"):
			data := bytes.TrimPrefix(f.Data, []byte("\xef\xbb\xbf"))
			var games []playniteGame
			if err := json.Unmarshal(data, &games); err != nil {
				var one playniteGame
				if json.Unmarshal(data, &one) != nil {
					return nil, fmt.Errorf("not a Playnite export: %w", err)
				}
				games = []playniteGame{one}
			}
			for _, g := range games {
				if g.Name != "" {
					out = append(out, g.item())
				}
			}
		case strings.HasSuffix(n, ".csv"):
			t, err := ParseCSV(f.Data)
			if err != nil {
				continue
			}
			for _, r := range t.Rows {
				g := playniteGame{ID: t.Get(r, "Id", "Game Id"), Name: t.Get(r, "Name"), Source: t.Get(r, "Source", "Library"), CompletionStatus: t.Get(r, "CompletionStatus", "Completion Status"),
					InstallDirectory: t.Get(r, "InstallDirectory", "Install Directory"), Description: t.Get(r, "Description"), Notes: t.Get(r, "Notes"),
					Added: t.Get(r, "Added", "Date Added"), LastActivity: t.Get(r, "LastActivity", "Last Activity", "Last Played"),
					Platforms: splitList(t.Get(r, "Platforms", "Platform"), ",;"), Genres: splitList(t.Get(r, "Genres"), ",;"),
					Developers: splitList(t.Get(r, "Developers"), ",;"), Publishers: splitList(t.Get(r, "Publishers"), ",;"),
					Tags: splitList(t.Get(r, "Tags"), ",;"), AgeRatings: splitList(t.Get(r, "AgeRatings", "Age Ratings"), ",;"),
					Favorite: truthy(t.Get(r, "Favorite")), IsInstalled: truthy(t.Get(r, "IsInstalled", "Installed")),
					PluginID: t.Get(r, "PluginId", "Plugin Id"), GameID: t.Get(r, "GameId", "Game ID")}
				g.ReleaseYear = flexNum(t.Int(r, "ReleaseYear", "Release Year"))
				g.UserScore = flexNum(t.Float(r, "UserScore", "User Score"))
				pt := t.Get(r, "Playtime", "Time Played")
				if strings.Contains(pt, ":") {
					parts := strings.Split(pt, ":")
					h, _ := strconv.Atoi(parts[0])
					m := 0
					if len(parts) > 1 {
						m, _ = strconv.Atoi(parts[1])
					}
					g.Playtime = flexNum((h*60 + m) * 60)
				} else {
					v, _ := strconv.ParseFloat(pt, 64)
					g.Playtime = flexNum(v)
				}
				if g.Name != "" {
					out = append(out, g.item())
				}
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no Playnite games found — export with tools/playnite-export.ps1")
	}
	return out, nil
}
