package imports

import (
	"encoding/binary"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Disc is a DVD, Blu-ray or CD in one of this computer's drives. Only the
// names on it are read (the label, the menu's title), never the films.
type Disc struct {
	Drive  string // "E:\" or the folder it's mounted at
	Label  string // the name the disc itself has
	Kind   string // "dvd", "bluray", "cd" or "data"
	Title  string // the label tidied up ("" = it says nothing useful)
	Season int
	Number int    // disc 2 of a set
	Serial string // the disc's own number, to tell two discs with one label apart
	TOC    []int  // audio CDs: where each track starts, then where the last ends
}

// KindName is what the disc is called on the page.
func (d Disc) KindName() string {
	return map[string]string{"dvd": "DVD", "bluray": "Blu-ray", "cd": "CD"}[d.Kind]
}

// Key remembers a disc: the same disc has the same kind, label and tracks.
func (d Disc) Key() string {
	k := d.Kind + ":" + strings.ToLower(d.Label) + ":" + d.Serial
	for _, n := range d.TOC {
		k += "," + strconv.Itoa(n)
	}
	return k
}

// Discs lists the discs in the drives now, films and music first.
func Discs() []Disc {
	var out []Disc
	for _, v := range discVolumes() {
		d := ReadDisc(v.root, v.label)
		d.Serial = v.serial
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind != "data" && out[j].Kind == "data" })
	return out
}

type discVolume struct{ root, label, serial string }

// ReadDisc says what the disc mounted at root is.
func ReadDisc(root, label string) Disc {
	d := Disc{Drive: root, Label: strings.TrimSpace(label), Kind: "data"}
	name := d.Label
	switch {
	case isDirAt(root, "BDMV"):
		d.Kind = "bluray"
		if t := blurayTitle(root); t != "" {
			name = t
		}
	case isDirAt(root, "VIDEO_TS"):
		d.Kind = "dvd"
	default:
		if d.TOC = cdTracks(root); len(d.TOC) > 0 {
			d.Kind = "cd"
		}
	}
	d.Title, d.Season, d.Number = CleanDiscName(name)
	if d.Number == 0 && name != d.Label { // the menu's title seldom says which disc
		_, s, n := CleanDiscName(d.Label)
		d.Number = n
		if d.Season == 0 {
			d.Season = s
		}
	}
	return d
}

func isDirAt(root, name string) bool {
	fi, err := os.Stat(filepath.Join(root, name))
	return err == nil && fi.IsDir()
}

// blurayTitle reads the name in the disc's own menu details, English first.
func blurayTitle(root string) string {
	files, _ := filepath.Glob(filepath.Join(root, "BDMV", "META", "DL", "bdmt_*.xml"))
	sort.SliceStable(files, func(i, j int) bool {
		return strings.Contains(strings.ToLower(files[i]), "bdmt_eng") && !strings.Contains(strings.ToLower(files[j]), "bdmt_eng")
	})
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil || fi.Size() > 1<<20 {
			continue
		}
		b, err := os.ReadFile(f) // #nosec G304 -- a small file at a fixed place on the disc
		if err != nil {
			continue
		}
		var x struct {
			Name string `xml:"discinfo>title>name"`
		}
		if xml.Unmarshal(b, &x) == nil {
			if t, _, _ := CleanDiscName(x.Name); t != "" {
				return strings.TrimSpace(x.Name)
			}
		}
	}
	return ""
}

