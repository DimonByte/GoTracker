package web_test

import (
	. "gotracker/internal/web"
	"os"
	"path/filepath"
	"strings"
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

// Subtitles named like the video are found anywhere in the folder, and ASS
// subtitles become WebVTT.
func TestNamedSubtitles(t *testing.T) {
	all := []string{"Show/extras/Show S01E02.en.srt", "Show/Show S01E02 [English].ass", "Show/Show S01E03.srt", "Show/Show S01E020.srt"}
	got := MatchNamedSubs("Show S01E02.mkv", nil, all)
	if len(got) != 2 {
		t.Fatalf("matched %v", got)
	}
	for _, g := range got {
		if strings.Contains(g, "E03") || strings.Contains(g, "E020") {
			t.Fatalf("matched another episode: %v", got)
		}
	}
	ass := "[Script Info]\nTitle: x\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.50,0:00:03.00,Default,,0,0,0,,{\\i1}Hello{\\i0}\\Nthere, you\n"
	vtt := AssToVTT(ass)
	if !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "00:00:01.500 --> 00:00:03.000\n<i>Hello</i>\nthere, you") {
		t.Fatalf("vtt:\n%s", vtt)
	}
}

// ASS styles and override tags keep their colour, bold and italics in WebVTT.
func TestStyledASS(t *testing.T) {
	ass := "[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline\n" +
		"Style: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0\n" +
		"Style: Sign,Arial,20,&H000000FF,&H000000FF,&H00000000,&H00000000,-1,0,0\n\n" +
		"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:00:01.00,0:00:02.00,Sign,,0,0,0,,Danger <here>\n" +
		"Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,Plain {\\c&H00FF00&}green{\\r} again\n"
	vtt := AssToVTT(ass)
	for _, want := range []string{"<c.gt-ff0000><b>Danger &lt;here&gt;</b></c>", "Plain <c.gt-00ff00>green</c> again"} {
		if !strings.Contains(vtt, want) {
			t.Fatalf("missing %q in\n%s", want, vtt)
		}
	}
}

// SRT font colours become WebVTT classes; white and other font tags go.
func TestStyledSRT(t *testing.T) {
	got := SrtStyled("1\n00:00:01.000 --> 00:00:02.000\n<font color=\"#00ff00\">Hi</font> <font face=\"Arial\">there</font> <font color=white>x</font>{\\an8}\n")
	if !strings.Contains(got, "<c.gt-00ff00>Hi</c> there x\n") || strings.Contains(got, "font") || strings.Contains(got, "an8") {
		t.Fatalf("srt: %q", got)
	}
}
