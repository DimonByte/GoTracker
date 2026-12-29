package core

import (
	"math"
	"strconv"
	"strings"
)

// Status is the user's consumption state of an entry.
type Status string

const (
	Planned   Status = "planned"
	Current   Status = "current"
	Completed Status = "completed"
	Paused    Status = "paused"
	Dropped   Status = "dropped"
	Repeating Status = "repeating"
)

// Statuses in display order.
var Statuses = []Status{Current, Planned, Completed, Paused, Dropped, Repeating}

// Label returns the type-aware label ("Watching", "Plan to read", ...).
func (s Status) Label(t MediaType) string {
	i := t.Info()
	switch s {
	case Planned:
		return i.PlanLabel
	case Current:
		return i.Verb
	case Completed:
		return "Completed"
	case Paused:
		return "Paused"
	case Dropped:
		return "Dropped"
	case Repeating:
		switch i.ConsumeWord {
		case "watch":
			return "Rewatching"
		case "read":
			return "Rereading"
		case "listen":
			return "Relistening"
		case "play":
			return "Replaying"
		}
		return "Repeating" // a mix of libraries (Everything)
	}
	return string(s)
}

// ParseStatus normalises the many spellings used by other trackers.
func ParseStatus(s string) Status {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	switch s {
	case "planned", "planning", "plan to watch", "plan to read", "plan to play", "plan to listen", "plantowatch", "plantoread",
		"ptw", "to read", "want to read", "wishlist", "watchlist", "want to watch", "want", "backlog", "6", "5":
		return Planned
	case "current", "watching", "reading", "playing", "listening", "in progress", "currently reading", "currently watching", "1":
		return Current
	case "completed", "complete", "finished", "watched", "read", "played", "beaten", "done", "2":
		return Completed
	case "paused", "on hold", "onhold", "hold", "stalled", "3":
		return Paused
	case "dropped", "did not finish", "dnf", "abandoned", "4":
		return Dropped
	case "repeating", "rewatching", "rereading", "replaying":
		return Repeating
	}
	return ""
}

// ---------- rating systems ----------

// RatingSystem describes how a 0-100 internal score is shown and entered.
type RatingSystem struct {
	Key   string
	Name  string
	Max   float64
	Step  float64
	Stars bool
}

// RatingSystems available per user.
// i18n: text
var RatingSystems = []RatingSystem{
	{"stars5", "5 stars (half stars)", 5, 0.5, true},
	{"stars5whole", "5 stars (whole)", 5, 1, true},
	{"point5dec", "5 point decimal, e.g. 4.3", 5, 0.1, false},
	{"point10", "10 point, whole numbers", 10, 1, false},
	{"point10dec", "10 point decimal, e.g. 8.5", 10, 0.1, false},
	{"point100", "100 point", 100, 1, false},
	{"point3", "3 point smiley", 3, 1, false},
}

// GuideKeys lists the scores a rating guide describes, best first:
// 10..1 for 10-point systems, 5..0.5 for half stars, 100..10 for 100-point, etc.
func (r RatingSystem) GuideKeys() []string {
	step := r.Step
	switch {
	case r.Max >= 100:
		step = 10
	case step < 1 && !r.Stars:
		step = 1
	}
	var out []string
	for v := r.Max; v >= step-1e-9; v -= step {
		out = append(out, strconv.FormatFloat(v, 'f', -1, 64))
	}
	return out
}

// GetRatingSystem returns the system by key, defaulting to 10 point decimal.
func GetRatingSystem(key string) RatingSystem {
	for _, r := range RatingSystems {
		if r.Key == key {
			return r
		}
	}
	return RatingSystems[4]
}

// ToUser converts an internal 0-100 score into the system's scale.
func (r RatingSystem) ToUser(score float64) float64 {
	if r.Key == "point3" {
		switch {
		case score <= 0:
			return 0
		case score < 45:
			return 1
		case score < 75:
			return 2
		default:
			return 3
		}
	}
	v := score / 100 * r.Max
	return math.Round(v/r.Step) * r.Step
}

// FromUser converts a value in the system's scale into 0-100.
func (r RatingSystem) FromUser(v float64) float64 {
	if r.Key == "point3" {
		switch {
		case v <= 0:
			return 0
		case v < 1.5:
			return 30
		case v < 2.5:
			return 60
		default:
			return 90
		}
	}
	if v < 0 {
		v = 0
	}
	if v > r.Max {
		v = r.Max
	}
	return math.Round(v/r.Max*1000) / 10
}

// Format renders a 0-100 score for display.
func (r RatingSystem) Format(score float64) string {
	v := r.ToUser(score)
	switch r.Key {
	case "point3":
		return [...]string{"–", "☹", "😐", "🙂"}[int(v)]
	case "stars5", "stars5whole":
		full := int(v)
		half := v-float64(full) >= 0.5
		s := strings.Repeat("★", full)
		if half {
			s += "½"
		}
		return s
	case "point100", "point10", "stars":
		return strconv.Itoa(int(math.Round(v)))
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// FormatShort renders a score as a compact number (used on cards).
func (r RatingSystem) FormatShort(score float64) string {
	v := r.ToUser(score)
	switch r.Key {
	case "point3":
		return r.Format(score)
	case "point100", "point10", "stars5whole":
		return strconv.Itoa(int(math.Round(v)))
	}
	// a decimal scale always shows its decimal: "8.0", not "8" (design kit §2.4)
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// ---------- media & entries ----------

// CustomStatus is a user-defined status label that lives inside one of the
// built-in statuses (so automatic rules keep working), e.g. "Might Continue"
// inside Paused.
type CustomStatus struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Base  Status `json:"base"`
	Color string `json:"color,omitempty"`
}

// DefaultStatusColors are used when the user has not picked their own.
var DefaultStatusColors = map[string]string{
	"current": "#3ecf8e", "repeating": "#3ecf8e", "completed": "#8b9cff", "planned": "#c9cfdb", "paused": "#f4cd6b", "dropped": "#f06a6a",
}

// PriorityLabels for display.
var PriorityLabels = []string{"None", "Low", "Medium", "High"}
