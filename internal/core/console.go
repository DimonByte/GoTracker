package core

import (
	"bytes"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
)

// The console: everything GoTracker prints to its terminal is also kept in
// memory (the last few thousand lines), so Admin → Console can show it and
// save it to a file for debugging.

const consoleMax = 4000

type consoleBuf struct {
	mu    sync.Mutex
	lines []string
	part  []byte
}

// Console receives a copy of the log output (main sets this up).
var Console = &consoleBuf{}

func (c *consoleBuf) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.part = append(c.part, p...)
	for {
		i := bytes.IndexByte(c.part, '\n')
		if i < 0 {
			break
		}
		c.lines = append(c.lines, string(c.part[:i]))
		c.part = c.part[i+1:]
	}
	if n := len(c.lines) - consoleMax; n > 0 {
		c.lines = append([]string(nil), c.lines[n:]...)
	}
	return len(p), nil
}

// Lines returns a copy of the kept lines, oldest first.
func (c *consoleBuf) Lines() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.lines...)
}

// Clear empties the kept lines (the terminal itself is unaffected).
func (c *consoleBuf) Clear() {
	c.mu.Lock()
	c.lines, c.part = nil, nil
	c.mu.Unlock()
}

var verbose atomic.Bool

func init() { verbose.Store(true) }

// SetVerbose turns the step-by-step console messages on or off.
func SetVerbose(on bool) { verbose.Store(on) }

// Verbose reports whether step-by-step console messages are on.
func Verbose() bool { return verbose.Load() }

// Logf prints a step-by-step message ("Getting metadata for …") when verbose
// console messages are on (Admin → Console).
func Logf(format string, args ...any) {
	if !verbose.Load() {
		return
	}
	for i, a := range args { // titles and names stay on one line
		if s, ok := a.(string); ok {
			args[i] = LogSafe(s)
		}
	}
	log.Print(LogSafe(fmt.Sprintf(format, args...))) // #nosec G706 -- control characters removed above
}
