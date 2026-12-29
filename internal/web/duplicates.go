package web

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Duplicates: the same picture, file or text kept more than once. The check
// (Admin → Storage) counts everything. Only cached pictures are changed, by
// the clean-up: they are copies GoTracker made itself.

// dupRow is one line of the check's result. Files of accounts are only ever
// counted: no names, so an admin learns nothing about what they are.
type dupRow struct {
	What, Note string
	Copies     int
	Bytes      int64
	Fixable    bool // Clean up now deals with it
}

type dupReport struct {
	At   string
	Rows []dupRow
}

// Fixable reports whether cleaning up would free anything.
func (d dupReport) Fixable() bool {
	return slices.ContainsFunc(d.Rows, func(r dupRow) bool { return r.Fixable && r.Copies > 0 })
}

// Total is the space every copy takes up.
func (d dupReport) Total() (n int64) {
	for _, r := range d.Rows {
		n += r.Bytes
	}
	return n
}

type sizedFile struct {
	path string
	info fs.FileInfo
}

// sameFiles groups the files that are byte for byte the same, the most
// recently used first. Only files of equal size are read. Names that already
// share one file on disk count as one.
func sameFiles(ctx context.Context, files []sizedFile) [][]sizedFile {
	bySize := map[int64][]sizedFile{}
	for _, f := range files {
		if f.info.Size() > 0 {
			bySize[f.info.Size()] = append(bySize[f.info.Size()], f)
		}
	}
	var out [][]sizedFile
	for _, l := range bySize {
		if len(l) < 2 {
			continue
		}
		slices.SortFunc(l, func(a, b sizedFile) int { return b.info.ModTime().Compare(a.info.ModTime()) })
		sums := map[[32]byte][]sizedFile{}
		for _, f := range l {
			if ctx.Err() != nil {
				return out
			}
			k, err := fileSum(f.path)
			if err != nil || slices.ContainsFunc(sums[k], func(g sizedFile) bool { return os.SameFile(g.info, f.info) }) {
				continue
			}
			sums[k] = append(sums[k], f)
		}
		for _, g := range sums {
			if len(g) > 1 {
				out = append(out, g)
			}
		}
	}
	return out
}

func fileSum(p string) (k [32]byte, err error) {
	f, err := os.Open(p) // #nosec G304 -- found by walking GoTracker's own folders
	if err != nil {
		return k, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return k, err
	}
	copy(k[:], h.Sum(nil))
	return k, nil
}

// walkedFiles lists the files under dir that keep accepts.
func walkedFiles(dir string, keep func(p string) bool) (out []sizedFile) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || (keep != nil && !keep(p)) {
			return nil
		}
		// (os.Stat: what a walk knows can't tell whether two names are one file)
		if fi, err := os.Stat(p); err == nil { // #nosec G304 -- see above
			out = append(out, sizedFile{p, fi})
		}
		return nil
	})
	return out
}

// cachedPictures lists the cache's pictures, without video frames, strips and
// the newer copies waiting to be swapped in.
func (s *Server) cachedPictures() []sizedFile {
	base := s.cacheDir()
	return walkedFiles(base, func(p string) bool {
		return strings.HasPrefix(filepath.Base(p), "x-") && filepath.Dir(filepath.Dir(p)) == filepath.Clean(base)
	})
}

// keyOfFile is the cache key in a picture's name ("x-<key>.jpg").
func keyOfFile(p string) string {
	n := filepath.Base(p)
	return strings.TrimPrefix(strings.TrimSuffix(n, filepath.Ext(n)), "x-")
}

// secondCopies lists the cached pictures whose address was also saved as a
// title's cover or background, and whose saved file is whole.
func (s *Server) secondCopies(files []sizedFile) (out []sizedFile) {
	for _, f := range files {
		if p := s.savedPicture(keyOfFile(f.path)); p != "" && checkImageFile(p) == "" {
			out = append(out, f)
		}
	}
	return out
}

