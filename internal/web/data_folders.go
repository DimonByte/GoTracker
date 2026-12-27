package web

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"gotracker/internal/core"
)

// Where the metadata pictures (covers, backgrounds, photos) and the cache are
// kept (Admin → Storage → Folders). Both live in the data folder unless an
// admin picks another place, such as a bigger drive. Changing one moves its
// files there first; GoTracker uses the new folder once they are all there.

// adminFolders: POST /admin/folders
func (s *Server) adminFolders(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	want := func(field, def string) (string, error) {
		v := strings.TrimSpace(r.FormValue(field))
		if v == "" || r.FormValue(field+"_default") == "on" {
			return "", nil // back to the data folder
		}
		// rebuilt from its drive, and refused with any ".." in it, before a
		// folder is made or emptied there
		abs, ok := localFile(v)
		if !ok || strings.Contains(abs, "..") {
			return "", errors.New("“" + v + "” isn't a full folder path (like D:\\GoTracker\\images)")
		}
		if samePath(abs, def) {
			return "", nil // the usual place
		}
		return abs, nil
	}
	defImages, defCache := filepath.Join(s.Store.DataDir, "images"), filepath.Join(s.Store.DataDir, "cache")
	images, err := want("images_dir", defImages)
	if err == nil {
		var cache string
		cache, err = want("cache_dir", defCache)
		if err == nil {
			if images != "" && cache != "" && (pathUnder(images, cache) || pathUnder(cache, images)) {
				err = errors.New("the pictures and the cache need folders of their own, not one inside the other")
			}
			if err == nil {
				oldImages, oldCache := s.Store.ImagesDir(), s.Store.CacheDir()
				newImages, newCache := orDefault(images, defImages), orDefault(cache, defCache)
				if samePath(oldImages, newImages) && samePath(oldCache, newCache) {
					redirectMsg(w, r, "/admin#storage", "Nothing changed", "")
					return
				}
				for _, p := range []struct{ from, to string }{{oldImages, newImages}, {oldCache, newCache}} {
					if !samePath(p.from, p.to) && !emptyOrMissing(p.to) {
						redirectMsg(w, r, "/admin#storage", "", "“"+p.to+"” already has files in it. Pick an empty or new folder, so nothing of yours gets mixed in or replaced.")
						return
					}
				}
				job := s.Jobs.Start(u.ID, "Moving the pictures and cache", func(ctx context.Context, j *core.Job) error {
					if !samePath(oldImages, newImages) {
						j.Logf("Moving the pictures to %s…", newImages)
						if err := moveFolder(oldImages, newImages); err != nil {
							return err
						}
					}
					if !samePath(oldCache, newCache) {
						j.Logf("Moving the cache to %s…", newCache)
						if err := moveFolder(oldCache, newCache); err != nil {
							// the cache can be made again: start an empty one rather than fail
							j.Logf("Couldn't move everything in the cache (%v); the rest is made again as needed", err)
							_ = os.MkdirAll(newCache, 0o750)
						}
					}
					if err := s.Store.SetFolders(images, cache); err != nil {
						return err
					}
					j.Logf("Done: pictures in %s, cache in %s", s.Store.ImagesDir(), s.Store.CacheDir())
					return nil
				})
				redirect(w, r, "/jobs/"+job.ID)
				return
			}
		}
	}
	redirectMsg(w, r, "/admin#storage", "", err.Error())
}

func orDefault(p, def string) string {
	if p == "" {
		return def
	}
	return p
}

func samePath(a, b string) bool { return pathUnder(a, b) && pathUnder(b, a) }

// emptyOrMissing reports whether dir doesn't exist yet or has nothing in it.
func emptyOrMissing(dir string) bool {
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	return err == nil && len(ents) == 0
}

// moveFolder moves everything in from to the (empty or new) folder to: a rename
// when both are on the same drive, otherwise a copy and then the old files go.
func moveFolder(from, to string) error {
	if _, err := os.Stat(from); errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(to, 0o750)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	_ = os.Remove(to) // an empty folder made in advance: rename needs it gone
	if os.Rename(from, to) == nil {
		return nil
	}
	if err := os.MkdirAll(to, 0o750); err != nil {
		return err
	}
	if err := copyTree(from, to); err != nil {
		return err
	}
	return os.RemoveAll(from)
}
