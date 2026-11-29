package imports

// Reading (and, for MP3 and FLAC, writing) the tags inside music files:
// ID3v2 / ID3v1 (MP3), Vorbis comments (FLAC) and iTunes atoms (M4A/M4B).
// Only the common fields are handled: title, artist, album artist, album,
// year, genre, track and disc numbers, and the front cover.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
)

// AudioTags are the tags of one music file.
type AudioTags struct {
	Title, Artist, AlbumArtist, Album, Genre string
	Year, Track, Disc                        int
	Cover                                    []byte
	CoverMIME                                string
	Format                                   string // mp3, flac, m4a
}

const maxTagRead = 64 << 20 // never read more than this from one file

// ReadAudioTags reads the tags of an MP3, FLAC or M4A/M4B file.
func ReadAudioTags(path string) (*AudioTags, error) {
	if path == "" {
		return nil, errors.New("empty path")
	}
	cleanPath := filepath.Clean(path)
	absPath, err := filepath.Abs(cleanPath)
	if err != nil || absPath == "" || !filepath.IsAbs(absPath) {
		return nil, fmt.Errorf("path must be absolute")
	}
	if absPath == ".." || strings.HasPrefix(absPath, ".."+string(os.PathSeparator)) ||
		strings.Contains(absPath, string(os.PathSeparator)+".."+string(os.PathSeparator)) ||
		strings.HasSuffix(absPath, string(os.PathSeparator)+"..") {
		return nil, fmt.Errorf("invalid path")
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	switch ext {
	case ".mp3", ".flac", ".m4a", ".m4b", ".mp4", ".aac":
		// supported
	default:
		return nil, fmt.Errorf("no tag support for %s files", ext)
	}

	f, err := os.Open(absPath) // #nosec G304 -- path is validated and expected to come from configured media roots
	if err != nil {
		return nil, err
	}
	defer f.Close()
	switch ext {
	case ".mp3":
		return readID3(f)
	case ".flac":
		return readFLAC(f)
	case ".m4a", ".m4b", ".mp4", ".aac":
		return readMP4(f)
	}
	return nil, fmt.Errorf("no tag support for %s files", ext)
}

// ---------- ID3 ----------

func syncsafe(b []byte) int {
	return int(b[0]&0x7f)<<21 | int(b[1]&0x7f)<<14 | int(b[2]&0x7f)<<7 | int(b[3]&0x7f)
}

func putSyncsafe(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

// id3Text decodes an ID3 text payload (encoding byte first).
func id3Text(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	enc, b := b[0], b[1:]
	var s string
	switch enc {
	case 1, 2: // UTF-16 with BOM / UTF-16BE
		be := enc == 2
		if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
			be, b = true, b[2:]
		} else if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
			be, b = false, b[2:]
		}
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			if be {
				u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
			} else {
				u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
			}
		}
		s = string(utf16.Decode(u))
	case 3:
		s = string(b)
	default: // ISO-8859-1
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		s = string(r)
	}
	s = strings.ReplaceAll(s, "\x00", "; ") // v2.4 multiple values
	return strings.TrimRight(strings.TrimSpace(s), "; ")
}

// leadNumber reads "3/12" → 3.
func leadNumber(s string) int {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "/-"); i > 0 {
		s = s[:i]
	}
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func year4(s string) int {
	s = strings.TrimSpace(s)
	if len(s) >= 4 {
		if n, err := strconv.Atoi(s[:4]); err == nil && n > 1000 {
			return n
		}
	}
	return 0
}

// cleanGenre turns "(17)Rock" / "(17)" into a name where it can.
func cleanGenre(g string) string {
	g = strings.TrimSpace(g)
	if strings.HasPrefix(g, "(") {
		if i := strings.Index(g, ")"); i > 0 {
			if rest := strings.TrimSpace(g[i+1:]); rest != "" {
				return rest
			}
			if n, err := strconv.Atoi(g[1:i]); err == nil && n >= 0 && n < len(id3Genres) {
				return id3Genres[n]
			}
		}
	}
	if n, err := strconv.Atoi(g); err == nil && n >= 0 && n < len(id3Genres) {
		return id3Genres[n]
	}
	return g
}

