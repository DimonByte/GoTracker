package web

import (
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"gotracker/internal/core"
)

// Has anything of yours changed since a page was made? A page the browser kept
// for its Back button asks when it is shown again, and is loaded anew only
// then. The number goes up with everything you save and with every change to
// an entry made in the background; it starts from the clock, so one from
// before a restart never matches.

var revStart = time.Now().UnixMilli()

func (s *Server) bumpRev(userID int64) {
	n, _ := s.revs.LoadOrStore(userID, new(atomic.Int64))
	n.(*atomic.Int64).Add(1)
}

func (s *Server) revOf(u *core.User) string {
	if u == nil {
		return ""
	}
	var n int64
	if v, ok := s.revs.Load(u.ID); ok {
		n = v.(*atomic.Int64).Load()
	}
	return strconv.FormatInt(revStart, 36) + "-" + strconv.FormatInt(u.ID, 36) + "-" + strconv.FormatInt(n, 36)
}

// revJSON: GET /rev
func (s *Server) revJSON(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"rev": s.revOf(s.currentUser(r))})
}
