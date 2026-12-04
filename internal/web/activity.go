package web

import (
	"net/http"
	"sort"

	"gotracker/internal/meta"
)

// activityJSON: GET /activity.json — what GoTracker is fetching from the
// internet right now (metadata, pictures) and your running tasks, for the
// spinning icon in the top bar.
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
	var jobs []job
	for _, j := range s.Jobs.List(u.ID) {
		if j.Status == "running" {
			jobs = append(jobs, job{j.ID, j.Name, j.Current, j.Done, j.Total})
		}
	}
	busy := len(jobs)
	for _, n := range kinds {
		busy += n
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"busy": busy, "metadata": kinds["metadata"], "pictures": kinds["pictures"], "sites": hosts, "jobs": jobs})
}
