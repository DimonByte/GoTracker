package web

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckImageFile(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for x := 0; x < 64; x++ {
		img.Set(x, x, color.RGBA{200, 10, 10, 255})
	}
	var jb, pb bytes.Buffer
	_ = jpeg.Encode(&jb, img, nil)
	_ = png.Encode(&pb, img)
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cases := []struct {
		name string
		data []byte
		ok   bool
	}{
		{"good.jpg", jb.Bytes(), true},
		{"good.png", pb.Bytes(), true},
		{"cut.jpg", jb.Bytes()[:jb.Len()*2/3], false},
		{"cut.png", pb.Bytes()[:pb.Len()-20], false},
		{"empty.jpg", nil, false},
		{"html.jpg", bytes.Repeat([]byte("<html>not a picture</html>"), 10), false},
	}
	for _, c := range cases {
		why := checkImageFile(write(c.name, c.data))
		if (why == "") != c.ok {
			t.Errorf("%s: got %q, want ok=%v", c.name, why, c.ok)
		}
	}
	if checkImageFile(filepath.Join(dir, "gone.jpg")) != "the file is missing" {
		t.Error("a missing file should say so")
	}
}

func TestFixMojibake(t *testing.T) {
	cases := []struct{ in, want string }{
		{"CafÃ© au lait", "Café au lait"},
		{"donâ€™t stop", "don’t stop"},
		{"PokÃ©mon: â€œGotta catch â€™em allâ€\u009d", "Pokémon: “Gotta catch ’em all”"},
		{"Café is fine", "Café is fine"}, // nothing garbled: left alone
		{"進撃の巨人 CafÃ©", "進撃の巨人 CafÃ©"},   // can't be decoded safely: left alone
	}
	for _, c := range cases {
		got, _ := fixMojibake(c.in)
		if got != c.want {
			t.Errorf("fixMojibake(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestLooksInternal(t *testing.T) {
	internal := []string{`open C:\Users\x\gotracker.db: access is denied`, "sql: no rows in result set", "dial tcp 10.0.0.2:443: connection refused",
		"database is locked", `read \\nas\share\a.mkv: i/o timeout`, "open /home/x/data/images/c.jpg: permission denied"}
	plain := []string{"That name is already taken", "Pick a file first", "Wrong password", "Offline mode is on: switch to Online first"}
	for _, m := range internal {
		if !looksInternal(m) {
			t.Errorf("should be hidden from users: %q", m)
		}
	}
	for _, m := range plain {
		if looksInternal(m) {
			t.Errorf("should be shown as it is: %q", m)
		}
	}
}
