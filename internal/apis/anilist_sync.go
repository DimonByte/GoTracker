package apis

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// AniList

const alListQuery = `query($u:String,$t:MediaType){MediaListCollection(userName:$u,type:$t){lists{name isCustomList entries{
status score(format:POINT_100) progress progressVolumes repeat notes private hiddenFromStatusLists customLists
startedAt{year month day} completedAt{year month day} createdAt updatedAt
media{id idMal type format episodes chapters duration isAdult averageScore title{romaji english native} coverImage{extraLarge large} startDate{year month day}}
}}}}`

func alStatus(s string) core.Status {
	switch s {
	case "CURRENT":
		return core.Current
	case "PLANNING":
		return core.Planned
	case "COMPLETED":
		return core.Completed
	case "DROPPED":
		return core.Dropped
	case "PAUSED":
		return core.Paused
	case "REPEATING":
		return core.Repeating
	}
	return core.Planned
}

type alD struct{ Year, Month, Day int }

func (d alD) s() string {
	if d.Year == 0 {
		return ""
	}
	m, dd := d.Month, d.Day
	if m == 0 {
		m = 1
	}
	if dd == 0 {
		dd = 1
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, m, dd)
}

// AniListPull reads a public (or token-authorised) AniList list.
func AniListPull(ctx context.Context, username, token string, job *core.Job) ([]imports.Item, error) {
	if username == "" && token != "" {
		var v struct {
			Viewer struct{ Name string }
		}
		if err := meta.AniListGQL(ctx, `{Viewer{name}}`, nil, token, &v); err != nil {
			return nil, err
		}
		username = v.Viewer.Name
	}
	if username == "" {
		return nil, errors.New("AniList username required")
	}
	var out []imports.Item
	for _, typ := range []string{"ANIME", "MANGA"} {
		var res struct {
			MediaListCollection struct {
				Lists []struct {
					Name         string
					IsCustomList bool `json:"isCustomList"`
					Entries      []struct {
						Status      string
						Score       float64
						Progress    int
						Repeat      int
						Notes       string
						Private     bool
						CustomLists map[string]bool `json:"customLists"`
						StartedAt   alD             `json:"startedAt"`
						CompletedAt alD             `json:"completedAt"`
						CreatedAt   int64           `json:"createdAt"`
						Media       struct {
							ID         int `json:"id"`
							IDMal      int `json:"idMal"`
							Format     string
							Episodes   int
							Chapters   int
							Duration   int
							IsAdult    bool `json:"isAdult"`
							Title      struct{ Romaji, English, Native string }
							CoverImage struct{ ExtraLarge, Large string } `json:"coverImage"`
							StartDate  alD                                `json:"startDate"`
						}
					}
				}
			}
		}
		logf(job, "Asking AniList for %s's %s list…", username, strings.ToLower(typ))
		if job != nil {
			job.SetCurrent("Downloading " + strings.ToLower(typ) + " list from AniList")
		}
		lctx, cancel := context.WithTimeout(ctx, 3*time.Minute) // big lists take a while
		err := meta.AniListGQL(lctx, alListQuery, map[string]any{"u": username, "t": typ}, token, &res)
		cancel()
		if err != nil {
			if strings.Contains(err.Error(), "Private User") || strings.Contains(err.Error(), "User not found") {
				return nil, fmt.Errorf("AniList: %v — check the username, or add an access token if the list is private", err)
			}
			return nil, err
		}
		seen := map[int]bool{}
		// status lists first; a custom list then only adds what is kept off
		// them on AniList ("Hide from status lists")
		all := res.MediaListCollection.Lists
		sort.SliceStable(all, func(i, j int) bool { return !all[i].IsCustomList && all[j].IsCustomList })
		for _, l := range all {
			for _, e := range l.Entries {
				if seen[e.Media.ID] {
					continue
				}
				seen[e.Media.ID] = true
				mt := core.Anime
				kind := "anime"
				if typ == "MANGA" {
					mt, kind = core.Manga, "manga"
				}
				it := imports.Item{Type: mt, Title: firstNonEmpty(e.Media.Title.English, e.Media.Title.Romaji), OriginalTitle: e.Media.Title.Native, Year: e.Media.StartDate.Year,
					Status: alStatus(e.Status), Score: imports.ScorePtr(e.Score), Progress: e.Progress, Repeats: e.Repeat, Notes: e.Notes,
					StartDate: e.StartedAt.s(), EndDate: e.CompletedAt.s(), Total: e.Media.Episodes + e.Media.Chapters, Runtime: e.Media.Duration,
					Cover: firstNonEmpty(e.Media.CoverImage.ExtraLarge, e.Media.CoverImage.Large), IsAdult: e.Media.IsAdult}
				if e.CreatedAt > 0 {
					it.AddedAt = time.Unix(e.CreatedAt, 0).UTC().Format(time.RFC3339)
				}
				for name, in := range e.CustomLists {
					if in {
						it.Lists = append(it.Lists, name)
					}
				}
				it.AddID("anilist", strconv.Itoa(e.Media.ID), fmt.Sprintf("https://anilist.co/%s/%d", kind, e.Media.ID))
				if e.Media.IDMal > 0 {
					it.AddID("mal", strconv.Itoa(e.Media.IDMal), fmt.Sprintf("https://myanimelist.net/%s/%d", kind, e.Media.IDMal))
				}
				out = append(out, it)
			}
		}
		logf(job, "AniList %s: %d entries", strings.ToLower(typ), len(seen))
	}
	return out, nil
}

