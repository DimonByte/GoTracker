package web

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	"gotracker/internal/providers/anilist"
)

// The seasonal anime chart: a season's new shows (from AniList's public API),
// with one click to put a show on your Planned list.

var seasonCache = struct {
	sync.Mutex
	m map[string]seasonHit
}{m: map[string]seasonHit{}}

type seasonHit struct {
	at    time.Time
	shows []anilist.SeasonShow
	err   error
}

var seasonNames = []string{"WINTER", "SPRING", "SUMMER", "FALL"}

// currentSeason is the anime season a date falls in.
func currentSeason(t time.Time) (string, int) {
	return seasonNames[(int(t.Month())-1)/3], t.Year()
}

type chartCard struct {
	anilist.SeasonShow
	EntryID int64
	Status  string
}

// NextAtText is when the next episode airs (RFC 3339), for "until".
func (c chartCard) NextAtText() string {
	if c.NextAt == 0 {
		return ""
	}
	return time.Unix(c.NextAt, 0).UTC().Format(time.RFC3339)
}

func (s *Server) seasonalPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	season, year := currentSeason(time.Now())
	if v := strings.ToUpper(q.Get("season")); v != "" {
		for _, n := range seasonNames {
			if n == v {
				season = v
			}
		}
	}
	if y, err := strconv.Atoi(q.Get("year")); err == nil && y >= 1940 && y <= time.Now().Year()+2 {
		year = y
	}
	adult := u.Settings.ShowAdult
	key := season + strconv.Itoa(year) + strconv.FormatBool(adult)
	seasonCache.Lock()
	hit, ok := seasonCache.m[key]
	seasonCache.Unlock()
	off := !meta.On(r.Context(), "anilist") // then nothing is asked
	stale := !ok || time.Since(hit.at) > 30*time.Minute || (hit.err != nil && time.Since(hit.at) > time.Minute)
	if s.slowFirst(w, r, "Seasonal anime", "seasonal", "leaf", "Loading "+season[:1]+strings.ToLower(season[1:])+" "+strconv.Itoa(year)+" anime from AniList…", !stale || off) {
		return
	}
	if off {
		hit = seasonHit{}
	} else if stale {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		shows, err := anilist.Season(ctx, season, year, adult)
		cancel()
		hit = seasonHit{at: time.Now(), shows: shows, err: err}
		seasonCache.Lock()
		seasonCache.m[key] = hit
		seasonCache.Unlock()
	}
	hideSequels, hideMine := q.Get("sequels") == "0", q.Get("mine") == "0"
	format := q.Get("format")
	var cards []chartCard
	formats := map[string]int{}
	for _, sh := range hit.shows {
		formats[sh.Format]++
		if (hideSequels && sh.Sequel) || (format != "" && sh.Format != format) {
			continue
		}
		c := chartCard{SeasonShow: sh}
		if m, err := s.Store.FindMediaByExternal("anilist", sh.ID); err == nil {
			if u.Limits.Hides(m) {
				continue
			}
			if e, err := s.entryOf(u, m.ID); err == nil {
				c.EntryID, c.Status = e.ID, e.Status.Label(core.Anime)
			}
		}
		if hideMine && c.EntryID > 0 {
			continue
		}
		cards = append(cards, c)
	}
	switch q.Get("sort") {
	case "score":
		sort.SliceStable(cards, func(i, j int) bool { return cards[i].Rating > cards[j].Rating })
	case "start":
		sort.SliceStable(cards, func(i, j int) bool { return cards[i].Start < cards[j].Start })
	case "title":
		sort.SliceStable(cards, func(i, j int) bool { return strings.ToLower(cards[i].Title) < strings.ToLower(cards[j].Title) })
	}
	var fmts []string
	for f := range formats {
		if f != "" {
			fmts = append(fmts, f)
		}
	}
	sort.Strings(fmts)
	// the season before and after, for the arrows
	si := 0
	for i, n := range seasonNames {
		if n == season {
			si = i
		}
	}
	prevS, prevY, nextS, nextY := seasonNames[(si+3)%4], year, seasonNames[(si+1)%4], year
	if si == 0 {
		prevY--
	}
	if si == 3 {
		nextY++
	}
	errText := ""
	if hit.err != nil {
		errText = hit.err.Error()
	}
	s.render(w, "seasonal", s.page(r, "Seasonal anime", "seasonal", map[string]any{
		"Season": season, "SeasonName": strings.ToUpper(season[:1]) + strings.ToLower(season[1:]), "Year": year, "Cards": cards, "Total": len(hit.shows),
		"Formats": fmts, "Format": format, "Sort": q.Get("sort"), "HideSequels": hideSequels, "HideMine": hideMine, "Err": errText, "Off": off,
		"PrevS": prevS, "PrevY": prevY, "NextS": nextS, "NextY": nextY, "Seasons": seasonNames,
	}))
}
