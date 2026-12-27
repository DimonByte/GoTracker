package intro

import "testing"

func TestParseAudio(t *testing.T) {
	out := `Input #0, matroska,webm, from 'x.mkv':
  Duration: 00:23:40.00, start: 0.000000, bitrate: 2000 kb/s
  Stream #0:0: Video: hevc (Main 10), yuv420p10le(tv), 1920x1080, 23.98 fps (default)
  Stream #0:1(jpn): Audio: aac (LC), 48000 Hz, stereo, fltp (default)
    Metadata:
      title           : Japanese
  Stream #0:2(eng): Audio: opus, 48000 Hz, 5.1, fltp
    Metadata:
      title           : English Dub
  Stream #0:3(eng): Subtitle: ass
    Metadata:
      title           : Signs
`
	got := parseAudio(out)
	if len(got) != 2 {
		t.Fatalf("want 2 tracks, got %d: %+v", len(got), got)
	}
	if got[0].Lang != "jpn" || got[0].Title != "Japanese" || got[0].Codec != "aac" || !got[0].Default || got[0].Channels != "stereo" {
		t.Errorf("track 0: %+v", got[0])
	}
	if got[1].Index != 1 || got[1].Lang != "eng" || got[1].Title != "English Dub" || got[1].Codec != "opus" || got[1].Channels != "5.1" {
		t.Errorf("track 1: %+v", got[1])
	}
}
