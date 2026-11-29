package logo

import (
	"bytes"
	"encoding/binary"
	"image"
)

// ICO is the logo as a single-image Windows .ico of the given size (≤ 255).
func ICO(size int) []byte {
	return encodeICO(Image(size))
}

// encodeICO writes a single 32-bit BGRA bitmap icon.
func encodeICO(img *image.NRGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var dib bytes.Buffer
	le := func(v any) { _ = binary.Write(&dib, binary.LittleEndian, v) }
	le(uint32(40))
	le(int32(w))     // #nosec G115 -- icon is 32 px
	le(int32(h * 2)) // #nosec G115 -- colour + mask, icon is 32 px
	le(uint16(1))
	le(uint16(32))
	le(uint32(0))
	le(uint32(0))
	le(int32(0))
	le(int32(0))
	le(uint32(0))
	le(uint32(0))
	for y := h - 1; y >= 0; y-- { // bottom-up
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			dib.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	dib.Write(make([]byte, ((w+31)/32)*4*h)) // AND mask: alpha does the work
	var out bytes.Buffer
	o := func(v any) { _ = binary.Write(&out, binary.LittleEndian, v) }
	o(uint16(0))
	o(uint16(1))
	o(uint16(1))
	out.WriteByte(byte(w)) // #nosec G115 -- 32
	out.WriteByte(byte(h)) // #nosec G115 -- 32
	out.WriteByte(0)
	out.WriteByte(0)
	o(uint16(1))
	o(uint16(32))
	o(uint32(dib.Len())) // #nosec G115 -- a few KB
	o(uint32(6 + 16))
	out.Write(dib.Bytes())
	return out.Bytes()
}
