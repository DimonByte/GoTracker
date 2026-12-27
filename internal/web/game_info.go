package web

import (
	"context"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// What the Games library knows about a game besides its metadata: whether it
// is still installed, the disk space it takes, how long it takes to finish and
// whether you own it in two stores.

var gameTypes = []core.MediaType{core.Game, core.VN, core.Mod}

func (s *Server) linkedGames(u *core.User) []*core.Entry {
	es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Types: gameTypes, HasLocal: true, Limit: 100000})
	return es
}

// checkInstalled looks whether the linked games' folders are there.
func (s *Server) checkInstalled(u *core.User) {
	known := s.Store.DiskSizes(u.ID)
	for _, e := range s.linkedGames(u) {
		if !s.pathAllowed(u, e.LocalPath) {
			continue
		}
		_, err := os.Stat(e.LocalPath)
		gone := err != nil && os.IsNotExist(err)
		if d, ok := known[e.ID]; !ok && gone || ok && d.Gone != gone {
			s.Store.SetDiskGone(e.ID, e.LocalPath, gone)
		}
	}
}

// gameFolder is the folder whose size counts for a game linked to p: a
// program file stands for the folder it is in, unless that is a whole drive
// or a media folder with other things in it ("" = count the file alone).
func (s *Server) gameFolder(p string) string {
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return p
	}
	dir := filepath.Dir(p)
	if filepath.Dir(dir) == dir {
		return ""
	}
	for _, r := range s.mediaRoots() {
		if pathUnder(r, dir) { // the folder is a media folder, or has one in it
			return ""
		}
	}
	return dir
}

// measureGame works out what one game takes and keeps it.
func (s *Server) measureGame(ctx context.Context, e *core.Entry, limit time.Duration) (int64, bool) {
	if _, err := os.Stat(e.LocalPath); err != nil {
		if os.IsNotExist(err) {
			s.Store.SetDiskGone(e.ID, e.LocalPath, true)
		}
		return 0, false
	}
	n := int64(0)
	if dir := s.gameFolder(e.LocalPath); dir == "" {
		n = fileSize(e.LocalPath)
	} else {
		var partial bool
		if n, _, partial = dirSize(ctx, dir, time.Now().Add(limit)); partial {
			return n, false
		}
	}
	s.Store.SetDiskSize(e.ID, e.LocalPath, n)
	return n, true
}

var measuring sync.Map // user id → true while a pass runs

// measureGames fills in missing and week-old sizes in the background.
func (s *Server) measureGames(u *core.User) {
	if _, busy := measuring.LoadOrStore(u.ID, true); busy {
		return
	}
	go func() {
		defer measuring.Delete(u.ID)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		old := time.Now().AddDate(0, 0, -7).UTC().Format(time.RFC3339)
		known := s.Store.DiskSizes(u.ID)
		for _, e := range s.linkedGames(u) {
			if d := known[e.ID]; ctx.Err() != nil || d.Gone || d.At > old || !s.pathAllowed(u, e.LocalPath) {
				continue
			}
			s.measureGame(ctx, e, 2*time.Minute)
		}
	}()
}

// entryDisk: GET /entry/{id}/disk — what a game takes, measured now.
func (s *Server) entryDisk(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if e.LocalPath == "" || !core.GameType(e.Media.Type) || !s.pathAllowed(u, e.LocalPath) {
		writeJSON(w, 404, map[string]string{"error": "no folder linked"})
		return
	}
	n, done := s.measureGame(r.Context(), e, 25*time.Second)
	if !done && n == 0 {
		writeJSON(w, 200, map[string]any{"gone": true, "text": "Not installed any more"})
		return
	}
	text := humanBytes(n) + " on disk"
	if !done {
		text = "Over " + text
	}
	writeJSON(w, 200, map[string]any{"bytes": n, "text": text})
}

// ---------- how long to beat ----------

type beatView struct {
	core.BeatTimes
	Typed   bool
	Played  int // minutes you have played
	Pct     int // of the usual time
	Left    int
	CanFind bool // IGDB is set up, so the times can be looked up
}

// Hours is a time as the form shows it ("12.5").
func (b beatView) Hours(min int) string {
	if min <= 0 {
		return ""
	}
	return strconv.FormatFloat(math.Round(float64(min)/6)/10, 'f', -1, 64)
}

