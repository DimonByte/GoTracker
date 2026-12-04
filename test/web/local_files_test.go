package web_test

import (
	"gotracker/internal/core"
	. "gotracker/internal/web"
	"os"
	"path/filepath"
	"testing"
)

func TestGuessTitle(t *testing.T) {
	cases := []struct {
		in    string
		file  bool
		title string
		year  int
	}{
		{"[SubsPlease] Darling in the FranXX (2018) [BD 1080p x265]", false, "Darling in the FranXX", 2018},
		{"Darling.in.the.Franxx.2018.S01.1080p.BluRay.x264", false, "Darling in the Franxx", 2018},
		{"Severance S01E04 1080p WEB-DL.mkv", true, "Severance", 0},
		{"Blade Runner 2049 (2017).mkv", true, "Blade Runner 2049", 2017},
		{"Cowboy Bebop", false, "Cowboy Bebop", 0},
	}
	for _, c := range cases {
		got, y := GuessTitle(c.in, c.file)
		if got != c.title || y != c.year {
			t.Errorf("GuessTitle(%q) = %q, %d; want %q, %d", c.in, got, y, c.title, c.year)
		}
	}
}

func TestMatchCandidates(t *testing.T) {
	e1 := &core.Entry{ID: 1, Media: &core.Media{Title: "Darling in the FranXX", Year: 2018, Type: core.Anime}}
	e2 := &core.Entry{ID: 2, Media: &core.Media{Title: "Dune", Year: 2021, Type: core.Movie}}
	e3 := &core.Entry{ID: 3, Media: &core.Media{Title: "Dune", Year: 1984, Type: core.Movie}}
	cands := []ScanCandidate{
		{Path: "/a", Title: "Darling in the Franxx", Year: 2018, Kind: "video"},
		{Path: "/b", Title: "Dune", Year: 1984, Kind: "video"},
		{Path: "/c", Title: "Something Else", Kind: "video"},
	}
	m, un := MatchCandidates(cands, []*core.Entry{e1, e2, e3})
	if len(m) != 2 || len(un) != 1 {
		t.Fatalf("matches %d unmatched %d", len(m), len(un))
	}
	for _, x := range m {
		if x.C.Path == "/b" && x.E.ID != 3 {
			t.Fatalf("Dune (1984) folder matched entry %d", x.E.ID)
		}
	}
}

// A linked folder that moved to a new media folder is found there.
func TestFindMoved(t *testing.T) {
	root := t.TempDir()
	show := filepath.Join(root, "Anime", "Bloom Into You (2018)")
	if err := os.MkdirAll(show, 0o750); err != nil {
		t.Fatal(err)
	}
	if got := FindMoved(`Z:\Old\Anime\Bloom Into You (2018)`, []string{root}); got != show {
		t.Fatalf("not found under the new folder: %q", got)
	}
	if got := FindMoved(`Z:\Old\Nothing Here`, []string{root}); got != "" {
		t.Fatalf("found something that isn't there: %q", got)
	}
}

// A new folder whose title and year match an entry goes to that entry's library.
func TestSuggestLibraries(t *testing.T) {
	anime := &core.Entry{ID: 1, Media: &core.Media{Type: core.Anime, Title: "Bloom Into You", Year: 2018}}
	other := &core.Entry{ID: 2, Media: &core.Media{Type: core.Book, Title: "Bloom Into You", Year: 2015}}
	c := []ScanCandidate{{Title: "Bloom Into You", Year: 2018, Kind: "video", Files: 13}, {Title: "Unknown Film", Kind: "video", Files: 1}}
	SuggestLibraries(c, []*core.Entry{other, anime}, "")
	if c[0].AddType != core.Anime || c[0].SameAs == nil || c[0].SameAs.ID != 1 {
		t.Fatalf("title + year should pick the anime: %+v", c[0])
	}
	if c[1].AddType != core.Movie {
		t.Fatalf("a single video with no match is a film: %s", c[1].AddType)
	}
}
