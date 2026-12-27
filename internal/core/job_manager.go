package core

import (
	"context"
	"fmt"
	"log"
	"runtime/debug"
	"sort"
	"sync"
	"time"
)

// Job is a background task (import, sync, metadata scan) with progress.
type Job struct {
	ID       string
	UserID   int64
	Name     string
	Status   string // running, done, failed, cancelled
	Done     int
	Total    int
	Log      []string
	Current  string // what the job is doing right now
	Verbose  bool   // also write every step to the log
	Started  time.Time
	Finished time.Time
	Result   any
	Next     string // the page with what it found, opened when it's done
	cancel   context.CancelFunc
	mu       sync.Mutex
}

// Logf appends a log line.
func (j *Job) Logf(format string, a ...any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Log = append(j.Log, time.Now().Format("15:04:05")+"  "+fmt.Sprintf(format, a...))
	if len(j.Log) > 2000 {
		j.Log = j.Log[len(j.Log)-2000:]
	}
}

// SetCurrent records the step in progress ("Processing: Title"); in verbose mode it is logged too.
func (j *Job) SetCurrent(s string) {
	if j == nil {
		return
	}
	j.mu.Lock()
	j.Current = s
	v := j.Verbose || Debug()
	j.mu.Unlock()
	if v && s != "" {
		j.Logf("· %s", s)
	}
}

// Finish keeps what a job found and the page that shows it.
func (j *Job) Finish(result any, next string) {
	j.mu.Lock()
	j.Result, j.Next = result, next
	j.mu.Unlock()
}

// Found is what a finished job kept with Finish.
func (j *Job) Found() any {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.Result
}

// SetVerbose turns step-by-step logging on or off.
func (j *Job) SetVerbose(v bool) {
	j.mu.Lock()
	j.Verbose = v
	j.mu.Unlock()
}

// SetProgress updates counters.
func (j *Job) SetProgress(done, total int) {
	j.mu.Lock()
	j.Done, j.Total = done, total
	j.mu.Unlock()
}

// Step increments the done counter.
func (j *Job) Step() {
	j.mu.Lock()
	j.Done++
	j.mu.Unlock()
}

// Snapshot is a JSON-friendly copy of a job.
type JobSnapshot struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Done     int      `json:"done"`
	Total    int      `json:"total"`
	Log      []string `json:"log"`
	Current  string   `json:"current"`
	Started  string   `json:"started"`
	Finished string   `json:"finished,omitempty"`
	Next     string   `json:"next,omitempty"`
}

// Snapshot copies job state.
func (j *Job) Snapshot() JobSnapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	s := JobSnapshot{ID: j.ID, Name: j.Name, Status: j.Status, Done: j.Done, Total: j.Total, Current: j.Current, Log: append([]string(nil), j.Log...), Started: j.Started.Format(time.RFC3339)}
	if j.Status == "done" {
		s.Next = j.Next
	}
	if !j.Finished.IsZero() {
		s.Finished = j.Finished.Format(time.RFC3339)
	}
	return s
}

// Jobs tracks running and recent jobs in memory.
type Jobs struct {
	mu   sync.Mutex
	jobs map[string]*Job
	// Wrap, when set, adds per-user information (such as their own metadata
	// provider choices) to every job's context.
	Wrap func(ctx context.Context, userID int64) context.Context
	// OnDone, when set, is called once a job has finished (done, failed or
	// cancelled) — used for notifications.
	OnDone func(j *Job)
}

// NewJobs creates a job registry.
func NewJobs() *Jobs { return &Jobs{jobs: map[string]*Job{}} }

// Start runs fn in the background and returns the job.
func (js *Jobs) Start(userID int64, name string, fn func(ctx context.Context, j *Job) error) *Job {
	ctx, cancel := context.WithCancel(context.Background())
	if js.Wrap != nil {
		ctx = js.Wrap(ctx, userID)
	}
	j := &Job{ID: RandomToken(9), UserID: userID, Name: name, Status: "running", Started: time.Now(), cancel: cancel}
	js.mu.Lock()
	js.jobs[j.ID] = j
	// prune old jobs
	if len(js.jobs) > 100 {
		var old []*Job
		for _, x := range js.jobs {
			if x.Status != "running" {
				old = append(old, x)
			}
		}
		sort.Slice(old, func(a, b int) bool { return old[a].Started.Before(old[b].Started) })
		for i := 0; i < len(old)-50; i++ {
			delete(js.jobs, old[i].ID)
		}
	}
	js.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				j.Logf("crashed: %v", r)
				log.Printf("job %q crashed: %v\n%s", j.Name, r, debug.Stack())
				j.mu.Lock()
				j.Status = "failed"
				j.Finished = time.Now()
				j.mu.Unlock()
			}
		}()
		err := fn(ctx, j)
		j.mu.Lock()
		switch {
		case ctx.Err() != nil:
			j.Status = "cancelled"
		case err != nil:
			j.Status = "failed"
			j.Log = append(j.Log, time.Now().Format("15:04:05")+"  ERROR: "+err.Error())
		default:
			j.Status = "done"
		}
		j.Finished = time.Now()
		j.Current = ""
		j.mu.Unlock()
		cancel()
		if js.OnDone != nil {
			js.OnDone(j)
		}
	}()
	return j
}

// Get returns a job owned by the user.
func (js *Jobs) Get(userID int64, id string) *Job {
	js.mu.Lock()
	defer js.mu.Unlock()
	j := js.jobs[id]
	if j == nil || j.UserID != userID {
		return nil
	}
	return j
}

// Cancel stops a job.
func (js *Jobs) Cancel(userID int64, id string) {
	if j := js.Get(userID, id); j != nil && j.cancel != nil {
		j.cancel()
	}
}

// List returns the user's jobs newest first.
func (js *Jobs) List(userID int64) []JobSnapshot {
	js.mu.Lock()
	var list []*Job
	for _, j := range js.jobs {
		if j.UserID == userID {
			list = append(list, j)
		}
	}
	js.mu.Unlock()
	sort.Slice(list, func(a, b int) bool { return list[a].Started.After(list[b].Started) })
	var out []JobSnapshot
	for _, j := range list {
		out = append(out, j.Snapshot())
	}
	return out
}