var id3Genres = []string{"Blues", "Classic Rock", "Country", "Dance", "Disco", "Funk", "Grunge", "Hip-Hop", "Jazz", "Metal", "New Age", "Oldies", "Other", "Pop", "R&B", "Rap",
	"Reggae", "Rock", "Techno", "Industrial", "Alternative", "Ska", "Death Metal", "Pranks", "Soundtrack", "Euro-Techno", "Ambient", "Trip-Hop", "Vocal", "Jazz+Funk", "Fusion",
	"Trance", "Classical", "Instrumental", "Acid", "House", "Game", "Sound Clip", "Gospel", "Noise", "Alternative Rock", "Bass", "Soul", "Punk", "Space", "Meditative",
	"Instrumental Pop", "Instrumental Rock", "Ethnic", "Gothic", "Darkwave", "Techno-Industrial", "Electronic", "Pop-Folk", "Eurodance", "Dream", "Southern Rock", "Comedy",
	"Cult", "Gangsta", "Top 40", "Christian Rap", "Pop/Funk", "Jungle", "Native American", "Cabaret", "New Wave", "Psychedelic", "Rave", "Showtunes", "Trailer", "Lo-Fi",
	"Tribal", "Acid Punk", "Acid Jazz", "Polka", "Retro", "Musical", "Rock & Roll", "Hard Rock"}

type id3Frame struct {
	ID   string
	Data []byte
}

// parseID3 returns the frames of an ID3v2 tag at the start of r, its
// version and its total size (0 when there is none).
func parseID3(r io.ReaderAt) ([]id3Frame, byte, int, error) {
	hdr := make([]byte, 10)
	if _, err := r.ReadAt(hdr, 0); err != nil || string(hdr[:3]) != "ID3" {
		return nil, 0, 0, nil
	}
	ver, flags := hdr[3], hdr[5]
	size := syncsafe(hdr[6:10])
	if size > maxTagRead {
		return nil, ver, 0, errors.New("ID3 tag too large")
	}
	body := make([]byte, size)
	if _, err := r.ReadAt(body, 10); err != nil && !errors.Is(err, io.EOF) {
		return nil, ver, 0, err
	}
	total := 10 + size
	if flags&0x10 != 0 {
		total += 10 // footer
	}
	if flags&0x80 != 0 { // unsynchronised: FF 00 → FF
		body = bytes.ReplaceAll(body, []byte{0xFF, 0x00}, []byte{0xFF})
	}
	pos := 0
	if flags&0x40 != 0 && len(body) >= 4 { // extended header
		if ver >= 4 {
			pos = syncsafe(body[:4])
		} else {
			pos = int(binary.BigEndian.Uint32(body[:4])) + 4
		}
	}
	var frames []id3Frame
	idLen, hdrLen := 4, 10
	if ver == 2 {
		idLen, hdrLen = 3, 6
	}
	for pos+hdrLen <= len(body) {
		id := string(body[pos : pos+idLen])
		if id[0] == 0 {
			break
		}
		var n int
		switch ver {
		case 2:
			n = int(body[pos+3])<<16 | int(body[pos+4])<<8 | int(body[pos+5])
		case 3:
			n = int(binary.BigEndian.Uint32(body[pos+4 : pos+8]))
		default:
			n = syncsafe(body[pos+4 : pos+8])
		}
		var fflags uint16
		if ver >= 3 {
			fflags = binary.BigEndian.Uint16(body[pos+8 : pos+10])
		}
		pos += hdrLen
		if n < 0 || pos+n > len(body) {
			break
		}
		data := body[pos : pos+n]
		pos += n
		// frames with extra header fields (compression, encryption, grouping,
		// per-frame unsynchronisation, a data length indicator) are skipped:
		// read as-is they'd be garbled, and rewritten they'd be corrupted
		if ver == 3 && fflags&0x00e0 != 0 || ver == 4 && fflags&0x004f != 0 {
			continue
		}
		frames = append(frames, id3Frame{id, data})
	}
	return frames, ver, total, nil
}

