package web_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
	"gotracker/internal/intro"
	. "gotracker/internal/web"
)

// A video in another quality, made by the real ffmpeg (skipped without it).
func TestConvertWhilePlaying(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg isn't installed")
	}
	c, st, u := newClient(t)
	dir := t.TempDir()
	film := filepath.Join(dir, "Film 100%.mkv")
	if b, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=10:d=14", "-f", "lavfi", "-i", "sine=d=14", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", film).CombinedOutput(); err != nil {
		t.Skip("this ffmpeg can't make the test video: ", string(b))
	}
	before, _ := os.ReadFile(film)
	m := &core.Media{Type: core.Movie, Title: "Film"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current, LocalPath: dir}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	base := "/media/" + itoa(e.ID) + "/0/"
	if b := c.do("GET", base+"info", nil).Body.String(); !strings.Contains(b, `"label": "720p"`) || strings.Contains(b, `"label": "1080p"`) {
		t.Error("qualities:", b)
	}
	l := c.do("GET", base+"hls/360/index.m3u8?c=abcdef", nil).Body.String()
	if strings.Count(l, "#EXTINF") != 3 || !strings.Contains(l, "#EXTINF:2.0") || !strings.Contains(l, `init.mp4?c=abcdef&a=0`) {
		t.Error(l)
	}
	for _, q := range []string{"360", "sound"} {
		// out of order, as after a jump
		for _, f := range []string{"init.mp4", "00002.m4s", "00000.m4s"} {
			w := c.do("GET", base+"hls/"+q+"/"+f+"?c=abcdef", nil)
			b := w.Body.String()
			if w.Code != 200 || (f == "init.mp4") != strings.Contains(b, "moov") || (f != "init.mp4") != strings.Contains(b, "moof") {
				t.Error(q, f, w.Code, len(b))
			}
		}
	}
	for _, f := range []string{"hls/360/00003.m4s", "hls/360/list.m3u8", "hls/123/init.mp4", "hls/360/%2e%2e%2finit.mp4"} {
		if w := c.do("GET", base+f, nil); w.Code != 404 {
			t.Error(f, w.Code)
		}
	}
	// somebody else's entry
	o, _ := st.CreateUser("other", "password123", false)
	tok, _ := st.CreateSession(o.ID, "test")
	if w := (&tclient{t: t, srv: c.srv, tok: tok}).do("GET", base+"hls/360/init.mp4", nil); w.Code == 200 {
		t.Error("another account got the video")
	}
	_ = st.SetSetting("convert_off", "1")
	if w := c.do("GET", base+"hls/360/init.mp4", nil); w.Code != 403 {
		t.Error("turned off, but converts", w.Code)
	}
	StopConverting()
	if after, _ := os.ReadFile(film); !bytes.Equal(before, after) {
		t.Error("the video file was changed")
	}
}

func TestConvertArgs(t *testing.T) {
	q, _ := intro.QualityOf(720)
	a := strings.Join(intro.Convert{Path: "-i evil.mkv", Dir: "x", First: 3, Quality: q, Audio: 1}.Args(), "\x00")
	for _, w := range []string{"-ss\x0018\x00-i\x00-i evil.mkv", "0:a:1?", "-start_number\x003", "x/list.m3u8"} {
		if !strings.Contains(a, w) {
			t.Errorf("%q isn't in %q", w, a)
		}
	}
	if s := strings.Join(intro.Convert{Dir: "x"}.Args(), " "); strings.Contains(s, "0:v") {
		t.Error("sound only, but the picture is converted too")
	}
	for _, x := range intro.QualitiesFor(1920, 800) { // a wide film is 1080p by its width
		if x.Height > 1080 {
			t.Error("larger than the film", x)
		}
	}
}
