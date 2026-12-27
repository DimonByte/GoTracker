package web

import (
	"testing"

	"gotracker/internal/core"
	"gotracker/internal/imports"
)

// A disc finds its entry by name, asks when it can't be sure, and remembers
// the answer for the whole set.
func TestDiscFindsItsEntry(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Server{Store: st}
	u, _ := st.CreateUser("viewer", "password123", true)
	add := func(typ core.MediaType, title string) *core.Entry {
		m := &core.Media{Type: typ, Title: title}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
		if err := st.SaveEntry(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	ve := add(core.Anime, "Violet Evergarden")
	add(core.Movie, "Violet Evergarden: The Movie")
	s2 := add(core.TV, "Mushishi Season 2")
	add(core.TV, "Mushishi")
	lotr := add(core.Movie, "The Lord of the Rings: The Two Towers")
	add(core.Game, "Rayman")

	disc := func(label string) imports.Disc { return imports.ReadDisc(t.TempDir(), label) }
	video := func(label string) imports.Disc { d := disc(label); d.Kind = "dvd"; return d }
	for label, want := range map[string]*core.Entry{"VIOLET_EVERGARDEN_D1": ve, "MUSHISHI_S2_D1": s2, "LORD_OF_THE_RINGS_THE_TWO_TO": lotr} {
		d := video(label)
		if e, maybe := s.matchDisc(u, d, d.Title); e == nil || e.ID != want.ID {
			t.Errorf("%s: %+v (%d to choose from)", label, e, len(maybe))
		}
	}
	if e, _ := s.matchDisc(u, video("RAYMAN"), "Rayman"); e != nil {
		t.Error("a DVD matched a game")
	}
	d := video("VIOLET")
	if e, maybe := s.matchDisc(u, d, d.Title); e != nil || len(maybe) != 2 {
		t.Errorf("unsure: %v, %d to choose from", e, len(maybe))
	}
	one := video("LOTR_BOX_D1")
	s.linkDisc(u.ID, one, one.Title, lotr.ID)
	two := video("LOTR_BOX_D2")
	if e, _ := s.matchDisc(u, two, two.Title); e == nil || e.ID != lotr.ID {
		t.Error("disc 2 didn't follow disc 1")
	}
	if e, _ := s.matchDisc(u, video("DVD_VIDEO"), ""); e != nil {
		t.Error("a disc with no name matched something")
	}
}
