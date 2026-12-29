package apis

// Pulls from media servers and scrobblers: Plex, Jellyfin / Emby, Kodi,
// Audiobookshelf, Last.fm and ListenBrainz. Media servers usually live on the
// local network, so the caller must pass a context from meta.AllowLocal.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// LocalServer reports whether a provider talks to a server the user runs.
func LocalServer(provider string) bool {
	switch provider {
	case "plex", "jellyfin", "emby", "kodi", "audiobookshelf", "komga", "kavita", "plex2", "jellyfin2":
		return true
	}
	return false
}

// serverURL cleans the server address the user typed ("192.168.1.5:32400" → "http://192.168.1.5:32400").
func serverURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("enter the server address, e.g. http://192.168.1.10:32400")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%q is not a server address (http://host:port)", raw)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery, u.Fragment = "", ""
	return u.String(), nil
}

// splitServerUser splits "http://host:8096 Alice" into the address and the
// optional user name after it.
func splitServerUser(s string) (string, string) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return "", ""
	}
	return f[0], strings.Join(f[1:], " ")
}

func unixDay(sec int64) string {
	if sec <= 0 {
		return ""
	}
	return time.Unix(sec, 0).UTC().Format("2006-01-02")
}

// addGUID adds an id from a "imdb://tt123" / "tmdb://603" / "tvdb://81189" style GUID.
func addGUID(it *imports.Item, g string) {
	k, v, ok := strings.Cut(g, "://")
	if !ok {
		return
	}
	switch k {
	case "imdb":
		it.AddID("imdb", v, "https://www.imdb.com/title/"+v)
	case "tmdb":
		kind := "movie"
		if it.Type == core.TV {
			kind = "tv"
		}
		it.AddID("tmdb", v, "https://www.themoviedb.org/"+kind+"/"+v)
	case "tvdb":
		it.AddID("tvdb", v, "")
	}
}

// ======================= Plex =======================

// PlexPull imports what you've watched on a Plex Media Server: movies and
// shows with a play count, plus your star ratings.
func PlexPull(ctx context.Context, server, token string, job *core.Job) ([]imports.Item, error) {
	base, err := serverURL(server)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errors.New("a Plex token is needed (sign in with Plex, or copy X-Plex-Token from any item's \"View XML\")")
	}
	h := map[string]string{"X-Plex-Token": token, "Accept": "application/json", "X-Plex-Client-Identifier": "gotracker", "X-Plex-Product": "GoTracker"}
	var secs struct {
		MediaContainer struct {
			Directory []struct {
				Key, Type, Title string
			}
		}
	}
	if err := meta.GetJSON(ctx, base+"/library/sections", &secs, h); err != nil {
		return nil, fmt.Errorf("could not reach Plex at %s: %w", base, err)
	}
	var out []imports.Item
	for _, d := range secs.MediaContainer.Directory {
		if d.Type != "movie" && d.Type != "show" {
			continue
		}
		logf(job, "Plex library %q", d.Title)
		var lib struct {
			MediaContainer struct {
				Metadata []struct {
					Title, Type, OriginalTitle, Summary, Thumb, Studio string
					Year                                               int
					ViewCount, LeafCount, ViewedLeafCount              int
					LastViewedAt, AddedAt                              int64
					UserRating                                         float64
					Duration                                           int64
					// Plex sends both "guid" (its own id, text) and "Guid" (the list
					// of outside ids); each needs its own exact name, or the text
					// is read into the list and the whole library fails
					PlexID string                `json:"guid"`
					Guid   []struct{ ID string } `json:"Guid"`
					Genre  []struct{ Tag string }
				}
			}
		}
		if err := meta.GetJSON(ctx, base+"/library/sections/"+url.PathEscape(d.Key)+"/all?includeGuids=1", &lib, h); err != nil {
			logf(job, "  skipped: %v", err)
			continue
		}
		for _, m := range lib.MediaContainer.Metadata {
			it := imports.Item{Type: core.Movie, Title: m.Title, OriginalTitle: m.OriginalTitle, Year: m.Year, Description: m.Summary, Publisher: m.Studio}
			if m.Type == "show" {
				it.Type = core.TV
				it.Total, it.Progress = m.LeafCount, m.ViewedLeafCount
			}
			for _, g := range m.Guid {
				addGUID(&it, g.ID)
			}
			for _, g := range m.Genre {
				it.Genres = append(it.Genres, g.Tag)
			}
			if m.Duration > 0 && it.Type == core.Movie {
				it.Runtime = int(m.Duration / 60000)
			}
			switch {
			case it.Type == core.Movie && m.ViewCount > 0, it.Type == core.TV && it.Total > 0 && it.Progress >= it.Total:
				it.Status = core.Completed
				if m.ViewCount > 1 && it.Type == core.Movie {
					it.Repeats = m.ViewCount - 1
				}
				it.EndDate = unixDay(m.LastViewedAt)
			case it.Progress > 0:
				it.Status = core.Current
			default:
				continue // in the library but never played: not tracked
			}
			if m.UserRating > 0 { // Plex stores 0-10
				sc := m.UserRating * 10
				it.Score = &sc
			}
			it.AddedAt = unixDay(m.AddedAt)
			it.Owned, it.OwnedFormat = true, "Digital"
			out = append(out, it)
		}
	}
	logf(job, "Plex: %d watched titles", len(out))
	return out, nil
}

