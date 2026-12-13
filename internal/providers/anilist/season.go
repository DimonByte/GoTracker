package anilist

import (
	"context"
	"fmt"
	"strconv"

	"gotracker/internal/meta"
)

// SeasonShow is one title of an anime season (the seasonal chart).
type SeasonShow struct {
	meta.Result
	Genres     []string
	Studio     string
	Start      string // YYYY-MM-DD (as far as known)
	Popularity int
	Episodes   int
	NextEp     int
	NextAt     int64
	Sequel     bool // a later season of something (has a prequel)
}

// Season lists an anime season's titles (WINTER, SPRING, SUMMER, FALL), most
// popular first; up to 4 pages of 50.
func Season(ctx context.Context, season string, year int, adult bool) ([]SeasonShow, error) {
	adultArg := ", isAdult: false"
	if adult {
		adultArg = ""
	}
	query := `query($s:MediaSeason,$y:Int,$p:Int){Page(page:$p,perPage:50){pageInfo{hasNextPage} media(season:$s,seasonYear:$y,type:ANIME,sort:POPULARITY_DESC` + adultArg + `){` +
		alSearchFields + ` genres popularity startDate{year month day} studios(isMain:true){nodes{name}} nextAiringEpisode{airingAt episode} relations{edges{relationType}}}}}`
	var all []SeasonShow
	for page := 1; page <= 4; page++ {
		var out struct {
			Page struct {
				PageInfo struct {
					HasNextPage bool `json:"hasNextPage"`
				} `json:"pageInfo"`
				Media []struct {
					alMedia
					Studios struct {
						Nodes []struct{ Name string }
					}
					Relations struct {
						Edges []struct {
							RelationType string `json:"relationType"`
						}
					}
				}
			}
		}
		if err := meta.AniListGQL(ctx, query, map[string]any{"s": season, "y": year, "p": page}, "", &out); err != nil {
			if len(all) > 0 {
				break
			}
			return nil, err
		}
		for _, m := range out.Page.Media {
			sh := SeasonShow{
				Result: meta.Result{
					ID: strconv.Itoa(m.ID), Title: meta.FirstNonEmpty(m.Title.English, m.Title.Romaji), AltTitle: meta.FirstNonEmpty(m.Title.Romaji, m.Title.Native),
					Year: m.StartDate.Year, Cover: meta.FirstNonEmpty(m.CoverImage.ExtraLarge, m.CoverImage.Large), Description: meta.CleanText(m.Description),
					Rating: float64(m.AverageScore), Format: m.Format, Units: m.Episodes, IsAdult: m.IsAdult,
					URL: fmt.Sprintf("https://anilist.co/anime/%d", m.ID),
				},
				Genres: m.Genres, Popularity: m.Popularity, Episodes: m.Episodes, Start: m.StartDate.String(),
			}
			if len(m.Studios.Nodes) > 0 {
				sh.Studio = m.Studios.Nodes[0].Name
			}
			if m.NextAiringEpisode != nil {
				sh.NextEp, sh.NextAt = m.NextAiringEpisode.Episode, m.NextAiringEpisode.AiringAt
			}
			for _, e := range m.Relations.Edges {
				if e.RelationType == "PREQUEL" {
					sh.Sequel = true
				}
			}
			all = append(all, sh)
		}
		if !out.Page.PageInfo.HasNextPage {
			break
		}
	}
	return all, nil
}
