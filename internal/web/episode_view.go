package web

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"time"

	"gotracker/internal/core"
)

// ---------- episodes: what the Episodes tab and the episode window share ----------

// epTab is one tab over a list of episodes: a season, a hundred episodes of a
// long show, or one kind of file (Dubbed, Subbed).
type epTab struct {
	Key, Label string
	N, Seen    int
	On         bool
}

// tabShut reports whether a tab isn't the open one.
func tabShut(tabs []epTab, key string) bool {
	for _, t := range tabs {
		if t.On {
			return t.Key != key
		}
	}
	return false
}

// Done reports whether everything in it was watched.
func (t epTab) Done() bool { return t.N > 0 && t.Seen >= t.N }

type epPlace struct {
	Abs, Season int
	Seen, Next  bool
}

const epChunk = 100

// epTabs sorts episodes into tabs: by season when there are several, by the
// hundred when a long show has none, and none at all for a short list. The one
// with the next episode is open. keys says which tab each episode is in.
// i18n: text
func epTabs(list []epPlace) (tabs []epTab, keys []string) {
	seasons := map[int]bool{}
	for _, p := range list {
		seasons[p.Season] = true
	}
	keys = make([]string, len(list))
	if len(seasons) < 2 && len(list) <= epChunk+epChunk/2 {
		return nil, keys
	}
	at := map[string]int{}
	open := -1
	for i, p := range list {
		k, label := "s"+strconv.Itoa(p.Season), fmt.Sprintf("Season %d", p.Season)
		switch {
		case len(seasons) < 2:
			c := max(0, p.Abs-1) / epChunk
			k, label = "c"+strconv.Itoa(c), fmt.Sprintf("%d–%d", c*epChunk+1, (c+1)*epChunk)
		case p.Season == 0:
			label = "Other"
		}
		n, ok := at[k]
		if !ok {
			n = len(tabs)
			at[k] = n
			tabs = append(tabs, epTab{Key: k, Label: label})
		}
		keys[i] = k
		tabs[n].N++
		if p.Seen {
			tabs[n].Seen++
		}
		if p.Next && open < 0 {
			open = n
		}
	}
	if len(tabs) < 2 {
		return nil, make([]string, len(list))
	}
	if open < 0 { // all watched: the last one
		open = len(tabs) - 1
	}
	tabs[open].On = true
	return tabs, keys
}

// partWatched says how much of each file was watched, in %, for the ones left
// partway (by path in the entry's folder).
func (s *Server) partWatched(u *core.User, e *core.Entry) map[string]int {
	out := map[string]int{}
	for _, p := range s.Store.PlayPositions(u.ID, e.ID) {
		if p.Dur > 0 && p.Pos >= spotFrom && p.Pos < p.Dur-spotFrom {
			out[p.File] = clampInt(int(math.Round(p.Pos/p.Dur*100)), 1, 99)
		}
	}
	return out
}

// epRow is one episode in the Episodes tab.
type epRow struct {
	core.Episode
	Tab        string
	Seen, Next bool
	Soon       bool   // not out yet
	Play       string // "" = no file
	Subbed     bool
	Frame      string // a picture from the file
	Part       int    // % watched, left partway
	Off        bool   // in a tab that isn't open
}

// epListView is the Episodes tab.
type epListView struct {
	Rows     []epRow
	Tabs     []epTab
	Next     *epRow
	Seen     int
	LeftMin  int // runtime of what is left and out
	HasFiles bool
}

// SeenPct is how much of the list was watched.
func (v epListView) SeenPct() int { return v.Seen * 100 / max(1, len(v.Rows)) }

func (s *Server) epListViewFor(u *core.User, e *core.Entry, eps []core.Episode, files map[int]MediaFile, now time.Time) epListView {
	v := epListView{HasFiles: len(files) > 0}
	links, subbed, frames := episodeFileLinks(e.ID, files)
	part := map[string]int{}
	if len(files) > 0 {
		part = s.partWatched(u, e)
	}
	today := now.Format("2006-01-02")
	places := make([]epPlace, 0, len(eps))
	next := -1
	for i, ep := range eps {
		row := epRow{Episode: ep, Seen: ep.Abs <= e.Progress, Soon: len(ep.Aired) >= 10 && ep.Aired[:10] > today,
			Play: links[ep.Abs], Subbed: subbed[ep.Abs], Frame: frames[ep.Abs]}
		if f, ok := files[ep.Abs]; ok {
			row.Part = part[filepath.ToSlash(f.Rel)]
		}
		switch {
		case row.Seen:
			v.Seen++
		case !row.Soon:
			v.LeftMin += ep.Runtime
		}
		if next < 0 && ep.Abs > e.Progress {
			next, row.Next = i, true
		}
		v.Rows = append(v.Rows, row)
		places = append(places, epPlace{Abs: ep.Abs, Season: ep.Season, Seen: row.Seen, Next: row.Next})
	}
	var keys []string
	v.Tabs, keys = epTabs(places)
	for i := range v.Rows {
		v.Rows[i].Tab, v.Rows[i].Off = keys[i], tabShut(v.Tabs, keys[i])
	}
	if next >= 0 {
		v.Next = &v.Rows[next]
	}
	return v
}

// playRow is one file in the episode window.
type playRow struct {
	F    MediaFile
	Ep   core.Episode
	Tab  string
	Next bool
	Part int
	Off  bool
}

// playListView is the episode window: the files, with a tab per kind of file
// when episodes have several, or per season.
func (s *Server) playListView(u *core.User, e *core.Entry, files []MediaFile, next int) map[string]any {
	eps := episodesByAbs(s.Store.MediaEpisodes(e.MediaID))
	part := s.partWatched(u, e)
	var cur MediaFile
	for _, f := range files {
		if f.Index == next {
			cur = f
		}
	}
	var rows []playRow
	var tabs []epTab
	seen := 0
	add := func(f MediaFile, tab string) {
		rows = append(rows, playRow{F: f, Ep: eps[f.Episode], Tab: tab, Next: f.Index == next, Part: part[filepath.ToSlash(f.Rel)]})
	}
	isSeen := func(f MediaFile) bool { return f.Episode > 0 && f.Episode <= e.Progress }
	if groups := playlistGroups(files, fileGroups(files), cur); len(groups) > 1 {
		for i, g := range groups {
			t := epTab{Key: "g" + strconv.Itoa(i), Label: g.Label, On: g.On, N: len(g.Files)}
			for _, f := range g.Files {
				if isSeen(f) {
					t.Seen++
				}
				add(f, t.Key)
			}
			tabs = append(tabs, t)
		}
	} else {
		var places []epPlace
		for _, f := range files {
			if !f.Hidden {
				season := f.Season
				if ep, ok := eps[f.Episode]; ok && ep.Season > 0 {
					season = ep.Season
				}
				places = append(places, epPlace{Abs: f.Episode, Season: season, Seen: isSeen(f), Next: f.Index == next})
				add(f, "")
			}
		}
		var keys []string
		tabs, keys = epTabs(places)
		for i := range rows {
			rows[i].Tab = keys[i]
		}
	}
	for i, r := range rows {
		rows[i].Off = tabShut(tabs, r.Tab)
		if isSeen(r.F) {
			seen++
		}
	}
	return map[string]any{"E": e, "Rows": rows, "Tabs": tabs, "Cur": next, "Seen": seen, "N": len(rows)}
}
