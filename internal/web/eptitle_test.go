package web

import "testing"

func TestEpTitle(t *testing.T) {
	cases := []struct {
		name string
		ep   int
		show string
		want string
	}{
		{"Red Planet S01E02 The Long Night 1080p.mkv", 2, "Red Planet", "The Long Night"},
		{"Red Planet - 02.mkv", 2, "Red Planet", ""},
		{"Dandadan Chapter 02.cbz", 2, "Dandadan", ""},
		{"Dandadan Ch.7.cbz", 7, "Dandadan", ""},
		{"Dandadan Chapter 02.cbz", 3, "Dandadan", "Chapter 02"},
		{"Dandadan Chapter 02 The Alien.cbz", 2, "Dandadan", "Chapter 02 The Alien"},
	}
	for _, c := range cases {
		if got := epTitle(MediaFile{Name: c.name, Episode: c.ep}, c.show); got != c.want {
			t.Errorf("epTitle(%q, ep %d) = %q, want %q", c.name, c.ep, got, c.want)
		}
	}
}
