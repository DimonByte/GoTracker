package web

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Watch parties: two or more people play the same local video, each on their
// own device, and GoTracker keeps them together. Whoever presses play, pause
// or seeks moves everyone. The host starts one from the video player and
// shares its link; anyone signed in to this GoTracker server can join with
// it. Guests are sent the host's file (they don't need it in their own
// library). Rooms live in memory only and close when everyone has left.

const (
	partyMax       = 100              // open rooms on the server
	partyPerUser   = 3                // rooms one person can host
	partyIdle      = 10 * time.Minute // a room with nobody in it closes
	partyMaxPeople = 20
	partyPatience  = 15 * time.Second // how long everyone waits for one page to load
)

type partyMember struct {
	ID     string // one per open page
	UserID int64
	Name   string
	Host   bool
	ch     chan []byte
	// its video ran dry (or hasn't loaded): the others wait for it, for a while
	waiting bool
	late    bool // waited for long enough: the party goes on until it is ready
	since   int  // counts the waits, so an old timer doesn't end a new one
}

type partyRoom struct {
	media    *core.Media // for the age limits of those who join
	Code     string
	HostID   int64
	EntryID  int64
	Title    string
	File     int    // index in the host's file list
	FileName string // shown to guests
	Playing  bool
	Held     bool      // playing, but standing still until everyone has loaded
	Pos      float64   // seconds, at At
	At       time.Time // when Pos was true
	By       string    // who did the last play / pause / seek
	Seq      int
	members  map[string]*partyMember
	empty    time.Time // since when nobody is in it
}

var (
	partyMu    sync.Mutex
	partyRooms = map[string]*partyRoom{}
)

// partyCode is 10 random letters and digits (no look-alikes).
func partyCode() string {
	const abc = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return string(b)
}

func partyMemberID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

// now is the position right now.
func (p *partyRoom) now() float64 {
	if !p.Playing || p.Held {
		return p.Pos
	}
	return p.Pos + time.Since(p.At).Seconds()
}

// hold stops the clock while a page loads, and starts it again when they all
// have (partyMu held). It says whether that changed anything.
func (p *partyRoom) hold() bool {
	held := false
	for _, m := range p.members {
		held = held || p.Playing && m.waiting && !m.late
	}
	if held == p.Held {
		return false
	}
	p.Pos, p.At, p.Held = p.now(), time.Now(), held
	p.Seq++
	return true
}

