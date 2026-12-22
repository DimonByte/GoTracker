package web

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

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
	RecsSrc   string    // the site Recs came from
	RecsFrom  string    // the site to ask when there are none ("" = no site has any for this type)
	Local     []recCard // titles in your own library with the most in common ("Find similar")
	Op, Ed    []string
	Compare   *ratingCompare
	Similar   *similarScores // how you scored similar titles
}

type distBar struct {
	Label string
	Href  string // your entries of this type with about this score
	N     int
	Pct   int // bar height, relative to the tallest bar
	Share float64
	Tip   string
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
	Text, Kind    string  // Kind: higher, lower, same
	YouPct        float64 // your score, 0-100 (its colour)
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
			b := distBar{Label: rs.FormatShort(float64(d.S)), N: d.N,
				Href: scoreHref(m.Type, rs, d.S)}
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
	x.Similar = s.similarScores(u, e, rs)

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
	for _, s := range searchSites[m.Type] {
		x.Searches = append(x.Searches, extLink{s[0], regionalURL(s[1], u.Settings.Region) + q, "search"})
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
			} else if core.MediaType(typ) != m.Type {
				continue // the manga of an anime, the book of a film: not the same kind of thing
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

	switch m.Type {
	case core.Anime, core.Manga:
		x.RecsFrom = "AniList"
	case core.Movie, core.TV:
		x.RecsFrom = "TMDB"
	}
	if len(x.Recs) > 0 {
		x.RecsSrc = m.Sources["recs"].Provider
		if x.RecsSrc == "" {
			x.RecsSrc = x.RecsFrom
		}
	}
	// and the titles in this library with the most in common (genres, tags,
	// studios, people…), as "Find similar" ranks them
	x.Local = s.localRecsKept(u, e)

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
	c := &ratingCompare{You: rs.Format(you), Everyone: rs.Format(avg), YouPct: you}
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

// scoreHref opens a library with only the titles a bar stands for: the scores
// that round to at (10, 20 … 100), in the user's own rating system, so a 9.5
// is under 10 and not under 9 as well.
func scoreHref(t core.MediaType, rs core.RatingSystem, at int) string {
	from, to := float64(at)-5, float64(at)+5
	lo, hi := rs.ToUser(math.Max(from, 0.5)), rs.ToUser(math.Min(to-0.1, 100))
	if rs.FromUser(lo) < from {
		lo += rs.Step
	}
	if rs.FromUser(hi) >= to {
		hi -= rs.Step
	}
	if hi < lo {
		hi = lo
	}
	two := func(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }
	return fmt.Sprintf("/library/%s?score_min=%s&score_max=%s", t, two(lo), two(hi))
}

// userScore writes a 0-100 score in the user's scale for a filter link.
func userScore(rs core.RatingSystem, v float64) string {
	return strconv.FormatFloat(math.Round(rs.ToUser(v)*100)/100, 'f', -1, 64)
}

// searchSites are searches the user can open for a title (GoTracker fetches
// nothing from them): streaming services, stores and databases per type.
var searchSites = map[core.MediaType][][2]string{
	core.Anime: {{"Crunchyroll", "https://www.crunchyroll.com/search?q="}, {"HIDIVE", "https://www.hidive.com/search?q="},
		{"Netflix", "https://www.netflix.com/search?q="}, {"Prime Video", "https://www.amazon.com/s?i=instant-video&k="},
		{"Hulu", "https://www.hulu.com/search?q="}, {"Disney+", "https://www.disneyplus.com/search?q="},
		{"Bilibili TV", "https://www.bilibili.tv/en/search-result?q="}, {"YouTube", "https://www.youtube.com/results?search_query="},
		{"JustWatch", "https://www.justwatch.com/us/search?q="}},
	core.Movie: {{"JustWatch", "https://www.justwatch.com/us/search?q="}, {"Netflix", "https://www.netflix.com/search?q="},
		{"Prime Video", "https://www.amazon.com/s?i=instant-video&k="}, {"Hulu", "https://www.hulu.com/search?q="},
		{"Disney+", "https://www.disneyplus.com/search?q="}, {"Apple TV", "https://tv.apple.com/search?term="},
		{"Max", "https://play.max.com/search?q="}, {"Paramount+", "https://www.paramountplus.com/search/?q="},
		{"YouTube", "https://www.youtube.com/results?search_query="}, {"Amazon (buy)", "https://www.amazon.com/s?i=movies-tv&k="},
		{"Letterboxd", "https://letterboxd.com/search/"}},
	core.TV: {{"JustWatch", "https://www.justwatch.com/us/search?q="}, {"Netflix", "https://www.netflix.com/search?q="},
		{"Prime Video", "https://www.amazon.com/s?i=instant-video&k="}, {"Hulu", "https://www.hulu.com/search?q="},
		{"Disney+", "https://www.disneyplus.com/search?q="}, {"Apple TV", "https://tv.apple.com/search?term="},
		{"Max", "https://play.max.com/search?q="}, {"Paramount+", "https://www.paramountplus.com/search/?q="},
		{"Crunchyroll", "https://www.crunchyroll.com/search?q="}, {"YouTube", "https://www.youtube.com/results?search_query="}},
	core.Manga: {{"MangaDex", "https://mangadex.org/search?q="}, {"MangaPlus", "https://mangaplus.shueisha.co.jp/search_result?keyword="},
		{"BookWalker", "https://global.bookwalker.jp/search/?word="}, {"Amazon", "https://www.amazon.com/s?i=stripbooks&k="},
		{"Comixology / Kindle", "https://www.amazon.com/s?i=digital-text&k="}},
	core.Comic: {{"Amazon", "https://www.amazon.com/s?i=stripbooks&k="}, {"Comixology / Kindle", "https://www.amazon.com/s?i=digital-text&k="},
		{"Marvel Unlimited", "https://www.marvel.com/search?limit=20&query="}, {"DC Universe Infinite", "https://www.dcuniverseinfinite.com/search?q="}},
	core.Book: {{"Amazon", "https://www.amazon.com/s?i=stripbooks&k="}, {"Kindle", "https://www.amazon.com/s?i=digital-text&k="},
		{"Audible", "https://www.audible.com/search?keywords="}, {"Goodreads", "https://www.goodreads.com/search?q="},
		{"Google Books", "https://www.google.com/search?tbm=bks&q="}, {"Libby / OverDrive", "https://www.overdrive.com/search?q="}},
	core.Game: {{"Steam", "https://store.steampowered.com/search/?term="}, {"Epic Games", "https://store.epicgames.com/en-US/browse?q="},
		{"GOG", "https://www.gog.com/en/games?query="}, {"PlayStation Store", "https://store.playstation.com/en-us/search/"},
		{"Xbox", "https://www.xbox.com/en-US/search/results/games?q="}, {"Nintendo eShop", "https://www.nintendo.com/us/search/#q="},
		{"HowLongToBeat", "https://howlongtobeat.com/?q="}},
	core.VN: {{"Steam", "https://store.steampowered.com/search/?term="}, {"VNDB", "https://vndb.org/v?q="}},
	core.Music: {{"Spotify", "https://open.spotify.com/search/"}, {"Apple Music", "https://music.apple.com/us/search?term="},
		{"YouTube Music", "https://music.youtube.com/search?q="}, {"Bandcamp", "https://bandcamp.com/search?q="}, {"Amazon Music", "https://music.amazon.com/search/"}},
	core.Podcast: {{"Spotify", "https://open.spotify.com/search/"}, {"Apple Podcasts", "https://podcasts.apple.com/us/search?term="},
		{"YouTube", "https://www.youtube.com/results?search_query="}, {"Pocket Casts", "https://pocketcasts.com/search?q="}},
	core.BoardGame: {{"BoardGameGeek", "https://boardgamegeek.com/geeksearch.php?action=search&objecttype=boardgame&q="}, {"Amazon", "https://www.amazon.com/s?k="}},
}

// fmtDate shows a stored date the way pages do ("May 24, 2026").
func fmtDate(s string) string {
	d := core.NormDate(s)
	if d == "" {
		return s
	}
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return s
	}
	return t.Format("Jan 2, 2006")
}

// amazonDomains maps a region to its Amazon store.
var amazonDomains = map[string]string{"GB": "amazon.co.uk", "DE": "amazon.de", "FR": "amazon.fr", "IT": "amazon.it", "ES": "amazon.es", "CA": "amazon.ca",
	"AU": "amazon.com.au", "JP": "amazon.co.jp", "IN": "amazon.in", "BR": "amazon.com.br", "MX": "amazon.com.mx", "NL": "amazon.nl", "SE": "amazon.se", "PL": "amazon.pl"}

// regionalURL points store and JustWatch searches at the user's country.
func regionalURL(u, region string) string {
	if region == "" || region == "US" {
		return u
	}
	if d, ok := amazonDomains[region]; ok {
		u = strings.Replace(u, "www.amazon.com/", "www."+d+"/", 1)
	}
	if region == "GB" {
		region = "UK" // JustWatch's code for the United Kingdom
	}
	return strings.Replace(u, "justwatch.com/us/", "justwatch.com/"+strings.ToLower(region)+"/", 1)
}

// brandStyle is how a site's link button looks: the site's accent colour and
// a short lettermark (letters only: no logos are copied).
type brandStyle struct{ Color, Mark string }

var brands = []struct{ match, color, mark string }{
	{"netflix", "#e50914", "N"}, {"prime video", "#1399ff", "PV"}, {"amazon music", "#25d1da", "AM"}, {"amazon", "#ff9900", "a"}, {"kindle", "#ff9900", "K"},
	{"comixology", "#ff9900", "K"}, {"hulu", "#1ce783", "H"}, {"disney", "#113ccf", "D+"}, {"max", "#002be7", "M"}, {"paramount", "#0064ff", "P+"},
	{"apple tv", "#555555", "tv"}, {"apple music", "#fa243c", "AM"}, {"apple podcasts", "#9933cc", "P"}, {"crunchyroll", "#f47521", "CR"},
	{"hidive", "#00aeef", "HI"}, {"bilibili", "#00a1d6", "B"}, {"youtube music", "#ff0000", "YM"}, {"youtube", "#ff0000", "YT"}, {"justwatch", "#f5c518", "JW"},
	{"spotify", "#1db954", "S"}, {"bandcamp", "#1da0c3", "bc"}, {"audible", "#f8991c", "A"}, {"goodreads", "#553b08", "g"}, {"google books", "#4285f4", "GB"},
	{"google", "#4285f4", "G"}, {"duckduckgo", "#de5833", "D"}, {"steam", "#1b2838", "S"}, {"epic", "#2a2a2a", "E"}, {"gog", "#86328a", "G"},
	{"playstation", "#003791", "PS"}, {"xbox", "#107c10", "X"}, {"nintendo", "#e60012", "N"}, {"howlongtobeat", "#287fc2", "H"}, {"vndb", "#264b6b", "V"},
	{"boardgamegeek", "#ff5100", "B"}, {"bookwalker", "#e60033", "BW"}, {"mangaplus", "#e60012", "M+"}, {"mangadex", "#ff6740", "MD"},
	{"marvel", "#ec1d24", "M"}, {"dc universe", "#0476f2", "DC"}, {"libby", "#a61f69", "L"}, {"overdrive", "#a61f69", "L"}, {"letterboxd", "#00c030", "L"},
	{"pocket casts", "#f43e37", "PC"}, {"anilist", "#02a9ff", "AL"}, {"myanimelist", "#2e51a2", "MAL"}, {"imdb", "#f5c518", "IMDb"}, {"tmdb", "#01b4e4", "T"},
	{"tvmaze", "#3c948b", "TV"}, {"trakt", "#ed1c24", "t"}, {"kitsu", "#f75239", "K"}, {"wikipedia", "#666666", "W"}, {"official", "#7c5cff", "W"},
	{"twitter", "#1d9bf0", "X"}, {"x.com", "#1d9bf0", "X"}, {"funimation", "#5b0bb5", "F"}, {"tubi", "#fa382f", "T"}, {"peacock", "#000000", "P"},
}

func brandOf(site string) brandStyle {
	l := strings.ToLower(site)
	for _, b := range brands {
		if strings.Contains(l, b.match) {
			return brandStyle{b.color, b.mark}
		}
	}
	mark := ""
	for _, r := range site {
		mark = strings.ToUpper(string(r))
		break
	}
	return brandStyle{"", mark}
}

// localRecs: up to 12 titles of the same type from the user's library, ranked
// the way "Find similar" ranks them.
func (s *Server) localRecs(u *core.User, e *core.Entry) []recCard {
	list, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: e.Media.Type, NoAdult: !u.Settings.ShowAdult, NoHidden: true, Limit: 100000})
	if err != nil {
		return nil
	}
	o := simOptions{Off: map[string]bool{}, ExcludeTags: map[string]bool{}, ExcludeIDs: map[int64]bool{}, MinScore: 2, SameType: true}
	var out []recCard
	for _, r := range similarEntries(e, list, 12, o) {
		m := r.E.Media
		c := recCard{Title: u.Settings.DisplayTitle(m), Cover: r.E.Cover(), URL: fmt.Sprintf("/entry/%d", r.E.ID), InLibrary: true, Year: m.Year}
		c.Status = u.Settings.StatusLabelFor(r.E.Status, m.Type, r.E.CustomStatus)
		out = append(out, c)
	}
	return out
}

