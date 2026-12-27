package web

import (
	"bytes"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Play now: every title with videos or music on this computer, as a
// library. Picking one shows its episodes / tracks (the next one first),
// and picking one of those opens the player.

// the Music tab: artist → albums → tracks
type playArtist struct {
	Name   string
	Albums []playAlbum
}

type playAlbum struct {
	T      playTile
	Tracks []playerTrack
}

type playTile struct {
	E      *core.Entry
	Videos int
	Audio  int
	Subbed int    // videos with a subtitle file next to them
	Next   int    // the file to play next (the episode after your progress)
	Label  string // "Play ep 4", "Play", "Listen"
}

type playFile struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Episode int    `json:"episode"`
	Kind    string `json:"kind"`
	Seen    bool   `json:"seen"`
	Next    bool   `json:"next"`
	Subs    int    `json:"subs,omitempty"` // subtitle files found for it
}

// playable lists the video and audio files of e that are not hidden.
func (s *Server) playable(u *core.User, e *core.Entry) []MediaFile {
	if e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		return nil
	}
	if t := e.Media.Type; t == core.Game || t == core.VN || t == core.Mod || t == core.Book || t == core.Comic || t == core.Manga {
		return nil // a game's soundtrack or a book's extras aren't what you'd play
	}
	files, _, err := s.entryMediaFiles(e)
	if err != nil {
		return nil
	}
	var out []MediaFile
	for _, f := range files {
		if !f.Hidden && (f.Kind == "video" || f.Kind == "audio") {
			out = append(out, f)
		}
	}
	return out
}

// nextFile is the file to play next: the episode after your progress, else the first.
func nextFile(e *core.Entry, files []MediaFile) int {
	for _, f := range files {
		if f.Episode > 0 && f.Episode == e.Progress+1 {
			return f.Index
		}
	}
	if len(files) > 0 {
		return files[0].Index
	}
	return -1
}

// playNowPage: GET /playnow
func (s *Server) playNowPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	qv := r.URL.Query()
	f := core.EntryFilter{UserID: u.ID, HasLocal: true, Sort: "updated", NoAdult: !u.Settings.ShowAdult, Limit: 100000}
	entries, _, _ := s.Store.ListEntries(f)
	want := core.MediaType(qv.Get("type"))
	q := strings.ToLower(strings.TrimSpace(qv.Get("q")))
	counts := map[string]int{}
	var tiles []playTile
	tracksOf := map[int64][]MediaFile{} // music: the files, for the track lists
	total := 0
	for _, e := range entries {
		files := s.playable(u, e)
		if len(files) == 0 {
			continue
		}
		counts[string(e.Media.Type)]++
		total++
		if (want.Valid() && e.Media.Type != want) || (q != "" && !strings.Contains(strings.ToLower(e.Media.Title), q)) {
			continue
		}
		t := playTile{E: e, Next: nextFile(e, files)}
		if want == core.MediaType("music") {
			tracksOf[e.ID] = files
		}
		for _, f := range files {
			if f.Kind == "video" {
				t.Videos++
				if len(f.Subs) > 0 {
					t.Subbed++
				}
			} else {
				t.Audio++
			}
		}
		t.Label = "Play"
		if t.Videos == 0 {
			t.Label = "Listen"
		}
		for _, f := range files {
			if f.Index == t.Next && f.Episode > 0 && t.Videos > 1 {
				t.Label = fmt.Sprintf("Play ep %d", f.Episode)
			}
		}
		tiles = append(tiles, t)
	}
	order := qv.Get("sort")
	if order != "title" && order != "changed" {
		order = "played"
		at := s.Store.LastPlayed(u.ID)
		sort.SliceStable(tiles, func(i, j int) bool { return at[tiles[i].E.ID] > at[tiles[j].E.ID] })
	}
	if order == "title" {
		sort.SliceStable(tiles, func(i, j int) bool {
			return strings.ToLower(tiles[i].E.Media.Title) < strings.ToLower(tiles[j].E.Media.Title)
		})
	}
	// Basic (the grid) or Theatre (rows); the last one picked is remembered
	view := qv.Get("view")
	vk := "playnow_view:" + itoa(u.ID)
	if view == "basic" || view == "theatre" {
		if view != s.Store.GetSetting(vk) {
			_ = s.Store.SetSetting(vk, view)
		}
	} else {
		view = s.Store.GetSetting(vk)
	}
	data := map[string]any{
		"Tiles": tiles, "Counts": counts, "Total": total, "Type": string(want), "Q": qv.Get("q"), "Sort": order, "View": view,
	}
	if want == core.MediaType("music") && view != "theatre" {
		data["Artists"] = musicByArtist(tiles, tracksOf)
	}
	if view == "theatre" {
		es := make([]*core.Entry, 0, len(tiles))
		for _, t := range tiles {
			es = append(es, t.E)
		}
		data["Hero"], data["Rows"] = theatreRows(es, false)
	}
	s.render(w, "playnow", s.page(r, "Play now", "playnow", data))
}

