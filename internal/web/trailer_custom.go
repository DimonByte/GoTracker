package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"gotracker/internal/core"
)

// A title's trailer can be set by hand (entry page → Trailer → "Change
// video") when the one found is missing or wrong. It's kept apart from the
// trailer the metadata sites give ("trailer"), so refreshing the metadata
// doesn't undo it. "none" means: this title has no video, don't look for one.
const customTrailerKey = "trailer_custom"

// normTrailerURL turns a YouTube or Niconico link (watch page, short link,
// Shorts or embed) into the player address GoTracker shows.
func normTrailerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if reYouTubeID.MatchString(raw) {
		return "https://www.youtube-nocookie.com/embed/" + raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("paste a YouTube or Niconico link")
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	id := ""
	switch host {
	case "youtube.com", "youtube-nocookie.com", "music.youtube.com":
		switch {
		case parts[0] == "watch":
			id = u.Query().Get("v")
		case len(parts) >= 2 && (parts[0] == "embed" || parts[0] == "shorts" || parts[0] == "live" || parts[0] == "v"):
			id = parts[1]
		}
	case "youtu.be":
		id = parts[0]
	case "nicovideo.jp", "embed.nicovideo.jp", "nico.ms", "sp.nicovideo.jp":
		v := parts[len(parts)-1]
		if reNicoID.MatchString(v) {
			return "https://embed.nicovideo.jp/watch/" + v, nil
		}
		return "", errors.New("that Niconico link doesn't name a video (sm…, so… or nm…)")
	}
	if reYouTubeID.MatchString(id) {
		return "https://www.youtube-nocookie.com/embed/" + id, nil
	}
	return "", errors.New("paste a YouTube or Niconico video link")
}

// customTrailer is the trailer set by hand (set = something was chosen,
// including "no video").
func customTrailer(m *core.Media) (u string, set bool) {
	if m == nil || m.Extra == nil {
		return "", false
	}
	v := m.Extra[customTrailerKey]
	switch {
	case v == "":
		return "", false
	case v == "none":
		return "", true
	}
	return v, true
}

// trailerOf is the title's own trailer: the one set by hand, else the one the
// metadata sites gave.
func trailerOf(m *core.Media) string {
	if v, set := customTrailer(m); set {
		return v
	}
	if m == nil || m.Extra == nil {
		return ""
	}
	return m.Extra["trailer"]
}

// entryTrailerSet: POST /entry/{id}/trailer — url = a YouTube / Niconico link,
// or action = none (no video) / auto (back to the one found automatically).
func (s *Server) entryTrailerSet(w http.ResponseWriter, r *http.Request) {
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	back := fmt.Sprintf("/entry/%d", e.ID)
	val, msg := "", ""
	switch r.FormValue("action") {
	case "none":
		val, msg = "none", "This title now shows no video"
	case "auto":
		val, msg = "", "Back to the video found automatically"
	default:
		v, err := normTrailerURL(r.FormValue("url"))
		if err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		val, msg = v, "Video link saved"
	}
	var err error
	if val == "" {
		_, err = s.Store.DB.Exec(`UPDATE media SET extra=json_remove(CASE WHEN json_valid(extra) THEN extra ELSE '{}' END, '$.trailer_custom') WHERE id=?`, e.MediaID)
	} else {
		_, err = s.Store.DB.Exec(`UPDATE media SET extra=json_set(CASE WHEN json_valid(extra) THEN extra ELSE '{}' END, '$.trailer_custom', ?) WHERE id=?`, val, e.MediaID)
	}
	if err != nil {
		redirectMsg(w, r, back, "", "Couldn't save: "+err.Error())
		return
	}
	redirectMsg(w, r, back, msg, "")
}
