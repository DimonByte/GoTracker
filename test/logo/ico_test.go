package logo_test

import (
	"gotracker/internal/logo"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// TestTrayIcon decodes the generated .ico (header, DIB, bottom-up BGRA rows) to
// make sure it is well formed; set GT_ICON_PNG to also write it out as a PNG.
func TestTrayIcon(t *testing.T) {
	ico := logo.ICO(32)
	if binary.LittleEndian.Uint16(ico[2:]) != 1 || binary.LittleEndian.Uint16(ico[4:]) != 1 {
		t.Fatal("bad ICONDIR")
	}
	w, h := int(ico[6]), int(ico[7])
	size := binary.LittleEndian.Uint32(ico[14:])
	off := binary.LittleEndian.Uint32(ico[18:])
	if w != 32 || h != 32 || int(off+size) != len(ico) {
		t.Fatalf("bad entry: %dx%d off %d size %d len %d", w, h, off, size, len(ico))
	}
	dib := ico[off:]
	if binary.LittleEndian.Uint32(dib) != 40 || int32(binary.LittleEndian.Uint32(dib[8:])) != 64 {
		t.Fatal("bad BITMAPINFOHEADER")
	}
	px := dib[40:]
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	opaque := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := ((h-1-y)*w + x) * 4
			c := color.NRGBA{px[i+2], px[i+1], px[i], px[i+3]}
			if c.A > 200 {
				opaque++
			}
			img.SetNRGBA(x, y, c)
		}
	}
	if opaque < 600 {
		t.Fatalf("icon looks empty: %d opaque pixels", opaque)
	}
	if p := os.Getenv("GT_ICON_PNG"); p != "" {
		f, _ := os.Create(p)
		png.Encode(f, img)
		f.Close()
	}
}
