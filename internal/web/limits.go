package web

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"gotracker/internal/core"
)

// Limits on accounts (Admin → Accounts → Limits): an age limit and features
// turned off. The age limit is part of every query (core.AgeOK); features are
// refused here, by route, so a hidden button isn't the only thing in the way.

// limitRoutes says which feature each route belongs to. Routes that do more
// than one thing check for themselves (entriesBulk, entryExtraSources).
var limitRoutes = map[string]string{
	"GET /play/{id}": core.FeatPlay, "GET /playnow": core.FeatPlay, "GET /playnow/{id}": core.FeatPlay,
	"GET /tv/play/{id}": core.FeatPlay, "GET /tv/playnow": core.FeatPlay,
	"GET /media/{id}/{n}/hls/{q}/{file}": core.FeatPlay, "POST /cast/play": core.FeatPlay, "GET /cast/devices": core.FeatPlay,
	"GET /media/{id}/{n}": core.FeatPlay, "GET /media/{id}/{n}/sub/{k}": core.FeatPlay, "GET /media/{id}/{n}/audio": core.FeatPlay,
	"GET /media/{id}/{n}/audio/{k}": core.FeatPlay, "GET /media/{id}/{n}/zip/{path...}": core.FeatPlay,
	"GET /media/{id}/{n}/search": core.FeatPlay, "GET /media/{id}/{n}/strips": core.FeatPlay, "GET /media/{id}/{n}/strips/{i}": core.FeatPlay,
	"GET /media/{id}/{n}/book": core.FeatPlay, "POST /media/{id}/{n}/book": core.FeatPlay, "POST /media/{id}/{n}/book/marks": core.FeatPlay,
	"GET /music": core.FeatPlay, "GET /music/album/{id}": core.FeatPlay, "GET /music/songs": core.FeatPlay,
	"GET /disc": core.FeatPlay, "POST /disc/play": core.FeatPlay, "POST /book/send": core.FeatPlay,

	"GET /entry/{id}/launch": core.FeatGames, "POST /entry/{id}/open": core.FeatGames,

	"GET /entry/{id}/trailer.json": core.FeatTrailer, "POST /entry/{id}/trailer": core.FeatTrailer, "POST /settings/trailers": core.FeatTrailer,

	"GET /party": core.FeatParty, "GET /party/{code}": core.FeatParty, "POST /party": core.FeatParty, "POST /party/{code}/state": core.FeatParty, "POST /party/{code}/wait": core.FeatParty,
	"POST /party/{code}/file": core.FeatParty, "GET /party/{code}/events": core.FeatParty, "GET /party/{code}/media": core.FeatParty,

	"POST /entry/{id}/comments": core.FeatComment, "POST /comments/{cid}/reply": core.FeatComment,

	"GET /compare": core.FeatShare, "POST /compare/allow": core.FeatShare, "POST /compare/file": core.FeatShare, "POST /lists/{id}/public": core.FeatShare,
	"GET /shared/lists/{id}": core.FeatShare, "POST /shared/lists/{id}/add": core.FeatShare,

	"GET /search/results": core.FeatOnline, "GET /preview": core.FeatOnline,
	"GET /seasonal": core.FeatOnline, "GET /radar": core.FeatOnline, "POST /follow": core.FeatOnline, "GET /scan": core.FeatOnline,
	"GET /manual/lookup": core.FeatOnline, "GET /manual/fetch": core.FeatOnline, "GET /entry/{id}/enrich": core.FeatOnline,
	"POST /entry/{id}/enrich": core.FeatOnline, "GET /entry/{id}/enrich/results": core.FeatOnline, "GET /api/v1/search": core.FeatOnline,

	"POST /add": core.FeatAdd, "GET /manual": core.FeatAdd, "POST /manual": core.FeatAdd, "POST /scan": core.FeatAdd, "POST /local/add": core.FeatAdd,
	"POST /import/games/add": core.FeatAdd, "POST /entry/{id}/duplicate": core.FeatAdd, "POST /disc/new": core.FeatAdd, "POST /api/v1/entries": core.FeatAdd,

	"GET /entry/{id}/edit": core.FeatEdit, "POST /entry/{id}/edit": core.FeatEdit, "POST /people/edit": core.FeatEdit, "POST /people/hide": core.FeatEdit,
	"POST /library/clear-metadata": core.FeatEdit, "POST /entry/{id}/move": core.FeatEdit,

	"POST /entry/{id}/delete": core.FeatDelete, "POST /entry/{id}/purge": core.FeatDelete, "POST /settings/delete-library": core.FeatDelete,
	"POST /duplicates": core.FeatDelete, "DELETE /api/v1/entries/{id}": core.FeatDelete,

	"POST /import/file": core.FeatImport, "POST /import/online": core.FeatImport, "GET /import/games": core.FeatImport, "POST /import/games": core.FeatImport,
	"POST /sync": core.FeatImport, "POST /sync/{provider}/run": core.FeatImport, "GET /sync/{provider}/connect": core.FeatImport,
	"POST /sync/{provider}/connect/poll": core.FeatImport, "POST /data/autosync": core.FeatImport, "POST /data/plex/pin": core.FeatImport,
	"GET /oauth/anilist/start": core.FeatImport, "GET /oauth/anilist/callback": core.FeatImport,

	"POST /settings/tokens": core.FeatApps, "POST /settings/reader-key": core.FeatApps, "POST /api/v1/scrobble": core.FeatApps,
}