type beatFinder interface {
	TimesToBeat(ctx context.Context, id, title string, year int) (core.BeatTimes, error)
}

func (s *Server) beatFinder(ctx context.Context) beatFinder {
	p := s.Reg.Get("igdb")
	if p == nil || s.adminOff(p) || !s.Reg.Enabled(ctx, p) {
		return nil
	}
	f, _ := p.(beatFinder)
	return f
}

func mediaBeatTimes(m *core.Media) core.BeatTimes {
	n := func(k string) int { v, _ := strconv.Atoi(m.Extra[k]); return max(v, 0) }
	return core.BeatTimes{Fast: n("beat_fast"), Main: n("beat_main"), Full: n("beat_full"), Source: "IGDB"}
}

func (s *Server) beatFor(ctx context.Context, u *core.User, e *core.Entry) *beatView {
	v := &beatView{BeatTimes: s.Store.UserBeatTimes(u.ID, e.MediaID), Played: e.PlaytimeMin}
	v.Typed = v.Any()
	if !v.Typed {
		v.BeatTimes = mediaBeatTimes(e.Media)
	}
	v.CanFind = s.beatFinder(ctx) != nil
	goal := v.Main
	if goal == 0 {
		goal = v.Fast
	}
	if goal == 0 {
		goal = v.Full
	}
	if goal > 0 && v.Played > 0 {
		v.Pct = min(100, v.Played*100/goal)
		if e.Status != core.Completed {
			v.Left = max(0, goal-v.Played)
		}
	}
	return v
}

// entryBeat: POST /entry/{id}/beat — type the times, forget them (all empty),
// or look them up at IGDB (act=find).
func (s *Server) entryBeat(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	back := "/entry/" + itoa(e.ID) + "#beat"
	if r.FormValue("act") == "find" {
		f := s.beatFinder(r.Context())
		if f == nil {
			redirectMsg(w, r, back, "", "IGDB isn't set up: an admin adds its free key under Data Providers")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		b, err := f.TimesToBeat(ctx, e.Media.ExtID("igdb"), e.Media.Title, e.Media.Year)
		if err != nil {
			redirectMsg(w, r, back, "", "Couldn't get the times: "+err.Error())
			return
		}
		if !b.Any() {
			redirectMsg(w, r, back, "", "IGDB has no times for this game yet. You can type them in yourself")
			return
		}
		if err := s.Store.SetMediaExtra(e.MediaID, map[string]string{"beat_fast": strconv.Itoa(b.Fast), "beat_main": strconv.Itoa(b.Main), "beat_full": strconv.Itoa(b.Full)}); err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		redirectMsg(w, r, back, "Times to beat added", "")
		return
	}
	mins := func(k string) int {
		h := parseFloat(strings.Replace(strings.TrimSpace(r.FormValue(k)), ",", ".", 1))
		if !(h > 0 && h <= 10000) {
			return 0
		}
		return int(math.Round(h * 60))
	}
	b := core.BeatTimes{Fast: mins("fast"), Main: mins("main"), Full: mins("full")}
	if err := s.Store.SaveUserBeatTimes(u.ID, e.MediaID, b); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	if !b.Any() {
		redirectMsg(w, r, back, "Your times were removed", "")
		return
	}
	redirectMsg(w, r, back, "Times to beat saved", "")
}

// gameExtras is what the entry page shows for a game.
func (s *Server) gameExtras(ctx context.Context, u *core.User, e *core.Entry, copies []*core.InventoryItem, data map[string]any) {
	if !core.GameType(e.Media.Type) {
		return
	}
	data["Beat"] = s.beatFor(ctx, u, e)
	if st := core.StoresOwned(e, copies); len(st) > 1 {
		data["ManyStores"] = joinAnd(st)
	}
	if e.LocalPath != "" {
		d := s.Store.DiskSizes(u.ID)[e.ID]
		data["Disk"] = map[string]any{"Known": d.Bytes > 0, "Bytes": d.Bytes, "Gone": d.Gone}
	}
}

// joinAnd writes a list as a sentence does: "Steam, Epic Games and GOG".
func joinAnd(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}