// tidyCache removes cached pictures that are saved as covers already, and
// lets identical ones share one file on disk. Every address keeps its name,
// so nothing has to be downloaded again.
func (s *Server) tidyCache(ctx context.Context, dry bool) (n int, freed int64) {
	root, err := os.OpenRoot(s.cacheDir()) // changes stay inside the folder
	if err != nil {
		return 0, 0
	}
	defer root.Close()
	rel := func(p string) string { r, _ := filepath.Rel(s.cacheDir(), p); return r }
	files := s.cachedPictures()
	gone := map[string]bool{}
	for _, f := range s.secondCopies(files) {
		if dry || root.Remove(rel(f.path)) == nil {
			gone[f.path] = true
			n++
			freed += f.info.Size()
		}
	}
	files = slices.DeleteFunc(files, func(f sizedFile) bool { return gone[f.path] })
	for _, g := range sameFiles(ctx, files) {
		for _, f := range g[1:] {
			if !dry && !shareFile(root, rel(g[0].path), rel(f.path), f.info) {
				continue
			}
			n++
			freed += f.info.Size()
		}
	}
	return n, freed
}

// shareFile makes name another name for the file keep (a hard link). Where
// the disk can't do that (exFAT, some network drives) both files stay.
func shareFile(root *os.Root, keep, name string, was fs.FileInfo) bool {
	tmp := name + ".same"
	_ = root.Remove(tmp)
	if root.Link(keep, tmp) != nil {
		return false
	}
	// a newer picture may have come in since it was compared
	if now, err := root.Stat(name); err != nil || now.Size() != was.Size() || !now.ModTime().Equal(was.ModTime()) || root.Rename(tmp, name) != nil {
		_ = root.Remove(tmp)
		return false
	}
	return true
}