// ======================= Jellyfin / Emby =======================

// JellyfinPull imports played movies and shows from Jellyfin (or Emby, which
// shares the API). server may be followed by a user name: "http://host:8096 Alice".
func JellyfinPull(ctx context.Context, server, token string, job *core.Job) ([]imports.Item, error) {
	addr, want := splitServerUser(server)
	base, err := serverURL(addr)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errors.New("an API key is needed (Dashboard → API Keys)")
	}
	h := map[string]string{"X-Emby-Token": token, "Authorization": `MediaBrowser Client="GoTracker", Device="GoTracker", DeviceId="gotracker", Version="1", Token="` + token + `"`}
	var users []struct{ ID, Name string }
	if err := meta.GetJSON(ctx, base+"/Users", &users, h); err != nil {
		return nil, fmt.Errorf("could not reach the server at %s: %w", base, err)
	}
	if len(users) == 0 {
		return nil, errors.New("the server has no users")
	}
	uid := ""
	for _, u := range users {
		if want == "" || strings.EqualFold(u.Name, want) {
			uid = u.ID
			if want == "" && len(users) > 1 {
				logf(job, "This server has %d users; reading %s's. For another, add the name after the address: %s Name", len(users), u.Name, base)
			}
			break
		}
	}
	if uid == "" {
		var names []string
		for _, u := range users {
			names = append(names, u.Name)
		}
		return nil, fmt.Errorf("no user %q on the server (users: %s)", want, strings.Join(names, ", "))
	}
	var res struct {
		Items []struct {
			Name, OriginalTitle, Type, Overview string
			ProductionYear                      int
			RunTimeTicks                        int64
			ProviderIds                         map[string]string
			Genres                              []string
			RecursiveItemCount                  int
			UserData                            struct {
				Played            bool
				PlayCount         int
				LastPlayedDate    string
				UnplayedItemCount int
				IsFavorite        bool
				Rating            float64
			}
		}
	}
	q := "/Users/" + url.PathEscape(uid) + "/Items?Recursive=true&IncludeItemTypes=Movie,Series&Fields=ProviderIds,Overview,Genres,RecursiveItemCount,OriginalTitle"
	if err := meta.GetJSON(ctx, base+q, &res, h); err != nil {
		return nil, err
	}
	var out []imports.Item
	for _, m := range res.Items {
		it := imports.Item{Type: core.Movie, Title: m.Name, OriginalTitle: m.OriginalTitle, Year: m.ProductionYear, Description: m.Overview, Genres: m.Genres, Favorite: m.UserData.IsFavorite}
		if m.Type == "Series" {
			it.Type = core.TV
			it.Total = m.RecursiveItemCount
			it.Progress = max(0, m.RecursiveItemCount-m.UserData.UnplayedItemCount)
		} else if m.RunTimeTicks > 0 {
			it.Runtime = int(m.RunTimeTicks / 600_000_000)
		}
		for k, v := range m.ProviderIds {
			switch strings.ToLower(k) {
			case "imdb":
				addGUID(&it, "imdb://"+v)
			case "tmdb":
				addGUID(&it, "tmdb://"+v)
			case "tvdb":
				addGUID(&it, "tvdb://"+v)
			}
		}
		switch {
		case m.UserData.Played:
			it.Status = core.Completed
			if m.UserData.PlayCount > 1 && it.Type == core.Movie {
				it.Repeats = m.UserData.PlayCount - 1
			}
			if len(m.UserData.LastPlayedDate) >= 10 {
				it.EndDate = m.UserData.LastPlayedDate[:10]
			}
		case it.Progress > 0:
			it.Status = core.Current
		case m.UserData.IsFavorite:
			it.Status = core.Planned
		default:
			continue
		}
		if m.UserData.Rating > 0 {
			sc := m.UserData.Rating * 10
			it.Score = &sc
		}
		it.Owned, it.OwnedFormat = true, "Digital"
		out = append(out, it)
	}
	logf(job, "Played titles: %d", len(out))
	return out, nil
}

