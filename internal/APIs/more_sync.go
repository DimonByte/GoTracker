package apis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// ======================= Kitsu (public library, no key) =======================

// KitsuPull reads a public Kitsu library (anime + manga) by username.
func KitsuPull(ctx context.Context, username string, job *core.Job) ([]imports.Item, error) {
	h := map[string]string{"Accept": "application/vnd.api+json"}
	var users struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := meta.GetJSON(ctx, "https://kitsu.io/api/edge/users?filter[slug]="+url.QueryEscape(username), &users, h); err != nil {
		return nil, err
	}
	if len(users.Data) == 0 {
		if err := meta.GetJSON(ctx, "https://kitsu.io/api/edge/users?filter[name]="+url.QueryEscape(username), &users, h); err != nil {
			return nil, err
		}
	}
	if len(users.Data) == 0 {
		return nil, fmt.Errorf("Kitsu user %q not found", username)
	}
	uid := users.Data[0].ID
	var out []imports.Item
	next := "https://kitsu.io/api/edge/library-entries?filter[userId]=" + uid + "&include=media,media.mappings&page[limit]=500"
	for next != "" && ctx.Err() == nil {
		if job != nil {
			job.SetCurrent(fmt.Sprintf("Downloading Kitsu library (%d so far)", len(out)))
		}
		var page struct {
			Data []struct {
				Attributes struct {
					Status         string `json:"status"`
					Progress       int    `json:"progress"`
					RatingTwenty   int    `json:"ratingTwenty"`
					ReconsumeCount int    `json:"reconsumeCount"`
					StartedAt      string `json:"startedAt"`
					ProgressedAt   string `json:"progressedAt"`
					FinishedAt     string `json:"finishedAt"`
					Notes          string `json:"notes"`
					CreatedAt      string `json:"createdAt"`
				} `json:"attributes"`
				Relationships struct {
					Media struct {
						Data *struct{ ID, Type string } `json:"data"`
					} `json:"media"`
				} `json:"relationships"`
			} `json:"data"`
			Included []struct {
				ID            string          `json:"id"`
				Type          string          `json:"type"`
				Attributes    json.RawMessage `json:"attributes"`
				Relationships struct {
					Mappings struct {
						Data []struct{ ID, Type string } `json:"data"`
					} `json:"mappings"`
				} `json:"relationships"`
			} `json:"included"`
			Links struct {
				Next string `json:"next"`
			} `json:"links"`
		}
		if err := meta.GetJSON(ctx, next, &page, h); err != nil {
			return nil, err
		}
		type mediaInfo struct {
			CanonicalTitle string                  `json:"canonicalTitle"`
			Titles         map[string]string       `json:"titles"`
			Slug           string                  `json:"slug"`
			StartDate      string                  `json:"startDate"`
			EpisodeCount   int                     `json:"episodeCount"`
			ChapterCount   int                     `json:"chapterCount"`
			EpisodeLength  int                     `json:"episodeLength"`
			NSFW           bool                    `json:"nsfw"`
			PosterImage    *struct{ Large string } `json:"posterImage"`
			ExternalSite   string                  `json:"externalSite"`
			ExternalID     string                  `json:"externalId"`
		}
		media := map[string]mediaInfo{}
		malByMapping := map[string]string{}
		mappingsOf := map[string][]string{}
		for _, inc := range page.Included {
			var mi mediaInfo
			_ = json.Unmarshal(inc.Attributes, &mi)
			if inc.Type == "mappings" {
				if strings.HasPrefix(mi.ExternalSite, "myanimelist/") {
					malByMapping[inc.ID] = mi.ExternalID
				}
				continue
			}
			media[inc.Type+":"+inc.ID] = mi
			for _, mp := range inc.Relationships.Mappings.Data {
				mappingsOf[inc.Type+":"+inc.ID] = append(mappingsOf[inc.Type+":"+inc.ID], mp.ID)
			}
		}
		mal := map[string]string{}
		for k, ids := range mappingsOf {
			for _, id := range ids {
				if v := malByMapping[id]; v != "" {
					mal[k] = v
				}
			}
		}
		for _, d := range page.Data {
			ref := d.Relationships.Media.Data
			if ref == nil {
				continue
			}
			mi := media[ref.Type+":"+ref.ID]
			a := d.Attributes
			t := core.Anime
			if ref.Type == "manga" {
				t = core.Manga
			}
			it := imports.Item{Type: t, Title: firstNonEmpty(mi.Titles["en"], mi.Titles["en_jp"], mi.CanonicalTitle), OriginalTitle: mi.Titles["ja_jp"],
				Year: core.YearOf(mi.StartDate), Progress: a.Progress, Repeats: a.ReconsumeCount, Notes: a.Notes, IsAdult: mi.NSFW,
				StartDate: core.NormDate(a.StartedAt), EndDate: core.NormDate(a.FinishedAt), AddedAt: a.CreatedAt, Total: mi.EpisodeCount + mi.ChapterCount,
				Runtime: mi.EpisodeLength, Score: imports.ScorePtr(float64(a.RatingTwenty) * 5)}
			if mi.PosterImage != nil {
				it.Cover = mi.PosterImage.Large
			}
			it.Status = map[string]core.Status{"current": core.Current, "planned": core.Planned, "completed": core.Completed, "on_hold": core.Paused, "dropped": core.Dropped}[a.Status]
			if it.Status == "" {
				it.Status = core.Planned
			}
			it.AddID("kitsu", ref.ID, "https://kitsu.io/"+ref.Type+"/"+mi.Slug)
			if v := mal[ref.Type+":"+ref.ID]; v != "" {
				it.AddID("mal", v, "")
			}
			out = append(out, it)
		}
		next = page.Links.Next
	}
	logf(job, "Kitsu: %d entries", len(out))
	return out, nil
}

