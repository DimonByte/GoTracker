package apis

import (
	"context"
	"errors"
	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
	"net/url"
	"strconv"
	"strings"
)

// ShikimoriPull reads a public Shikimori anime + manga list.
func ShikimoriPull(ctx context.Context, username string, job *core.Job) ([]imports.Item, error) {
	if strings.TrimSpace(username) == "" {
		return nil, errors.New("Shikimori username required")
	}
	base := "https://shikimori.io/api/users/" + url.PathEscape(username)
	var out []imports.Item
	for _, kind := range []string{"anime", "manga"} {
		var rows []struct {
			Score     int        `json:"score"`
			Status    string     `json:"status"`
			Episodes  int        `json:"episodes"`
			Chapters  int        `json:"chapters"`
			Rewatches int        `json:"rewatches"`
			Text      string     `json:"text"`
			CreatedAt string     `json:"created_at"`
			UpdatedAt string     `json:"updated_at"`
			Anime     *shikiItem `json:"anime"`
			Manga     *shikiItem `json:"manga"`
		}
		if err := meta.GetJSON(ctx, base+"/"+kind+"_rates?limit=5000", &rows, nil); err != nil {
			if kind == "manga" && len(out) > 0 {
				logf(job, "Shikimori manga list skipped: %v", err)
				break
			}
			return nil, err
		}
		for _, r := range rows {
			si := r.Anime
			t := core.Anime
			if si == nil {
				si, t = r.Manga, core.Manga
			}
			if si == nil {
				continue
			}
			it := imports.Item{Type: t, Title: si.Name, Score: imports.ScorePtr(float64(r.Score) * 10), Progress: r.Episodes + r.Chapters,
				Repeats: r.Rewatches, Notes: r.Text, AddedAt: r.CreatedAt, Total: si.Episodes + si.Chapters, Year: core.YearOf(si.AiredOn)}
			it.Status = map[string]core.Status{"planned": core.Planned, "watching": core.Current, "rewatching": core.Repeating, "completed": core.Completed,
				"on_hold": core.Paused, "dropped": core.Dropped}[r.Status]
			if it.Status == "" {
				it.Status = core.Planned
			}
			if it.Status == core.Completed {
				it.EndDate = core.NormDate(r.UpdatedAt)
			}
			id := strconv.Itoa(si.ID)
			it.AddID("mal", id, "https://myanimelist.net/"+kind+"/"+id)
			out = append(out, it)
		}
		logf(job, "Shikimori %s: %d entries", kind, len(rows))
	}
	return out, nil
}

type shikiItem struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Episodes int    `json:"episodes"`
	Chapters int    `json:"chapters"`
	AiredOn  string `json:"aired_on"`
}

// ======================= Open Library reading log (public) =======================