// ======================= Kodi =======================

// KodiPull reads watched movies and shows over Kodi's JSON-RPC web interface
// (Settings → Services → Control → Allow remote control via HTTP).
// server is http://host:8080; token is "user:password" when Kodi asks for one.
func KodiPull(ctx context.Context, server, token string, job *core.Job) ([]imports.Item, error) {
	base, err := serverURL(server)
	if err != nil {
		return nil, err
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Basic " + basicAuth(token)
	}
	call := func(method string, props []string, v any) error {
		body := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": map[string]any{"properties": props}}
		var raw struct {
			Result json.RawMessage
			Error  *struct{ Message string }
		}
		if err := meta.PostJSON(ctx, base+"/jsonrpc", body, &raw, h); err != nil {
			return fmt.Errorf("could not reach Kodi at %s: %w", base, err)
		}
		if raw.Error != nil {
			return errors.New("Kodi: " + raw.Error.Message)
		}
		return json.Unmarshal(raw.Result, v)
	}
	type kodiItem struct {
		Title, Plot, Lastplayed, Imdbnumber, Dateadded string
		Year, Playcount, Episode, Watchedepisodes      int
		Userrating                                     float64
		Runtime                                        int
		Genre                                          []string
		Uniqueid                                       map[string]string
	}
	var out []imports.Item
	add := func(t core.MediaType, m kodiItem) {
		it := imports.Item{Type: t, Title: m.Title, Year: m.Year, Description: m.Plot, Genres: m.Genre}
		for k, v := range m.Uniqueid {
			addGUID(&it, strings.ToLower(k)+"://"+v)
		}
		if strings.HasPrefix(m.Imdbnumber, "tt") {
			addGUID(&it, "imdb://"+m.Imdbnumber)
		}
		if t == core.TV {
			it.Total, it.Progress = m.Episode, m.Watchedepisodes
		} else if m.Runtime > 0 {
			it.Runtime = m.Runtime / 60
		}
		switch {
		case t == core.Movie && m.Playcount > 0, t == core.TV && it.Total > 0 && it.Progress >= it.Total:
			it.Status = core.Completed
			if t == core.Movie && m.Playcount > 1 {
				it.Repeats = m.Playcount - 1
			}
			if len(m.Lastplayed) >= 10 {
				it.EndDate = m.Lastplayed[:10]
			}
		case it.Progress > 0:
			it.Status = core.Current
		default:
			return
		}
		if m.Userrating > 0 {
			sc := m.Userrating * 10
			it.Score = &sc
		}
		if len(m.Dateadded) >= 10 {
			it.AddedAt = m.Dateadded[:10]
		}
		it.Owned, it.OwnedFormat = true, "Digital"
		out = append(out, it)
	}
	var mv struct{ Movies []kodiItem }
	if err := call("VideoLibrary.GetMovies", []string{"title", "year", "playcount", "lastplayed", "imdbnumber", "uniqueid", "userrating", "plot", "genre", "runtime", "dateadded"}, &mv); err != nil {
		return nil, err
	}
	for _, m := range mv.Movies {
		add(core.Movie, m)
	}
	var tv struct{ Tvshows []kodiItem }
	if err := call("VideoLibrary.GetTVShows", []string{"title", "year", "playcount", "lastplayed", "imdbnumber", "uniqueid", "userrating", "plot", "genre", "episode", "watchedepisodes", "dateadded"}, &tv); err != nil {
		logf(job, "TV shows skipped: %v", err)
	}
	for _, m := range tv.Tvshows {
		add(core.TV, m)
	}
	logf(job, "Kodi: %d watched titles", len(out))
	return out, nil
}

