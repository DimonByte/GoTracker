package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Now returns the current UTC time as RFC3339.
func Now() string { return time.Now().UTC().Format(time.RFC3339) }

// Today returns the local date as YYYY-MM-DD.
func Today() string { return time.Now().Format("2006-01-02") }

// NormDate accepts many date spellings and returns YYYY-MM-DD or "".
func NormDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "0000") {
		return ""
	}
	layouts := []string{
		"2006-01-02", time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04:05 -0700",
		"2006-01-02T15:04:05.000Z", "2006/01/02", "2006/1/2", "01/02/2006", "1/2/2006", "02.01.2006", "Jan 2, 2006", "2 Jan, 2006", "2 Jan 2006",
		"January 2, 2006", "Jan 2006", "2006-01", "2006", "Mon, 02 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", time.RFC1123Z, time.RFC1123,
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			if t.Year() < 1800 {
				return ""
			}
			return t.Format("2006-01-02")
		}
	}
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// YearOf extracts a year from a date string.
func YearOf(s string) int {
	if len(s) >= 4 {
		if y, err := strconv.Atoi(s[:4]); err == nil && y > 1000 {
			return y
		}
	}
	return 0
}

// FormatMinutes renders minutes as "3d 4h", "5h 12m" etc.
func FormatMinutes(m int) string {
	if m <= 0 {
		return "0h"
	}
	d := m / 1440
	h := (m % 1440) / 60
	mm := m % 60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh", d, h)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, mm)
	}
	return fmt.Sprintf("%dm", mm)
}

// NormTitle lower-cases and strips punctuation for duplicate detection.
func NormTitle(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r > 127:
			b.WriteRune(r)
		case r == '&':
			b.WriteString("and")
		}
	}
	out := b.String()
	out = strings.TrimPrefix(out, "the")
	return out
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// FirstNonEmptyString returns the first non-blank string.
func FirstNonEmptyString(v ...string) string { return firstNonEmpty(v...) }
