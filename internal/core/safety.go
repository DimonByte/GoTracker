package core

import (
	"errors"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrUnsafePath is returned when a name would leave its base folder.
var ErrUnsafePath = errors.New("invalid file name or path")

// SafeJoin joins an untrusted relative name onto base and guarantees the result
// stays inside base (no "..", no absolute paths, no drive letters, no NUL bytes).
func SafeJoin(base, name string) (string, error) {
	// Names inside GoTracker's folders always use "/" — a backslash, a leading
	// slash, a drive letter or ".." is never legitimate, on any OS.
	if name == "" || strings.ContainsRune(name, 0) || strings.Contains(name, "\\") || strings.Contains(name, "..") ||
		path.IsAbs(name) || filepath.IsAbs(name) || filepath.VolumeName(name) != "" || strings.Contains(name, ":") {
		return "", ErrUnsafePath
	}
	cleanBase := filepath.Clean(base)
	p := filepath.Join(cleanBase, filepath.FromSlash(name))
	rel, err := filepath.Rel(cleanBase, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", ErrUnsafePath
	}
	return p, nil
}

// CleanAbs validates a folder or file path typed by an admin/user: it must be
// absolute and is returned cleaned.
func CleanAbs(p string) (string, error) {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if p == "" || strings.ContainsRune(p, 0) {
		return "", ErrUnsafePath
	}
	if !filepath.IsAbs(p) {
		return "", ErrUnsafePath
	}
	normalized := strings.ReplaceAll(p, "\\", "/")
	for _, part := range strings.Split(normalized, "/") {
		if part == ".." {
			return "", ErrUnsafePath
		}
	}
	return filepath.Clean(p), nil
}

// LogSafe makes user-supplied text safe to log: control characters (including
// line breaks, which could forge log lines) are replaced and long values cut.
func LogSafe(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if len(s) > 4000 {
		cut := 4000
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut-- // don't split a character
		}
		s = s[:cut] + "…"
	}
	return s
}
