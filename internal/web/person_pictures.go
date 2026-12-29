package web

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	"gotracker/internal/providers/anilist"
	"gotracker/internal/providers/tmdb"
)

// Pictures of people: a title's details bring them along, but not every site
// has them and not for everyone. When somebody without one is on the screen,
// the page asks for it (app.js) and it is looked up by name, once, in the
// background: characters and voice actors on AniList, actors and film crew on
// TMDB. Whoever nobody has a picture of is asked about again after a month.

const (
	facesAgain  = 30 * 24 * time.Hour
	facesRetry  = 5 * time.Minute // after a site didn't answer
	facesAtOnce = 60              // how many one page may ask for
)

type faceWant struct {
	key string
	ask anilist.FaceAsk
	// which sites know the titles they are in
	drawn, filmed bool
}

type faceJob struct {
	want []faceWant
	ctx  context.Context // the user's provider choices and keys
}

type faceBook struct {
	mu      sync.Mutex
	once    sync.Once
	known   map[string]core.PersonPicture
	pending map[string]bool
	failed  map[string]time.Time
	ch      chan faceJob
}

func (s *Server) facesReady() {
	s.faces.once.Do(func() {
		s.faces.known = s.Store.PersonPictures()
		s.faces.pending, s.faces.failed = map[string]bool{}, map[string]time.Time{}
		s.faces.ch = make(chan faceJob, 200)
		go func() {
			for j := range s.faces.ch {
				s.findFaces(j)
			}
		}()
	})
}

// facePictures puts the pictures found by name where a list of people has none.
func (s *Server) facePictures(x *peopleIndex) {
	s.facesReady()
	s.faces.mu.Lock()
	defer s.faces.mu.Unlock()
	for _, p := range x.by {
		if p.Image != "" {
			continue
		}
		for _, k := range faceKeys(p) {
			if u := s.faces.known[k].URL; u != "" {
				p.Image = u
				break
			}
		}
	}
	for _, p := range x.by {
		for i := range p.Titles {
			for j := range p.Titles[i].Parts {
				o := &p.Titles[i].Parts[j]
				if o.Image != "" || o.Name == "" {
					continue
				}
				if q := x.by[otherKind(p.Kind)+"|"+strings.ToLower(strings.TrimSpace(o.Name))]; q != nil {
					o.Image = q.Image
				}
			}
		}
	}
}

// faceKeys are the names somebody's picture may be kept under: a character's
// belongs to a title, and another account may have others of theirs.
func faceKeys(p *personAgg) []string {
	if p.Kind != "character" {
		return []string{core.PersonPictureKey(p.Kind, p.Name, 0)}
	}
	var out []string
	for _, t := range p.Titles {
		out = append(out, core.PersonPictureKey(p.Kind, p.Name, t.MediaID))
	}
	return out
}

// wantOf says who to ask about somebody, from the titles they are in. Titles
// made up by hand (a home video) have no id anywhere: nobody is asked.
func (s *Server) wantOf(p *personAgg) (faceWant, bool) {
	w := faceWant{ask: anilist.FaceAsk{Name: p.Name, Native: p.Native, Character: p.Kind == "character"}}
	for _, t := range p.Titles[:min(len(p.Titles), 8)] {
		m, err := s.Store.GetMedia(t.MediaID)
		if err != nil || m == nil || len(m.IDs) == 0 {
			continue
		}
		switch t.Type {
		case core.Anime, core.Manga:
			w.drawn = true
		case core.VN:
			w.drawn = w.drawn || p.Kind != "character"
		case core.Movie, core.TV:
			w.filmed = w.filmed || p.Kind != "character"
		default:
			continue
		}
		if w.key == "" {
			w.key = core.PersonPictureKey(p.Kind, p.Name, t.MediaID)
		}
		if id := m.ExtID("anilist"); id != "" {
			w.ask.IDs = append(w.ask.IDs, id)
		}
		w.ask.Titles = append(append(w.ask.Titles, m.Title, m.OriginalTitle), m.AltTitles...)
	}
	return w, w.drawn || w.filmed
}