// AniListPush saves an entry to AniList (needs an access token).
func AniListPush(ctx context.Context, token string, e *core.Entry) error {
	if token == "" {
		return errors.New("no AniList token")
	}
	id, _ := strconv.Atoi(e.Media.ExtID("anilist"))
	if id == 0 {
		return errors.New("not linked to AniList")
	}
	status := map[core.Status]string{core.Current: "CURRENT", core.Planned: "PLANNING", core.Completed: "COMPLETED", core.Dropped: "DROPPED", core.Paused: "PAUSED", core.Repeating: "REPEATING"}[e.Status]
	vars := map[string]any{"id": id, "status": status, "progress": e.Progress, "repeat": e.Repeats, "notes": e.Notes}
	if e.Score != nil {
		vars["score"] = int(*e.Score + 0.5)
	} else {
		vars["score"] = 0
	}
	date := func(s string) map[string]any {
		if len(s) < 10 {
			return map[string]any{"year": nil, "month": nil, "day": nil}
		}
		y, _ := strconv.Atoi(s[:4])
		m, _ := strconv.Atoi(s[5:7])
		d, _ := strconv.Atoi(s[8:10])
		return map[string]any{"year": y, "month": m, "day": d}
	}
	vars["start"], vars["end"] = date(e.StartDate), date(e.EndDate)
	q := `mutation($id:Int,$status:MediaListStatus,$progress:Int,$score:Int,$repeat:Int,$notes:String,$start:FuzzyDateInput,$end:FuzzyDateInput){
SaveMediaListEntry(mediaId:$id,status:$status,progress:$progress,scoreRaw:$score,repeat:$repeat,notes:$notes,startedAt:$start,completedAt:$end){id}}`
	var out any
	return meta.AniListGQL(ctx, q, vars, token, &out)
}

// AniListDelete removes an entry from the AniList list.
func AniListDelete(ctx context.Context, token string, m *core.Media) error {
	id, _ := strconv.Atoi(m.ExtID("anilist"))
	if id == 0 || token == "" {
		return nil
	}
	var found struct {
		MediaList *struct{ ID int } `json:"MediaList"`
	}
	var v struct{ Viewer struct{ ID int } }
	if err := meta.AniListGQL(ctx, `{Viewer{id}}`, nil, token, &v); err != nil {
		return err
	}
	if err := meta.AniListGQL(ctx, `query($m:Int,$u:Int){MediaList(mediaId:$m,userId:$u){id}}`, map[string]any{"m": id, "u": v.Viewer.ID}, token, &found); err != nil || found.MediaList == nil {
		if err != nil && strings.Contains(err.Error(), "Not Found") {
			return nil // not on the list: nothing to remove
		}
		return err
	}
	var out any
	return meta.AniListGQL(ctx, `mutation($id:Int){DeleteMediaListEntry(id:$id){deleted}}`, map[string]any{"id": found.MediaList.ID}, token, &out)
}

// AniListExchangeCode trades an OAuth authorization code for an access token
// (AniList API client: anilist.co/settings/developer → Create client).
func AniListExchangeCode(ctx context.Context, clientID, secret, redirect, code string) (token, username string, err error) {
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Message     string `json:"message"`
	}
	body := map[string]string{"grant_type": "authorization_code", "client_id": clientID, "client_secret": secret, "redirect_uri": redirect, "code": code}
	if err := meta.PostJSON(ctx, "https://anilist.co/api/v2/oauth/token", body, &out, nil); err != nil {
		return "", "", fmt.Errorf("AniList token exchange failed: %w", err)
	}
	if out.AccessToken == "" {
		return "", "", fmt.Errorf("AniList did not return a token: %s %s", out.Error, out.Message)
	}
	var v struct {
		Viewer struct{ Name string }
	}
	if err := meta.AniListGQL(ctx, `{Viewer{name}}`, nil, out.AccessToken, &v); err != nil {
		return out.AccessToken, "", nil
	}
	return out.AccessToken, v.Viewer.Name, nil
}
