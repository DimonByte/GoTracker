package anilist

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// AniList gives 25 people at a time and can't say how many there are (its
// totals are wrong until the last page), so the pages are read to the end,
// several in one request.
const (
	peoplePerAsk = 5
	peoplePages  = core.MaxPeople / 25
)

// People fetches everyone in a title: the cast, the staff and the voice actors
// in every language.
func People(ctx context.Context, id string) (*core.Media, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return nil, fmt.Errorf("invalid AniList id %q", id)
	}
	all := alMedia{}
	moreStaff, moreChars := true, true
	for page := 1; page <= peoplePages && (moreStaff || moreChars); page += peoplePerAsk {
		var q strings.Builder
		for p := page; p < page+peoplePerAsk; p++ {
			if moreStaff {
				fmt.Fprintf(&q, "s%d:staff(page:%d,perPage:25,sort:RELEVANCE){pageInfo{hasNextPage} %s}\n", p-page, p, alStaffFields)
			}
			if moreChars {
				fmt.Fprintf(&q, "c%d:characters(page:%d,perPage:25,sort:[ROLE,RELEVANCE]){pageInfo{hasNextPage} %s}\n", p-page, p, alCharFields)
			}
		}
		var out struct {
			Media struct {
				Type, CountryOfOrigin string
				S0, S1, S2, S3, S4    *alStaff
				C0, C1, C2, C3, C4    *alChars
			}
		}
		if err := meta.AniListGQL(ctx, `query($id:Int){Media(id:$id){type countryOfOrigin `+q.String()+`}}`, map[string]any{"id": n}, "", &out); err != nil {
			return nil, err
		}
		m := out.Media
		all.Type, all.CountryOfOrigin = m.Type, m.CountryOfOrigin
		for _, s := range []*alStaff{m.S0, m.S1, m.S2, m.S3, m.S4} {
			if s != nil && moreStaff {
				all.Staff.Edges = append(all.Staff.Edges, s.Edges...)
				moreStaff = s.PageInfo.HasNextPage
			}
		}
		for _, c := range []*alChars{m.C0, m.C1, m.C2, m.C3, m.C4} {
			if c != nil && moreChars {
				all.Characters.Edges = append(all.Characters.Edges, c.Edges...)
				moreChars = c.PageInfo.HasNextPage
			}
		}
	}
	md := &core.Media{AllStaff: all.staff()}
	md.AllCast, md.Voices = all.cast()
	return md, nil
}