// limited wraps a route's handler with the check for its feature, if it has one.
func (s *Server) limited(pattern string, h http.HandlerFunc) http.HandlerFunc {
	feat := limitRoutes[pattern]
	if feat == "" {
		return h
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.currentUser(r).Can(feat) {
			s.refuse(w, r, feat)
			return
		}
		h(w, r)
	}
}

func offText(feat string) string {
	for _, f := range core.Features {
		if f.Key == feat {
			return uiText("An admin has set this account so it can't " + f.Off)
		}
	}
	return uiText("An admin has turned this off for your account")
}

// refuse says what is turned off: as a page for someone looking at one, as
// JSON for a script.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, feat string) {
	msg := offText(feat)
	if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		s.render(w, "limits", s.page(r, "Turned off for your account", "", map[string]any{"Refused": msg, "Hidden": s.hiddenFor(r)}))
		return
	}
	if r.Header.Get("Accept") == "application/json" || r.Method == http.MethodGet || strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": msg})
		return
	}
	redirectMsg(w, r, localBack(r.Referer(), "/"), "", msg)
}

func (s *Server) hiddenFor(r *http.Request) int {
	if u := s.currentUser(r); u.Limits.MaxAge >= 0 {
		return s.Store.HiddenByAge(u.ID)
	}
	return 0
}

// limitsPage: GET /limits — what an admin has limited, and what is kept about it.
func (s *Server) limitsPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "limits", s.page(r, "Limits on your account", "", map[string]any{"Hidden": s.hiddenFor(r)}))
}

// limitsSeen: POST /limits — the account has read the notice.
func (s *Server) limitsSeen(w http.ResponseWriter, r *http.Request) {
	_ = s.Store.SeenLimits(s.currentUser(r).ID)
	redirect(w, r, localBack(r.FormValue("back"), "/"))
}

var errTooOld = errors.New("this title is above the age limit an admin has set for your account")

// entryOf is the account's entry for a title, or nothing when they have none
// or their age limit hides it.
func (s *Server) entryOf(u *core.User, mediaID int64) (*core.Entry, error) {
	e, err := s.Store.GetEntryByMedia(u.ID, mediaID)
	if err != nil {
		return nil, err
	}
	if u.Limits.Hides(e.Media) {
		return nil, core.ErrNotFound
	}
	return e, nil
}

// limitsFromForm reads the admin's form: age, unrated, off (each ticked
// feature is one the account may use) and a note.
func limitsFromForm(r *http.Request) (core.Limits, error) {
	l := core.Limits{MaxAge: -1, Note: strings.TrimSpace(r.FormValue("limit_note"))}
	if len(l.Note) > 500 {
		return l, errors.New("the message is too long (500 characters at most)")
	}
	if v := r.FormValue("max_age"); v != "" {
		n := formInt(r, "max_age")
		if !slices.Contains(core.AgeSteps, n) {
			return l, errors.New("choose one of the age limits")
		}
		l.MaxAge, l.HideUnrated = n, r.FormValue("hide_unrated") == "on"
	}
	for _, f := range core.Features {
		if !slices.Contains(r.Form["can"], f.Key) {
			if l.Off == nil {
				l.Off = map[string]bool{}
			}
			l.Off[f.Key] = true
		}
	}
	return l, nil
}

// limitText is one line about an account's limits, for the list of accounts.
func limitText(l core.Limits) string {
	var out []string
	if l.MaxAge >= 0 {
		out = append(out, fmt.Sprintf("Titles up to %d", l.MaxAge))
	}
	if n := len(l.Off); n > 0 {
		out = append(out, fmt.Sprintf("%d %s off", n, plural(n, "feature", "features")))
	}
	return strings.Join(out, ", ")
}

// setLimits saves them for an account (never an admin's) and tells the history.
func (s *Server) setLimits(me *core.User, u *core.User, r *http.Request) (string, error) {
	if u.IsAdmin {
		return "", errors.New("admins can't be limited: take away their admin rights first")
	}
	l, err := limitsFromForm(r)
	if err != nil {
		return "", err
	}
	if l.Any() && r.FormValue("told") != "on" {
		return "", errors.New("tick the box about telling the person before setting limits")
	}
	if err := s.Store.SetLimits(u.ID, l); err != nil {
		return "", err
	}
	s.bumpRev(u.ID)
	s.Store.LogHistory(core.HistoryEvent{UserID: me.ID, Action: "settings", Source: "admin", Detail: "limits for " + u.Username + ": " + cond(l.Any(), limitText(l), "none")})
	if !l.Any() {
		return u.Username + " has no limits", nil
	}
	return "Limits saved. " + u.Username + " is told about them on their next page", nil
}

// sentence is an error's text as a sentence of its own.
func sentence(err error) string {
	t := err.Error()
	return strings.ToUpper(t[:1]) + t[1:]
}

// ageLimited reports whether the account behind a request has an age limit.
func ageLimited(r *http.Request) bool {
	u, ok := r.Context().Value(userKey).(*core.User)
	return ok && u != nil && u.Limits.MaxAge >= 0
}

func cond(b bool, yes, no string) string {
	if b {
		return yes
	}
	return no
}
