package core

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ErrLogName is the error log kept in the data folder.
const ErrLogName = "err.log"

// errLogMax is the size at which err.log is rotated to err.log.1.
const errLogMax = 2 << 20

var errLine = regexp.MustCompile(`(?i)\b(error|errors|err|failed|failure|panic|panicked|fatal|crash(ed)?|cannot|can't|unable|refused|invalid|denied|timeout|timed out)\b`)

// errFilter copies log lines that look like problems into err.log.
type errFilter struct {
	mu sync.Mutex
	f  *os.File
}

func (e *errFilter) Write(p []byte) (int, error) {
	if errLine.Match(p) {
		RecordError(string(p))
		if e.f != nil {
			e.mu.Lock()
			_, _ = e.f.Write(p) // logging must never fail because of the error log
			e.mu.Unlock()
		}
	}
	return len(p), nil
}

// ErrorEvent is one problem shown on the Errors page.
type ErrorEvent struct {
	Time time.Time
	Text string
}

var (
	recentMu   sync.Mutex
	recentErrs []ErrorEvent
)

// RecordError remembers a problem for the Errors page (the last 200).
func RecordError(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	recentMu.Lock()
	defer recentMu.Unlock()
	recentErrs = append(recentErrs, ErrorEvent{time.Now(), text})
	if len(recentErrs) > 200 {
		recentErrs = append([]ErrorEvent(nil), recentErrs[len(recentErrs)-200:]...)
	}
	if f := onError.Load(); f != nil {
		go (*f)(text) // not while holding the lock, and never inside the logger
	}
}

var onError atomic.Pointer[func(string)]

// OnError sets what is told about every problem recorded (notifications).
func OnError(f func(text string)) { onError.Store(&f) }

// RecentErrors returns the remembered problems, newest first.
func RecentErrors() []ErrorEvent {
	recentMu.Lock()
	defer recentMu.Unlock()
	out := make([]ErrorEvent, len(recentErrs))
	for i, e := range recentErrs {
		out[len(recentErrs)-1-i] = e
	}
	return out
}

// ErrorsSince counts problems recorded after t.
func ErrorsSince(t time.Time) int {
	recentMu.Lock()
	defer recentMu.Unlock()
	n := 0
	for _, e := range recentErrs {
		if e.Time.After(t) {
			n++
		}
	}
	return n
}

// ClearErrors empties the list on the Errors page.
func ClearErrors() {
	recentMu.Lock()
	recentErrs = nil
	recentMu.Unlock()
}

// SetupErrLog keeps a record of errors and crashes in <dir>/err.log, next to
// the database: every logged error or warning line, the stack trace of a page
// that crashed, and — if GoTracker itself dies — Go's crash report. Windows
// release builds have no console, so without this a crash would leave no trace.
// It returns the log's path ("" if it can't be written) and a function that
// closes the file.
func SetupErrLog(dir string) (string, func()) {
	if dir == "" {
		return "", func() {}
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", func() {}
	}
	path := filepath.Join(filepath.Clean(dir), ErrLogName)
	if fi, err := os.Stat(path); err == nil && fi.Size() > errLogMax {
		_ = os.Rename(path, path+".1") // keep one older file
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304 -- GoTracker's own data folder
	if err != nil {
		return "", func() {}
	}
	_ = debug.SetCrashOutput(f, debug.CrashOptions{}) // fatal crashes (unrecovered panics) are written here too
	log.SetOutput(io.MultiWriter(log.Writer(), &errFilter{f: f}))
	return path, func() { _ = f.Close() }
}