// cdTracks reads the .cda files Windows shows for an audio CD: 44 bytes each,
// with the track's number, start and length (in frames, 75 a second).
func cdTracks(root string) []int {
	files, _ := filepath.Glob(filepath.Join(root, "*.cda"))
	start := map[int]int{}
	end, last := 0, 0
	for _, f := range files {
		b, err := os.ReadFile(f) // #nosec G304 -- the 44-byte track files on the disc
		if err != nil || len(b) < 36 || string(b[:4]) != "RIFF" || string(b[8:12]) != "CDDA" {
			continue
		}
		n := int(binary.LittleEndian.Uint16(b[22:]))
		at := int(binary.LittleEndian.Uint32(b[28:])) + 150 // the two seconds before track 1
		start[n] = at
		last = max(last, n)
		end = max(end, at+int(binary.LittleEndian.Uint32(b[32:])))
	}
	var toc []int
	for n := 1; n <= last; n++ {
		if _, ok := start[n]; !ok {
			return nil // a track is missing: the rest wouldn't identify the CD
		}
		toc = append(toc, start[n])
	}
	if len(toc) == 0 {
		return nil
	}
	return append(toc, end)
}

var (
	reDiscNo = regexp.MustCompile(`(?i)\b(?:disc|disk|dvd|bd|cd|d|vol|volume)[ .]*(\d{1,2})\b`)
	reSeason = regexp.MustCompile(`(?i)\b(?:season|series|s)[ .]*(\d{1,2})(?:[ .]*(?:d|disc|disk)[ .]*(\d{1,2}))?\b`)
	reJunk   = regexp.MustCompile(`(?i)\b(?:blu-?ray(?: disc)?|bdrom|bd|dvd(?:video|rom| video)?|disc|disk|ntsc|pal|region ?\d|r\d|uhd|4k|16x9|4x3|ws|fs|widescreen|fullscreen|the complete series|complete series|special edition|tm|™|®)\b|[™®]`)
	reNoName = regexp.MustCompile(`(?i)^(?:(?:audio cd|dvd ?video|dvd|cdrom|cd|untitled|new|no ?name|my ?disc|disc ?\d*|logical volume id(?:entifier)?|undefined|volume|title|video|movie|bdrom)\s*\d*|\d{0,2})$`)
)

// CleanDiscName turns a disc's label into a title: VIOLET_EVERGARDEN_S1_D2 is
// "Violet Evergarden", season 1, disc 2. The title is "" when the label is
// one that thousands of discs share, like DVD_VIDEO.
func CleanDiscName(label string) (title string, season, disc int) {
	s := strings.Join(strings.Fields(strings.NewReplacer("_", " ", "\t", " ").Replace(label)), " ")
	if !strings.Contains(s, " ") { // Violet.Evergarden, VIOLET-EVERGARDEN
		s = strings.NewReplacer(".", " ", "-", " ").Replace(s)
	}
	if reNoName.MatchString(s) {
		return "", 0, 0
	}
	if m := reSeason.FindStringSubmatchIndex(s); m != nil && m[0] > 0 {
		season, _ = strconv.Atoi(s[m[2]:m[3]])
		if m[4] >= 0 {
			disc, _ = strconv.Atoi(s[m[4]:m[5]])
		}
		s = s[:m[0]] + " " + s[m[1]:]
	}
	if m := reDiscNo.FindStringSubmatchIndex(s); m != nil && m[0] > 0 {
		disc, _ = strconv.Atoi(s[m[2]:m[3]])
		s = s[:m[0]] + " " + s[m[1]:]
	}
	s = strings.Join(strings.Fields(reJunk.ReplaceAllString(s, " ")), " ")
	s = strings.NewReplacer("( )", "", "()", "", "[]", "").Replace(s)
	s = strings.Trim(s, " -–—:,.")
	if reNoName.MatchString(s) {
		return "", season, disc
	}
	if s == strings.ToUpper(s) || s == strings.ToLower(s) { // labels are often all capitals
		small := map[string]bool{"a": true, "an": true, "and": true, "at": true, "for": true, "in": true, "no": true, "of": true, "on": true, "or": true, "the": true, "to": true}
		ws := strings.Fields(strings.ToLower(s))
		for i, w := range ws {
			if i > 0 && small[w] {
				continue
			}
			if strings.Trim(w, "ivx") == "" && i > 0 { // Part II
				ws[i] = strings.ToUpper(w)
				continue
			}
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			ws[i] = string(r)
		}
		s = strings.Join(ws, " ")
	}
	return s, season, disc
}
