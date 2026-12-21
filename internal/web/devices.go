package web

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Signed-in devices (Settings → Account → Signed-in devices).

// seenSessions keeps when each session was last written as used, so a page
// full of requests writes it at most every two minutes.
var seenSessions sync.Map // token → time.Time

func (s *Server) sessionUsed(tok string, r *http.Request) {
	now := time.Now()
	if t, ok := seenSessions.Load(tok); ok && now.Sub(t.(time.Time)) < 2*time.Minute {
		return
	}
	seenSessions.Store(tok, now)
	s.Store.SessionSeen(tok, clientIP(r))
}

// endSession: POST /settings/sessions/end — sign out one device (id), or
// every other one (all=1).
func (s *Server) endSession(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	tok := s.sessionToken(r)
	back := "/settings#devices"
	if r.FormValue("all") == "1" {
		n := s.Store.EndOtherSessions(u.ID, tok)
		s.sessions.clear()
		forgetSeen()
		redirectMsg(w, r, back, fmt.Sprintf("%d %s signed out", n, plural(int(n), "other device was", "other devices were")), "")
		return
	}
	id := r.FormValue("id")
	if id == core.SessionID(tok) {
		redirectMsg(w, r, back, "", "That's this device — use Sign out in the menu instead.")
		return
	}
	if !s.Store.EndSession(u.ID, id) {
		redirectMsg(w, r, back, "", "That device was already signed out.")
		return
	}
	s.sessions.clear()
	forgetSeen()
	redirectMsg(w, r, back, "Signed out", "")
}

func forgetSeen() { seenSessions.Range(func(k, _ any) bool { seenSessions.Delete(k); return true }) }
