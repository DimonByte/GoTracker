package apis

import (
	"context"
	"errors"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// Xbox (OpenXBL)

// XboxPull imports Xbox title history using an OpenXBL API key.
func XboxPull(ctx context.Context, key string, job *core.Job) ([]imports.Item, error) {
	if key == "" {
		return nil, errors.New("OpenXBL API key required (xbl.io)")
	}
	var r struct {
		Titles []struct {
			TitleID      string   `json:"titleId"`
			Name         string   `json:"name"`
			DisplayImage string   `json:"displayImage"`
			Devices      []string `json:"devices"`
			Type         string   `json:"type"`
			Achievement  struct {
				ProgressPercentage float64 `json:"progressPercentage"`
			} `json:"achievement"`
			TitleHistory struct {
				LastTimePlayed string `json:"lastTimePlayed"`
			} `json:"titleHistory"`
		} `json:"titles"`
	}
	if err := meta.GetJSON(ctx, "https://xbl.io/api/v2/achievements", &r, map[string]string{"X-Authorization": key, "Accept": "application/json"}); err != nil {
		return nil, err
	}
	var out []imports.Item
	for _, t := range r.Titles {
		if t.Type != "" && t.Type != "Game" {
			continue
		}
		it := imports.Item{Type: core.Game, Title: cleanGameName(t.Name), Status: core.Current, Owned: true, OwnedFormat: "Xbox", Platforms: t.Devices, Cover: t.DisplayImage}
		if t.Achievement.ProgressPercentage >= 100 {
			it.Status = core.Completed
		}
		if d := core.NormDate(t.TitleHistory.LastTimePlayed); d != "" {
			it.Activity = []core.Activity{{Day: d, Kind: "import", Amount: 1}}
			if it.Status == core.Completed {
				it.EndDate = d
			}
		}
		it.AddID("xbox", t.TitleID, "")
		out = append(out, it)
	}
	logf(job, "Xbox: %d games", len(out))
	return out, nil
}
