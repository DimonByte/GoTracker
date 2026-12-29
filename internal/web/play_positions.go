package web

import (
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Continue on another device: the players save where you stopped (every few
// seconds while playing, and on pause), with a name for the device, so the
// same title opened on a phone, another PC or the TV view can offer
// "Continue from 12:34 (on your phone)".

// spotFrom: a spot nearer the start or the end than this (seconds) isn't one to
// go back to. The players use the same number.
const spotFrom = 30

// deviceName is a short, readable name for the device a request came from.
// i18n: text
func deviceName(ua string, tv bool) string {
	if tv {
		return "the TV view"
	}
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "iphone"):
		return "your iPhone"
	case strings.Contains(l, "ipad"):
		return "your iPad"
	case strings.Contains(l, "android") && strings.Contains(l, "mobile"):
		return "your phone"
	case strings.Contains(l, "android"):
		return "your tablet"
	case strings.Contains(l, "cros"):
		return "a Chromebook"
	case strings.Contains(l, "windows"):
		return "a Windows PC"
	case strings.Contains(l, "macintosh"), strings.Contains(l, "mac os"):
		return "a Mac"
	case strings.Contains(l, "linux"):
		return "a Linux PC"
	}
	return "another device"
}

// playPosSave: POST /play/pos — entry, f (file index), file (path in the
// entry's folder), ep, pos and dur (seconds), device (this browser's id), tv.
func (s *Server) playPosSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.FormValue("entry"), 10, 64)
	if _, err := s.Store.GetEntry(u.ID, id); err != nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	file := strings.TrimSpace(r.FormValue("file"))
	pos, _ := strconv.ParseFloat(r.FormValue("pos"), 64)
	dur, _ := strconv.ParseFloat(r.FormValue("dur"), 64)
	if file == "" || len(file) > 1000 || pos < 0 || pos > 1e6 || dur < 0 || dur > 1e6 {
		writeJSON(w, 400, map[string]string{"error": "bad position"})
		return
	}
	fi, _ := strconv.Atoi(r.FormValue("f"))
	ep, _ := strconv.Atoi(r.FormValue("ep"))
	dev := strings.TrimSpace(r.FormValue("device"))
	if len(dev) > 64 {
		dev = dev[:64]
	}
	p := core.PlayPos{EntryID: id, File: file, FileIndex: fi, Episode: ep, Pos: pos, Dur: dur,
		Device: deviceName(r.UserAgent(), r.FormValue("tv") == "1"), DeviceID: dev}
	// only opened again, or the first seconds looked at: the spot it was left at
	// before stays, so it can still be offered
	if was, ok := s.Store.PlayPosFor(u.ID, id, file); ok && pos < spotFrom && was.Pos >= spotFrom && was.Pos < was.Dur-spotFrom {
		writeJSON(w, 200, map[string]bool{"ok": true, "kept": true})
		return
	}
	if err := s.Store.SavePlayPos(u.ID, p); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// playPosGet: GET /play/pos?entry=&file= — where this file stopped last, on
// which device and how long ago; also the entry's latest file when that's a
// different one ("latest").
func (s *Server) playPosGet(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.URL.Query().Get("entry"), 10, 64)
	if _, err := s.Store.GetEntry(u.ID, id); err != nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	out := map[string]any{}
	if p, ok := s.Store.PlayPosFor(u.ID, id, r.URL.Query().Get("file")); ok {
		out["here"] = p
		out["ago"] = agoText(p.Updated)
	}
	if p, ok := s.Store.LatestPlayPos(u.ID, id); ok {
		out["latest"] = p
		out["latest_ago"] = agoText(p.Updated)
	}
	writeJSON(w, 200, out)
}

// agoText says how long ago an RFC 3339 time was ("5 minutes ago").
func agoText(t string) string {
	at, err := time.Parse(time.RFC3339, t)
	if err != nil {
		return ""
	}
	d := time.Since(at)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		n := int(d.Minutes())
		return pluralN(n, "minute") + " ago"
	case d < 48*time.Hour:
		n := int(d.Hours())
		return pluralN(n, "hour") + " ago"
	}
	return pluralN(int(d.Hours()/24), "day") + " ago"
}

func pluralN(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// playDamaged: POST /play/damaged — the player stepped over a damaged part of a
// file (frames or sound the browser couldn't decode). It's written to the log
// and the person gets a notification, once per spot, so a broken file doesn't
// go unnoticed. Fields: entry, file (path under the entry's folder), f (index),
// at and to (seconds), tv ("1" from the TV player).
func (s *Server) playDamaged(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.FormValue("entry"), 10, 64)
	e, err := s.Store.GetEntry(u.ID, id)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "not found"})
		return
	}
	file := strings.TrimSpace(r.FormValue("file"))
	at, _ := strconv.ParseFloat(r.FormValue("at"), 64)
	to, _ := strconv.ParseFloat(r.FormValue("to"), 64)
	if file == "" || len(file) > 1000 || at < 0 || at > 1e6 || to < at || to > 1e6 {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	fi, _ := strconv.Atoi(r.FormValue("f"))
	name := filepath.Base(filepath.FromSlash(file))
	log.Printf("playback: damaged data in %q (entry %d) at %s, skipped to %s", file, id, clockTime(at), clockTime(to))
	n := core.Notification{
		Kind:  "error",
		Title: "Damaged part in " + name,
		Body: fmt.Sprintf("%s: the video couldn't be played at %s (damaged frames or sound), so the player skipped to %s. The file may be corrupted; a fresh copy fixes it.",
			e.Media.Title, clockTime(at), clockTime(to)),
		Link: fmt.Sprintf("/play/%d?f=%d", id, fi),
	}
	// once per spot (10-second steps), however often it's played
	s.notify(u.ID, n, fmt.Sprintf("damaged:%d:%s:%d", id, file, int(at)/10))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// clockTime: 427 → "7:07", 3725 → "1:02:05".
func clockTime(sec float64) string {
	t := int(sec)
	h, m, x := t/3600, t/60%60, t%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, x)
	}
	return fmt.Sprintf("%d:%02d", m, x)
}
