package web

import (
	"net/http"
	"sort"
	"sync"
	"time"

	"gotracker/internal/meta"
)

// activityJSON: GET /activity.json — what GoTracker is doing right now
// (fetching metadata and pictures, backing up, checking the database…), your
// running tasks, and how many possible duplicates you have, for the
// activity window in the top bar.
func (s *Server) activityJSON(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	kinds, hosts, _ := meta.ActivityNow()
	sort.Strings(hosts)
	if len(hosts) > 6 {
		hosts = hosts[:6]
	}
	type job struct {
		ID, Name, Current string
		Done, Total       int
	}
	lang := s.langOf(r)
	var jobs []job
	for _, j := range s.Jobs.List(u.ID) {
		if j.Status == "running" {
			jobs = append(jobs, job{j.ID, trValue(lang, j.Name), TMessage(lang, j.Current), j.Done, j.Total})
		}
	}
	busy := len(jobs)
	for _, n := range kinds {
		busy += n
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"busy": busy, "kinds": kinds, "metadata": kinds["metadata"], "pictures": kinds["pictures"],
		"sites": hosts, "jobs": jobs, "duplicates": s.dupCount(u.ID)})
}

// Possible duplicates per user, counted in the background at most every few
// minutes (it reads the whole library), for the sidebar badge and the
// activity window.
var (
	dupMu    sync.Mutex
	dupCache = map[int64]dupCount{}
)

type dupCount struct {
	n       int
	at      time.Time
	running bool
}

func (s *Server) dupCount(uid int64) int {
	dupMu.Lock()
	defer dupMu.Unlock()
	c := dupCache[uid]
	if !c.running && time.Since(c.at) > 3*time.Minute {
		c.running = true
		dupCache[uid] = c
		go func() {
			defer func() { _ = recover() }()
			n := 0
			for _, g := range s.Store.FindDuplicates(uid) {
				n += len(g.Entries) - 1
			}
			dupMu.Lock()
			dupCache[uid] = dupCount{n: n, at: time.Now()}
			dupMu.Unlock()
		}()
	}
	return c.n
}

// forgetDupCount makes the next look count again (after merging or ignoring).
func forgetDupCount(uid int64) {
	dupMu.Lock()
	delete(dupCache, uid)
	dupMu.Unlock()
}
