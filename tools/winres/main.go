// Command winres writes the Windows resource files (rsrc_windows_*.syso) that
// give gotracker.exe its icon. `go build` links a .syso in the package folder
// automatically, so the icon needs no extra build step; run this only when the
// logo changes:
//
//	go run ./tools/winres
//
// It renders the logo (internal/logo) at the usual icon sizes as PNG images and
// wraps them in a small COFF object with an RT_ICON / RT_GROUP_ICON resource
// tree — the same thing tools like rsrc or go-winres produce.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"log"
	"os"

	"gotracker/internal/logo"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	langEnUS    = 0x0409
)

var sizes = []int{16, 24, 32, 48, 64, 128, 256}

func main() {
	var icons [][]byte
	for _, n := range sizes {
		var b bytes.Buffer
		if err := png.Encode(&b, logo.Image(n)); err != nil {
			log.Fatal(err)
		}
		icons = append(icons, b.Bytes())
	}
	for _, t := range []struct {
		arch    string
		machine uint16
		relType uint16
	}{
		{"amd64", 0x8664, 3}, // IMAGE_REL_AMD64_ADDR32NB
		{"arm64", 0xAA64, 2}, // IMAGE_REL_ARM64_ADDR32NB
		{"386", 0x014c, 7},   // IMAGE_REL_I386_DIR32NB
	} {
		obj := coff(t.machine, t.relType, icons)
		name := "rsrc_windows_" + t.arch + ".syso"
		if err := os.WriteFile(name, obj, 0o644); err != nil { // #nosec G306 -- a build input, like source code
			log.Fatal(err)
		}
		fmt.Printf("wrote %s (%d bytes)\n", name, len(obj))
	}
}

// coff builds an object file with one .rsrc section holding the icons.
func coff(machine, relType uint16, icons [][]byte) []byte {
	n := len(icons)
	// ---- layout of the .rsrc section ----
	const dirSize, entrySize, dataEntrySize = 16, 8, 16
	rootOff := 0
	typeIconOff := rootOff + dirSize + 2*entrySize
	typeGroupOff := typeIconOff + dirSize + n*entrySize
	langOff := typeGroupOff + dirSize + entrySize // n+1 language directories
	dataEntOff := langOff + (n+1)*(dirSize+entrySize)
	blobOff := dataEntOff + (n+1)*dataEntrySize

	group := groupIcon(icons)
	blobs := append(append([][]byte{}, icons...), group)
	offs := make([]int, len(blobs))
	pos := blobOff
	for i, b := range blobs {
		pos = align(pos, 8)
		offs[i] = pos
		pos += len(b)
	}
	sec := make([]byte, align(pos, 8))
	put16 := func(at int, v uint16) { binary.LittleEndian.PutUint16(sec[at:], v) }
	put32 := func(at int, v uint32) { binary.LittleEndian.PutUint32(sec[at:], v) }
	dir := func(at, ids int) { put16(at+14, uint16(ids)) }          // #nosec G115 -- a handful of entries
	sub := func(off int) uint32 { return 0x80000000 | uint32(off) } // #nosec G115 -- small offsets

	// root: RT_ICON, RT_GROUP_ICON (sorted by id)
	dir(rootOff, 2)
	put32(rootOff+dirSize, rtIcon)
	put32(rootOff+dirSize+4, sub(typeIconOff))
	put32(rootOff+dirSize+8, rtGroupIcon)
	put32(rootOff+dirSize+12, sub(typeGroupOff))
	// RT_ICON → ids 1..n
	dir(typeIconOff, n)
	for i := 0; i < n; i++ {
		e := typeIconOff + dirSize + i*entrySize
		put32(e, uint32(i+1)) // #nosec G115 -- small
		put32(e+4, sub(langOff+i*(dirSize+entrySize)))
	}
	// RT_GROUP_ICON → id 1
	dir(typeGroupOff, 1)
	put32(typeGroupOff+dirSize, 1)
	put32(typeGroupOff+dirSize+4, sub(langOff+n*(dirSize+entrySize)))
	// language level → data entries
	for i := 0; i <= n; i++ {
		l := langOff + i*(dirSize+entrySize)
		dir(l, 1)
		put32(l+dirSize, langEnUS)
		put32(l+dirSize+4, uint32(dataEntOff+i*dataEntrySize)) // #nosec G115 -- small (leaf: high bit clear)
	}
	// data entries (OffsetToData is an RVA: relocated by the linker)
	var relocs []int
	for i, b := range blobs {
		d := dataEntOff + i*dataEntrySize
		put32(d, uint32(offs[i]))  // #nosec G115 -- small; the section's RVA is added at link time
		put32(d+4, uint32(len(b))) // #nosec G115 -- icon sizes
		relocs = append(relocs, d)
		copy(sec[offs[i]:], b)
	}

	// ---- COFF file: header, section header, raw data, relocations, symbols ----
	const fileHdr, secHdr = 20, 40
	rawOff := fileHdr + secHdr
	relOff := rawOff + len(sec)
	symOff := relOff + len(relocs)*10
	var out bytes.Buffer
	w := func(v any) { _ = binary.Write(&out, binary.LittleEndian, v) }
	w(machine)
	w(uint16(1))      // sections
	w(uint32(0))      // timestamp
	w(uint32(symOff)) // #nosec G115 -- small
	w(uint32(1))      // symbols
	w(uint16(0))      // optional header size
	w(uint16(0))      // characteristics
	out.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))           // virtual size
	w(uint32(0))           // virtual address
	w(uint32(len(sec)))    // #nosec G115 -- small
	w(uint32(rawOff))      // #nosec G115 -- small
	w(uint32(relOff))      // #nosec G115 -- small
	w(uint32(0))           // line numbers
	w(uint16(len(relocs))) // #nosec G115 -- a handful
	w(uint16(0))           // line number count
	w(uint32(0x40000040))  // initialized data, readable
	out.Write(sec)
	for _, r := range relocs {
		w(uint32(r)) // #nosec G115 -- small
		w(uint32(0)) // symbol 0: the .rsrc section
		w(relType)
	}
	// symbol 0: ".rsrc", section 1, static
	out.WriteString(".rsrc\x00\x00\x00")
	w(uint32(0))
	w(int16(1))
	w(uint16(0))
	out.WriteByte(3) // IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)
	w(uint32(4)) // empty string table
	return out.Bytes()
}

// groupIcon is the RT_GROUP_ICON directory pointing at icon ids 1..n.
func groupIcon(icons [][]byte) []byte {
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	w(uint16(0))
	w(uint16(1))
	w(uint16(len(icons))) // #nosec G115 -- a handful
	for i, ic := range icons {
		s := sizes[i]
		if s >= 256 {
			s = 0 // 0 means 256
		}
		b.WriteByte(byte(s)) // #nosec G115 -- ≤ 255
		b.WriteByte(byte(s)) // #nosec G115 -- ≤ 255
		b.WriteByte(0)       // colours
		b.WriteByte(0)
		w(uint16(1))       // planes
		w(uint16(32))      // bits per pixel
		w(uint32(len(ic))) // #nosec G115 -- icon sizes
		w(uint16(i + 1))   // #nosec G115 -- icon id
	}
	return b.Bytes()
}

func align(v, a int) int { return (v + a - 1) / a * a }
