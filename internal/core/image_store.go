package core

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Image layout inside the data folder (paths stored in the database use "/"):
//
//	images/covers/ab/c-ab12cd34ef56.jpg     covers of tracked titles
//	images/backdrops/ab/b-ab12cd34ef56.jpg  background images
//	images/local/ab/l-....jpg               covers copied from local libraries (Calibre, Playnite)
//	images/uploads/<user id>/u-....jpg      images users uploaded (custom covers, photos, avatars)
//	cache/ab/x-....jpg                      offline copies of every other image
//
// The two hex characters ("ab") shard folders so none grows huge.

// ImageRel returns the relative path (with "/") for a stored image file name.
func ImageRel(name string) string {
	if strings.Contains(name, "/") || len(name) < 5 {
		return name
	}
	shard := name[2:4]
	switch name[0] {
	case 'c':
		return "covers/" + shard + "/" + name
	case 'b':
		return "backdrops/" + shard + "/" + name
	case 'l':
		return "local/" + shard + "/" + name
	case 'x':
		return shard + "/" + name
	case 'u':
		return "uploads/" + name
	}
	return "misc/" + name
}

// UploadRel returns the relative path for a user's uploaded file.
func UploadRel(userID int64, name string) string {
	return "uploads/" + strconv.FormatInt(userID, 10) + "/" + name
}

// OrganizeImages moves images from the old flat layout into sub folders and
// updates the database. It runs once at start-up and is safe to repeat.
func (s *Store) OrganizeImages() {
	move := func(base, name string) string {
		rel := ImageRel(name)
		if rel == name {
			return ""
		}
		dst := filepath.Join(base, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o750)
		if err := os.Rename(filepath.Join(base, name), dst); err != nil {
			return ""
		}
		return rel
	}
	moved := 0
	ents, _ := os.ReadDir(s.ImagesDir())
	for _, e := range ents {
		if e.IsDir() || strings.HasPrefix(e.Name(), "dl-") {
			continue
		}
		name := e.Name()
		if rel := move(s.ImagesDir(), name); rel != "" {
			_, _ = s.DB.Exec(`UPDATE media SET cover_local=? WHERE cover_local=?`, rel, name)
			_, _ = s.DB.Exec(`UPDATE media SET backdrop_local=? WHERE backdrop_local=?`, rel, name)
			moved++
		}
	}
	cache := s.CacheDir()
	ents, _ = os.ReadDir(cache)
	for _, e := range ents {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "x-") {
			if move(cache, e.Name()) != "" {
				moved++
			}
		}
	}
	if moved > 0 {
		log.Printf("organized %d image files into sub folders", moved)
	}
}

// CleanImages deletes stored images that nothing references any more.
func (s *Store) CleanImages() int {
	defer Begin("images", "")()
	used := map[string]bool{}
	add := func(q string) {
		rows, err := s.DB.Query(q)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var a, b string
			if err := rows.Scan(&a, &b); err != nil {
				continue
			}
			used[a], used[b] = true, true
		}
	}
	add(`SELECT cover_local, backdrop_local FROM media`)
	add(`SELECT custom_cover, custom_backdrop FROM entries`)
	add(`SELECT file, file FROM attachments`)
	add(`SELECT image, image FROM shots`)
	add(`SELECT coalesce(json_extract(profile,'$.avatar'),''), coalesce(json_extract(profile,'$.banner'),'') FROM users`)
	add(`SELECT coalesce(json_extract(value,'$.file'),''), '' FROM settings WHERE key LIKE 'person:%' AND json_valid(value)`) // people's pictures
	n := 0
	root, err := os.OpenRoot(s.ImagesDir())
	if err != nil {
		return 0
	}
	defer root.Close()
	// walk the folder through the root, and delete through it too: neither can
	// leave images/ even if something inside is a symlink
	_ = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !used[rel] && !used[d.Name()] {
			if root.Remove(rel) == nil {
				n++
			}
		}
		return nil
	})
	return n
}