// pictureKinds says what each cached picture is, by its cache key.
func (s *Server) pictureKinds(ctx context.Context) map[string]string {
	out := map[string]string{}
	add := func(u, kind string) {
		if u != "" && out[cacheKey(u)] == "" {
			out[cacheKey(u)] = kind
		}
	}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT m.cover_url, m.backdrop_url, m.cast_json, m.staff, m.creators, coalesce(v.voices,'[]') FROM media m LEFT JOIN media_voices v ON v.media_id=m.id`)
	if err != nil {
		return out
	}
	for rows.Next() {
		var cover, back, cast, staff, creators, voices string
		if rows.Scan(&cover, &back, &cast, &staff, &creators, &voices) != nil {
			continue
		}
		add(cover, "cover")
		add(back, "cover")
		var ps []core.Person
		_ = json.Unmarshal([]byte(cast), &ps)
		for _, p := range ps {
			add(p.ActorImage, "voice")
			add(p.Image, "cast")
		}
		var vs []core.Voice
		_ = json.Unmarshal([]byte(voices), &vs)
		for _, v := range vs {
			add(v.Image, "voice")
		}
		for _, js := range []string{staff, creators} {
			ps = nil
			_ = json.Unmarshal([]byte(js), &ps)
			for _, p := range ps {
				add(p.Image, "staff")
			}
		}
	}
	_ = rows.Close()
	rows, err = s.Store.DB.QueryContext(ctx, `SELECT thumb, thumb_alt FROM media_episodes`)
	if err != nil {
		return out
	}
	for rows.Next() {
		var a, b string
		if rows.Scan(&a, &b) == nil {
			add(a, "episode")
			add(b, "episode")
		}
	}
	_ = rows.Close()
	return out
}

// findDuplicates counts what is kept more than once. It changes nothing.
// i18n: text
func (s *Server) findDuplicates(ctx context.Context) (dupReport, error) {
	rep := dupReport{At: time.Now().UTC().Format(time.RFC3339)}
	cached := s.cachedPictures()
	second := dupRow{What: "Covers and backgrounds also in the cache", Note: "The saved one is shown instead, so the cached one can go", Fixable: true}
	skip := map[string]bool{}
	for _, f := range s.secondCopies(cached) {
		skip[f.path] = true
		second.Copies++
		second.Bytes += f.info.Size()
	}
	rep.Rows = append(rep.Rows, second)

	// identical pictures from different addresses, by what they show
	kinds, by := s.pictureKinds(ctx), map[string]*dupRow{}
	order := []struct{ key, what string }{{"cast", "Character and cast pictures"}, {"voice", "Voice actor pictures"}, {"staff", "Staff and creator pictures"},
		{"episode", "Episode pictures"}, {"cover", "Covers in the cache"}, {"", "Search results and other cached pictures"}}
	for _, o := range order {
		by[o.key] = &dupRow{What: o.what, Note: "Identical pictures from different addresses; they can share one file", Fixable: true}
	}
	for _, g := range sameFiles(ctx, slices.DeleteFunc(cached, func(f sizedFile) bool { return skip[f.path] })) {
		for _, f := range g[1:] {
			r := by[kinds[keyOfFile(f.path)]]
			r.Copies++
			r.Bytes += f.info.Size()
		}
	}
	for _, o := range order {
		rep.Rows = append(rep.Rows, *by[o.key])
	}

	// everything else is only counted
	count := func(what, note string, files []sizedFile) {
		r := dupRow{What: what, Note: note}
		for _, g := range sameFiles(ctx, files) {
			r.Copies += len(g) - 1
			r.Bytes += int64(len(g)-1) * g[0].info.Size()
		}
		rep.Rows = append(rep.Rows, r)
	}
	uploads := filepath.Join(s.Store.ImagesDir(), "uploads")
	count("Saved covers and backgrounds", "Each belongs to its own title, and is kept", walkedFiles(s.Store.ImagesDir(), func(p string) bool { return !pathUnder(p, uploads) }))
	count("Uploads, attachments and screenshots", "People's own files are never changed", append(walkedFiles(uploads, nil), walkedFiles(filepath.Join(s.Store.DataDir, "users"), nil)...))
	count("Video frames and previews", "Made from your videos; they go when unused", append(walkedFiles(filepath.Join(s.cacheDir(), "frames"), nil), walkedFiles(filepath.Join(s.cacheDir(), "strips"), nil)...))
	count("Backups", "Identical backups are kept, so none goes missing", walkedFiles(s.Store.BackupsDir(), nil))
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	d, err := s.Store.FindRepeats()
	if err != nil {
		return rep, err
	}
	rep.Rows = append(rep.Rows,
		dupRow{What: "Long texts", Note: "Descriptions, synopses, notes and other text stored word for word twice", Copies: d.Texts, Bytes: d.TextBytes},
		dupRow{What: "People on several titles", Note: "Kept with each title, so a refresh of one doesn't change another", Copies: d.People, Bytes: d.PeopleBytes},
		dupRow{What: "Identical records", Note: "Rows in the database that say exactly the same", Copies: d.Rows},
		dupRow{What: "Titles", Note: "In the same library twice, for anyone here. Tools → Duplicates merges your own", Copies: d.Titles})
	return rep, nil
}

func (s *Server) lastDuplicates() *dupReport {
	var d dupReport
	if json.Unmarshal([]byte(s.Store.GetSetting("last_duplicates")), &d) != nil || d.At == "" {
		return nil
	}
	return &d
}

// adminDuplicates: POST /admin/duplicates looks for duplicates; with fix=1
// the ones in the cache are cleaned up first.
func (s *Server) adminDuplicates(w http.ResponseWriter, r *http.Request) {
	fix := r.FormValue("fix") == "1"
	s.runQuick(w, r, "Check for duplicates", "/admin#duplicates", func(ctx context.Context) (string, error) {
		msg := ""
		if fix {
			cleanMu.Lock()
			n, freed := s.tidyCache(ctx, false)
			cleanMu.Unlock()
			msg = fmt.Sprintf("%d duplicate pictures cleaned up (%s). ", n, humanBytes(freed))
		}
		d, err := s.findDuplicates(ctx)
		if err != nil {
			return "", fmt.Errorf("the check stopped: %w", err)
		}
		b, _ := json.Marshal(d)
		_ = s.Store.SetSetting("last_duplicates", string(b))
		if fix {
			return msg + "The table shows what is left.", nil
		}
		return "Checked for duplicates: the copies take up " + humanBytes(d.Total()), nil
	})
}
