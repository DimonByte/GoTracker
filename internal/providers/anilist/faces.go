package anilist

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// FaceAsk is a person or character whose picture is wanted. A character is
// only taken when it is in one of the titles given, as many share a name.
type FaceAsk struct {
	Name, Native string
	Character    bool
	IDs, Titles  []string // AniList ids and names of titles they are in
}

// FacesPerAsk is how many are looked up in one request.
const FacesPerAsk = 6

type alFace struct {
	Name struct {
		Full, Native string
		Alternative  []string
	}
	Image struct{ Large string }
	Media struct {
		Nodes []struct {
			ID    int
			Title alTitle
		}
	}
}

// Faces looks up pictures by exact name, up to FacesPerAsk at a time. The
// answers are in the order of the questions; "" is somebody AniList doesn't
// have, or has no picture of.
func Faces(ctx context.Context, asks []FaceAsk) ([]string, error) {
	asks = asks[:min(len(asks), FacesPerAsk)]
	var head, body strings.Builder
	vars := map[string]any{}
	for i, a := range asks {
		n := strconv.Itoa(i)
		vars["q"+n] = SwapName(a.Name)
		fmt.Fprintf(&head, "$q%s:String,", n)
		if a.Character {
			fmt.Fprintf(&body, "a%s:Page(perPage:10){list:characters(search:$q%s){name{full native alternative} image{large} media(perPage:25,sort:POPULARITY_DESC){nodes{id title{romaji english native}}}}}\n", n, n)
		} else {
			fmt.Fprintf(&body, "a%s:Page(perPage:10){list:staff(search:$q%s){name{full native alternative} image{large}}}\n", n, n)
		}
	}
	var out map[string]struct{ List []alFace }
	if err := meta.AniListGQL(ctx, "query("+head.String()+"){"+body.String()+"}", vars, "", &out); err != nil {
		return nil, err
	}
	res := make([]string, len(asks))
	for i, a := range asks {
		for _, f := range out["a"+strconv.Itoa(i)].List {
			if u := f.Image.Large; strings.HasPrefix(u, "https://") && !strings.Contains(u, "/default.") && f.is(a) {
				res[i] = u
				break
			}
		}
	}
	return res, nil
}

// SwapName turns "Ishikawa, Yui" (MyAnimeList's way) into "Yui Ishikawa".
func SwapName(s string) string {
	if last, first, ok := strings.Cut(s, ","); ok && strings.TrimSpace(first) != "" {
		return strings.TrimSpace(first) + " " + strings.TrimSpace(last)
	}
	return strings.TrimSpace(s)
}

// is: the same name (in either order), and for a character one of the titles.
func (f alFace) is(a FaceAsk) bool {
	want := map[string]bool{core.NormTitle(SwapName(a.Name)): true}
	if a.Native != "" {
		want[core.NormTitle(a.Native)] = true
	}
	same := want[core.NormTitle(f.Name.Full)] || f.Name.Native != "" && want[core.NormTitle(f.Name.Native)]
	if w := strings.Fields(f.Name.Full); len(w) == 2 {
		same = same || want[core.NormTitle(w[1]+w[0])]
	}
	if a.Character { // checked against the titles too, so another name of theirs will do
		for _, n := range f.Name.Alternative {
			same = same || want[core.NormTitle(n)]
		}
	}
	if !same || !a.Character {
		return same
	}
	in := map[string]bool{}
	for _, id := range a.IDs {
		in["#"+id] = true
	}
	for _, t := range a.Titles {
		if t = core.NormTitle(t); t != "" {
			in[t] = true
		}
	}
	for _, m := range f.Media.Nodes {
		if in["#"+strconv.Itoa(m.ID)] || in[core.NormTitle(m.Title.Romaji)] || in[core.NormTitle(m.Title.English)] || in[core.NormTitle(m.Title.Native)] {
			return true
		}
	}
	return false
}
