package web

import (
	"image"
	"math"
	"os"
	"strings"
	"unicode"

	"gotracker/internal/core"
)

// Favourite characters are kept per title (two shows can both have a
// "Light"), so the same character in a sequel or film of the same series
// would otherwise need starring again. A character is the same one in
// another of your titles when it has the same name and either the same
// actor / voice actor, or the titles belong to one series ("Violet
// Evergarden" and "Violet Evergarden: Eternity and the Auto Memory Doll").

// sameCharacter lists the other titles where the character named name, of
// the title mediaID, also appears.
func (s *Server) sameCharacter(u *core.User, name string, mediaID int64) []personTitle {
	p := s.peopleOf(u).by["character|"+strings.ToLower(strings.TrimSpace(name))]
	if p == nil {
		return nil
	}
	var from *personTitle
	for i := range p.Titles {
		if p.Titles[i].MediaID == mediaID {
			from = &p.Titles[i]
			break
		}
	}
	if from == nil {
		return nil
	}
	var out []personTitle
	for _, t := range p.Titles {
		if t.MediaID == mediaID {
			continue
		}
		sameActor := from.Other != "" && strings.EqualFold(strings.TrimSpace(t.Other), strings.TrimSpace(from.Other))
		if sameActor || sameSeries(from.Title, t.Title) {
			out = append(out, t)
		}
	}
	return out
}

// seriesName is a title without its subtitle or season ("Attack on Titan
// Season 2" → "attack on titan"), letters and digits only.
func seriesName(title string) string {
	t := strings.ToLower(title)
	for _, sep := range []string{":", " - ", " – ", " — ", "(", "[", " season ", " movie", " the movie", " film", " part ", " 2nd", " 3rd", " ova"} {
		if i := strings.Index(t, sep); i > 0 {
			t = t[:i]
		}
	}
	var b strings.Builder
	space := false
	for _, r := range t {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space && b.Len() > 0 {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// sameSeries: are the two titles parts of one series?
func sameSeries(a, b string) bool {
	x, y := seriesName(a), seriesName(b)
	if len([]rune(x)) < 4 || len([]rune(y)) < 4 {
		return false // too short to tell ("K", "Re")
	}
	return x == y || strings.HasPrefix(y, x+" ") || strings.HasPrefix(x, y+" ")
}

// syncFavCharacter stars (on) or un-stars the same character in your other
// titles of the series; it returns how many changed.
func (s *Server) syncFavCharacter(u *core.User, fav core.FavPerson, on bool) int {
	n := 0
	for _, t := range s.sameCharacter(u, fav.Name, fav.MediaID) {
		if on {
			c := fav
			c.MediaID = t.MediaID
			if ok, _ := s.Store.AddFavPerson(c); ok {
				n++
			}
		} else if s.Store.RemoveFavKey(u.ID, core.FavKey("character", fav.Name, t.MediaID)) == nil {
			n++
		}
	}
	return n
}

// syncFavDuplicates stars, for every favourite character, the same
// character in your other titles of the series (added since, or starred
// before this was done automatically).
func (s *Server) syncFavDuplicates(u *core.User) int {
	n := 0
	for _, f := range s.Store.FavPeople(u.ID) {
		if f.Kind == "character" && f.MediaID > 0 {
			n += s.syncFavCharacter(u, f, true)
		}
	}
	return n
}

// mergeFavCharacters shows a character starred in several titles once (the
// newest), listing the other titles. It is the same character when the name
// matches and either the titles belong to one series, or the picture is the
// same (the titles may be named in different languages: "Tokidoki Bosotto…"
// and "Alya Sometimes Hides…").
func (s *Server) mergeFavCharacters(list []core.FavPerson) []core.FavPerson {
	out := make([]core.FavPerson, 0, len(list))
	at := map[string]int{}
	byName := map[string][]favPic{} // the pictures of each name so far
	for _, p := range list {
		if p.Kind != "character" || p.MediaID == 0 {
			out = append(out, p)
			continue
		}
		name := strings.ToLower(strings.TrimSpace(p.Name))
		k := name + "|" + seriesName(p.MediaTitle)
		i, ok := at[k]
		ok = ok && seriesName(p.MediaTitle) != ""
		if !ok {
			for _, o := range byName[name] {
				if s.samePicture(o.image, p.Image) {
					i, ok = o.at, true
					at[k] = i
					break
				}
			}
		}
		if ok {
			byName[name] = append(byName[name], favPic{p.Image, i})
			out[i].Also = append(out[i].Also, p.MediaID)
			out[i].AlsoIDs = append(out[i].AlsoIDs, p.ID)
			if p.MediaTitle != "" {
				out[i].AlsoTitles = append(out[i].AlsoTitles, p.MediaTitle)
			}
			if out[i].Image == "" {
				out[i].Image = p.Image
			}
			continue
		}
		at[k] = len(out)
		byName[name] = append(byName[name], favPic{p.Image, len(out)})
		out = append(out, p)
	}
	return out
}

type favPic struct {
	image string
	at    int // index in the merged list
}

// samePicture: do two picture addresses show the same picture? The same
// address does; two sites' copies do when the copies kept in the image cache
// look alike.
func (s *Server) samePicture(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	x, y := s.tinyPicture(a), s.tinyPicture(b)
	if x == nil || y == nil {
		return false
	}
	diff := 0.0
	for i := range x {
		diff += math.Abs(x[i] - y[i])
	}
	return diff/float64(len(x)) < 9 // of 255
}

// tinyPicture is a cached picture as 12×12 averaged RGB values (nil when it
// isn't cached or can't be read). Kept in memory: a cached file never changes.
func (s *Server) tinyPicture(u string) []float64 {
	p := s.cachedFile(u)
	if p == "" {
		return nil
	}
	if v, ok := s.tinyPics.Load(p); ok {
		return v.([]float64)
	}
	f, err := os.Open(p) // #nosec G304 -- inside the cache folder
	if err != nil {
		return nil
	}
	defer f.Close()
	if c, _, err := image.DecodeConfig(f); err != nil || c.Width*c.Height > 16_000_000 {
		return nil
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	const n = 12
	r := img.Bounds()
	if r.Dx() < n || r.Dy() < n {
		return nil
	}
	sum, cnt := make([]float64, n*n*3), make([]float64, n*n)
	stepX, stepY := max(1, r.Dx()/96), max(1, r.Dy()/96)
	for y := 0; y < r.Dy(); y += stepY {
		for x := 0; x < r.Dx(); x += stepX {
			cell := y*n/r.Dy()*n + x*n/r.Dx()
			cr, cg, cb, _ := img.At(r.Min.X+x, r.Min.Y+y).RGBA()
			sum[cell*3] += float64(cr >> 8)
			sum[cell*3+1] += float64(cg >> 8)
			sum[cell*3+2] += float64(cb >> 8)
			cnt[cell]++
		}
	}
	for i := range sum {
		if c := cnt[i/3]; c > 0 {
			sum[i] /= c
		}
	}
	s.tinyPics.Store(p, sum)
	return sum
}
