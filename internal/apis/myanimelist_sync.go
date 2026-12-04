package apis

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// MyAnimeList (official API v2)
//
// Reads a public list with MyAnimeList's official API. It needs a free Client ID
// (myanimelist.net/apiconfig → Create ID, app type "other"); MAL's terms do not
// allow scraping its website, so GoTracker no longer reads the list pages.

// MALPull reads a public MyAnimeList anime + manga list.
func MALPull(ctx context.Context, username, clientID string, job *core.Job) ([]imports.Item, error) {
	if username == "" {
		return nil, errors.New("MyAnimeList username required")
	}
	if clientID == "" {
		return nil, errors.New("add a MyAnimeList Client ID in Data Providers → Global metadata (free at myanimelist.net/apiconfig) — or import your MAL XML export instead, which needs nothing")
	}
	h := map[string]string{"X-MAL-CLIENT-ID": clientID}
	var out []imports.Item
	for _, kind := range []string{"anime", "manga"} {
		fields := "list_status{status,score,num_episodes_watched,num_chapters_read,is_rewatching,is_rereading,start_date,finish_date,num_times_rewatched,num_times_reread,tags,comments,updated_at},num_episodes,num_chapters,alternative_titles,start_date,main_picture,nsfw"
		next := fmt.Sprintf("https://api.myanimelist.net/v2/users/%s/%slist?limit=1000&nsfw=true&fields=%s", url.PathEscape(username), kind, url.QueryEscape(fields))
		n := 0
		for next != "" && ctx.Err() == nil {
			if job != nil {
				job.SetCurrent(fmt.Sprintf("Downloading MyAnimeList %s list (%d so far)", kind, n))
			}
			var page struct {
				Data []struct {
					Node struct {
						ID          int    `json:"id"`
						Title       string `json:"title"`
						NumEpisodes int    `json:"num_episodes"`
						NumChapters int    `json:"num_chapters"`
						StartDate   string `json:"start_date"`
						NSFW        string `json:"nsfw"`
						MainPicture struct {
							Large string `json:"large"`
						} `json:"main_picture"`
						AltTitles struct {
							En string `json:"en"`
							Ja string `json:"ja"`
						} `json:"alternative_titles"`
					} `json:"node"`
					ListStatus struct {
						Status       string   `json:"status"`
						Score        int      `json:"score"`
						Episodes     int      `json:"num_episodes_watched"`
						Chapters     int      `json:"num_chapters_read"`
						Rewatching   bool     `json:"is_rewatching"`
						Rereading    bool     `json:"is_rereading"`
						StartDate    string   `json:"start_date"`
						FinishDate   string   `json:"finish_date"`
						TimesWatched int      `json:"num_times_rewatched"`
						TimesRead    int      `json:"num_times_reread"`
						Tags         []string `json:"tags"`
						Comments     string   `json:"comments"`
					} `json:"list_status"`
				} `json:"data"`
				Paging struct {
					Next string `json:"next"`
				} `json:"paging"`
			}
			if err := meta.GetJSON(ctx, next, &page, h); err != nil {
				var he *meta.HTTPError
				if errors.As(err, &he) && (he.Status == 403 || he.Status == 404) && kind == "anime" {
					return nil, fmt.Errorf("MyAnimeList list for %q is private or the user doesn't exist", username)
				}
				return nil, err
			}
			for _, d := range page.Data {
				t := core.Anime
				if kind == "manga" {
					t = core.Manga
				}
				ls := d.ListStatus
				it := imports.Item{Type: t, Title: firstNonEmpty(d.Node.AltTitles.En, d.Node.Title), OriginalTitle: d.Node.AltTitles.Ja,
					Year: core.YearOf(d.Node.StartDate), Score: imports.ScorePtr(float64(ls.Score) * 10), Progress: ls.Episodes + ls.Chapters,
					Total: d.Node.NumEpisodes + d.Node.NumChapters, StartDate: core.NormDate(ls.StartDate), EndDate: core.NormDate(ls.FinishDate),
					Repeats: ls.TimesWatched + ls.TimesRead, Notes: ls.Comments, Tags: ls.Tags, Cover: d.Node.MainPicture.Large,
					IsAdult: d.Node.NSFW == "black"}
				it.Status = map[string]core.Status{"watching": core.Current, "reading": core.Current, "completed": core.Completed, "on_hold": core.Paused,
					"dropped": core.Dropped, "plan_to_watch": core.Planned, "plan_to_read": core.Planned}[ls.Status]
				if ls.Rewatching || ls.Rereading {
					it.Status = core.Repeating
				}
				if it.Status == "" {
					it.Status = core.Planned
				}
				id := strconv.Itoa(d.Node.ID)
				it.AddID("mal", id, "https://myanimelist.net/"+kind+"/"+id)
				out = append(out, it)
				n++
			}
			next = page.Paging.Next
		}
		logf(job, "MyAnimeList %s: %d entries", kind, n)
	}
	return out, nil
}
