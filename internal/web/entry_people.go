package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	"gotracker/internal/providers/anilist"
)

// ---------- everyone in a title: the first few on its page, the rest on request ----------

// peopleMore is the line under a list of people: how many more there are.
type peopleMore struct {
	URL     string // gives the next ones: &from=&n=
	What    string // "characters", "people", "staff"
	From    int    // how many are shown
	Left    int
	Pending bool // the whole list is being looked up
}

// Next is how many the button loads.
func (m peopleMore) Next() int { return min(10, m.Left) }

// staffView is the staff an entry shows.
type staffView struct {
	List []core.Person
	More peopleMore
}

// peopleSites are the sites that say who made a title, by the name a title's
// source has.
var peopleSites = map[string]string{"AniList": "anilist", "TMDB": "tmdb", "TVmaze": "tvmaze", "VNDB": "vndb"}

// peopleSite is where a title's cast and staff came from, with its id there.
func peopleSite(m *core.Media) (key, id string) {
	for _, f := range []string{"staff", "cast"} {
		if k := peopleSites[m.Sources[f].Provider]; k != "" && m.ExtID(k) != "" {
			return k, m.ExtID(k)
		}
	}
	return "", ""
}

// titlePeople is everyone in a title, with their voices in every language.
type titlePeople struct {
	Cast, Staff []core.Person
	Voices      []core.Voice
	Pending     bool // still being asked
}

// peopleFor is everyone in a title. The first time, the site its cast or staff
// came from is asked in the background, once per title (AniList for an anime's
// voice actors); the page waits a moment for it (longer when even the actors'
// photos are missing), and otherwise shows them when they are there (app.js).
func (s *Server) peopleFor(ctx context.Context, m *core.Media) titlePeople {
	if m == nil {
		return titlePeople{}
	}
	out, voicesAsked, listed := s.keptPeople(m)
	drawn := m.Type == core.Anime || m.Type == core.Manga
	al := m.ExtID("anilist")
	site, id := peopleSite(m)
	wantVoices := drawn && !voicesAsked && al != "" && len(m.Cast) > 0 && meta.LookupOn(ctx, "voices") && meta.On(ctx, "anilist")
	wantAll := !listed && site != "" && meta.LookupOn(ctx, "people") && meta.On(ctx, site)
	if meta.Offline() || !wantVoices && !wantAll {
		return out
	}
	if t, ok := s.peopleFailed.Load(m.ID); ok && time.Since(t.(time.Time)) < 5*time.Minute {
		return out // it didn't answer a moment ago
	}
	if _, busy := s.voicesBusy.LoadOrStore(m.ID, true); busy {
		out.Pending = true
		return out
	}
	wait := 1200 * time.Millisecond
	if wantVoices && noActorPhotos(m.Cast) {
		wait = 4 * time.Second
	}
	mediaType, done := m.Type, make(chan bool, 1)
	mediaID := m.ID
	go func() { // #nosec G118 -- may outlive the request on purpose
		defer func() { s.voicesBusy.Delete(mediaID); done <- true }()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
		defer cancel()
		var src *core.Media
		var err error
		switch {
		case wantAll && site == "anilist":
			src, err = anilist.People(ctx, id)
		case wantAll:
			src, err = s.Reg.Fetch(ctx, site, id, mediaType)
		}
		if err != nil {
			debugf("people of a title: %v", err) // asked again next time the page is opened
			s.peopleFailed.Store(mediaID, time.Now())
			src = nil
		}
		if src != nil {
			// (a site that lists no more than the title has: remembered, so it isn't asked again)
			if err := s.Store.SetMediaPeople(mediaID, src.AllCast, src.AllStaff); err != nil {
				debugf("people of a title: %v", err)
			}
		}
		if wantVoices && (src == nil || src.Voices == nil) {
			if src, err = s.Reg.Fetch(ctx, "anilist", al, mediaType); err != nil || src == nil {
				s.peopleFailed.Store(mediaID, time.Now())
				return
			}
		}
		// the voices of characters further down come with the whole list
		if src != nil && src.Voices != nil && meta.LookupOn(ctx, "voices") {
			if err := s.Store.SetMediaVoices(mediaID, src.Voices); err != nil {
				debugf("voice actors: %v", err)
				return
			}
			cast := src.Cast
			if cast == nil {
				cast = src.AllCast
			}
			if fresh, err := s.Store.GetMedia(mediaID); err == nil && noActorPhotos(fresh.Cast) {
				core.FillActorImages(fresh.Cast, cast)
				if s.Store.SaveMedia(fresh) == nil {
					s.prefetchPeople(ctx, fresh) // keep the new photos for offline use
				}
			}
			s.resetPeople()
		}
	}()
	select {
	case <-done:
		if fresh, err := s.Store.GetMedia(m.ID); err == nil {
			m.Cast = fresh.Cast
		}
		out, _, _ = s.keptPeople(m)
	case <-time.After(wait):
		out.Pending = true
	}
	return out
}

// keptPeople is what is known about a title's people without asking anyone.
func (s *Server) keptPeople(m *core.Media) (p titlePeople, voicesAsked, listed bool) {
	if m.Type == core.Anime || m.Type == core.Manga {
		p.Voices, voicesAsked = s.Store.MediaVoices(m.ID)
	}
	all, at, ok := s.Store.MediaPeople(m.ID)
	// a title still running gets new people now and then
	listed = ok && !at.IsZero() && (m.NextAirAt == "" || time.Since(at) < 30*24*time.Hour)
	p.Cast = withMore(m.Cast, all.Cast, func(c core.Person) string { return core.CharKey(c.Character) + "|" + core.NormTitle(c.Name) })
	p.Staff = m.Staff
	if m.Extra["staff_label"] == "" { // (an album's "staff" is its tracks)
		p.Staff = withMore(m.Staff, all.Staff, func(c core.Person) string { return core.NormTitle(c.Name) + "|" + core.NormTitle(c.Role) })
	}
	return p, voicesAsked, listed
}

