package web

import (
	"bytes"
	"context"
	"html/template"
	"net/http"
	"sort"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// ---------- characters and their voice actors, one tab per language ----------

// langTab is one language of a cast, with the flag that stands for it.
type langTab struct {
	Lang  string
	Flag  template.HTML // "" = none drawn
	N     int
	On    bool
	Names []string // a character's page: who voices them in it
}

func newLangTab(lang string) langTab {
	t := langTab{Lang: lang}
	if v := countryViews(core.LanguageCountry(lang)); len(v) > 0 {
		t.Flag = v[0].Flag
	}
	return t
}

// castView is the cast an entry shows: the chosen language's.
type castView struct {
	Tabs    []langTab // empty = one language, or none known
	List    []core.Person
	Pending bool // the other languages are being looked up
}

// voicesByChar groups a title's voice actors by character.
func voicesByChar(voices []core.Voice) (by map[string][]core.Voice, charOf map[string]string) {
	by, charOf = map[string][]core.Voice{}, map[string]string{}
	for _, v := range voices {
		k := core.CharKey(v.Character)
		by[k] = append(by[k], v)
		if n := core.NormTitle(v.Name); charOf[n] == "" {
			charOf[n] = k
		}
	}
	return by, charOf
}

// voicesOf finds a cast row's voice actors: by the character, else (another
// site writes the character differently) by the actor.
func voicesOf(c core.Person, by map[string][]core.Voice, charOf map[string]string) []core.Voice {
	name := c.Character
	if name == "" {
		name = c.Name // a character with nobody named in the original language
	}
	if v := by[core.CharKey(name)]; len(v) > 0 {
		return v
	}
	if c.Character == "" {
		return nil
	}
	return by[charOf[core.NormTitle(c.Name)]]
}

// castFor picks the cast in one language ("" = the one the title was made in).
func castFor(m *core.Media, voices []core.Voice, lang string) castView {
	by, charOf := voicesByChar(voices)
	count := map[string]int{}
	mine := map[string]int{} // the languages of the actors already in the cast
	for _, c := range m.Cast {
		seen := map[string]bool{}
		for _, v := range voicesOf(c, by, charOf) {
			if !seen[v.Lang] {
				seen[v.Lang] = true
				count[v.Lang]++
			}
			if core.NormTitle(v.Name) == core.NormTitle(c.Name) {
				mine[v.Lang]++
			}
		}
	}
	if len(count) == 0 {
		return castView{List: m.Cast}
	}
	orig := core.CountryLanguage(m.Country)
	if count[orig] == 0 {
		orig = "Japanese"
	}
	if count[orig] == 0 {
		for l, n := range count {
			if orig == "Japanese" && count[orig] == 0 || mine[l] > mine[orig] || mine[l] == mine[orig] && (n > count[orig] || n == count[orig] && l < orig) {
				orig = l
			}
		}
	}
	if count[lang] == 0 {
		lang = orig
	}
	v := castView{}
	for l, n := range count {
		t := newLangTab(l)
		t.N, t.On = n, l == lang
		v.Tabs = append(v.Tabs, t)
	}
	sort.Slice(v.Tabs, func(i, j int) bool {
		a, b := v.Tabs[i], v.Tabs[j]
		if (a.Lang == orig) != (b.Lang == orig) {
			return a.Lang == orig
		}
		return a.N > b.N || a.N == b.N && a.Lang < b.Lang
	})
	if len(v.Tabs) < 2 {
		v.Tabs = nil
	}
	for _, c := range m.Cast {
		vs := voicesOf(c, by, charOf)
		known, here := "", false
		for _, x := range vs {
			if core.NormTitle(x.Name) == core.NormTitle(c.Name) {
				known, here = x.Lang, here || x.Lang == lang
			}
		}
		// an actor nobody lists (typed by hand, or spelled differently): the
		// cast of the original language stays as it is
		if known == "" && lang == orig && (c.Character != "" || len(vs) == 0) {
			v.List = append(v.List, c)
			continue
		}
		char := c.Character
		if char == "" {
			char = c.Name
		}
		added := false
		for _, x := range vs {
			if x.Lang != lang {
				continue
			}
			added = true
			if here && core.NormTitle(x.Name) == core.NormTitle(c.Name) {
				if c.ActorImage == "" {
					c.ActorImage = x.Image
				}
				v.List = append(v.List, c)
				continue
			}
			v.List = append(v.List, core.Person{Name: x.Name, Native: x.Native, First: x.First, Last: x.Last, Role: c.Role, Character: char, Image: c.Image, ActorImage: x.Image, URL: x.URL})
		}
		if !added && lang == orig { // the character is still in it
			v.List = append(v.List, core.Person{Name: char, Role: c.Role, Image: c.Image})
		}
	}
	return v
}

// voicesFor is an anime's or manga's voice actors in every language. The first
// time, AniList is asked in the background, once per title; the page waits a
// moment for it (longer when even the actors' photos are missing), and
// otherwise shows them when they are there (app.js). pending says it's still
// being asked.
func (s *Server) voicesFor(ctx context.Context, m *core.Media) (voices []core.Voice, pending bool) {
	if m == nil || m.Type != core.Anime && m.Type != core.Manga {
		return nil, false
	}
	voices, asked := s.Store.MediaVoices(m.ID)
	id := m.ExtID("anilist")
	if asked || id == "" || len(m.Cast) == 0 || meta.Offline() {
		return voices, false
	}
	if !meta.LookupOn(ctx, "voices") || !meta.On(ctx, "anilist") {
		return nil, false
	}
	if _, busy := s.voicesBusy.LoadOrStore(m.ID, true); busy {
		return nil, true
	}
	wait := 1200 * time.Millisecond
	if noActorPhotos(m.Cast) {
		wait = 4 * time.Second
	}
	type answer struct {
		voices []core.Voice
		cast   []core.Person
	}
	done := make(chan answer, 1)
	go func() { // #nosec G118 -- may outlive the request on purpose
		defer s.voicesBusy.Delete(m.ID)
		var a answer
		defer func() { done <- a }()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		src, err := s.Reg.Fetch(ctx, "anilist", id, m.Type)
		if err != nil || src == nil {
			return // asked again next time the page is opened
		}
		if err := s.Store.SetMediaVoices(m.ID, src.Voices); err != nil {
			debugf("voice actors: %v", err)
			return
		}
		a.voices = src.Voices
		if fresh, err := s.Store.GetMedia(m.ID); err == nil && noActorPhotos(fresh.Cast) {
			core.FillActorImages(fresh.Cast, src.Cast)
			if s.Store.SaveMedia(fresh) == nil {
				a.cast = fresh.Cast
				s.prefetchPeople(ctx, fresh) // keep the new photos for offline use
			}
		}
		s.resetPeople()
	}()
	select {
	case a := <-done:
		if a.cast != nil {
			m.Cast = a.cast
		}
		return a.voices, false
	case <-time.After(wait):
		return nil, true
	}
}

// noActorPhotos: does this cast have characters, and no photo of any actor?
func noActorPhotos(cast []core.Person) bool {
	chars := false
	for _, p := range cast {
		if p.ActorImage != "" {
			return false
		}
		chars = chars || p.Character != ""
	}
	return chars
}

// entryCast: GET /entry/{id}/cast?lang= — the cast section in one language.
func (s *Server) entryCast(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	voices, _ := s.voicesFor(r.Context(), e.Media)
	cv := castFor(e.Media, voices, r.URL.Query().Get("lang"))
	p := s.page(r, "", "", map[string]any{"E": e, "M": e.Media, "Cast": cv, "FavPeople": s.Store.FavPeopleKeys(u.ID), "SeenIn": s.seenInFor(u, e, cv.List)})
	var b bytes.Buffer
	if err := s.pages["entry"].ExecuteTemplate(&b, "castpanel", p); err != nil {
		core.Logf("Cast: %v", err)
		http.Error(w, "The cast couldn't be shown", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = b.WriteTo(w)
}
