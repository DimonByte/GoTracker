package web_test

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
)

func addTitle(t *testing.T, st *core.Store, u *core.User, title string, genres []string, status core.Status, score float64) *core.Entry {
	t.Helper()
	m := &core.Media{Type: core.Anime, Title: title, Genres: genres}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: status}
	if score > 0 {
		e.Score = &score
	}
	if err := st.SaveEntry(e); err != nil {
		t.Fatal(err)
	}
	return e
}

// A title no site has votes for shows how you scored finished titles with
// similar genres instead.
func TestSimilarScores(t *testing.T) {
	c, st, u := newClient(t)
	g := []string{"Action", "Horror", "Romance"}
	e := addTitle(t, st, u, "New One", g, core.Planned, 0)
	addTitle(t, st, u, "Alike A", g, core.Completed, 80)
	addTitle(t, st, u, "Alike B", []string{"horror", "Action"}, core.Completed, 90)
	page := func() string { return c.do("GET", fmt.Sprintf("/entry/%d", e.ID), nil).Body.String() }
	if strings.Contains(page(), "How you scored similar titles") {
		t.Fatal("two titles are too few to go by")
	}
	addTitle(t, st, u, "Alike C", g, core.Completed, 76)
	addTitle(t, st, u, "One Genre", []string{"Action", "Comedy"}, core.Completed, 10)
	addTitle(t, st, u, "Not Finished", g, core.Current, 10)
	if b := page(); !strings.Contains(b, "You tend to rate these highly, at 8.2 on average across 3 finished entries") {
		t.Fatal("no summary of similar titles")
	} else if !strings.Contains(b, "score_min=8.5&amp;score_max=9.4\"") {
		t.Fatal("the bars should open the titles with that score")
	}
}

// Scoring an episode without sending its note keeps the note.
func TestEpisodeScoreKeepsNote(t *testing.T) {
	c, st, u := newClient(t)
	e := addTitle(t, st, u, "Noted", nil, core.Current, 0)
	sc := 50.0
	if err := st.SetEpisodeRating(u.ID, e.ID, 2, &sc, "the twist"); err != nil {
		t.Fatal(err)
	}
	c.do("POST", fmt.Sprintf("/entry/%d/episode", e.ID), url.Values{"episode": {"2"}, "score": {"8"}})
	r := st.EpisodeRatings(u.ID, e.ID)[2]
	if r.Score == nil || *r.Score != 80 || r.Note != "the twist" {
		t.Fatalf("score %v, note %q", r.Score, r.Note)
	}
}

// Favourites: one character starred under two differently named titles is one
// card when the picture is the same, also from two sites; a namesake with
// another picture stays apart.
func TestFavouriteCharactersSamePicture(t *testing.T) {
	c, st, u := newClient(t)
	pic := func(address, ext string, flip bool) {
		img := image.NewRGBA(image.Rect(0, 0, 120, 180))
		for y := 0; y < 180; y++ {
			for x := 0; x < 120; x++ {
				v := x * 2
				if flip {
					v = 240 - v
				}
				img.Set(x, y, color.RGBA{uint8(v), uint8(y), 90, 255})
			}
		}
		h := sha1.Sum([]byte(address))
		k := hex.EncodeToString(h[:6])
		dir := filepath.Join(st.CacheDir(), k[:2])
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "x-"+k+ext))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if ext == ".png" {
			err = png.Encode(f, img)
		} else {
			err = jpeg.Encode(f, img, nil)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	pic("https://a.example/1.png", ".png", false)
	pic("https://b.example/2.jpg", ".jpg", false)
	pic("https://c.example/3.png", ".png", true)
	for _, x := range [][2]string{{"Tokidoki Bosotto", "https://a.example/1.png"}, {"Alya Sometimes Hides", "https://a.example/1.png"},
		{"Roshidere Special", "https://b.example/2.jpg"}, {"Unrelated Show", "https://c.example/3.png"}} {
		e := addTitle(t, st, u, x[0], nil, core.Completed, 0)
		if _, err := st.AddFavPerson(core.FavPerson{UserID: u.ID, Kind: "character", Name: "Alisa Kujou", Image: x[1], MediaID: e.MediaID}); err != nil {
			t.Fatal(err)
		}
	}
	b := c.do("GET", "/favorites", nil).Body.String()
	if n := strings.Count(b, `class="person-cell"`); n != 2 {
		t.Fatalf("%d cards, want 2 (three merged, the namesake apart)", n)
	}
	if !strings.Contains(html.UnescapeString(b), "+2 more") {
		t.Error("the merged card should list its other titles")
	}
}