var v22 = map[string]string{"TT2": "TIT2", "TP1": "TPE1", "TP2": "TPE2", "TAL": "TALB", "TYE": "TYER", "TCO": "TCON", "TRK": "TRCK", "TPA": "TPOS", "PIC": "APIC"}

func readID3(f *os.File) (*AudioTags, error) {
	t := &AudioTags{Format: "mp3"}
	frames, ver, _, err := parseID3(f)
	if err != nil {
		return nil, err
	}
	for _, fr := range frames {
		id := fr.ID
		if ver == 2 {
			id = v22[id]
		}
		switch id {
		case "TIT2":
			t.Title = id3Text(fr.Data)
		case "TPE1":
			t.Artist = id3Text(fr.Data)
		case "TPE2":
			t.AlbumArtist = id3Text(fr.Data)
		case "TALB":
			t.Album = id3Text(fr.Data)
		case "TYER", "TDRC", "TDOR":
			if t.Year == 0 {
				t.Year = year4(id3Text(fr.Data))
			}
		case "TCON":
			t.Genre = cleanGenre(id3Text(fr.Data))
		case "TRCK":
			t.Track = leadNumber(id3Text(fr.Data))
		case "TPOS":
			t.Disc = leadNumber(id3Text(fr.Data))
		case "APIC":
			if t.Cover == nil {
				t.Cover, t.CoverMIME = apicImage(fr.Data, ver == 2)
			}
		}
	}
	if len(frames) == 0 { // ID3v1 at the end
		if st, err := f.Stat(); err == nil && st.Size() > 128 {
			b := make([]byte, 128)
			if _, err := f.ReadAt(b, st.Size()-128); err == nil && string(b[:3]) == "TAG" {
				s := func(x []byte) string { return strings.TrimSpace(strings.TrimRight(string(x), "\x00 ")) }
				t.Title, t.Artist, t.Album = s(b[3:33]), s(b[33:63]), s(b[63:93])
				t.Year = year4(s(b[93:97]))
				if b[125] == 0 && b[126] != 0 {
					t.Track = int(b[126])
				}
				if int(b[127]) < len(id3Genres) {
					t.Genre = id3Genres[b[127]]
				}
			}
		}
	}
	return t, nil
}

// apicImage returns the picture in an APIC (or v2.2 PIC) frame.
func apicImage(b []byte, v22 bool) ([]byte, string) {
	if len(b) < 4 {
		return nil, ""
	}
	enc := b[0]
	p := 1
	mime := ""
	if v22 {
		mime = "image/" + strings.ToLower(string(b[1:4]))
		p = 4
	} else {
		i := bytes.IndexByte(b[p:], 0)
		if i < 0 {
			return nil, ""
		}
		mime = string(b[p : p+i])
		p += i + 1
	}
	p++ // picture type
	// description, terminated by 0 (or 0 0 for UTF-16)
	if enc == 1 || enc == 2 {
		for p+1 < len(b) && !(b[p] == 0 && b[p+1] == 0) {
			p += 2
		}
		p += 2
	} else {
		i := bytes.IndexByte(b[min(p, len(b)):], 0)
		if i < 0 {
			return nil, ""
		}
		p += i + 1
	}
	if p >= len(b) {
		return nil, ""
	}
	if mime == "" || mime == "image/jpg" {
		mime = "image/jpeg"
	}
	return append([]byte(nil), b[p:]...), mime
}

// ---------- FLAC ----------

type flacBlock struct {
	Type byte
	Data []byte
}

// parseFLAC returns the metadata blocks and where the audio starts.
func parseFLAC(r io.ReaderAt) ([]flacBlock, int64, error) {
	head := make([]byte, 4)
	off := int64(0)
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, 0, err
	}
	if string(head[:3]) == "ID3" { // some FLACs carry an ID3 tag first
		_, _, n, _ := parseID3(r)
		off = int64(n)
		if _, err := r.ReadAt(head, off); err != nil {
			return nil, 0, err
		}
	}
	if string(head) != "fLaC" {
		return nil, 0, errors.New("not a FLAC file")
	}
	off += 4
	var blocks []flacBlock
	total := 0
	for {
		h := make([]byte, 4)
		if _, err := r.ReadAt(h, off); err != nil {
			return nil, 0, err
		}
		n := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
		total += n
		if total > maxTagRead {
			return nil, 0, errors.New("FLAC metadata too large")
		}
		data := make([]byte, n)
		if _, err := r.ReadAt(data, off+4); err != nil {
			return nil, 0, err
		}
		blocks = append(blocks, flacBlock{h[0] & 0x7f, data})
		off += 4 + int64(n)
		if h[0]&0x80 != 0 {
			break
		}
	}
	return blocks, off, nil
}