// playNowFiles: GET /playnow/{id} — the episodes / tracks of one title (JSON).
func (s *Server) playNowFiles(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	files := s.playable(u, e)
	next := nextFile(e, files)
	out := make([]playFile, 0, len(files))
	for _, f := range files {
		out = append(out, playFile{Index: f.Index, Name: f.Name, Episode: f.Episode, Kind: f.Kind,
			Seen: f.Episode > 0 && f.Episode <= e.Progress, Next: f.Index == next, Subs: len(f.Subs)})
	}
	res := map[string]any{"title": e.Media.Title, "id": strconv.FormatInt(e.ID, 10), "files": out}
	if c := s.playContinue(u, e, files, next); c != nil {
		res["cont"] = c
	}
	// ?html=1: the list as the video player draws it (pictures, names,
	// lengths, and groups when an episode has more than one file)
	if r.URL.Query().Get("html") == "1" && len(files) > 1 {
		var cur MediaFile
		for _, f := range files {
			if f.Index == next {
				cur = f
			}
		}
		d := map[string]any{"E": e, "Files": files, "Cur": next, "Eps": episodesByAbs(s.Store.MediaEpisodes(e.MediaID))}
		if pl := playlistGroups(files, fileGroups(files), cur); len(pl) > 1 {
			d["Groups"] = pl
		}
		var b bytes.Buffer
		if err := s.pages["player"].ExecuteTemplate(&b, "playDlgList", d); err == nil {
			res["html"] = b.String()
		} else {
			core.Logf("Play list: %v", err)
		}
	}
	writeJSON(w, 200, res)
}

// playContinue is the button at the top of a title's episode window: the file
// played last at the time it stopped, or the next episode when that one was
// seen to the end. nil before anything was played or watched.
func (s *Server) playContinue(u *core.User, e *core.Entry, files []MediaFile, next int) map[string]any {
	name := func(f MediaFile) string {
		if f.Episode > 0 {
			return f.EpLong()
		}
		return f.ListLabel()
	}
	if p, ok := s.Store.LatestPlayPos(u.ID, e.ID); ok && p.Pos >= 5 && (p.Dur <= 0 || p.Pos < p.Dur*0.95) && (p.Episode == 0 || p.Episode > e.Progress) {
		for _, f := range files {
			if filepath.ToSlash(f.Rel) == p.File {
				return map[string]any{"title": "Continue where you left off?", "text": name(f) + " at " + clockTime(p.Pos), "url": fmt.Sprintf("/play/%d?f=%d&t=%d", e.ID, f.Index, int(p.Pos))}
			}
		}
	}
	if e.Progress > 0 {
		for _, f := range files {
			if f.Index == next && f.Episode == e.Progress+1 {
				return map[string]any{"title": "Continue where you left off?", "text": name(f), "url": fmt.Sprintf("/play/%d?f=%d", e.ID, f.Index)}
			}
		}
	}
	return nil
}

// musicByArtist groups albums by artist (A to Z), each artist's albums by
// title, and lists each album's tracks in album order.
func musicByArtist(tiles []playTile, files map[int64][]MediaFile) []playArtist {
	idx := map[string]int{}
	var out []playArtist
	for _, t := range tiles {
		name := "Unknown artist"
		if m := t.E.Media; m != nil && len(m.Creators) > 0 && strings.TrimSpace(m.Creators[0].Name) != "" {
			name = strings.TrimSpace(m.Creators[0].Name)
		}
		key := strings.ToLower(name)
		i, ok := idx[key]
		if !ok {
			i = len(out)
			idx[key] = i
			out = append(out, playArtist{Name: name})
		}
		out[i].Albums = append(out[i].Albums, playAlbum{T: t, Tracks: albumTracks(t.E.ID, files[t.E.ID], name)})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	for _, a := range out {
		sort.SliceStable(a.Albums, func(i, j int) bool {
			return strings.ToLower(a.Albums[i].T.E.Media.Title) < strings.ToLower(a.Albums[j].T.E.Media.Title)
		})
	}
	return out
}
