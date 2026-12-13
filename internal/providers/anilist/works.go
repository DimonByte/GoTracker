package anilist

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"gotracker/internal/meta"
)

// Work is a title found for a followed studio or person (the release radar).
type Work struct {
	ID      string
	Type    string // ANIME, MANGA
	Title   string
	Cover   string
	Release string // YYYY-MM-DD as far as known
	Status  string // NOT_YET_RELEASED, RELEASING, FINISHED…
	URL     string
	IsAdult bool
}

type workNode struct {
	ID         int
	Type       string
	Status     string
	IsAdult    bool                   `json:"isAdult"`
	Title      alTitle                `json:"title"`
	CoverImage struct{ Large string } `json:"coverImage"`
	StartDate  alDate                 `json:"startDate"`
}

func (n workNode) work() Work {
	return Work{ID: strconv.Itoa(n.ID), Type: n.Type, Title: meta.FirstNonEmpty(n.Title.English, n.Title.Romaji), Cover: n.CoverImage.Large,
		Release: n.StartDate.String(), Status: n.Status, IsAdult: n.IsAdult, URL: fmt.Sprintf("https://anilist.co/%s/%d", strings.ToLower(n.Type), n.ID)}
}

const workFields = `id type status isAdult title{romaji english} coverImage{large} startDate{year month day}`

// StudioWorks lists a studio's newest titles (and the ones announced).
func StudioWorks(ctx context.Context, name string) ([]Work, error) {
	q := `query($q:String){Studio(search:$q){name media(sort:START_DATE_DESC,perPage:25){nodes{` + workFields + `}}}}`
	var out struct {
		Studio struct {
			Name  string
			Media struct{ Nodes []workNode }
		}
	}
	if err := meta.AniListGQL(ctx, q, map[string]any{"q": name}, "", &out); err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(out.Studio.Name), strings.TrimSpace(name)) {
		return nil, nil // another studio with a similar name: better nothing than the wrong one
	}
	var res []Work
	for _, n := range out.Studio.Media.Nodes {
		res = append(res, n.work())
	}
	return res, nil
}

// StaffWorks lists a person's newest anime and manga (director, author, composer…).
func StaffWorks(ctx context.Context, name string) ([]Work, error) {
	q := `query($q:String){Staff(search:$q){name{full} staffMedia(sort:START_DATE_DESC,perPage:25){nodes{` + workFields + `}}}}`
	var out struct {
		Staff struct {
			Name       struct{ Full string }
			StaffMedia struct{ Nodes []workNode } `json:"staffMedia"`
		}
	}
	if err := meta.AniListGQL(ctx, q, map[string]any{"q": name}, "", &out); err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(out.Staff.Name.Full), strings.TrimSpace(name)) {
		return nil, nil
	}
	var res []Work
	for _, n := range out.Staff.StaffMedia.Nodes {
		res = append(res, n.work())
	}
	return res, nil
}
