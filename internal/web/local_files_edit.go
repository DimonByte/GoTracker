package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/intro"
)

// An entry's Local files tab: a small picture for each episode and renaming
// a file.

// frameSlots keeps at most two pictures being taken at once.
var frameSlots = make(chan struct{}, 2)

// serveFileThumb: GET /media/{id}/{n}/thumb — a small picture for a file:
// the episode's picture from its metadata when there is one, else a frame
// from the video itself (needs ffmpeg; kept in the cache folder).
func (s *Server) serveFileThumb(w http.ResponseWriter, r *http.Request) {
	_, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	if !ok || f.Kind != "video" {
		http.NotFound(w, r)
		return
	}
	// ?frame=1 is the fallback for when the metadata site's picture fails:
	// always a frame from the file itself
	if f.Episode > 0 && r.URL.Query().Get("frame") == "" {
		for _, ep := range s.Store.MediaEpisodes(e.MediaID) {
			if ep.Abs == f.Episode || (ep.Abs == 0 && ep.Number == f.Episode) {
				for _, t := range []string{ep.Thumb, ep.ThumbAlt} {
					if to := cacheImageURL(t); to != "" {
						http.Redirect(w, r, to, http.StatusFound)
						return
					}
				}
			}
		}
	}
	out, err := s.videoFrame(r.Context(), f.Path)
	if err != nil {
		debugf("thumb: %s: %v", f.Rel, err)
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=604800")
	http.ServeFile(w, r, out)
}

// videoFrame returns a picture from a video file (kept in the cache's frames
// folder, made with ffmpeg the first time), from about ten minutes in and
// never inside the intro or the end credits (see frameAt).
func (s *Server) videoFrame(ctx context.Context, path string) (string, error) {
	p, ok := localFile(path)
	if !ok {
		return "", errors.New("outside the folders GoTracker may use")
	}
	if intro.FFmpeg() == "" {
		return "", errors.New("ffmpeg isn't installed")
	}
	st, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	at := s.frameAt(ctx, p, st)
	sum := sha256.Sum256([]byte(p + "|" + strconv.FormatInt(st.Size(), 10) + "|" + st.ModTime().UTC().String() + "|" + strconv.FormatFloat(at, 'f', 0, 64)))
	dir := filepath.Join(s.Store.CacheDir(), "frames")
	out := filepath.Join(dir, hex.EncodeToString(sum[:12])+".jpg")
	if _, err := os.Stat(out); err == nil {
		useFile(out)
		return out, nil
	}
	_ = os.MkdirAll(dir, 0o750)
	select {
	case frameSlots <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-frameSlots }()
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := intro.Frame(c, p, at, out); err != nil {
		if err := intro.Frame(c, p, 3, out); err != nil {
			return "", err
		}
	}
	return out, nil
}

// renameLocalFile: POST /entry/{id}/files/rename — rename one of the entry's
// files on disk, in its own folder. Its subtitle files ("Name.en.srt") and
// its intro and credits times go with it.
func (s *Server) renameLocalFile(w http.ResponseWriter, r *http.Request) {
	defer forgetMediaLists() // the new name shows at once
	_, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "That file isn't there any more."})
		return
	}
	newPath, err := renameTarget(f.Path, r.FormValue("name"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if newPath == f.Path {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": filepath.Base(newPath)})
		return
	}
	old, ok := localFile(f.Path)
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "That file is outside the folders GoTracker may use."})
		return
	}
	newPath, ok = inFolder(filepath.Dir(old), filepath.Base(newPath))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Type a plain file name, without folders."})
		return
	}
	if _, err := os.Lstat(newPath); err == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "A file with that name is already there."})
		return
	}
	if err := os.Rename(old, newPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Couldn't rename it: " + err.Error()})
		return
	}
	core.Logf("Renamed %s to %s", f.Rel, filepath.Base(newPath))
	// its subtitles: same start, new name ("Old.en.srt" → "New.en.srt")
	oldStem := strings.TrimSuffix(filepath.Base(old), filepath.Ext(old))
	newStem := strings.TrimSuffix(filepath.Base(newPath), filepath.Ext(newPath))
	for _, sub := range f.Subs {
		sp := filepath.Join(filepath.Dir(old), filepath.Base(sub))
		b := filepath.Base(sp)
		if !strings.HasPrefix(b, oldStem) {
			continue
		}
		to, ok := inFolder(filepath.Dir(old), newStem+strings.TrimPrefix(b, oldStem))
		if !ok {
			continue
		}
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		_ = os.Rename(sp, to)
	}
	// the intro and credits found for it
	if m, had := s.Store.IntroMarkFor(f.Path, f.Size); had {
		m.Path = newPath
		_ = s.Store.SaveIntroMark(m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": filepath.Base(newPath)})
}

// inFolder joins a plain file name onto dir. Anything with a folder part or
// ".." (or an absolute path) is refused, so the result stays in dir.
func inFolder(dir, name string) (string, bool) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name {
		return "", false
	}
	return filepath.Join(dir, name), true
}

// renameTarget checks a new file name and returns the new path, in the same
// folder. Without an extension the file keeps its own.
func renameTarget(oldPath, name string) (string, error) {
	name = strings.TrimSpace(name)
	ext := filepath.Ext(oldPath)
	switch {
	case name == "" || name == "." || name == "..":
		return "", errors.New("Type a name.")
	case strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsRune(name, 0):
		return "", errors.New(`A file name can't have / \ : * ? " < > or |.`)
	case len(name) > 200:
		return "", errors.New("That name is too long.")
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return "", errors.New("A file name can't end with a dot or a space.")
	}
	if !strings.EqualFold(filepath.Ext(name), ext) {
		name += ext // the type stays: "Episode 1" becomes "Episode 1.mkv"
	}
	return filepath.Join(filepath.Dir(oldPath), name), nil
}

// frameAt is the moment an episode's picture is taken: ten minutes in (the
// middle of a shorter video), moved past the intro and before the end
// credits when they are known.
func (s *Server) frameAt(ctx context.Context, p string, st os.FileInfo) float64 {
	dur := 0.0
	ck := p + "|" + strconv.FormatInt(st.Size(), 10) + "|" + st.ModTime().String()
	if v, ok := probeCache.Load(ck); ok {
		dur = v.(intro.Info).Duration
	} else if intro.FFmpeg() != "" {
		c, cancel := context.WithTimeout(ctx, 15*time.Second)
		if in, err := intro.Probe(c, p); err == nil {
			probeCache.Store(ck, in)
			dur = in.Duration
		}
		cancel()
	}
	at := 600.0
	if dur > 0 && at > dur*0.6 {
		at = dur * 0.45
	}
	if m, ok := s.Store.IntroMarkFor(p, st.Size()); ok {
		if m.IntroStart >= 0 && m.IntroEnd > m.IntroStart && at >= m.IntroStart-5 && at <= m.IntroEnd+5 {
			at = m.IntroEnd + 60
		}
		if m.Credits > 0 && at >= m.Credits-10 {
			at = math.Max(m.Credits*0.5, math.Max(m.IntroEnd, 0)+30)
		}
	}
	if dur > 0 && at > dur-5 {
		at = dur / 2
	}
	return math.Round(math.Max(at, 3))
}
