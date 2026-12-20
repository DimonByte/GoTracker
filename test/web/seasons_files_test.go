package web_test

import (
	"os"
	"path/filepath"
	"testing"

	. "gotracker/internal/web"
)

func TestFileSeasons(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"She-Ra - Horde Prime (2018) S05EP01.mp4",
		"She-Ra - The Sword (2018) S01E01.mp4",
		"Season 2/Show - 03.mkv",
		"Show - Episode 12.mkv",
	} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o750)
		_ = os.WriteFile(p, []byte("1"), 0o600)
	}
	files, err := ListMediaFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][3]int{ // season, number in season, episode
		"She-Ra - Horde Prime (2018) S05EP01.mp4": {5, 1, 1},
		"She-Ra - The Sword (2018) S01E01.mp4":    {1, 1, 1},
		"Show - 03.mkv":                           {2, 3, 3},
		"Show - Episode 12.mkv":                   {0, 0, 12},
	}
	for _, f := range files {
		w, ok := want[f.Name]
		if !ok {
			continue
		}
		if f.Season != w[0] || f.SeasonEp != w[1] || f.Episode != w[2] {
			t.Errorf("%s: season %d, number %d, episode %d; want %v", f.Name, f.Season, f.SeasonEp, f.Episode, w)
		}
	}
	for _, f := range files {
		if f.Name == "She-Ra - Horde Prime (2018) S05EP01.mp4" && f.EpShort() != "S5 E1" {
			t.Errorf("label %q", f.EpShort())
		}
	}
}
