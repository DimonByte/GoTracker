package web

import (
	"os"
	"path/filepath"
	"strings"

	"gotracker/internal/core"
)

// Moved media folders: when a title's linked folder or file can't be reached
// any more (a drive letter changed, the folder moved, an old media folder was
// replaced by a new one), look for the same folder or file under the current
// media folders and relink it. "D:\Anime\Bloom Into You" becomes
// "E:\Media\Bloom Into You" (or "E:\Media\Anime\Bloom Into You").

// relocateMoved relinks one user's unreachable titles (userID 0 = everyone's)
// and returns how many were moved.
func (s *Server) relocateMoved(userID int64) int {
	roots := s.mediaRoots()
	if len(roots) == 0 {
		return 0
	}
	q := `SELECT id, local_path FROM entries WHERE local_path<>''`
	var args []any
	if userID > 0 {
		q += ` AND user_id=?`
		args = append(args, userID)
	}
	rows, err := s.Store.DB.Query(q, args...)
	if err != nil {
		return 0
	}
	type link struct {
		id   int64
		path string
	}
	var gone []link
	for rows.Next() {
		var l link
		if rows.Scan(&l.id, &l.path) == nil {
			gone = append(gone, l)
		}
	}
	_ = rows.Close()
	moved := 0
	for _, l := range gone {
		if _, err := os.Stat(l.path); err == nil {
			continue // still there
		}
		if np := findMoved(l.path, roots); np != "" {
			if _, err := s.Store.DB.Exec(`UPDATE entries SET local_path=?, updated_at=? WHERE id=?`, np, core.Now(), l.id); err == nil {
				moved++
				// choices about which file to use were stored by path inside the folder, so they still apply
			}
		}
	}
	if moved > 0 {
		core.Logf("Relinked %d titles whose files moved to another media folder", moved)
	}
	return moved
}

// findMoved looks for the end of an old path ("Bloom Into You", then
// "Anime/Bloom Into You", …) under each media folder.
func findMoved(old string, roots []string) string {
	// Windows paths are split on either slash, so a link saved on another
	// system is understood too
	parts := strings.FieldsFunc(old, func(r rune) bool { return r == '\\' || r == '/' })
	if len(parts) == 0 {
		return ""
	}
	for k := 1; k <= 4 && k < len(parts); k++ {
		suffix := filepath.Join(parts[len(parts)-k:]...)
		for _, root := range roots {
			cand := filepath.Join(root, suffix)
			if cand == old {
				continue
			}
			if rel, err := filepath.Rel(root, cand); err != nil || strings.HasPrefix(rel, "..") {
				continue // never outside a media folder
			}
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	return ""
}