func vorbisComments(b []byte) (vendor string, list []string) {
	if len(b) < 8 {
		return "", nil
	}
	vl := int(binary.LittleEndian.Uint32(b))
	if 4+vl+4 > len(b) {
		return "", nil
	}
	vendor = string(b[4 : 4+vl])
	p := 4 + vl
	n := int(binary.LittleEndian.Uint32(b[p:]))
	p += 4
	for i := 0; i < n && p+4 <= len(b); i++ {
		l := int(binary.LittleEndian.Uint32(b[p:]))
		p += 4
		if p+l > len(b) {
			break
		}
		list = append(list, string(b[p:p+l]))
		p += l
	}
	return vendor, list
}

func flacPicture(b []byte) ([]byte, string, uint32) {
	rd := func(p int) (int, bool) {
		if p+4 > len(b) {
			return 0, false
		}
		return int(binary.BigEndian.Uint32(b[p:])), true
	}
	typ, ok := rd(0)
	if !ok {
		return nil, "", 0
	}
	ml, ok := rd(4)
	if !ok || 8+ml > len(b) {
		return nil, "", 0
	}
	mime := string(b[8 : 8+ml])
	p := 8 + ml
	dl, ok := rd(p)
	if !ok {
		return nil, "", 0
	}
	p += 4 + dl + 16
	n, ok := rd(p)
	if !ok || p+4+n > len(b) {
		return nil, "", 0
	}
	return append([]byte(nil), b[p+4:p+4+n]...), mime, uint32(typ) // #nosec G115 -- read from a 32-bit field
}

