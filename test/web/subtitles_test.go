package web_test

import (
	. "gotracker/internal/web"
	"os"
	"path/filepath"
	"testing"
)

func TestSubsFor(t *testing.T) {
	root := t.TempDir()
	touch := func(rel string) string {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o750)
		os.WriteFile(p, []byte("1"), 0o600)
		return p
	}
	v1 := touch("Show/Show S01E01.mkv")
	v2 := touch("Show/Show S01E02.mkv")
	touch("Show/Show S01E01.en.srt")
	touch("Show/Subs/Show S01E02/2_English.srt")
	touch("Show/Subtitles/Episode 01 - Japanese.srt")
	movie := touch("Movie/Movie (2020).mp4")
	touch("Movie/Subs/English.srt")

	cache := DirCache{}
	if got := SubsFor(v1, cache); len(got) != 2 {
		t.Fatalf("episode 1: want sidecar + episode-number match, got %v", got)
	}
	got := SubsFor(v2, cache)
	if len(got) != 1 || filepath.Base(got[0]) != "2_English.srt" {
		t.Fatalf("episode 2: want Subs/<name>/2_English.srt, got %v", got)
	}
	if l := SubLabel(got[0], v2); l != "English" {
		t.Fatalf("label = %q", l)
	}
	if got := SubsFor(movie, cache); len(got) != 1 {
		t.Fatalf("movie: want the lone Subs file, got %v", got)
	}
	files, err := ListMediaFiles(filepath.Join(root, "Show"))
	if err != nil || len(files) != 2 {
		t.Fatalf("listing should skip the Subs folders: %v %v", files, err)
	}
}
