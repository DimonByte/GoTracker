package web

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	"gotracker/internal/providers/anilist"
	"gotracker/internal/providers/openlibrary"
)

// The release radar: follow a studio, an author, a director (any person in a
// title's staff or cast) and hear when they have something new. Every 12
// hours each follow is looked up on AniList (anime and manga studios and
// staff) and Open Library (authors); titles that are announced, airing or
// came out in the last few months are kept and shown on the Release radar
// page, with a notification.

const radarEvery = 12 * time.Hour

// radarRecent says whether a release date is "new": upcoming, or in the last 120 days.
func radarRecent(release string) bool {
	if release == "" {
		return false
	}
	if len(release) == 4 {
		y, _ := strconv.Atoi(release)
		return y >= time.Now().Year()
	}
	t, err := time.Parse("2006-01-02", release)
	return err == nil && time.Since(t) < 120*24*time.Hour
}

// radarSites says which of the two sites the radar asks may be asked now.
func radarSites(ctx context.Context) (aniList, openLibrary bool) {
	on := meta.LookupOn(ctx, "radar")
	return on && meta.On(ctx, "anilist"), on && meta.On(ctx, "openlibrary")
}

// radarCheck looks one follow up; it returns how many new titles were found.
func (s *Server) radarCheck(ctx context.Context, f core.Follow, adult bool) int {
	n := 0
	keep := func(h core.FollowHit) {
		h.FollowID = f.ID
		if s.Store.AddFollowHit(h) {
			n++
		}
	}
	al, ol := radarSites(ctx)
	if !al && (!ol || f.Kind != "person") {
		return 0 // nothing may be asked: looked up once a site is on
	}
	var works []anilist.Work
	var err error
	switch {
	case !al:
	case f.Kind == "studio":
		works, err = anilist.StudioWorks(ctx, f.Name)
	default:
		works, err = anilist.StaffWorks(ctx, f.Name)
	}
	if err != nil {
		log.Printf("release radar: %s %q: %v", f.Kind, f.Name, err)
	}
	for _, w := range works {
		if w.IsAdult && !adult {
			continue
		}
		if w.Status != "NOT_YET_RELEASED" && w.Status != "RELEASING" && !radarRecent(w.Release) {
			continue
		}
		t := core.Anime
		if w.Type == "MANGA" {
			t = core.Manga
		}
		keep(core.FollowHit{Provider: "anilist", ExtID: w.ID, Title: w.Title, Type: t, Cover: w.Cover, Release: w.Release, URL: w.URL})
	}
	if f.Kind == "person" && ol {
		books, err := openlibrary.AuthorWorks(ctx, f.Name)
		if err != nil {
			log.Printf("release radar: author %q: %v", f.Name, err)
		}
		for _, b := range books {
			if b.Year < time.Now().Year()-1 {
				continue
			}
			keep(core.FollowHit{Provider: "openlibrary", ExtID: b.Key, Title: b.Title, Type: core.Book, Cover: b.Cover, Release: strconv.Itoa(b.Year), URL: "https://openlibrary.org" + b.Key})
		}
	}
	s.Store.FollowChecked(f.ID)
	return n
}

// radarPass checks the follows that are due (from the scheduler).
func (s *Server) radarPass(ctx context.Context) {
	if meta.Offline() {
		return
	}
	for uid, fs := range s.Store.AllFollows() {
		u, err := s.Store.GetUser(uid)
		if err != nil {
			continue
		}
		found := 0
		var who []string
		for _, f := range fs {
			if t, err := time.Parse(time.RFC3339, f.Checked); err == nil && time.Since(t) < radarEvery {
				continue
			}
			c, cancel := context.WithTimeout(userCtx(ctx, u), 40*time.Second) // their own choice of sites
			n := s.radarCheck(c, f, u.Settings.ShowAdult)
			cancel()
			if n > 0 && f.Checked != "" { // the first look only fills the page, without a notification
				found += n
				who = append(who, f.Name)
			}
		}
		if found > 0 {
			s.notify(uid, core.Notification{Kind: "radar", Title: strconv.Itoa(found) + " new on your release radar", Body: "From " + strings.Join(who, ", "), Link: "/radar"}, "")
		}
	}
}

func (s *Server) radarPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	hits := s.Store.FollowHits(u.ID, 300)
	hits = slices.DeleteFunc(hits, func(h core.FollowHit) bool {
		m, err := s.Store.FindMediaByExternal(h.Provider, h.ExtID)
		return err == nil && u.Limits.Hides(m)
	})
	for i := range hits {
		if m, err := s.Store.FindMediaByExternal(hits[i].Provider, hits[i].ExtID); err == nil {
			if e, err := s.entryOf(u, m.ID); err == nil {
				hits[i].InLib = e.ID
			}
		}
	}
	al, ol := radarSites(r.Context())
	p := s.page(r, "Release radar", "radar", map[string]any{"AniListOff": !al, "BooksOff": !ol, "Follows": s.Store.Follows(u.ID), "Hits": hits})
	s.render(w, "radar", p)
	s.Store.MarkFollowHitsSeen(u.ID) // seen now (the "new" marks show this once)
}

// followPost: POST /follow — kind (studio, person), name, on (1 / 0), back.
func (s *Server) followPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	kind, name := r.FormValue("kind"), strings.TrimSpace(r.FormValue("name"))
	back := localBack(r.FormValue("back"), "/radar")
	if (kind != "studio" && kind != "person") || name == "" || len(name) > 200 {
		redirectMsg(w, r, back, "", "Follow a studio or a person by name")
		return
	}
	on := r.FormValue("on") != "0"
	if err := s.Store.SetFollow(u.ID, kind, name, on); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	if !on {
		redirectMsg(w, r, back, "Stopped following "+name, "")
		return
	}
	// look it up now, in the background, so the radar isn't empty until the next pass
	go func() {
		for _, f := range s.Store.Follows(u.ID) {
			if f.Kind == kind && strings.EqualFold(f.Name, name) && f.Checked == "" && !meta.Offline() {
				c, cancel := context.WithTimeout(userCtx(context.Background(), u), 40*time.Second)
				s.radarCheck(c, f, u.Settings.ShowAdult)
				cancel()
			}
		}
	}()
	redirectMsg(w, r, back, "Following "+name+": new titles show on the Release radar", "")
}
