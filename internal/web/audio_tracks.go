package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/intro"
)

// The player's Audio button: a file's other audio tracks (a dub, a
// commentary…). Browsers other than Safari can't switch a file's own audio
// track, so the chosen one is saved once as its own file (in the cache
// folder's "audio" folder) and plays beside the muted video.

var audioTrackList sync.Map // path|size|time → []intro.AudioStream

// audioMaking keeps one ffmpeg per track being saved.
var audioMaking sync.Map // out path → *sync.Mutex

func (s *Server) audioFile(w http.ResponseWriter, r *http.Request) (string, os.FileInfo, bool) {
	_, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return "", nil, false
	}
	f, ok := fileAt(files, r)
	if !ok || f.Kind != "video" {
		http.NotFound(w, r)
		return "", nil, false
	}
	p, ok := localFile(f.Path)
	if !ok {
		http.NotFound(w, r)
		return "", nil, false
	}
	st, err := os.Stat(p)
	if err != nil {
		http.NotFound(w, r)
		return "", nil, false
	}
	return p, st, true
}

func (s *Server) audioTracksOf(ctx context.Context, p string, st os.FileInfo) ([]intro.AudioStream, error) {
	ck := p + "|" + strconv.FormatInt(st.Size(), 10) + "|" + st.ModTime().String()
	if v, ok := audioTrackList.Load(ck); ok {
		return v.([]intro.AudioStream), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	list, err := intro.AudioTracks(ctx, p)
	if err == nil {
		audioTrackList.Store(ck, list)
	}
	return list, err
}

// serveAudioTracks: GET /media/{id}/{n}/audio — the file's audio tracks.
func (s *Server) serveAudioTracks(w http.ResponseWriter, r *http.Request) {
	p, st, ok := s.audioFile(w, r)
	if !ok {
		return
	}
	list, err := s.audioTracksOf(r.Context(), p, st)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"tracks": []any{}, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tracks": list})
}

// serveAudioTrack: GET /media/{id}/{n}/audio/{k} — audio track k as .m4a
// (saved the first time; ?ready=1 only waits for that and answers JSON).
func (s *Server) serveAudioTrack(w http.ResponseWriter, r *http.Request) {
	p, st, ok := s.audioFile(w, r)
	if !ok {
		return
	}
	k, err := strconv.Atoi(r.PathValue("k"))
	if err != nil || k < 0 || k > 64 {
		http.NotFound(w, r)
		return
	}
	list, err := s.audioTracksOf(r.Context(), p, st)
	if err != nil || k >= len(list) {
		http.Error(w, "No such audio track", http.StatusNotFound)
		return
	}
	sum := sha256.Sum256([]byte(p + "|" + strconv.FormatInt(st.Size(), 10) + "|" + st.ModTime().UTC().String()))
	dir := filepath.Join(s.cacheDir(), "audio")
	out := filepath.Join(dir, hex.EncodeToString(sum[:])[:16]+"-"+strconv.Itoa(k)+".m4a")
	if _, err := os.Stat(out); err != nil {
		mu, _ := audioMaking.LoadOrStore(out, &sync.Mutex{})
		mu.(*sync.Mutex).Lock()
		if _, err := os.Stat(out); err != nil {
			if err := os.MkdirAll(dir, 0o750); err == nil {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
				err = intro.AudioTrack(ctx, p, k, list[k].Codec, out)
				cancel()
			}
			if err != nil {
				mu.(*sync.Mutex).Unlock()
				http.Error(w, "Couldn't get that audio track: "+strings.TrimSpace(err.Error()), http.StatusInternalServerError)
				return
			}
		}
		mu.(*sync.Mutex).Unlock()
	}
	if r.URL.Query().Get("ready") == "1" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	useFile(out)
	fh, err := os.Open(out) // #nosec G304 -- a name made here, inside the cache folder
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer fh.Close()
	fst, _ := fh.Stat()
	w.Header().Set("Content-Type", "audio/mp4")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, filepath.Base(out), fst.ModTime(), fh)
}
