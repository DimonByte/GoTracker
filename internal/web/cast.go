package web

import (
	"context"
	"crypto/subtle"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/cast"
	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// The player's Cast menu: TVs and players of the home network that speak
// DLNA/UPnP (see internal/cast). GoTracker only looks for them when somebody
// opens the menu. The TV has no account, so it gets an address with a random
// code that opens this one file, for this TV, until casting stops.

const castLife = 12 * time.Hour // a file's address stops working after this

type castPlay struct {
	dev   cast.Device
	token string
	path  string
	name  string
	ep    string
	user  int64
	entry int64
	since time.Time
}

var casting struct {
	mu    sync.Mutex
	found map[string]cast.Device // by ID, from the last search
	plays map[int64]*castPlay    // one per person
}

// castOK: people on the home network (and admins) may use its TVs, unless an
// admin turned it off. A request a proxy passed on doesn't count as home.
func (s *Server) castOK(w http.ResponseWriter, r *http.Request) (*core.User, bool) {
	u := s.currentUser(r)
	home := localIP(clientIP(r))
	for _, h := range proxyHeaders {
		if len(r.Header.Values(h)) > 0 {
			home = false
		}
	}
	switch {
	case s.Store.GetSetting("cast_off") == "1":
		writeJSON(w, 403, map[string]any{"error": "Casting to devices is turned off on this server"})
	case !home && !u.IsAdmin:
		writeJSON(w, 403, map[string]any{"error": "Only devices on the same network as GoTracker can use its TVs"})
	default:
		return u, true
	}
	return nil, false
}

// castDevices: GET /cast/devices — looks for TVs (about 3 seconds).
func (s *Server) castDevices(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.castOK(w, r); !ok {
		return
	}
	if meta.Offline() {
		writeJSON(w, 200, map[string]any{"devices": []any{}, "error": "GoTracker is in offline mode, which also stops it from talking to devices on your network"})
		return
	}
	list, err := cast.Discover(r.Context(), 3*time.Second)
	if err != nil {
		writeJSON(w, 200, map[string]any{"devices": []any{}, "error": "This computer isn't on a home network"})
		return
	}
	casting.mu.Lock()
	casting.found = map[string]cast.Device{}
	out := []map[string]string{}
	for _, d := range list {
		casting.found[d.ID] = d
		out = append(out, map[string]string{"id": d.ID, "name": d.Name, "model": d.Model})
	}
	casting.mu.Unlock()
	msg := ""
	if !listensOnNetwork(ListenAddr) {
		msg = "GoTracker only answers this computer now, so a TV can't fetch the video. An admin can change that under Admin, Network"
	}
	writeJSON(w, 200, map[string]any{"devices": out, "error": msg})
}

// castStart: POST /cast/play (device, entry, f, pos)
func (s *Server) castStart(w http.ResponseWriter, r *http.Request) {
	u, ok := s.castOK(w, r)
	if !ok {
		return
	}
	casting.mu.Lock()
	dev, ok := casting.found[r.FormValue("device")]
	casting.mu.Unlock()
	if !ok {
		writeJSON(w, 404, map[string]any{"error": "That device isn't there any more. Look for devices again"})
		return
	}
	e, err := s.Store.GetEntry(u.ID, int64(formInt(r, "entry")))
	if err != nil || e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) || u.Limits.Hides(e.Media) {
		writeJSON(w, 404, map[string]any{"error": "That entry isn't in your library"})
		return
	}
	files, _, err := s.entryMediaFiles(e)
	f := formInt(r, "f")
	if err != nil || f < 0 || f >= len(files) || files[f].Kind != "video" {
		writeJSON(w, 400, map[string]any{"error": "Only videos can be cast"})
		return
	}
	p, ok := localFile(files[f].Path)
	if !ok {
		writeJSON(w, 404, map[string]any{"error": "That file isn't there any more"})
		return
	}
	if err := s.startStream(u, castStream(u.ID), e, files[f].Name, files[f].EpLong(), dev.IP); err != nil {
		writeJSON(w, 429, map[string]any{"error": err.Error()})
		return
	}
	host := ownAddressFor(dev.IP)
	if host == "" {
		writeJSON(w, 500, map[string]any{"error": "That device can't be reached from this computer"})
		return
	}
	pl := &castPlay{dev: dev, token: core.RandomToken(24), path: p, name: files[f].Name, ep: files[f].EpLong(), user: u.ID, entry: e.ID, since: time.Now()}
	casting.mu.Lock()
	if casting.plays == nil {
		casting.plays = map[int64]*castPlay{}
	}
	for id, o := range casting.plays { // the TV shows one thing: whoever had it before no longer steers it
		if o.dev.ID == dev.ID {
			delete(casting.plays, id)
		}
	}
	casting.plays[u.ID] = pl
	casting.mu.Unlock()
	title := u.Settings.DisplayTitle(e.Media)
	if ep := files[f].EpLong(); ep != "" {
		title += " · " + ep
	}
	// plain HTTP also when HTTPS is on: a TV doesn't know this server's certificate
	addr := "http://" + net.JoinHostPort(host, listenPort(ListenAddr)) + "/cast/file/" + pl.token + "/video" + url.PathEscape(strings.ToLower(filepath.Ext(p)))
	if err := dev.Play(r.Context(), addr, castMime(p), title, parseFloat(r.FormValue("pos"))); err != nil {
		s.castForget(u.ID)
		writeJSON(w, 502, map[string]any{"error": err.Error()})
		return
	}
	core.Logf("%s casts %s to %s", u.Username, files[f].Name, dev.Name)
	writeJSON(w, 200, map[string]any{"ok": true, "name": dev.Name})
}

