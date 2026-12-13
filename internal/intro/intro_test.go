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
