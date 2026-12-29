package intro

import (
	"math"
	"math/rand"
	"testing"
)

// a "theme song": a few notes that change every quarter second
func theme(seconds float64, seed int64) []float64 {
	r := rand.New(rand.NewSource(seed))
	n := int(seconds * rate)
	out := make([]float64, n)
	f := 440.0
	for i := range out {
		if i%(rate/4) == 0 {
			f = 300 + r.Float64()*1500
		}
		out[i] = 0.4*math.Sin(2*math.Pi*f*float64(i)/rate) + 0.2*math.Sin(2*math.Pi*f*1.5*float64(i)/rate)
	}
	return out
}

func noise(seconds float64, seed int64) []float64 {
	r := rand.New(rand.NewSource(seed))
	out := make([]float64, int(seconds*rate))
	for i := range out {
		out[i] = (r.Float64() - 0.5) * 0.6
	}
	return out
}

func TestMatchFindsTheRepeatedPart(t *testing.T) {
	th := theme(40, 7)
	// episode 1: 12 s of its own sound, the theme, then more; episode 2: 30 s first
	a := append(append(noise(12, 1), th...), noise(40, 2)...)
	b := append(append(noise(30, 3), th...), noise(25, 4)...)
	f := matchClips(newClip(a), newClip(b))
	if f.n < 37 || f.n > 43 {
		t.Fatalf("matched %.1f s, want about 40", f.n)
	}
	if math.Abs(f.a-12) > 1 {
		t.Fatalf("intro starts at %.1f s in the first episode, want about 12", f.a)
	}
	if math.Abs(f.b-30) > 1 {
		t.Fatalf("intro starts at %.1f s in the second episode, want about 30", f.b)
	}
}

func TestNoMatchBetweenDifferentSound(t *testing.T) {
	f := matchClips(newClip(noise(60, 5)), newClip(theme(60, 6)))
	if f.n >= minLen {
		t.Fatalf("found a %.1f s match between unrelated sound", f.n)
	}
}

func TestChaptersFromFFmpeg(t *testing.T) {
	out := `Input #0, matroska,webm, from 'x.mkv':
  Metadata:
    title           : The whole film
  Duration: 00:24:00.00, start: 0.000000, bitrate: 900 kb/s
  Chapters:
    Chapter #0:0: start 0.000000, end 61.500000
      Metadata:
        title           : Prologue
    Chapter #0:1: start 61.500000, end 151.500000
      Metadata:
        title           : Opening
    Chapter #0:2: start 151.500000, end 1340.000000
    Chapter #0:3: start 1340.000000, end 1430.000000
      Metadata:
        title           : Ending
  Stream #0:0: Video: h264, yuv420p, 1920x1080
      Metadata:
        title           : not a chapter
`
	in := parseProbe(out)
	if len(in.Chapters) != 4 || in.Chapters[1] != (Chapter{61.5, 151.5, "Opening"}) || in.Chapters[2].Title != "" {
		t.Fatalf("%+v", in.Chapters)
	}
	if a, b, c := NamedParts(in.Chapters); a != 61.5 || b != 151.5 || c != 1340 {
		t.Error(a, b, c)
	}
	if a, _, c := NamedParts([]Chapter{{0, 30, "The Opening of the Gate"}, {30, 90, "Endings and beginnings"}}); a >= 0 || c >= 0 {
		t.Error("a story chapter was taken for the intro", a, c)
	}
	if parseChapters("Chapter #0:0: start 0, end 10\n") != nil {
		t.Error("one chapter isn't a list")
	}
}