func applyVorbis(t *AudioTags, list []string) {
	for _, c := range list {
		k, v, ok := strings.Cut(c, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(k) {
		case "TITLE":
			t.Title = v
		case "ARTIST":
			if t.Artist == "" {
				t.Artist = v
			}
		case "ALBUMARTIST", "ALBUM ARTIST":
			t.AlbumArtist = v
		case "ALBUM":
			t.Album = v
		case "DATE", "YEAR", "ORIGINALDATE":
			if t.Year == 0 {
				t.Year = year4(v)
			}
		case "GENRE":
			if t.Genre == "" {
				t.Genre = v
			}
		case "TRACKNUMBER":
			t.Track = leadNumber(v)
		case "DISCNUMBER":
			t.Disc = leadNumber(v)
		}
	}
}

func readFLAC(f *os.File) (*AudioTags, error) {
	blocks, _, err := parseFLAC(f)
	if err != nil {
		return nil, err
	}
	t := &AudioTags{Format: "flac"}
	for _, b := range blocks {
		switch b.Type {
		case 4:
			_, list := vorbisComments(b.Data)
			applyVorbis(t, list)
		case 6:
			if img, mime, typ := flacPicture(b.Data); img != nil && (t.Cover == nil || typ == 3) {
				t.Cover, t.CoverMIME = img, mime
			}
		}
	}
	return t, nil
}

// ---------- MP4 / M4A ----------

func readMP4(f *os.File) (*AudioTags, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	t := &AudioTags{Format: "m4a"}
	// find moov → udta → meta → ilst
	var walk func(off, end int64, path []string) error
	walk = func(off, end int64, path []string) error {
		if len(path) > 6 { // moov/udta/meta/ilst is all we need; a deeper nest is a broken file
			return nil
		}
		for off+8 <= end {
			h := make([]byte, 8)
			if _, err := f.ReadAt(h, off); err != nil {
				return err
			}
			size := int64(binary.BigEndian.Uint32(h))
			typ := string(h[4:8])
			hl := int64(8)
			if size == 1 {
				x := make([]byte, 8)
				if _, err := f.ReadAt(x, off+8); err != nil {
					return err
				}
				u := binary.BigEndian.Uint64(x)
				if u > 1<<62 { // no real file is this large
					return nil
				}
				size, hl = int64(u), 16 // #nosec G115 -- checked just above
			} else if size == 0 {
				size = end - off
			}
			if size < hl || off+size > end {
				return nil
			}
			body := off + hl
			switch {
			case typ == "moov" || typ == "udta":
				if err := walk(body, off+size, append(path, typ)); err != nil {
					return err
				}
			case typ == "meta":
				if err := walk(body+4, off+size, append(path, typ)); err != nil { // version + flags
					return err
				}
			case typ == "ilst":
				if size-hl > maxTagRead {
					return nil
				}
				b := make([]byte, size-hl)
				if _, err := f.ReadAt(b, body); err != nil {
					return err
				}
				mp4Items(t, b)
			}
			off += size
		}
		return nil
	}
	if err := walk(0, st.Size(), nil); err != nil {
		return nil, err
	}
	return t, nil
}

func mp4Items(t *AudioTags, b []byte) {
	for p := 0; p+8 <= len(b); {
		size := int(binary.BigEndian.Uint32(b[p:]))
		if size < 8 || p+size > len(b) {
			return
		}
		name := string(b[p+4 : p+8])
		item := b[p+8 : p+size]
		p += size
		// the first "data" atom inside the item
		if len(item) < 16 || string(item[4:8]) != "data" {
			continue
		}
		dl := int(binary.BigEndian.Uint32(item))
		if dl > len(item) || dl < 16 {
			continue
		}
		kind := binary.BigEndian.Uint32(item[8:12]) & 0xffffff
		val := item[16:dl]
		text := string(val)
		switch name {
		case "\xa9nam":
			t.Title = text
		case "\xa9ART":
			t.Artist = text
		case "aART":
			t.AlbumArtist = text
		case "\xa9alb":
			t.Album = text
		case "\xa9day":
			t.Year = year4(text)
		case "\xa9gen":
			t.Genre = text
		case "gnre":
			if len(val) >= 2 {
				if n := int(binary.BigEndian.Uint16(val)) - 1; n >= 0 && n < len(id3Genres) {
					t.Genre = id3Genres[n]
				}
			}
		case "trkn":
			if len(val) >= 4 {
				t.Track = int(binary.BigEndian.Uint16(val[2:4]))
			}
		case "disk":
			if len(val) >= 4 {
				t.Disc = int(binary.BigEndian.Uint16(val[2:4]))
			}
		case "covr":
			if t.Cover == nil {
				t.Cover = append([]byte(nil), val...)
				t.CoverMIME = map[uint32]string{13: "image/jpeg", 14: "image/png"}[kind]
				if t.CoverMIME == "" {
					t.CoverMIME = "image/jpeg"
				}
			}
		}
	}
}

// ---------- writing ----------

// CanWriteTags reports whether WriteAudioTags supports this file type.
func CanWriteTags(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".flac":
		return true
	}
	return false
	cleanPath := filepath.Clean(path)
	if cleanPath == ".." || strings.HasPrefix(cleanPath, ".."+string(os.PathSeparator)) ||
		strings.Contains(cleanPath, string(os.PathSeparator)+".."+string(os.PathSeparator)) ||
		strings.HasSuffix(cleanPath, string(os.PathSeparator)+"..") {
		return errors.New("invalid path")
	}
	absPath, err := filepath.Abs(cleanPath)

// WriteAudioTags stores the non-empty fields of t in the file (MP3 and FLAC).
// Other tags already in the file are kept. The new file is written next to
	if resolvedPath, err := filepath.EvalSymlinks(absPath); err == nil && resolvedPath != absPath {
		return errors.New("invalid path")
	if cleanPath == "." {
	src, err := os.Open(absPath) // #nosec G304 -- caller provides media-library file; path is canonicalized
	}
	for _, part := range strings.Split(filepath.ToSlash(cleanPath), "/") {
		if part == ".." {
			return fmt.Errorf("invalid file path")
		}
	}
	absPath, err := filepath.Abs(cleanPath)
	if err != nil {
	if !st.Mode().IsRegular() {
		return errors.New("invalid file type")
	}
		return err
	}
	switch strings.ToLower(filepath.Ext(absPath)) {
	if err != nil {
		resolvedPath = absPath
	}
	stInfo, err := os.Lstat(resolvedPath)
	if err != nil {
		return fmt.Errorf("writing tags into %s files is not supported", filepath.Ext(absPath))
	}
	if stInfo.Mode()&os.ModeSymlink != 0 || !stInfo.Mode().IsRegular() {
		return fmt.Errorf("invalid file path")
	}
	tmp, err := os.CreateTemp(filepath.Dir(absPath), ".gotracker-tag-*")
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return err
	}
	tmpDir := filepath.Dir(st.Name())
	if tmpDir == "." || tmpDir == "" {
		return fmt.Errorf("could not determine temp directory for %q", st.Name())
	}
	var head []byte
	var audioAt int64
	switch strings.ToLower(filepath.Ext(resolvedPath)) {
	case ".mp3":
		head, audioAt, err = buildID3(src, t)
	case ".flac":
		head, audioAt, err = buildFLAC(src, t)
	default:
		return fmt.Errorf("writing tags into %s files is not supported", filepath.Ext(resolvedPath))
	if err := os.Rename(tmpName, absPath); err != nil {
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(tmpDir, ".gotracker-tag-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(head); err != nil {
		return err
	}
	if _, err := io.Copy(tmp, io.NewSectionReader(src, audioAt, st.Size()-audioAt)); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = src.Close()
	if err := os.Rename(tmpName, resolvedPath); err != nil {
		return err
	}
	ok = true
	return nil
}

func id3TextFrame(id, v string) id3Frame {
	return id3Frame{id, append([]byte{3}, []byte(v)...)} // UTF-8 (ID3v2.4)
}

// buildID3 makes a new ID3v2.4 tag: the existing frames, with the given
// fields replaced. It returns the tag and where the audio starts.
func buildID3(src *os.File, t AudioTags) ([]byte, int64, error) {
	frames, ver, size, err := parseID3(src)
	if err != nil {
		return nil, 0, err
	}
	if ver == 2 { // too old to carry its other fields over safely: leave the file alone
		return nil, 0, errors.New("this file has an old ID3v2.2 tag; GoTracker doesn't rewrite those, to avoid losing its other fields")
	}
	set := map[string]string{"TIT2": t.Title, "TPE1": t.Artist, "TPE2": t.AlbumArtist, "TALB": t.Album, "TCON": t.Genre}
	if t.Year > 0 {
		set["TDRC"] = strconv.Itoa(t.Year)
	}
	if t.Track > 0 {
		set["TRCK"] = strconv.Itoa(t.Track)
	}
	if t.Disc > 0 {
		set["TPOS"] = strconv.Itoa(t.Disc)
	}
	var out []id3Frame
	for _, f := range frames {
		if v, ok := set[f.ID]; ok && v != "" {
			continue
		}
		if f.ID == "TYER" && set["TDRC"] != "" || f.ID == "APIC" && t.Cover != nil {
			continue
		}
		out = append(out, f)
	}
	for _, id := range []string{"TIT2", "TPE1", "TPE2", "TALB", "TDRC", "TCON", "TRCK", "TPOS"} {
		if v := set[id]; v != "" {
			out = append(out, id3TextFrame(id, v))
		}
	}
	if t.Cover != nil {
		mime := t.CoverMIME
		if mime == "" {
			mime = "image/jpeg"
		}
		d := append([]byte{3}, []byte(mime)...)
		d = append(d, 0, 3, 0) // terminator, front cover, empty description
		out = append(out, id3Frame{"APIC", append(d, t.Cover...)})
	}
	var body bytes.Buffer
	for _, f := range out {
		body.WriteString(f.ID)
		body.Write(putSyncsafe(len(f.Data)))
		body.Write([]byte{0, 0})
		body.Write(f.Data)
	}
	body.Write(make([]byte, 2048)) // padding for later edits
	var tag bytes.Buffer
	tag.WriteString("ID3")
	tag.Write([]byte{4, 0, 0})
	tag.Write(putSyncsafe(body.Len()))
	tag.Write(body.Bytes())
	return tag.Bytes(), int64(size), nil
}

// buildFLAC rebuilds the FLAC metadata with the given fields in the Vorbis
// comment (and a new front cover when one is given).
func buildFLAC(src *os.File, t AudioTags) ([]byte, int64, error) {
	blocks, audioAt, err := parseFLAC(src)
	if err != nil {
		return nil, 0, err
	}
	set := map[string]string{"TITLE": t.Title, "ARTIST": t.Artist, "ALBUMARTIST": t.AlbumArtist, "ALBUM": t.Album, "GENRE": t.Genre}
	if t.Year > 0 {
		set["DATE"] = strconv.Itoa(t.Year)
	}
	if t.Track > 0 {
		set["TRACKNUMBER"] = strconv.Itoa(t.Track)
	}
	if t.Disc > 0 {
		set["DISCNUMBER"] = strconv.Itoa(t.Disc)
	}
	vendor := "GoTracker"
	var comments []string
	var kept []flacBlock
	for _, b := range blocks {
		switch b.Type {
		case 1: // padding: a new one is added at the end
		case 4:
			vendor, comments = vorbisComments(b.Data)
		case 6:
			if _, _, typ := flacPicture(b.Data); t.Cover != nil && typ == 3 {
				continue // replaced below
			}
			kept = append(kept, b)
		default:
			kept = append(kept, b)
		}
	}
	var newComments []string
	for _, c := range comments {
		k, _, _ := strings.Cut(c, "=")
		if v, ok := set[strings.ToUpper(k)]; ok && v != "" {
			continue
		}
		newComments = append(newComments, c)
	}
	for _, k := range []string{"TITLE", "ARTIST", "ALBUMARTIST", "ALBUM", "DATE", "GENRE", "TRACKNUMBER", "DISCNUMBER"} {
		if v := set[k]; v != "" {
			newComments = append(newComments, k+"="+v)
		}
	}
	var vc bytes.Buffer
	le := func(n int) { _ = binary.Write(&vc, binary.LittleEndian, uint32(n)) } // #nosec G115 -- lengths of tag strings
	le(len(vendor))
	vc.WriteString(vendor)
	le(len(newComments))
	for _, c := range newComments {
		le(len(c))
		vc.WriteString(c)
	}
	// STREAMINFO must stay first
	out := []flacBlock{}
	if len(kept) > 0 && kept[0].Type == 0 {
		out = append(out, kept[0])
		kept = kept[1:]
	}
	out = append(out, flacBlock{4, vc.Bytes()})
	out = append(out, kept...)
	if t.Cover != nil {
		var pb bytes.Buffer
		be := func(n int) { _ = binary.Write(&pb, binary.BigEndian, uint32(n)) } // #nosec G115 -- picture sizes
		mime := t.CoverMIME
		if mime == "" {
			mime = "image/jpeg"
		}
		be(3)
		be(len(mime))
		pb.WriteString(mime)
		be(0)
		be(0)
		be(0)
		be(0)
		be(0)
		be(len(t.Cover))
		pb.Write(t.Cover)
		out = append(out, flacBlock{6, pb.Bytes()})
	}
	out = append(out, flacBlock{1, make([]byte, 4096)})
	var buf bytes.Buffer
	buf.WriteString("fLaC")
	for i, b := range out {
		if len(b.Data) >= 1<<24 {
			return nil, 0, errors.New("a FLAC metadata block is too large")
		}
		h := b.Type
		if i == len(out)-1 {
			h |= 0x80
		}
		n := len(b.Data)
		buf.Write([]byte{h, byte(n >> 16), byte(n >> 8), byte(n)}) // #nosec G115 -- n < 1<<24, checked above
		buf.Write(b.Data)
	}
	return buf.Bytes(), audioAt, nil
}