// ======================= Audiobookshelf =======================

// AudiobookshelfPull imports audiobooks (and their listening progress) from an
// Audiobookshelf server. token is an API token (Settings → Users → your user).
func AudiobookshelfPull(ctx context.Context, server, token string, job *core.Job) ([]imports.Item, error) {
	base, err := serverURL(server)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errors.New("an API token is needed (Audiobookshelf → Settings → Users → your user → API token)")
	}
	h := map[string]string{"Authorization": "Bearer " + token}
	type progress struct {
		LibraryItemID      string  `json:"libraryItemId"`
		EpisodeID          string  `json:"episodeId"`
		Progress           float64 `json:"progress"`
		IsFinished         bool    `json:"isFinished"`
		StartedAt          int64   `json:"startedAt"`
		FinishedAt         int64   `json:"finishedAt"`
		HideFromContinuing bool    `json:"hideFromContinueListening"`
	}
	var me struct {
		MediaProgress []progress `json:"mediaProgress"`
	}
	if err := meta.GetJSON(ctx, base+"/api/me", &me, h); err != nil {
		return nil, fmt.Errorf("could not reach Audiobookshelf at %s: %w", base, err)
	}
	prog := map[string]progress{}
	for _, p := range me.MediaProgress {
		if p.EpisodeID == "" {
			prog[p.LibraryItemID] = p
		}
	}
	var libs struct {
		Libraries []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			MediaType string `json:"mediaType"`
		} `json:"libraries"`
	}
	if err := meta.GetJSON(ctx, base+"/api/libraries", &libs, h); err != nil {
		return nil, err
	}
	var out []imports.Item
	for _, l := range libs.Libraries {
		if l.MediaType != "book" {
			continue
		}
		logf(job, "Library %q", l.Name)
		for page := 0; ctx.Err() == nil; page++ {
			var items struct {
				Results []struct {
					ID    string `json:"id"`
					Media struct {
						Duration float64 `json:"duration"`
						Metadata struct {
							Title         string   `json:"title"`
							AuthorName    string   `json:"authorName"`
							NarratorName  string   `json:"narratorName"`
							PublishedYear string   `json:"publishedYear"`
							Description   string   `json:"description"`
							Publisher     string   `json:"publisher"`
							ISBN          string   `json:"isbn"`
							ASIN          string   `json:"asin"`
							Genres        []string `json:"genres"`
						} `json:"metadata"`
					} `json:"media"`
				} `json:"results"`
				Total int `json:"total"`
			}
			if err := meta.GetJSON(ctx, base+"/api/libraries/"+url.PathEscape(l.ID)+"/items?limit=200&minified=1&page="+strconv.Itoa(page), &items, h); err != nil {
				return nil, err
			}
			for _, b := range items.Results {
				md := b.Media.Metadata
				it := imports.Item{Type: core.Book, Title: md.Title, Description: md.Description, Genres: md.Genres, Publisher: md.Publisher,
					Owned: true, OwnedFormat: "Audiobook", Runtime: int(b.Media.Duration / 60), Status: core.Planned}
				it.Year, _ = strconv.Atoi(md.PublishedYear)
				for _, a := range strings.Split(md.AuthorName, ",") {
					if a = strings.TrimSpace(a); a != "" {
						it.Creators = append(it.Creators, a)
					}
				}
				if md.ISBN != "" {
					it.AddID("isbn", md.ISBN, "")
				}
				if md.ASIN != "" {
					it.AddID("audible", md.ASIN, "https://www.audible.com/pd/"+md.ASIN)
				}
				if p, ok := prog[b.ID]; ok {
					switch {
					case p.IsFinished:
						it.Status, it.EndDate = core.Completed, unixDay(p.FinishedAt/1000)
					case p.Progress > 0:
						it.Status = core.Current
					}
					it.StartDate = unixDay(p.StartedAt / 1000)
					it.Notes = fmt.Sprintf("Listened %d%% in Audiobookshelf", int(p.Progress*100))
				}
				out = append(out, it)
			}
			if len(items.Results) == 0 || (page+1)*200 >= items.Total {
				break
			}
		}
	}
	logf(job, "Audiobookshelf: %d audiobooks", len(out))
	return out, nil
}

