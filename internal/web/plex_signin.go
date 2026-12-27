package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	apis "gotracker/internal/apis"
	"gotracker/internal/core"
)

// plexPins remembers which user started which Plex sign-in, so one user can't
// pick up the token of a sign-in someone else approved.
var (
	plexPinsMu sync.Mutex
	plexPins   = map[int64]plexPinOwner{}
)

type plexPinOwner struct {
	user int64
	at   time.Time
}

// plexClientID is this server's Plex client identifier (made once).
func (s *Server) plexClientID() string {
	id := s.Store.GetSetting("plex_client_id")
	if id == "" {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		id = "gotracker-" + hex.EncodeToString(b)
		_ = s.Store.SetSetting("plex_client_id", id)
	}
	return id
}

// plexPinStart begins "Sign in with Plex": the page opens the returned URL and
// polls plexPinCheck until the user approved it.
func (s *Server) plexPinStart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	id, auth, err := apis.PlexPin(ctx, s.plexClientID())
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	plexPinsMu.Lock()
	for k, v := range plexPins { // sign-ins expire on plex.tv after 30 minutes
		if time.Since(v.at) > 30*time.Minute {
			delete(plexPins, k)
		}
	}
	plexPins[id] = plexPinOwner{s.currentUser(r).ID, time.Now()}
	plexPinsMu.Unlock()
	writeJSON(w, 200, map[string]any{"id": id, "url": auth})
}

// plexPinCheck saves the Plex token (and the first server found) once the
// sign-in is approved.
func (s *Server) plexPinCheck(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	plexPinsMu.Lock()
	owner, ok := plexPins[id]
	plexPinsMu.Unlock()
	if !ok || owner.user != u.ID {
		writeJSON(w, 404, map[string]string{"error": "unknown sign-in — start it again"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	tok, err := apis.PlexPinToken(ctx, s.plexClientID(), id)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	if tok == "" {
		writeJSON(w, 200, map[string]any{"waiting": true})
		return
	}
	server := ""
	for _, a := range s.Store.SyncAccounts(u.ID) {
		if a.Provider == "plex" {
			server = a.Username
		}
	}
	if list, err := apis.PlexServers(ctx, s.plexClientID(), tok); err == nil && len(list) > 0 {
		// a server shared with you takes its own token, not your account's
		if server == "" {
			server, tok = list[0].URL, list[0].Token
		} else {
			for _, sv := range list {
				if strings.EqualFold(strings.TrimRight(server, "/"), strings.TrimRight(sv.URL, "/")) {
					tok = sv.Token
				}
			}
		}
	}
	plexPinsMu.Lock()
	delete(plexPins, id) // a sign-in is used once
	plexPinsMu.Unlock()
	if err := s.Store.SaveSyncAccount(&core.SyncAccount{UserID: u.ID, Provider: "plex", Username: server, Token: tok}); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"done": true, "server": server})
}
