package web

import (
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

// mergeFavCharacters shows a character starred in several titles of one
// series once (the newest), listing the other titles.
func mergeFavCharacters(list []core.FavPerson) []core.FavPerson {
	out := make([]core.FavPerson, 0, len(list))
	at := map[string]int{}
	for _, p := range list {
		if p.Kind != "character" || p.MediaID == 0 {
			out = append(out, p)
			continue
		}
		k := strings.ToLower(strings.TrimSpace(p.Name)) + "|" + seriesName(p.MediaTitle)
		if i, ok := at[k]; ok && seriesName(p.MediaTitle) != "" {
			out[i].Also = append(out[i].Also, p.MediaID)
			if p.MediaTitle != "" {
				out[i].AlsoTitles = append(out[i].AlsoTitles, p.MediaTitle)
			}
			if out[i].Image == "" {
				out[i].Image = p.Image
			}
			continue
		}
		at[k] = len(out)
		out = append(out, p)
	}
	return out
}