// ======================= Last.fm / ListenBrainz =======================

// album groups listens of one album.
type album struct {
	title, artist, cover, mbid string
	plays                      int
	first, last                int64
	days                       map[string]int
}

func albumsToItems(albums map[string]*album, source string) []imports.Item {
	var out []imports.Item
	for _, a := range albums {
		it := imports.Item{Type: core.Music, Title: a.title, Creators: []string{a.artist}, Cover: a.cover, Status: core.Completed,
			StartDate: unixDay(a.first), EndDate: unixDay(a.last), Notes: fmt.Sprintf("%d plays on %s", a.plays, source)}
		if a.mbid != "" {
			it.AddID("musicbrainz", a.mbid, "https://musicbrainz.org/release/"+a.mbid)
		}
		days := make([]string, 0, len(a.days))
		for d := range a.days {
			days = append(days, d)
		}
		sort.Strings(days)
		for _, d := range days {
			it.Activity = append(it.Activity, core.Activity{Day: d, Kind: "progress", Amount: a.days[d], Detail: "listened on " + source})
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

func (a *album) listen(ts int64) {
	a.plays++
	if a.first == 0 || ts < a.first {
		a.first = ts
	}
	if ts > a.last {
		a.last = ts
	}
	if d := unixDay(ts); d != "" {
		a.days[d]++
	}
}

// maxListens caps how much history one sync reads.
const maxListens = 20000

// LastFMPull imports the albums you've scrobbled on Last.fm (needs an API key
// from last.fm/api/account/create, set by the admin or pasted as the token).
func LastFMPull(ctx context.Context, username, key string, job *core.Job) ([]imports.Item, error) {
	if username == "" {
		return nil, errors.New("enter your Last.fm username")
	}
	if key == "" {
		return nil, errors.New("a Last.fm API key is needed (free at last.fm/api/account/create)")
	}
	albums := map[string]*album{}
	n := 0
	for page, pages := 1, 1; page <= pages && n < maxListens && ctx.Err() == nil; page++ {
		if job != nil {
			job.SetCurrent(fmt.Sprintf("Reading Last.fm scrobbles, page %d of %d", page, pages))
		}
		var res struct {
			RecentTracks struct {
				Track []struct {
					Name   string `json:"name"`
					Artist struct {
						Text string `json:"#text"`
					} `json:"artist"`
					Album struct {
						Text string `json:"#text"`
						MBID string `json:"mbid"`
					} `json:"album"`
					Image []struct {
						Size string `json:"size"`
						Text string `json:"#text"`
					} `json:"image"`
					Date *struct {
						UTS string `json:"uts"`
					} `json:"date"`
				} `json:"track"`
				Attr struct {
					TotalPages string `json:"totalPages"`
				} `json:"@attr"`
			} `json:"recenttracks"`
			Message string `json:"message"`
		}
		u := "https://ws.audioscrobbler.com/2.0/?method=user.getrecenttracks&format=json&limit=200&user=" + url.QueryEscape(username) + "&api_key=" + url.QueryEscape(key) + "&page=" + strconv.Itoa(page)
		if err := meta.GetJSON(ctx, u, &res, nil); err != nil {
			return nil, err
		}
		if res.Message != "" {
			return nil, errors.New("Last.fm: " + res.Message)
		}
		pages, _ = strconv.Atoi(res.RecentTracks.Attr.TotalPages)
		for _, t := range res.RecentTracks.Track {
			if t.Date == nil || t.Album.Text == "" { // now playing, or a single without an album
				continue
			}
			ts, _ := strconv.ParseInt(t.Date.UTS, 10, 64)
			k := strings.ToLower(t.Artist.Text + "\x00" + t.Album.Text)
			a := albums[k]
			if a == nil {
				a = &album{title: t.Album.Text, artist: t.Artist.Text, mbid: t.Album.MBID, days: map[string]int{}}
				for _, im := range t.Image {
					if im.Size == "extralarge" && im.Text != "" {
						a.cover = im.Text
					}
				}
				albums[k] = a
			}
			a.listen(ts)
			n++
		}
	}
	logf(job, "Last.fm: %d scrobbles, %d albums", n, len(albums))
	return albumsToItems(albums, "Last.fm"), nil
}

// ListenBrainzPull imports the albums from a public ListenBrainz history.
func ListenBrainzPull(ctx context.Context, username, token string, job *core.Job) ([]imports.Item, error) {
	if username == "" {
		return nil, errors.New("enter your ListenBrainz username")
	}
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Token " + token
	}
	albums := map[string]*album{}
	n := 0
	var maxTS int64
	for n < maxListens && ctx.Err() == nil {
		if job != nil {
			job.SetCurrent(fmt.Sprintf("Reading ListenBrainz listens (%d so far)", n))
		}
		var res struct {
			Payload struct {
				Listens []struct {
					ListenedAt    int64 `json:"listened_at"`
					TrackMetadata struct {
						ArtistName  string `json:"artist_name"`
						ReleaseName string `json:"release_name"`
						Additional  struct {
							ReleaseMBID string `json:"release_mbid"`
						} `json:"additional_info"`
						Mapping *struct {
							ReleaseMBID    string `json:"release_mbid"`
							CAAReleaseMBID string `json:"caa_release_mbid"`
						} `json:"mbid_mapping"`
					} `json:"track_metadata"`
				} `json:"listens"`
			} `json:"payload"`
		}
		u := "https://api.listenbrainz.org/1/user/" + url.PathEscape(username) + "/listens?count=1000"
		if maxTS > 0 {
			u += "&max_ts=" + strconv.FormatInt(maxTS, 10)
		}
		if err := meta.GetJSON(ctx, u, &res, h); err != nil {
			return nil, err
		}
		ls := res.Payload.Listens
		if len(ls) == 0 {
			break
		}
		for _, l := range ls {
			if maxTS == 0 || l.ListenedAt < maxTS {
				maxTS = l.ListenedAt
			}
			tm := l.TrackMetadata
			if tm.ReleaseName == "" {
				continue
			}
			k := strings.ToLower(tm.ArtistName + "\x00" + tm.ReleaseName)
			a := albums[k]
			if a == nil {
				a = &album{title: tm.ReleaseName, artist: tm.ArtistName, mbid: tm.Additional.ReleaseMBID, days: map[string]int{}}
				if tm.Mapping != nil {
					a.mbid = firstNonEmpty(a.mbid, tm.Mapping.ReleaseMBID)
					if c := firstNonEmpty(tm.Mapping.CAAReleaseMBID, tm.Mapping.ReleaseMBID); c != "" {
						a.cover = "https://coverartarchive.org/release/" + c + "/front-500"
					}
				}
				albums[k] = a
			}
			a.listen(l.ListenedAt)
			n++
		}
		if len(ls) < 1000 {
			break
		}
	}
	logf(job, "ListenBrainz: %d listens, %d albums", n, len(albums))
	return albumsToItems(albums, "ListenBrainz"), nil
}

func basicAuth(userPass string) string {
	return base64.StdEncoding.EncodeToString([]byte(userPass))
}

// ======================= Plex sign-in (PIN) =======================

const plexProduct = "GoTracker"

func plexHeaders(clientID string) map[string]string {
	return map[string]string{"X-Plex-Product": plexProduct, "X-Plex-Client-Identifier": clientID, "Accept": "application/json"}
}

// PlexPin starts a Plex sign-in: it returns the pin id and the plex.tv page
// where the user approves GoTracker.
func PlexPin(ctx context.Context, clientID string) (int64, string, error) {
	var pin struct {
		ID   int64  `json:"id"`
		Code string `json:"code"`
	}
	b, err := meta.Do(ctx, "POST", "https://plex.tv/api/v2/pins?strong=true", nil, plexHeaders(clientID))
	if err != nil {
		return 0, "", err
	}
	if err := json.Unmarshal(b, &pin); err != nil || pin.ID == 0 {
		return 0, "", errors.New("Plex did not start a sign-in")
	}
	auth := "https://app.plex.tv/auth#?clientID=" + url.QueryEscape(clientID) + "&code=" + url.QueryEscape(pin.Code) + "&context%5Bdevice%5D%5Bproduct%5D=" + plexProduct
	return pin.ID, auth, nil
}

// PlexPinToken returns the token once the user approved the sign-in ("" while waiting).
func PlexPinToken(ctx context.Context, clientID string, id int64) (string, error) {
	var pin struct {
		AuthToken string `json:"authToken"`
	}
	if err := meta.GetJSON(ctx, "https://plex.tv/api/v2/pins/"+strconv.FormatInt(id, 10), &pin, plexHeaders(clientID)); err != nil {
		return "", err
	}
	return pin.AuthToken, nil
}

// PlexServer is a server a Plex account can reach, with the token it takes: a
// server someone shares with you has its own, your account's isn't accepted.
type PlexServer struct{ Name, URL, Token string }

// PlexServers lists the servers a Plex account can reach: your own first, each
// with its best address (one on this network, else a direct one, else relayed).
func PlexServers(ctx context.Context, clientID, token string) ([]PlexServer, error) {
	h := plexHeaders(clientID)
	h["X-Plex-Token"] = token
	var res []plexResource
	if err := meta.GetJSON(ctx, "https://plex.tv/api/v2/resources?includeHttps=1", &res, h); err != nil {
		return nil, err
	}
	return pickPlexServers(res, token), nil
}

type plexResource struct {
	Name        string `json:"name"`
	Provides    string `json:"provides"`
	Owned       bool   `json:"owned"`
	AccessToken string `json:"accessToken"`
	Connections []struct {
		URI   string `json:"uri"`
		Local bool   `json:"local"`
		Relay bool   `json:"relay"`
	} `json:"connections"`
}

func pickPlexServers(res []plexResource, account string) []PlexServer {
	var own, shared []PlexServer
	for _, r := range res {
		if !strings.Contains(r.Provides, "server") || len(r.Connections) == 0 {
			continue
		}
		best := r.Connections[0]
		rank := func(local, relay bool) int {
			switch {
			case local:
				return 2
			case !relay:
				return 1
			}
			return 0
		}
		for _, c := range r.Connections[1:] {
			if rank(c.Local, c.Relay) > rank(best.Local, best.Relay) {
				best = c
			}
		}
		sv := PlexServer{Name: r.Name, URL: best.URI, Token: firstNonEmpty(r.AccessToken, account)}
		if r.Owned {
			own = append(own, sv)
		} else {
			shared = append(shared, sv)
		}
	}
	return append(own, shared...)
}