// castStream is the name a TV's video goes by among the videos playing now.
func castStream(user int64) string { return "cast-" + strconv.FormatInt(user, 10) }

// castAllowed looks again whether the person may still play this: an admin can
// limit or remove the account, or take its folder away, while a TV is playing.
func (s *Server) castAllowed(p *castPlay) error {
	casting.mu.Lock()
	on := casting.plays[p.user] == p
	casting.mu.Unlock()
	u, err := s.Store.GetUser(p.user)
	if !on || err != nil || !u.Can(core.FeatPlay) || s.Store.GetSetting("cast_off") == "1" {
		return core.ErrNotFound
	}
	e, err := s.Store.GetEntry(p.user, p.entry)
	if err != nil || e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) || u.Limits.Hides(e.Media) {
		return core.ErrNotFound
	}
	return s.startStream(u, castStream(p.user), e, p.name, p.ep, p.dev.IP) // counts as a video that is playing
}

// castWriter asks again every few seconds: a TV may fetch a whole film in one go.
type castWriter struct {
	http.ResponseWriter
	ok   func() error
	next time.Time
}

func (c *castWriter) Write(b []byte) (int, error) {
	if now := time.Now(); now.After(c.next) {
		if err := c.ok(); err != nil {
			return 0, err
		}
		c.next = now.Add(10 * time.Second)
	}
	return c.ResponseWriter.Write(b)
}

func (s *Server) castForget(user int64) {
	casting.mu.Lock()
	delete(casting.plays, user)
	casting.mu.Unlock()
}

func castOf(user int64) *castPlay {
	casting.mu.Lock()
	defer casting.mu.Unlock()
	p := casting.plays[user]
	if p != nil && time.Since(p.since) > castLife {
		delete(casting.plays, user)
		return nil
	}
	return p
}

