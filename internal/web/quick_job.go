package web

import (
	"context"
	"net/http"
	"time"

	"gotracker/internal/core"
)

// quickWait is how long a page waits for a job before showing its progress.
const quickWait = 1500 * time.Millisecond

// jobSoon waits a moment for a job, so one that takes no time answers at once
// and only a long one sends you to its progress page.
func jobSoon(ctx context.Context, j *core.Job, wait time.Duration) bool {
	end := time.Now().Add(wait)
	for {
		if j.Snapshot().Status != "running" {
			return true
		}
		if ctx.Err() != nil || time.Now().After(end) {
			return false
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// runQuick runs work that is usually short but grows with the library (a
// backup, a clean-up) as a job: a slow one no longer holds the page, and
// leaving the page doesn't cut it off. fn answers what to say when it's done.
func (s *Server) runQuick(w http.ResponseWriter, r *http.Request, name, back string, fn func(ctx context.Context) (string, error)) {
	done := make(chan [2]string, 1)
	j := s.Jobs.Start(s.currentUser(r).ID, name, func(ctx context.Context, j *core.Job) error {
		j.SetCurrent(name)
		msg, err := fn(ctx)
		if err != nil {
			done <- [2]string{"", err.Error()}
			return err
		}
		done <- [2]string{msg, ""}
		j.Logf("%s", msg)
		return nil
	})
	if jobSoon(r.Context(), j, quickWait) {
		select {
		case m := <-done:
			redirectMsg(w, r, back, m[0], m[1])
			return
		default: // it crashed: its page says so
		}
	}
	redirect(w, r, "/jobs/"+j.ID)
}
