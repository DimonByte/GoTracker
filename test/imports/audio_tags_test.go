package imports_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	. "gotracker/internal/imports"
)

// a fake MP3: an ID3v2.3 tag with title/artist/album/year, then "audio"
func fakeMP3(t *testing.T, dir string) string {
	frame := func(id, text string) []byte {
		data := append([]byte{0}, []byte(text)...) // ISO-8859-1
		b := []byte(id)
		b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
		b = append(b, 0, 0)
		return append(b, data...)
	}
	var body []byte
	body = append(body, frame("TIT2", "Song One")...)
	body = append(body, frame("TPE1", "The Band")...)
	body = append(body, frame("TALB", "First Album")...)
	body = append(body, frame("TYER", "1999")...)
	body = append(body, frame("TRCK", "3/12")...)
	n := len(body)
	hdr := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
	p := filepath.Join(dir, "01.mp3")
	audio := bytes.Repeat([]byte{0xFF, 0xFB, 0x90, 0x00}, 64)
	if err := os.WriteFile(p, append(append(hdr, body...), audio...), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMP3TagsRoundTrip(t *testing.T) {
	p := fakeMP3(t, t.TempDir())
	tg, err := ReadAudioTags(p)
	if err != nil {
		t.Fatal(err)
	}
	if tg.Title != "Song One" || tg.Artist != "The Band" || tg.Album != "First Album" || tg.Year != 1999 || tg.Track != 3 {
		t.Fatalf("read %+v", tg)
	}
	cover := []byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3, 4}
	if err := WriteAudioTags(p, AudioTags{Genre: "Rock", Album: "Renamed Album", Cover: cover, CoverMIME: "image/jpeg"}); err != nil {
		t.Fatal(err)
	}
	tg, err = ReadAudioTags(p)
	if err != nil {
		t.Fatal(err)
	}
	if tg.Title != "Song One" || tg.Album != "Renamed Album" || tg.Genre != "Rock" || tg.Year != 1999 || !bytes.Equal(tg.Cover, cover) {
		t.Fatalf("after write %+v", tg)
	}
	b, _ := os.ReadFile(p)
	if !bytes.HasSuffix(b, bytes.Repeat([]byte{0xFF, 0xFB, 0x90, 0x00}, 64)) {
		t.Fatal("audio data changed")
	}
}

// a fake FLAC: STREAMINFO, a Vorbis comment, then "audio"
func fakeFLAC(t *testing.T, dir string) string {
	var vc bytes.Buffer
	le := func(n int) { _ = binary.Write(&vc, binary.LittleEndian, uint32(n)) }
	vendor := "test"
	le(len(vendor))
	vc.WriteString(vendor)
	cs := []string{"TITLE=Track", "ARTIST=Someone", "DATE=2004-05-01"}
	le(len(cs))
	for _, c := range cs {
		le(len(c))
		vc.WriteString(c)
	}
	var b bytes.Buffer
	b.WriteString("fLaC")
	b.Write([]byte{0, 0, 0, 34})
	b.Write(make([]byte, 34))
	n := vc.Len()
	b.Write([]byte{0x84, byte(n >> 16), byte(n >> 8), byte(n)})
	b.Write(vc.Bytes())
	b.Write(bytes.Repeat([]byte{0xFF, 0xF8}, 50))
	p := filepath.Join(dir, "01.flac")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFLACTagsRoundTrip(t *testing.T) {
	p := fakeFLAC(t, t.TempDir())
	tg, err := ReadAudioTags(p)
	if err != nil || tg.Title != "Track" || tg.Artist != "Someone" || tg.Year != 2004 {
		t.Fatalf("read %+v %v", tg, err)
	}
	if err := WriteAudioTags(p, AudioTags{Album: "An Album", Cover: []byte{0x89, 'P', 'N', 'G'}, CoverMIME: "image/png"}); err != nil {
		t.Fatal(err)
	}
	tg, err = ReadAudioTags(p)
	if err != nil || tg.Title != "Track" || tg.Album != "An Album" || tg.CoverMIME != "image/png" || len(tg.Cover) != 4 {
		t.Fatalf("after write %+v %v", tg, err)
	}
	b, _ := os.ReadFile(p)
	if !bytes.HasSuffix(b, bytes.Repeat([]byte{0xFF, 0xF8}, 50)) {
		t.Fatal("audio frames changed")
	}
}
