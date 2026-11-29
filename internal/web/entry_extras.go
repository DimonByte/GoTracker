package web

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// entryExtras is the community information shown on an entry page: how people
// voted, where to watch, recommendations and theme songs.
type entryExtras struct {
	Dist      []distBar
	DistTotal int
	DistSrc   string
	Links     []extLink
	Searches  []extLink
	Recs      []recCard
	Op, Ed    []string
	Compare   *ratingCompare
}

type distBar struct {
	Label string
	N     int
	Pct   int // bar height, relative to the tallest bar
	Share float64
}

type extLink struct{ Site, URL, Kind string }

type recCard struct {
	Title, Cover, URL, Status string
	Year                      int
	InLibrary                 bool
}

// ratingCompare compares the user's score with the community average.
type ratingCompare struct {
	You, Everyone string
	Text, Kind    string // Kind: higher, lower, same
}

func (s *Server) buildExtras(u *core.User, e *core.Entry) entryExtras {
	m := e.Media
	var x entryExtras
	rs := core.GetRatingSystem(u.Settings.RatingSystem)

	// score distribution (AniList votes per score, 10..100)
	var dist []struct {
		S int `json:"s"`
		N int `json:"n"`
	}
	if json.Unmarshal([]byte(m.Extra["score_dist"]), &dist) == nil && len(dist) > 0 {
		sort.Slice(dist, func(i, j int) bool { return dist[i].S < dist[j].S })
		top := 0
		for _, d := range dist {
			x.DistTotal += d.N
			top = max(top, d.N)
		}
		for _, d := range dist {
			b := distBar{Label: rs.FormatShort(float64(d.S)), N: d.N}
			if top > 0 {
				b.Pct = int(math.Round(float64(d.N) * 100 / float64(top)))
			}
			if x.DistTotal > 0 {
				b.Share = math.Round(float64(d.N)*1000/float64(x.DistTotal)) / 10
			}
			x.Dist = append(x.Dist, b)
		}
		x.DistSrc = "AniList"
	}

	// links from the source (streaming services, official site, social)
	var links []map[string]string
	if json.Unmarshal([]byte(m.Extra["links"]), &links) == nil {
		for _, l := range links {
			if u := l["url"]; strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
				x.Links = append(x.Links, extLink{l["site"], u, l["type"]})
			}
		}
		// streaming first, then the rest
		sort.SliceStable(x.Links, func(i, j int) bool { return x.Links[i].Kind == "streaming" && x.Links[j].Kind != "streaming" })
	}
	// searches you can open yourself (nothing is fetched by GoTracker)
	q := url.QueryEscape(m.Title)
	word := map[core.MediaType]string{core.Anime: " anime", core.Manga: " manga", core.Movie: " film", core.TV: " TV series", core.Book: " book", core.Game: " game", core.VN: " visual novel"}[m.Type]
	qw := url.QueryEscape(m.Title + word)
	x.Searches = append(x.Searches, extLink{"Google", "https://www.google.com/search?q=" + qw, "search"}, extLink{"DuckDuckGo", "https://duckduckgo.com/?q=" + qw, "search"})
	switch m.Type {
	case core.Anime:
		x.Searches = append(x.Searches, extLink{"Crunchyroll", "https://www.crunchyroll.com/search?q=" + q, "search"},
			extLink{"Bilibili TV", "https://www.bilibili.tv/en/search-result?q=" + q, "search"}, extLink{"Netflix", "https://www.netflix.com/search?q=" + q, "search"})
	case core.Movie, core.TV:
		x.Searches = append(x.Searches, extLink{"JustWatch", "https://www.justwatch.com/us/search?q=" + q, "search"}, extLink{"Netflix", "https://www.netflix.com/search?q=" + q, "search"})
	case core.Manga:
		x.Searches = append(x.Searches, extLink{"MangaDex", "https://mangadex.org/search?q=" + q, "search"})
	}

	// recommendations, marked when they're already in your library
	var recs []map[string]any
	if json.Unmarshal([]byte(m.Extra["recs"]), &recs) == nil {
		for _, r := range recs {
			title, _ := r["t"].(string)
			if title == "" {
				continue
			}
			if adult, _ := r["adult"].(bool); adult && !u.Settings.ShowAdult {
				continue
			}
			c := recCard{Title: title}
			c.Cover, _ = r["c"].(string)
			if y, ok := r["y"].(float64); ok {
				c.Year = int(y)
			}
			typ, _ := r["type"].(string)
			if !core.MediaType(typ).Valid() {
				typ = string(m.Type)
			}
			prov, _ := r["p"].(string)
			id, _ := r["id"].(string)
			if rm, err := s.Store.FindMediaByExternal(prov, id); err == nil && rm != nil {
				if re, err := s.Store.GetEntryByMedia(u.ID, rm.ID); err == nil && re != nil {
					c.InLibrary, c.URL = true, fmt.Sprintf("/entry/%d", re.ID)
					c.Status = u.Settings.StatusLabelFor(re.Status, rm.Type, re.CustomStatus)
				}
			}
			if c.URL == "" {
				c.URL = "/search?type=" + url.QueryEscape(typ) + "&q=" + url.QueryEscape(title)
			}
			x.Recs = append(x.Recs, c)
		}
	}

	// theme songs (MyAnimeList)
	for _, l := range strings.Split(m.Extra["op"], "\n") {
		if l = strings.TrimSpace(l); l != "" {
			x.Op = append(x.Op, l)
		}
	}
	for _, l := range strings.Split(m.Extra["ed"], "\n") {
		if l = strings.TrimSpace(l); l != "" {
			x.Ed = append(x.Ed, l)
		}
	}

	if !u.Settings.NoRatingCompare && e.Score != nil && m.AvgRating > 0 {
		x.Compare = compareRating(*e.Score, m.AvgRating, rs)
	}
	return x
}

// compareRating describes how a score (0-100) differs from the community's.
func compareRating(you, avg float64, rs core.RatingSystem) *ratingCompare {
	d := you - avg
	c := &ratingCompare{You: rs.Format(you), Everyone: rs.Format(avg)}
	switch {
	case d >= 15:
		c.Text, c.Kind = "You liked this a lot more than most people did.", "higher"
	case d >= 6:
		c.Text, c.Kind = "You liked this a bit more than most people.", "higher"
	case d <= -15 && avg >= 80:
		c.Text, c.Kind = "Everyone loved this; you didn't :(", "lower"
	case d <= -15:
		c.Text, c.Kind = "You liked this a lot less than most people did.", "lower"
	case d <= -6:
		c.Text, c.Kind = "You liked this a bit less than most people.", "lower"
	default:
		c.Text, c.Kind = "You and everyone else agree on this one.", "same"
	}
	return c
}