// peoplePicturesJSON: GET /people/pictures?p=person|Name&p=character|Name — the
// pictures of people on the page that had none. The ones never looked for are
// queued, and "wait" says it is worth asking again in a moment. Only people in
// the account's own titles are looked up.
func (s *Server) peoplePicturesJSON(w http.ResponseWriter, r *http.Request) {
	u, ctx := s.currentUser(r), r.Context()
	x := s.peopleOf(u)
	s.facesReady()
	may := !meta.Offline() && !incognito(r) && meta.LookupOn(ctx, "faces")
	ani, tm := may && meta.On(ctx, "anilist"), may && meta.On(ctx, "tmdb")
	hidden := s.peopleHidden(u)
	pics, wait := map[string]string{}, false
	var jobs []faceWant
	asked := r.URL.Query()["p"]
	for _, q := range asked[:min(len(asked), facesAtOnce)] {
		kind, name, _ := strings.Cut(q, "|")
		p := x.find(kind, name, "", 0)
		if p == nil || hidden[p.Key()] {
			continue
		}
		if p.Image != "" {
			pics[q] = cacheImageURL(p.Image)
			continue
		}
		var got string
		var busy, done bool
		s.faces.mu.Lock()
		for _, k := range faceKeys(p) {
			l, ok := s.faces.known[k]
			if l.URL != "" {
				got = l.URL
				break
			}
			at, _ := time.Parse(time.RFC3339, l.CheckedAt)
			busy = busy || s.faces.pending[k]
			done = done || ok && time.Since(at) < facesAgain || time.Since(s.faces.failed[k]) < facesRetry
		}
		s.faces.mu.Unlock()
		switch {
		case got != "":
			pics[q] = cacheImageURL(got)
		case busy:
			wait = true
		case done || !ani && !tm:
		default:
			if fw, ok := s.wantOf(p); ok {
				fw.drawn, fw.filmed = fw.drawn && ani, fw.filmed && tm
				if fw.drawn || fw.filmed {
					jobs = append(jobs, fw)
				}
			}
		}
	}
	for len(jobs) > 0 {
		n := min(len(jobs), anilist.FacesPerAsk)
		if s.queueFaces(faceJob{jobs[:n:n], context.WithoutCancel(ctx)}) {
			wait = true
		}
		jobs = jobs[n:]
	}
	writeJSON(w, http.StatusOK, map[string]any{"pics": pics, "wait": wait})
}

func (s *Server) queueFaces(j faceJob) bool {
	s.faces.mu.Lock()
	defer s.faces.mu.Unlock()
	select {
	case s.faces.ch <- j:
		for _, w := range j.want {
			s.faces.pending[w.key] = true
		}
		return true
	default: // plenty waiting already; the page asks again
		return false
	}
}

// findFaces looks up a handful of people and keeps what was found.
func (s *Server) findFaces(j faceJob) {
	ctx, cancel := context.WithTimeout(j.ctx, 40*time.Second)
	defer cancel()
	found := make([]core.PersonPicture, len(j.want))
	failed := make([]bool, len(j.want))
	var drawn []int
	var asks []anilist.FaceAsk
	for i, w := range j.want {
		if w.drawn {
			drawn, asks = append(drawn, i), append(asks, w.ask)
		}
	}
	if len(asks) > 0 {
		pics, err := anilist.Faces(ctx, asks)
		if err != nil {
			debugf("pictures of people: %v", err)
		}
		for n, i := range drawn {
			if failed[i] = err != nil; err == nil && pics[n] != "" {
				found[i] = core.PersonPicture{URL: pics[n], Source: "AniList"}
			}
		}
	}
	for i, w := range j.want {
		if !w.filmed || found[i].URL != "" {
			continue
		}
		u, err := tmdb.Face(ctx, w.ask.Name, w.ask.Titles)
		if err != nil {
			debugf("a person's picture: %v", err)
			failed[i] = true
		} else if u != "" {
			found[i] = core.PersonPicture{URL: u, Source: "TMDB"}
		}
	}
	news := false
	for i, w := range j.want {
		p := found[i]
		p.CheckedAt = core.Now()
		keep := p.URL != "" || !failed[i]
		if keep {
			if err := s.Store.SetPersonPicture(w.key, p); err != nil {
				log.Printf("a person's picture: %v", err)
				keep = false
			}
		}
		s.faces.mu.Lock()
		delete(s.faces.pending, w.key)
		if keep {
			s.faces.known[w.key] = p
			news = news || p.URL != ""
		} else {
			s.faces.failed[w.key] = time.Now()
		}
		s.faces.mu.Unlock()
	}
	if news {
		s.resetPeople()
	}
}
