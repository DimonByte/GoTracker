package web_test

import (
	"strings"
	"testing"

	"gotracker/internal/core"
)

// Characters: the same name with the same picture is one character; the same
// name with another picture (two "Yamada"s in two shows) is two.
func TestCharactersSplitByPicture(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title, img string) {
		m := &core.Media{Type: core.Anime, Title: title, Cast: []core.Person{{Name: "Actor " + title, Character: "Yamada", Image: img, Role: "Main"}}}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current})
	}
	add("Show A", "https://img.example/yamada-a.jpg")
	add("Show A Season 2", "https://img.example/yamada-a.jpg")
	add("Show B", "https://img.example/yamada-b.jpg")
	b := c.do("GET", "/people?kind=character", nil).Body.String()
	if n := strings.Count(b, `class="people-tile k-character"`); n != 2 {
		t.Fatalf("%d Yamada tiles, want 2 (one per picture)", n)
	}
	if !strings.Contains(b, "&amp;v=") {
		t.Fatal("the second Yamada has no link of its own")
	}
}
