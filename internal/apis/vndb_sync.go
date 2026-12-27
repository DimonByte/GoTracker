package apis

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// VNDB

// VNDBPull reads a VNDB user list (public, or private with token).
func VNDBPull(ctx context.Context, username, token string, job *core.Job) ([]imports.Item, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("VNDB username or user id required")
	}
	uid := username
	if !regexp.MustCompile(`^u\d+$`).MatchString(uid) {
		var users map[string]*struct {
			ID string `json:"id"`
		}
		if err := meta.GetJSON(ctx, "https://api.vndb.org/kana/user?q="+url.QueryEscape(username), &users, nil); err != nil {
			return nil, err
		}
		u := users[username]
		if u == nil {
			for _, v := range users {
				u = v
			}
		}
		if u == nil {
			return nil, fmt.Errorf("VNDB user %q not found", username)
		}
		uid = u.ID
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Token " + token
	}
	var out []imports.Item
	for page := 1; page < 100; page++ {
		var res struct {
			More    bool `json:"more"`
			Results []struct {
				ID       string `json:"id"`
				Vote     int    `json:"vote"`
				Started  string `json:"started"`
				Finished string `json:"finished"`
				Notes    string `json:"notes"`
				Added    int64  `json:"added"`
				Labels   []struct {
					ID    int    `json:"id"`
					Label string `json:"label"`
				} `json:"labels"`
				VN struct {
					Title         string `json:"title"`
					Released      string `json:"released"`
					LengthMinutes int    `json:"length_minutes"`
					Image         *struct {
						URL    string  `json:"url"`
						Sexual float64 `json:"sexual"`
					} `json:"image"`
				} `json:"vn"`
			} `json:"results"`
		}
		body := map[string]any{"user": uid, "fields": "id,vote,started,finished,notes,added,labels.id,labels.label,vn.title,vn.released,vn.length_minutes,vn.image.url,vn.image.sexual", "results": 100, "page": page}
		if err := meta.PostJSON(ctx, "https://api.vndb.org/kana/ulist", body, &res, h); err != nil {
			return nil, err
		}
		for _, r := range res.Results {
			it := imports.Item{Type: core.VN, Title: r.VN.Title, Year: core.YearOf(r.VN.Released), Score: imports.ScorePtr(float64(r.Vote)), Notes: r.Notes,
				StartDate: core.NormDate(r.Started), EndDate: core.NormDate(r.Finished), Runtime: r.VN.LengthMinutes}
			if r.VN.Image != nil {
				it.Cover = r.VN.Image.URL
				it.IsAdult = r.VN.Image.Sexual >= 1.5
			}
			if r.Added > 0 {
				it.AddedAt = time.Unix(r.Added, 0).UTC().Format(time.RFC3339)
			}
			for _, l := range r.Labels {
				switch l.ID {
				case 1:
					it.Status = core.Current
				case 2:
					it.Status = core.Completed
				case 3:
					it.Status = core.Paused
				case 4:
					it.Status = core.Dropped
				case 5:
					if it.Status == "" {
						it.Status = core.Planned
					}
				case 6:
					// blacklist: skip label
				default:
					if l.ID > 10 {
						it.Lists = append(it.Lists, l.Label)
					}
				}
			}
			if it.Status == "" {
				if it.Score != nil {
					it.Status = core.Completed
				} else {
					it.Status = core.Planned
				}
			}
			it.AddID("vndb", r.ID, "https://vndb.org/"+r.ID)
			out = append(out, it)
		}
		if !res.More {
			break
		}
	}
	logf(job, "VNDB: %d entries", len(out))
	return out, nil
}
