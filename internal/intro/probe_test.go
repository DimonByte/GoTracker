package intro

import "testing"

func TestParseProbe(t *testing.T) {
	out := `Input #0, matroska,webm, from 'Show - S05E01.mkv':
  Duration: 00:23:40.05, start: 0.000000, bitrate: 2345 kb/s
  Stream #0:0(jpn): Video: hevc (Main 10), yuv420p10le(tv, bt2020nc/bt2020/smpte2084), 3840x2160 [SAR 1:1 DAR 16:9], 23.98 fps, 23.98 tbr, 1k tbn (default)
  Stream #0:1(jpn): Audio: aac (LC), 48000 Hz, 5.1, fltp, 384 kb/s (default)
  Stream #0:2(eng): Audio: aac (LC), 48000 Hz, stereo, fltp
  Stream #0:3(eng): Subtitle: ass (default)
  Stream #0:4: Video: mjpeg (Baseline), yuvj420p(pc), 600x600, 90k tbr (attached pic)
At least one output file must be specified`
	in := parseProbe(out)
	if in.Container != "matroska" || in.TotalKbps != 2345 || in.Duration < 1420 || in.Duration > 1421 {
		t.Fatalf("container/bitrate/duration: %+v", in)
	}
	if in.VideoCodec != "hevc" || in.Width != 3840 || in.Height != 2160 || in.FPS != 23.98 || !in.HDR || in.PixFmt != "yuv420p10le" {
		t.Fatalf("video: %+v", in)
	}
	if in.AudioCodec != "aac" || in.AudioKbps != 384 || in.SampleRate != 48000 || in.Channels != "5.1" || in.AudioTracks != 2 || in.SubtitleCount != 1 {
		t.Fatalf("audio/subs: %+v", in)
	}
}