// withMore puts the people only the whole list has after the title's own.
func withMore(own, all []core.Person, key func(core.Person) string) []core.Person {
	if len(all) == 0 {
		return own
	}
	seen := make(map[string]bool, len(own))
	out := make([]core.Person, 0, len(own)+len(all))
	for _, p := range own {
		seen[key(p)] = true
		out = append(out, p)
	}
	for _, p := range all {
		if k := key(p); !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// pagePart cuts one part out of a list of people.
func pagePart(l []core.Person, from, n int) ([]core.Person, int) {
	from = clampInt(from, 0, len(l))
	end := from + clampInt(n, 0, len(l)-from)
	return l[from:end], len(l) - end
}

// peoplePart reads which part of a list is asked for: from and n, or the start.
func peoplePart(r *http.Request, first int) (from, n int) {
	q := r.URL.Query()
	if q.Get("n") == "" {
		return 0, first
	}
	from, _ = strconv.Atoi(q.Get("from"))
	n, _ = strconv.Atoi(q.Get("n"))
	return max(0, from), clampInt(n, 1, core.MaxPeople)
}

func castViewFor(u *core.User, e *core.Entry, p titlePeople, lang string, from, n int) castView {
	m := *e.Media
	m.Cast = p.Cast
	cv := castFor(&m, p.Voices, lang)
	what := "people"
	if m.Type == core.Anime || m.Type == core.Manga || m.Type == core.VN {
		what = "characters"
	}
	cv.Pending = p.Pending
	cv.More = peopleMore{URL: "/entry/" + strconv.FormatInt(e.ID, 10) + "/cast", What: what, Pending: p.Pending}
	cv.List, cv.More.Left = pagePart(cv.List, from, n)
	cv.More.From = from + len(cv.List)
	return cv
}

func staffViewFor(e *core.Entry, p titlePeople, from, n int) staffView {
	v := staffView{More: peopleMore{URL: "/entry/" + strconv.FormatInt(e.ID, 10) + "/staff", What: "staff", Pending: p.Pending}}
	if e.Media.Extra["staff_label"] != "" {
		n = len(p.Staff)
	}
	v.List, v.More.Left = pagePart(p.Staff, from, n)
	v.More.From = from + len(v.List)
	return v
}

// entryCast: GET /entry/{id}/cast?lang= — the cast section in one language;
// with from= and n=, only those people and the line under them.
func (s *Server) entryCast(w http.ResponseWriter, r *http.Request) { s.entryPeople(w, r, "cast") }

// entryStaff: GET /entry/{id}/staff — the same for the staff.
func (s *Server) entryStaff(w http.ResponseWriter, r *http.Request) { s.entryPeople(w, r, "staff") }

func (s *Server) entryPeople(w http.ResponseWriter, r *http.Request, part string) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	all := s.peopleFor(r.Context(), e.Media)
	data := map[string]any{"E": e, "M": e.Media, "FavPeople": s.Store.FavPeopleKeys(u.ID)}
	if part == "cast" {
		from, n := peoplePart(r, u.Settings.CastFirst())
		cv := castViewFor(u, e, all, r.URL.Query().Get("lang"), from, n)
		data["Cast"], data["SeenIn"] = cv, s.seenInFor(u, e, cv.List, nil)
	} else {
		from, n := peoplePart(r, u.Settings.StaffFirst())
		sv := staffViewFor(e, all, from, n)
		data["Staff"], data["SeenIn"] = sv, s.seenInFor(u, e, nil, sv.List)
	}
	name := part + "panel"
	if r.URL.Query().Get("n") != "" {
		name = part + "cells"
	}
	var b bytes.Buffer
	if err := s.tmpl(s.langOf(r), "entry").ExecuteTemplate(&b, name, s.page(r, "", "", data)); err != nil {
		core.Logf("People of a title: %v", err)
		http.Error(w, "The list couldn't be shown", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if all.Pending {
		w.WriteHeader(http.StatusAccepted) // more to come: app.js asks again
	}
	_, _ = b.WriteTo(w)
}

// ---------- theme songs: asked once, then kept ----------

// themesFor returns a title's kept theme songs, or asks for them. They are
// asked for again after a Refresh, once a week while it is airing, and once a
// month when the site had none.
func (s *Server) themesFor(m *core.Media, ask func() (map[string]any, error)) (any, error) {
	data, at, ok := s.Store.MediaLookup(m.ID, core.LookupThemes)
	keep := time.Duration(1<<63 - 1)
	switch {
	case m.NextAirAt != "":
		keep = 7 * 24 * time.Hour
	case data == "{}":
		keep = 30 * 24 * time.Hour
	}
	if ok && (meta.Offline() || !at.IsZero() && time.Since(at) < keep) {
		return json.RawMessage(data), nil
	}
	v, err := ask()
	if err != nil {
		if ok { // the ones kept are better than none
			return json.RawMessage(data), nil
		}
		return nil, err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if err := s.Store.SetMediaLookup(m.ID, core.LookupThemes, string(b)); err != nil {
		debugf("theme songs: %v", err)
	}
	return v, nil
}