// castControl: POST /cast/do (action play|pause|stop|seek, pos)
func (s *Server) castControl(w http.ResponseWriter, r *http.Request) {
	u, ok := s.castOK(w, r)
	if !ok {
		return
	}
	p := castOf(u.ID)
	if p == nil {
		writeJSON(w, 404, map[string]any{"error": "Nothing is being cast"})
		return
	}
	if a := r.FormValue("action"); (a == "play" || a == "seek") && s.castAllowed(p) != nil { // stopping it is always fine
		s.refuse(w, r, core.FeatPlay)
		return
	}
	var err error
	switch r.FormValue("action") {
	case "play":
		err = p.dev.Resume(r.Context())
	case "pause":
		err = p.dev.Pause(r.Context())
	case "seek":
		err = p.dev.Seek(r.Context(), parseFloat(r.FormValue("pos")))
	case "stop":
		s.castForget(u.ID)
		err = p.dev.Stop(r.Context())
	default:
		writeJSON(w, 400, map[string]any{"error": "unknown action"})
		return
	}
	if err != nil {
		writeJSON(w, 502, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// castState: GET /cast/state — where the TV is.
func (s *Server) castState(w http.ResponseWriter, r *http.Request) {
	u, ok := s.castOK(w, r)
	if !ok {
		return
	}
	p := castOf(u.ID)
	if p == nil {
		writeJSON(w, 200, map[string]any{"casting": false})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	st, err := p.dev.State(ctx)
	if err != nil {
		writeJSON(w, 200, map[string]any{"casting": true, "name": p.dev.Name, "quiet": true})
		return
	}
	writeJSON(w, 200, map[string]any{"casting": true, "name": p.dev.Name, "state": st})
}

// castFile: GET /cast/file/{token}/{name} — the file for the TV. There is no
// sign-in: the code is random, lasts as long as the casting, and works only
// from the TV's own address.
func (s *Server) castFile(w http.ResponseWriter, r *http.Request) {
	var pl *castPlay
	casting.mu.Lock()
	for _, p := range casting.plays {
		if subtle.ConstantTimeCompare([]byte(p.token), []byte(r.PathValue("token"))) == 1 && p.dev.IP == strings.Trim(clientIP(r), "[]") && time.Since(p.since) < castLife {
			pl = p
		}
	}
	casting.mu.Unlock()
	if pl == nil || s.castAllowed(pl) != nil {
		http.NotFound(w, r)
		return
	}
	fh, err := os.Open(pl.path) // #nosec G304 -- castStart checked it: localFile and the person's pathAllowed
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", castMime(pl.path))
	h.Set("Cache-Control", "no-store")
	h["transferMode.dlna.org"] = []string{"Streaming"}
	h["contentFeatures.dlna.org"] = []string{cast.ContentFeatures}
	var to http.ResponseWriter = &castWriter{ResponseWriter: w, ok: func() error { return s.castAllowed(pl) }, next: time.Now().Add(10 * time.Second)}
	if set := s.streaming(); set.Mbps > 0 && !set.RemoteOnly {
		to = &capped{ResponseWriter: to, rate: float64(set.Mbps) * 1e6 / 8, start: time.Now()}
	}
	http.ServeContent(to, r, "", st.ModTime(), fh)
}

func castMime(p string) string {
	switch ext := strings.ToLower(filepath.Ext(p)); ext {
	case ".mkv":
		return "video/x-matroska"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".avi":
		return "video/x-msvideo"
	case ".ts", ".m2ts":
		return "video/mpeg"
	default:
		if t := mime.TypeByExtension(ext); strings.HasPrefix(t, "video/") {
			return t
		}
		return "video/mp4"
	}
}

// ownAddressFor is this computer's address on the network a device is on.
// (Nothing is sent: UDP only picks the route.)
func ownAddressFor(ip string) string {
	c, err := net.Dial("udp4", net.JoinHostPort(ip, "9")) // #nosec G704 -- a UDP "dial" sends nothing; ip is a private address that answered the search
	if err != nil {
		return ""
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok {
		return a.IP.String()
	}
	return ""
}

func castPath(p string) bool { return strings.HasPrefix(p, "/cast/file/") }