// waitingFor names the people the party waits for.
func (p *partyRoom) waitingFor() []string {
	out := []string{}
	for _, m := range p.members {
		if m.waiting && !m.late {
			out = append(out, m.Name)
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// state is what every page is sent after a change.
func (p *partyRoom) state(kind string) []byte {
	type person struct {
		Name  string `json:"name"`
		Host  bool   `json:"host"`
		Pages int    `json:"pages"`
	}
	byUser := map[int64]*person{}
	var order []int64
	for _, m := range p.members {
		if byUser[m.UserID] == nil {
			byUser[m.UserID] = &person{Name: m.Name}
			order = append(order, m.UserID)
		}
		byUser[m.UserID].Pages++
		if m.Host {
			byUser[m.UserID].Host = true
		}
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := byUser[order[i]], byUser[order[j]]
		if a.Host != b.Host {
			return a.Host
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	people := make([]person, 0, len(order))
	for _, id := range order {
		people = append(people, *byUser[id])
	}
	b, _ := json.Marshal(map[string]any{
		"type": kind, "code": p.Code, "title": p.Title, "file": p.File, "fileName": p.FileName,
		"playing": p.Playing, "pos": math.Round(p.now()*1000) / 1000, "by": p.By, "seq": p.Seq,
		"now": time.Now().UnixMilli(), "people": people, "held": p.Held, "waiting": p.waitingFor(),
	})
	return b
}

// broadcast sends a state to every page in the room (partyMu held).
func (p *partyRoom) broadcast(kind string) {
	msg := p.state(kind)
	for _, m := range p.members {
		select {
		case m.ch <- msg:
		default: // a slow page catches up with the next one
		}
	}
}

// sweepParties closes rooms nobody has been in for a while (partyMu held).
func sweepParties() {
	for code, p := range partyRooms {
		if len(p.members) == 0 && time.Since(p.empty) > partyIdle {
			delete(partyRooms, code)
		}
	}
}

func getParty(code string) *partyRoom {
	return partyRooms[strings.ToLower(strings.TrimSpace(code))]
}

// partyStart: POST /party (entry, f) — the host starts a watch party for a
// file of one of their entries, or gets the one already open for it.
func (s *Server) partyStart(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	e, err := s.Store.GetEntry(u.ID, int64(formInt(r, "entry")))
	if err != nil {
		writeJSON(w, 404, map[string]any{"error": "That entry isn't in your library"})
		return
	}
	if e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		writeJSON(w, 403, map[string]any{"error": "This entry has no local files you can share"})
		return
	}
	files, _, err := s.entryMediaFiles(e)
	f := formInt(r, "f")
	if err != nil || f < 0 || f >= len(files) || files[f].Kind != "video" {
		writeJSON(w, 400, map[string]any{"error": "Only videos can be watched together"})
		return
	}
	partyMu.Lock()
	defer partyMu.Unlock()
	sweepParties()
	mine := 0
	for _, p := range partyRooms {
		if p.HostID == u.ID {
			if p.EntryID == e.ID {
				p.setFile(f, files[f].Name)
				writeJSON(w, 200, map[string]any{"code": p.Code})
				return
			}
			mine++
		}
	}
	if mine >= partyPerUser || len(partyRooms) >= partyMax {
		writeJSON(w, 429, map[string]any{"error": "Too many watch parties are open; end one first"})
		return
	}
	p := &partyRoom{Code: partyCode(), HostID: u.ID, EntryID: e.ID, Title: e.Media.Title, media: e.Media, File: f, FileName: files[f].Name,
		Pos: 0, At: time.Now(), members: map[string]*partyMember{}, empty: time.Now()}
	partyRooms[p.Code] = p
	core.Logf("Watch party %s started by %s for %q", p.Code, u.Username, e.Media.Title)
	writeJSON(w, 200, map[string]any{"code": p.Code})
}

// setFile moves the room to another file, from the start, paused
// (partyMu held).
func (p *partyRoom) setFile(f int, name string) {
	if p.File == f {
		return
	}
	p.File, p.FileName, p.Pos, p.At, p.Playing = f, name, 0, time.Now(), false
	p.Held = false
	for _, m := range p.members {
		m.waiting, m.late = false, false
	}
	p.Seq++
	p.broadcast("file")
}

// partyFile: POST /party/{code}/file (f) — the host went to another file
// (Next episode…): everyone follows.
func (s *Server) partyFile(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	partyMu.Lock()
	p := getParty(r.PathValue("code"))
	if p == nil || p.HostID != u.ID {
		partyMu.Unlock()
		writeJSON(w, 404, map[string]any{"error": "That watch party has ended"})
		return
	}
	entryID := p.EntryID
	partyMu.Unlock()
	e, err := s.Store.GetEntry(u.ID, entryID)
	if err != nil {
		writeJSON(w, 404, map[string]any{"error": "That entry isn't in your library any more"})
		return
	}
	files, _, err := s.entryMediaFiles(e)
	f := formInt(r, "f")
	if err != nil || f < 0 || f >= len(files) || files[f].Kind != "video" {
		writeJSON(w, 400, map[string]any{"error": "Only videos can be watched together"})
		return
	}
	partyMu.Lock()
	if p = getParty(r.PathValue("code")); p != nil {
		p.setFile(f, files[f].Name)
	}
	partyMu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}

// partyState: POST /party/{code}/state (action play|pause|seek, pos) —
// someone pressed play or pause or moved the position.
func (s *Server) partyState(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	pos, err := strconv.ParseFloat(r.FormValue("pos"), 64)
	if err != nil || pos < 0 || pos > 48*3600 || math.IsNaN(pos) {
		writeJSON(w, 400, map[string]any{"error": "bad position"})
		return
	}
	partyMu.Lock()
	defer partyMu.Unlock()
	p := getParty(r.PathValue("code"))
	if p == nil || !p.hasUser(u.ID) {
		writeJSON(w, 404, map[string]any{"error": "That watch party has ended"})
		return
	}
	if f := r.FormValue("file"); f != "" && f != strconv.Itoa(p.File) {
		writeJSON(w, 409, map[string]any{"error": "The party moved to another file"})
		return
	}
	switch r.FormValue("action") {
	case "play":
		if p.Held { // "go on without them"
			for _, m := range p.members {
				m.late = m.late || m.waiting
			}
		}
		p.Playing, p.Held = true, false
	case "pause":
		p.Playing, p.Held = false, false
	case "seek":
	default:
		writeJSON(w, 400, map[string]any{"error": "unknown action"})
		return
	}
	p.Pos, p.At, p.By = pos, time.Now(), u.DisplayName()
	p.Seq++
	p.broadcast(r.FormValue("action"))
	writeJSON(w, 200, map[string]any{"ok": true, "seq": p.Seq})
}

// partyWait: POST /party/{code}/wait (page, on) — a page's video ran dry
// (on=1) or can play again. The others stand still meanwhile, as in Jellyfin's
// SyncPlay, but never longer than partyPatience.
func (s *Server) partyWait(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	partyMu.Lock()
	defer partyMu.Unlock()
	p := getParty(r.PathValue("code"))
	var m *partyMember
	if p != nil {
		m = p.members[r.FormValue("page")]
	}
	if m == nil || m.UserID != u.ID {
		writeJSON(w, 404, map[string]any{"error": "That watch party has ended"})
		return
	}
	on := r.FormValue("on") == "1"
	if on != m.waiting {
		m.waiting = on
		m.since++
		if !on {
			m.late = false
		} else {
			n := m.since
			time.AfterFunc(partyPatience, func() {
				partyMu.Lock()
				defer partyMu.Unlock()
				if m.waiting && m.since == n && !m.late {
					m.late = true
					if p.hold() {
						p.broadcast("ready")
					}
				}
			})
		}
		if p.hold() {
			if p.Held {
				p.broadcast("wait")
			} else {
				p.broadcast("ready")
			}
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// partyClock: GET /party/clock — the server's time, so that a page can tell
// how far its own clock is off and how long a message takes to arrive.
func (s *Server) partyClock(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"now": time.Now().UnixMilli()})
}

func (p *partyRoom) hasUser(id int64) bool {
	if p.HostID == id {
		return true
	}
	for _, m := range p.members {
		if m.UserID == id {
			return true
		}
	}
	return false
}

// partyEnd: POST /party/{code}/end — the host ends it for everyone.
func (s *Server) partyEnd(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	partyMu.Lock()
	defer partyMu.Unlock()
	p := getParty(r.PathValue("code"))
	if p == nil || p.HostID != u.ID {
		writeJSON(w, 404, map[string]any{"error": "That watch party has ended"})
		return
	}
	p.broadcast("end")
	for _, m := range p.members {
		close(m.ch)
	}
	p.members = map[string]*partyMember{}
	delete(partyRooms, p.Code)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// partyEvents: GET /party/{code}/events — a stream of the room's state
// (server-sent events) for as long as the page is open; being connected is
// being in the room.
func (s *Server) partyEvents(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	partyMu.Lock()
	p := getParty(r.PathValue("code"))
	if p == nil || u.Limits.Hides(p.media) {
		partyMu.Unlock()
		http.Error(w, "That watch party has ended", http.StatusNotFound)
		return
	}
	if len(p.members) >= partyMaxPeople {
		partyMu.Unlock()
		http.Error(w, "This watch party is full", http.StatusTooManyRequests)
		return
	}
	m := &partyMember{ID: partyMemberID(), UserID: u.ID, Name: u.DisplayName(), Host: u.ID == p.HostID, ch: make(chan []byte, 16)}
	hello, _ := json.Marshal(map[string]string{"type": "hello", "page": m.ID})
	m.ch <- hello
	p.members[m.ID] = m
	p.broadcast("people")
	partyMu.Unlock()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = fmt.Fprintf(w, "retry: 3000\n\n")
	fl.Flush()
	leave := func() {
		partyMu.Lock()
		defer partyMu.Unlock()
		if cur := getParty(p.Code); cur != nil {
			if _, in := cur.members[m.ID]; in {
				delete(cur.members, m.ID)
				close(m.ch)
				if len(cur.members) == 0 {
					cur.empty = time.Now()
				}
				if cur.hold() { // it was the one everybody waited for
					cur.broadcast("ready")
				} else {
					cur.broadcast("people")
				}
			}
		}
	}
	defer leave()
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-m.ch:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", msg); err != nil {
				return
			}
			fl.Flush()
		case <-tick.C:
			if _, err := fmt.Fprintf(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

// partyHostFile finds the room's file on the host's side, checked against
// the host's media folders.
func (s *Server) partyHostFile(code string) (MediaFile, bool) {
	partyMu.Lock()
	p := getParty(code)
	if p == nil {
		partyMu.Unlock()
		return MediaFile{}, false
	}
	hostID, entryID, f := p.HostID, p.EntryID, p.File
	partyMu.Unlock()
	host, err := s.Store.GetUser(hostID)
	if err != nil {
		return MediaFile{}, false
	}
	e, err := s.Store.GetEntry(hostID, entryID)
	if err != nil || e.LocalPath == "" || !s.pathAllowed(host, e.LocalPath) {
		return MediaFile{}, false
	}
	files, _, err := s.entryMediaFiles(e)
	if err != nil || f < 0 || f >= len(files) || files[f].Kind != "video" {
		return MediaFile{}, false
	}
	return files[f], true
}

// partyMedia: GET /party/{code}/media — the room's video, for everyone in it.
func (s *Server) partyMedia(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	partyMu.Lock()
	p := getParty(r.PathValue("code"))
	in := p != nil && p.hasUser(u.ID) && !u.Limits.Hides(p.media)
	partyMu.Unlock()
	if !in {
		http.NotFound(w, r)
		return
	}
	f, ok := s.partyHostFile(r.PathValue("code"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	lp, ok := localFile(f.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	fh, err := os.Open(lp) // #nosec G304 -- localFile: a clean full path rebuilt from its drive; partyHostFile checked the host's pathAllowed
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer fh.Close()
	st, _ := fh.Stat()
	if strings.EqualFold(filepath.Ext(f.Name), ".mkv") {
		w.Header().Set("Content-Type", "video/webm") // lets Chromium-based browsers try to play Matroska
	}
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, f.Name, st.ModTime(), fh)
}

// partyPage: GET /party/{code} — join a watch party; GET /party lists
// yours and lets you type a code.
func (s *Server) partyPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	code := strings.ToLower(strings.TrimSpace(r.PathValue("code")))
	if code == "" {
		code = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("code")))
	}
	data := map[string]any{"Code": code}
	partyMu.Lock()
	sweepParties()
	var mine []map[string]any
	for _, p := range partyRooms {
		if p.HostID == u.ID {
			mine = append(mine, map[string]any{"Code": p.Code, "Title": p.Title, "File": p.FileName, "People": len(p.members), "EntryID": p.EntryID, "FileIdx": p.File})
		}
	}
	p := getParty(code)
	if p != nil && u.Limits.Hides(p.media) {
		p = nil // like one that has ended: its title isn't shown
	}
	if p != nil {
		data["Room"] = map[string]any{"Code": p.Code, "Title": p.Title, "FileName": p.FileName, "Host": p.HostID == u.ID, "EntryID": p.EntryID, "File": p.File}
	}
	partyMu.Unlock()
	data["Mine"] = mine
	if code != "" && p == nil {
		data["Gone"] = true
	}
	// the host watches in their own player, which keeps the party
	if p != nil && p.HostID == u.ID {
		http.Redirect(w, r, fmt.Sprintf("/play/%d?f=%d&party=%s", p.EntryID, p.File, p.Code), http.StatusSeeOther)
		return
	}
	s.render(w, "party", s.page(r, "Watch party", "party", data))
}