// ======================= Shikimori (public, ids are MyAnimeList ids) =======================

// ShikimoriPull reads a public Shikimori anime + manga list.
func ShikimoriPull(ctx context.Context, username string, job *core.Job) ([]imports.Item, error) {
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

// OpenLibraryPull reads a public Open Library reading log.
func OpenLibraryPull(ctx context.Context, username string, job *core.Job) ([]imports.Item, error) {
	if username == "" {
		return nil, errors.New("Open Library username required")
	}
	shelves := map[string]core.Status{"want-to-read": core.Planned, "currently-reading": core.Current, "already-read": core.Completed}
	var out []imports.Item
	for shelf, st := range shelves {
		for page := 1; page < 200; page++ {
			var res struct {
				Entries []struct {
					Work struct {
						Title       string   `json:"title"`
						Key         string   `json:"key"`
						AuthorNames []string `json:"author_names"`
						FirstYear   int      `json:"first_publish_year"`
						CoverID     int      `json:"cover_id"`
					} `json:"work"`
					LoggedDate string `json:"logged_date"`
				} `json:"reading_log_entries"`
			}
			u := fmt.Sprintf("https://openlibrary.org/people/%s/books/%s.json?page=%d", url.PathEscape(username), shelf, page)
			if err := meta.GetJSON(ctx, u, &res, nil); err != nil {
				if page == 1 && shelf == "want-to-read" {
					return nil, fmt.Errorf("could not read Open Library reading log (is it public?): %w", err)
				}
				break
			}
			for _, e := range res.Entries {
				it := imports.Item{Type: core.Book, Title: e.Work.Title, Year: e.Work.FirstYear, Creators: e.Work.AuthorNames, Status: st,
					AddedAt: core.NormDate(strings.ReplaceAll(e.LoggedDate, "/", "-"))}
				if st == core.Completed {
					it.EndDate = it.AddedAt
				}
				if e.Work.CoverID > 0 {
					it.Cover = fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", e.Work.CoverID)
				}
				id := strings.TrimPrefix(e.Work.Key, "/works/")
				it.AddID("openlibrary", id, "https://openlibrary.org"+e.Work.Key)
				out = append(out, it)
			}
			if len(res.Entries) < 100 {
				break
			}
		}
	}
	logf(job, "Open Library: %d books", len(out))
	return out, nil
}
