package anilist

import (
	"encoding/json"
	"testing"
)

// A picture found by name must be of the right person: a character only counts
// when they are in one of the same titles.
func TestFaceIsTheRightOne(t *testing.T) {
	face := func(s string) (f alFace) {
		if err := json.Unmarshal([]byte(s), &f); err != nil {
			t.Fatal(err)
		}
		return f
	}
	yamada := face(`{"name":{"full":"Anna Yamada","native":"山田杏奈","alternative":["Yamada"]},"media":{"nodes":[{"id":7,"title":{"romaji":"Boku no Kokoro no Yabai Yatsu","english":"The Dangers in My Heart"}}]}}`)
	yui := face(`{"name":{"full":"Yui Ishikawa","native":"石川由依"}}`)
	for name, c := range map[string]struct {
		f    alFace
		a    FaceAsk
		want bool
	}{
		"by id":           {yamada, FaceAsk{Name: "Yamada", Character: true, IDs: []string{"7"}}, true},
		"by title":        {yamada, FaceAsk{Name: "Anna Yamada", Character: true, Titles: []string{"", "The Dangers in My Heart"}}, true},
		"another show":    {yamada, FaceAsk{Name: "Yamada", Character: true, IDs: []string{"8"}, Titles: []string{"", "Working!!"}}, false},
		"another name":    {yamada, FaceAsk{Name: "Kyotaro", Character: true, IDs: []string{"7"}}, false},
		"voice actor":     {yui, FaceAsk{Name: "Yui Ishikawa"}, true},
		"family first":    {yui, FaceAsk{Name: "Ishikawa, Yui"}, true},
		"no comma":        {yui, FaceAsk{Name: "Ishikawa Yui"}, true},
		"in Japanese":     {yui, FaceAsk{Name: "Y. Ishikawa", Native: "石川由依"}, true},
		"someone similar": {yui, FaceAsk{Name: "Yui Ishida"}, false},
	} {
		if got := c.f.is(c.a); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