// localRecsKept keeps each entry's "from your library" picks for ten
// minutes: finding them reads every title of that library.
var keptRecs sync.Map // "user:entry" → keptRec

type keptRec struct {
	cards []recCard
	at    time.Time
}

func (s *Server) localRecsKept(u *core.User, e *core.Entry) []recCard {
	key := fmt.Sprintf("%d:%d", u.ID, e.ID)
	if v, ok := keptRecs.Load(key); ok && time.Since(v.(keptRec).at) < 10*time.Minute {
		return v.(keptRec).cards
	}
	cards := s.localRecs(u, e)
	keptRecs.Store(key, keptRec{cards: cards, at: time.Now()})
	return cards
}

// similarScores is how the user scored finished titles of the same library
// that share this title's genres.
type similarScores struct {
	Text string
	Dist []distBar
	Tags string // the genres and tags they were matched on
}

func (s *Server) similarScores(u *core.User, e *core.Entry, rs core.RatingSystem) *similarScores {
	m := e.Media
	// genres say what a title is like; the first tags help when there are few
	var names []string
	want := map[string]bool{}
	add := func(list []string, most int) {
		for _, n := range list {
			k := strings.ToLower(strings.TrimSpace(n))
			if k != "" && !want[k] && len(names) < most {
				want[k] = true
				names = append(names, n)
			}
		}
	}
	add(m.Genres, 6)
	if len(names) < 2 {
		add(m.Tags, 5)
	}
	if len(names) == 0 {
		return nil
	}
	es, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: m.Type, NoAdult: !u.Settings.ShowAdult, NoHidden: true, Limit: 100000})
	if err != nil {
		return nil
	}
	need := (len(names) + 1) / 2 // half of them, and two when there are two or more
	if len(names) > 1 {
		need = max(need, 2)
	}
	var count [11]int
	var titles [11][]string
	sum, n := 0.0, 0
	for _, o := range es {
		if o.ID == e.ID || o.Media == nil || o.Score == nil || *o.Score <= 0 || (o.Status != core.Completed && o.Status != core.Repeating) {
			continue
		}
		shared := map[string]bool{}
		for _, list := range [][]string{o.Media.Genres, o.Media.Tags} {
			for _, g := range list {
				if k := strings.ToLower(strings.TrimSpace(g)); want[k] {
					shared[k] = true
				}
			}
		}
		if len(shared) < need {
			continue
		}
		b := min(10, max(1, int(math.Round(*o.Score/10))))
		count[b]++
		if len(titles[b]) < 6 {
			titles[b] = append(titles[b], u.Settings.DisplayTitle(o.Media))
		}
		sum += *o.Score
		n++
	}
	if n < 3 { // too few to say anything
		return nil
	}
	top := 0
	for _, c := range count {
		top = max(top, c)
	}
	x := &similarScores{Tags: strings.Join(names, ", ")}
	for b := 1; b <= 10; b++ {
		tip := fmt.Sprintf("%d scored about %s", count[b], rs.FormatShort(float64(b*10)))
		if len(titles[b]) > 0 {
			tip += ": " + strings.Join(titles[b], ", ")
			if count[b] > len(titles[b]) {
				tip += "…"
			}
		}
		bar := distBar{Label: rs.FormatShort(float64(b * 10)), N: count[b], Pct: int(math.Round(float64(count[b]) * 100 / float64(top))), Tip: tip}
		if count[b] > 0 { // that library, only the titles with this score
			bar.Href = scoreHref(m.Type, rs, b*10)
		}
		x.Dist = append(x.Dist, bar)
	}
	avg := sum / float64(n)
	how := "You tend to rate these low"
	switch {
	case avg >= 75:
		how = "You tend to rate these highly"
	case avg >= 60:
		how = "You tend to like these"
	case avg >= 45:
		how = "You tend to be split on these"
	}
	x.Text = fmt.Sprintf("%s, at %s on average across %d finished entries that have similar tags.", how, rs.FormatShort(avg), n)
	return x
}

// topTag is one of the tags beside an entry's status: your own, or a genre
// or tag of the title.
type topTag struct {
	Name string
	Mine bool
}

// topTags picks what the header shows: your own tags first, then the title's
// genres and tags until there are three. more are the rest.
func topTags(e *core.Entry) (out struct{ Show, More []topTag }) {
	seen := map[string]bool{}
	add := func(list []string, mine bool) {
		for _, n := range list {
			k := strings.ToLower(strings.TrimSpace(n))
			if k == "" || seen[k] || core.IsEncrypted(n) {
				continue
			}
			seen[k] = true
			if len(out.Show) < 3 {
				out.Show = append(out.Show, topTag{n, mine})
			} else {
				out.More = append(out.More, topTag{n, mine})
			}
		}
	}
	add(e.Tags, true)
	add(e.Media.Genres, false)
	add(e.Media.Tags, false)
	return out
}
