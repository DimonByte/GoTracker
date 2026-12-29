package imports

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

// Format describes an import source shown in the UI.
type Format struct {
	Key   string
	Name  string
	Kind  string // file | online
	Help  string
	Types string
}

// Formats lists every import source.
// i18n: text
var Formats = []Format{
	{"auto", "Auto-detect file", "file", "Drop any supported export (CSV, XML, JSON, ZIP, GZ) and GoTracker figures out what it is.", "All"},
	{"gotracker", "GoTracker backup", "file", "A .zip or entries.csv exported from GoTracker (Import → Export). Restores everything including metadata, history and lists.", "All"},
	{"playnite", "Playnite library", "file", "Run tools/playnite-export.ps1 inside Playnite (Extensions → Interactive SDK PowerShell) and import the playnite-export.json it puts on your Desktop. CSV from the “Library Exporter” extension works too.", "Games"},
	{"yamtrack", "Yamtrack CSV", "file", "Yamtrack → Settings → Export → CSV.", "All"},
	{"yamtrackdb", "Yamtrack database (db.sqlite3)", "file", "Yamtrack’s own SQLite database file (in its data volume, usually db.sqlite3). Your GoTracker database is backed up first. If the file has several users, type which one below.", "All"},
	{"mal", "MyAnimeList XML", "file", "myanimelist.net/panel.php?go=export → download the anime and/or manga .xml.gz. (Kitsu and AniList's MAL-format exports work too.)", "Anime, Manga"},
	{"trakt", "Trakt export", "file", "A zip or the JSON files from a Trakt data export (watched, ratings, watchlist, history).", "Movies, TV"},
	{"tvtime", "TV Time export", "file", "The zip from TV Time's GDPR data request (support.tvtime.com), or the CSV files inside it.", "TV, Movies"},
	{"simkl", "Simkl export", "file", "Simkl → Settings → Data → Export as CSV or JSON backup.", "Movies, TV, Anime"},
	{"imdb", "IMDb CSV", "file", "IMDb → Your Ratings / Watchlist → ⋯ → Export (ratings.csv, watchlist.csv).", "Movies, TV, Games"},
	{"letterboxd", "Letterboxd export", "file", "Letterboxd → Settings → Import & Export → Export your data (zip).", "Movies"},
	{"goodreads", "Goodreads CSV", "file", "goodreads.com/review/import → Export Library.", "Books"},
	{"storygraph", "StoryGraph CSV", "file", "StoryGraph → Manage Account → Export StoryGraph Library.", "Books"},
	{"csv", "Generic CSV", "file", "Any CSV with at least a title column. Recognised columns: title, type, status, score/rating, progress, start/end date, notes, imdb/tmdb/mal ids.", "Any"},
	{"anilist", "AniList (username)", "online", "Public AniList profile — no login needed.", "Anime, Manga"},
	{"malonline", "MyAnimeList (username)", "online", "Public MyAnimeList list — no login needed.", "Anime, Manga"},
	{"vndb", "VNDB (username)", "online", "Public VNDB user list — no login needed.", "Visual Novels"},
	{"steam", "Steam (profile)", "online", "SteamID64, vanity name or profile URL. Profile and game details must be public. A free Steam Web API key (Data Providers) gives playtime.", "Games"},
	{"psn", "PlayStation (NPSSO)", "online", "Sign in at playstation.com, then open ca.account.sony.com/api/v1/ssocookie and paste the npsso value. Imports played games with playtime. ⚠ Uses Sony's unofficial app API (as Playnite's PlayStation plugin does) — use at your own risk.", "Games"},
	{"xbox", "Xbox (OpenXBL key)", "online", "Free API key from xbl.io (sign in with your Xbox account). Imports your title history.", "Games"},
	{"kitsu", "Kitsu (username)", "online", "Public Kitsu library — no login needed.", "Anime, Manga"},
	{"shikimori", "Shikimori (username)", "online", "Public Shikimori list — no login needed.", "Anime, Manga"},
	{"openlibrary", "Open Library (username)", "online", "Your Open Library reading log (must be public).", "Books"},
	{"calibre", "Calibre library (folder)", "online", "Path to your Calibre library folder on the computer running GoTracker (the one containing metadata.db).", "Books, Comics, Manga"},
	{"traktonline", "Trakt (username)", "online", "Needs a Trakt API client ID (free, trakt.tv/oauth/applications) in Data Providers. Profile must be public.", "Movies, TV"},
	{"plex", "Plex Media Server", "online", "Your server's address and a Plex token. Imports what you've watched, with your ratings.", "Movies, TV"},
	{"jellyfin", "Jellyfin", "online", "Your server's address (add a space and a user name to pick a user) and an API key.", "Movies, TV"},
	{"emby", "Emby", "online", "Your server's address (add a space and a user name to pick a user) and an API key.", "Movies, TV"},
	{"kodi", "Kodi", "online", "Kodi's web interface address (Settings → Services → Control) and user:password if set.", "Movies, TV"},
	{"audiobookshelf", "Audiobookshelf", "online", "Your server's address and an API token. Imports audiobooks with your listening progress.", "Books"},
	{"komga", "Komga", "online", "Your server's address and an API key. Imports every series with how much of it you've read.", "Comics, Manga, Books"},
	{"kavita", "Kavita", "online", "Your server's address and an API key. Imports every series with how much of it you've read and your ratings.", "Comics, Manga, Books"},
	{"lastfm", "Last.fm (username)", "online", "Your scrobbled albums. Needs a free Last.fm API key (admin, or paste your own).", "Music"},
	{"listenbrainz", "ListenBrainz (username)", "online", "Your listened albums from a public ListenBrainz profile.", "Music"},
}

// Detect guesses the format of uploaded files.
func Detect(files []File) string {
	for _, f := range files {
		if strings.HasPrefix(string(f.Data[:min(len(f.Data), 16)]), "SQLite format 3") {
			return "yamtrackdb"
		}
		if IsPlayniteJSON(f.Data) {
			return "playnite"
		}
	}
	if k := detectMore(files); k != "" {
		return k
	}
	for _, f := range files {
		n := strings.ToLower(lastPath(f.Name))
		d := f.Data
		head := strings.ToLower(string(d[:min(len(d), 4000)]))
		switch {
		case strings.HasSuffix(n, ".xml") && strings.Contains(head, "<myanimelist"):
			return "mal"
		case strings.HasSuffix(n, ".json") && (strings.Contains(head, `"trakt"`) || strings.Contains(n, "watched-") || strings.Contains(n, "watched_")):
			return "trakt"
		case strings.HasSuffix(n, ".json") && (strings.Contains(head, `"simkl"`)):
			return "simkl"
		case !strings.HasSuffix(n, ".csv"):
			continue
		}
		t, err := ParseCSV(d)
		if err != nil {
			continue
		}
		switch {
		case IsGoTrackerCSV(t):
			return "gotracker"
		case t.Has("CompletionStatus", "Completion Status") && t.Has("Name"):
			return "playnite"
		case t.Has("media_id") && t.Has("source") && t.Has("media_type"):
			return "yamtrack"
		case t.Has("Exclusive Shelf") || t.Has("Bookshelves"):
			return "goodreads"
		case t.Has("Read Status") && t.Has("Star Rating"):
			return "storygraph"
		case t.Has("Letterboxd URI"):
			return "letterboxd"
		case t.Has("Const") && t.Has("Title Type"):
			return "imdb"
		case t.Has("SIMKL_ID") || t.Has("simkl id") || t.Has("LastEpWatched"):
			return "simkl"
		case t.Has("tv_show_name") || t.Has("episode_season_number") || strings.Contains(n, "tracking-prod") || strings.Contains(n, "seen_episode") || strings.Contains(n, "followed_tv_show"):
			return "tvtime"
		}
	}
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			return "csv"
		}
	}
	return ""
}

// Parse dispatches to the parser for format.
func Parse(format string, files []File, defaultType core.MediaType) ([]Item, error) {
	if format == "auto" || format == "" {
		format = Detect(files)
		if format == "" {
			return nil, fmt.Errorf("could not recognise the file format — pick it explicitly")
		}
	}
	if items, ok, err := parseMore(format, files, defaultType); ok {
		return items, err
	}
	switch format {
	case "gotracker":
		return ParseGoTracker(files)
	case "yamtrack":
		return eachCSV(files, parseYamtrack)
	case "playnite":
		return parsePlaynite(files)
	case "mal":
		return parseMALFiles(files)
	case "trakt":
		return parseTrakt(files)
	case "tvtime":
		return parseTVTime(files)
	case "simkl":
		return parseSimkl(files)
	case "imdb":
		return eachCSV(files, parseIMDb)
	case "letterboxd":
		return parseLetterboxd(files)
	case "goodreads":
		return eachCSV(files, parseGoodreads)
	case "storygraph":
		return eachCSV(files, parseStoryGraph)
	case "csv":
		return eachCSV(files, func(t *CSVTable) ([]Item, error) { return parseGenericCSV(t, defaultType) })
	}
	return nil, fmt.Errorf("unknown format %q", format)
}

// FormatName returns a display name for a format key.
func FormatName(key string) string {
	for _, f := range Formats {
		if f.Key == key {
			return f.Name
		}
	}
	return key
}

func eachCSV(files []File, fn func(*CSVTable) ([]Item, error)) ([]Item, error) {
	var out []Item
	var lastErr error
	for _, f := range files {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".csv") && len(files) > 1 {
			continue
		}
		t, err := ParseCSV(f.Data)
		if err != nil {
			lastErr = err
			continue
		}
		items, err := fn(t)
		if err != nil {
			lastErr = err
			continue
		}
		out = append(out, items...)
	}
	if len(out) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return out, nil
}

// ---------------- Yamtrack ----------------

func yamProvider(source string, t core.MediaType, id string) (string, string) {
	switch strings.ToLower(source) {
	case "tmdb":
		kind := "movie"
		if t != core.Movie {
			kind = "tv"
		}
		return "tmdb", kind + ":" + id
	case "mal":
		return "mal", id
	case "manual", "":
		return "", ""
	}
	return strings.ToLower(source), id
}

func parseYamtrack(t *CSVTable) ([]Item, error) {
	type agg struct {
		item     *Item
		episodes map[string]string // "s|e" -> date
		seasons  int
	}
	byKey := map[string]*agg{}
	var order []string
	for _, r := range t.Rows {
		mt := strings.ToLower(t.Get(r, "media_type"))
		source := t.Get(r, "source")
		mid := t.Get(r, "media_id")
		key := source + ":" + mid
		typ := core.ParseType(mt)
		if mt == "season" || mt == "episode" {
			typ = core.TV
		}
		if source == "mal" && typ == core.TV {
			typ = core.Anime
		}
		a := byKey[key]
		if a == nil {
			a = &agg{item: &Item{Type: typ}, episodes: map[string]string{}}
			byKey[key] = a
			order = append(order, key)
			if p, id := yamProvider(source, typ, mid); p != "" {
				a.item.AddID(p, id, "")
			}
		}
		it := a.item
		if title := t.Get(r, "title"); title != "" && (it.Title == "" || mt == "tv" || mt == "movie" || mt == "anime") {
			if mt == "season" || mt == "episode" {
				if it.Title == "" {
					it.Title = title
				}
			} else {
				it.Title = title
			}
		}
		switch mt {
		case "episode":
			k := t.Get(r, "season_number") + "|" + t.Get(r, "episode_number")
			a.episodes[k] = core.NormDate(t.Get(r, "end_date", "watch_date", "created_at"))
			continue
		case "season":
			a.seasons += t.Int(r, "progress")
			if d := core.NormDate(t.Get(r, "start_date")); d != "" && (it.StartDate == "" || d < it.StartDate) {
				it.StartDate = d
			}
			continue
		}
		if img := t.Get(r, "image"); img != "" && !strings.Contains(img, "none.svg") {
			it.Cover = img
		}
		it.Status = mapYamStatus(t.Get(r, "status"))
		if s := t.Float(r, "score"); s > 0 {
			it.Score = ScorePtr(s * 10)
		}
		it.Progress = t.Int(r, "progress")
		it.Notes = t.Get(r, "notes")
		it.StartDate = firstNonEmpty(core.NormDate(t.Get(r, "start_date")), it.StartDate)
		it.EndDate = core.NormDate(t.Get(r, "end_date"))
		it.Repeats = t.Int(r, "repeats")
		it.AddedAt = t.Get(r, "created_at")
	}
	var out []Item
	for _, k := range order {
		a := byKey[k]
		it := a.item
		if len(a.episodes) > 0 {
			it.Progress = len(a.episodes)
			days := map[string]int{}
			for _, d := range a.episodes {
				if d != "" {
					days[d]++
				}
			}
			for d, n := range days {
				it.Activity = append(it.Activity, core.Activity{Day: d, Kind: "import", Amount: n})
			}
		} else if it.Type == core.TV && it.Progress == 0 && a.seasons > 0 {
			it.Progress = a.seasons
		}
		if it.Status == "" {
			if it.Progress > 0 {
				it.Status = core.Current
			} else {
				it.Status = core.Planned
			}
		}
		out = append(out, *it)
	}
	return out, nil
}

func mapYamStatus(s string) core.Status {
	switch strings.ToLower(s) {
	case "in progress":
		return core.Current
	case "planning":
		return core.Planned
	}
	return core.ParseStatus(s)
}

// ---------------- MyAnimeList XML ----------------

type malXML struct {
	Info struct {
		Type int `xml:"user_export_type"`
	} `xml:"myinfo"`
	Anime []struct {
		ID         string  `xml:"series_animedb_id"`
		Title      string  `xml:"series_title"`
		Type       string  `xml:"series_type"`
		Episodes   int     `xml:"series_episodes"`
		Watched    int     `xml:"my_watched_episodes"`
		Start      string  `xml:"my_start_date"`
		Finish     string  `xml:"my_finish_date"`
		Score      float64 `xml:"my_score"`
		Status     string  `xml:"my_status"`
		Times      int     `xml:"my_times_watched"`
		Comments   string  `xml:"my_comments"`
		Tags       string  `xml:"my_tags"`
		Storage    string  `xml:"my_storage"`
		Rewatching string  `xml:"my_rewatching"`
	} `xml:"anime"`
	Manga []struct {
		ID        string  `xml:"manga_mangadb_id"`
		Title     string  `xml:"manga_title"`
		Volumes   int     `xml:"manga_volumes"`
		Chapters  int     `xml:"manga_chapters"`
		ReadCh    int     `xml:"my_read_chapters"`
		ReadVol   int     `xml:"my_read_volumes"`
		Start     string  `xml:"my_start_date"`
		Finish    string  `xml:"my_finish_date"`
		Score     float64 `xml:"my_score"`
		Status    string  `xml:"my_status"`
		Times     int     `xml:"my_times_read"`
		Comments  string  `xml:"my_comments"`
		Tags      string  `xml:"my_tags"`
		Storage   string  `xml:"my_storage"`
		Rereading string  `xml:"my_rereading"`
	} `xml:"manga"`
}

func parseMALFiles(files []File) ([]Item, error) {
	var out []Item
	for _, f := range files {
		if !strings.Contains(string(f.Data[:min(len(f.Data), 2000)]), "<myanimelist") {
			continue
		}
		items, err := ParseMALXML(f.Data)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no MyAnimeList XML found")
	}
	return out, nil
}

// ParseMALXML parses a MyAnimeList export.
func ParseMALXML(data []byte) ([]Item, error) {
	var x malXML
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	dec.Strict = false
	if err := dec.Decode(&x); err != nil {
		return nil, err
	}
	var out []Item
	for _, a := range x.Anime {
		it := Item{Type: core.Anime, Title: a.Title, Status: malStatus(a.Status), Score: ScorePtr(a.Score * 10), Progress: a.Watched, Total: a.Episodes,
			StartDate: core.NormDate(a.Start), EndDate: core.NormDate(a.Finish), Repeats: a.Times, Notes: a.Comments, Tags: splitList(a.Tags, ","),
			Owned: a.Storage != "" && a.Storage != "None", OwnedFormat: strings.TrimPrefix(a.Storage, "None")}
		if a.Rewatching == "1" {
			it.Status = core.Repeating
		}
		it.AddID("mal", a.ID, "https://myanimelist.net/anime/"+a.ID)
		out = append(out, it)
	}
	for _, m := range x.Manga {
		it := Item{Type: core.Manga, Title: m.Title, Status: malStatus(m.Status), Score: ScorePtr(m.Score * 10), Progress: m.ReadCh, Total: m.Chapters,
			StartDate: core.NormDate(m.Start), EndDate: core.NormDate(m.Finish), Repeats: m.Times, Notes: m.Comments, Tags: splitList(m.Tags, ","),
			Owned: m.Storage != "" && m.Storage != "None", OwnedFormat: strings.TrimPrefix(m.Storage, "None")}
		if m.Rereading == "1" {
			it.Status = core.Repeating
		}
		it.AddID("mal", m.ID, "https://myanimelist.net/manga/"+m.ID)
		out = append(out, it)
	}
	return out, nil
}

func malStatus(s string) core.Status {
	switch strings.TrimSpace(s) {
	case "1", "Watching", "Reading":
		return core.Current
	case "2", "Completed":
		return core.Completed
	case "3", "On-Hold":
		return core.Paused
	case "4", "Dropped":
		return core.Dropped
	case "6", "Plan to Watch", "Plan to Read":
		return core.Planned
	}
	if st := core.ParseStatus(s); st != "" {
		return st
	}
	return core.Planned
}

// ---------------- Trakt ----------------

type traktIDs struct {
	Trakt int    `json:"trakt"`
	Slug  string `json:"slug"`
	IMDb  string `json:"imdb"`
	TMDB  int    `json:"tmdb"`
	TVDB  int    `json:"tvdb"`
}

type traktMedia struct {
	Title         string   `json:"title"`
	Year          int      `json:"year"`
	IDs           traktIDs `json:"ids"`
	Runtime       int      `json:"runtime"`
	AiredEpisodes int      `json:"aired_episodes"`
}

// TraktRow is one row of a Trakt export or API response.
type TraktRow struct {
	Type          string      `json:"type"`
	Plays         int         `json:"plays"`
	LastWatchedAt string      `json:"last_watched_at"`
	WatchedAt     string      `json:"watched_at"`
	Rating        float64     `json:"rating"`
	RatedAt       string      `json:"rated_at"`
	ListedAt      string      `json:"listed_at"`
	Movie         *traktMedia `json:"movie"`
	Show          *traktMedia `json:"show"`
	Episode       *struct {
		Season int `json:"season"`
		Number int `json:"number"`
	} `json:"episode"`
	Seasons []struct {
		Number   int `json:"number"`
		Episodes []struct {
			Number        int    `json:"number"`
			Plays         int    `json:"plays"`
			LastWatchedAt string `json:"last_watched_at"`
		} `json:"episodes"`
	} `json:"seasons"`
}

// ParseTraktRows converts Trakt API/export rows into items (shared with online sync).
func ParseTraktRows(groups map[string][]TraktRow) []Item {
	items := map[string]*Item{}
	var order []string
	get := func(m *traktMedia, t core.MediaType) *Item {
		key := fmt.Sprintf("%s:%d:%s", t, m.IDs.Trakt, m.Title)
		it := items[key]
		if it == nil {
			it = &Item{Type: t, Title: m.Title, Year: m.Year, Runtime: m.Runtime}
			if t == core.TV && m.AiredEpisodes > 0 {
				it.Total = m.AiredEpisodes
			}
			kind := "movie"
			if t == core.TV {
				kind = "tv"
			}
			if m.IDs.Trakt > 0 {
				it.AddID("trakt", strconv.Itoa(m.IDs.Trakt), "https://trakt.tv/"+map[core.MediaType]string{core.Movie: "movies", core.TV: "shows"}[t]+"/"+m.IDs.Slug)
			}
			it.AddID("imdb", m.IDs.IMDb, "")
			if m.IDs.TMDB > 0 {
				it.AddID("tmdb", kind+":"+strconv.Itoa(m.IDs.TMDB), "")
			}
			if m.IDs.TVDB > 0 && t == core.TV {
				it.AddID("tvdb", strconv.Itoa(m.IDs.TVDB), "")
			}
			items[key] = it
			order = append(order, key)
		}
		return it
	}
	episodesSeen := map[*Item]map[string]bool{}
	for kind, rows := range groups {
		for _, r := range rows {
			var it *Item
			switch {
			case r.Movie != nil:
				it = get(r.Movie, core.Movie)
			case r.Show != nil:
				it = get(r.Show, core.TV)
			default:
				continue
			}
			switch {
			case strings.Contains(kind, "rating"):
				if r.Rating > 0 && (r.Episode == nil) {
					it.Score = ScorePtr(r.Rating * 10)
				}
			case strings.Contains(kind, "watchlist"):
				if it.Status == "" {
					it.Status = core.Planned
				}
				it.AddedAt = firstNonEmpty(it.AddedAt, r.ListedAt)
			case strings.Contains(kind, "history"):
				day := core.NormDate(r.WatchedAt)
				if r.Movie != nil {
					it.Status = core.Completed
					if day > it.EndDate {
						it.EndDate = day
					}
					it.Activity = append(it.Activity, core.Activity{Day: day, Kind: "import", Amount: 1})
				} else if r.Episode != nil {
					if episodesSeen[it] == nil {
						episodesSeen[it] = map[string]bool{}
					}
					k := fmt.Sprintf("%d|%d", r.Episode.Season, r.Episode.Number)
					if r.Episode.Season > 0 && !episodesSeen[it][k] {
						episodesSeen[it][k] = true
						it.Activity = append(it.Activity, core.Activity{Day: day, Kind: "import", Amount: 1})
						if day > it.EndDate {
							it.EndDate = day
						}
						if it.StartDate == "" || day < it.StartDate {
							it.StartDate = day
						}
					}
				}
			default: // watched
				day := core.NormDate(r.LastWatchedAt)
				if r.Movie != nil {
					it.Status = core.Completed
					it.EndDate = day
					if r.Plays > 1 {
						it.Repeats = r.Plays - 1
					}
					if len(it.Activity) == 0 {
						it.Activity = append(it.Activity, core.Activity{Day: day, Kind: "import", Amount: 1})
					}
				} else {
					if episodesSeen[it] == nil {
						episodesSeen[it] = map[string]bool{}
					}
					for _, s := range r.Seasons {
						if s.Number == 0 {
							continue
						}
						for _, e := range s.Episodes {
							k := fmt.Sprintf("%d|%d", s.Number, e.Number)
							if !episodesSeen[it][k] {
								episodesSeen[it][k] = true
								it.Activity = append(it.Activity, core.Activity{Day: core.NormDate(e.LastWatchedAt), Kind: "import", Amount: 1})
							}
						}
					}
					it.EndDate = day
				}
			}
		}
	}
	var out []Item
	for _, k := range order {
		it := items[k]
		if it.Type == core.TV {
			if n := len(episodesSeen[it]); n > 0 {
				it.Progress = n
				if it.Total > 0 && n >= it.Total {
					it.Status = core.Completed
				} else {
					it.Status = core.Current
					it.EndDate = ""
				}
			}
			// merge activity by day
			days := map[string]int{}
			for _, a := range it.Activity {
				if a.Day != "" {
					days[a.Day] += a.Amount
				}
			}
			it.Activity = nil
			for d, n := range days {
				it.Activity = append(it.Activity, core.Activity{Day: d, Kind: "import", Amount: n})
			}
			sort.Slice(it.Activity, func(i, j int) bool { return it.Activity[i].Day < it.Activity[j].Day })
		}
		if it.Status == "" {
			if it.Score != nil {
				it.Status = core.Completed
			} else {
				it.Status = core.Planned
			}
		}
		if it.Type == core.Movie && it.Status == core.Completed {
			it.Progress = 1
		}
		out = append(out, *it)
	}
	return out
}

func parseTrakt(files []File) ([]Item, error) {
	groups := map[string][]TraktRow{}
	for _, f := range files {
		n := strings.ToLower(lastPath(f.Name))
		if !strings.HasSuffix(n, ".json") {
			continue
		}
		var rows []TraktRow
		if err := json.Unmarshal(f.Data, &rows); err != nil {
			continue
		}
		kind := "watched"
		switch {
		case strings.Contains(n, "rating"):
			kind = "ratings"
		case strings.Contains(n, "watchlist"):
			kind = "watchlist"
		case strings.Contains(n, "history"):
			kind = "history"
		case strings.Contains(n, "collection"):
			kind = "collection"
		}
		if kind == "collection" {
			for i := range rows {
				rows[i].LastWatchedAt = ""
			}
			continue
		}
		groups[kind+n] = rows
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("no Trakt JSON files found")
	}
	// prefer 'watched' over 'history' to avoid double counting if both exist
	hasWatched := false
	for k := range groups {
		if strings.HasPrefix(k, "watched") {
			hasWatched = true
		}
	}
	if hasWatched {
		for k := range groups {
			if strings.HasPrefix(k, "history") {
				delete(groups, k)
			}
		}
	}
	return ParseTraktRows(groups), nil
}

// ---------------- TV Time ----------------

func parseTVTime(files []File) ([]Item, error) {
	type show struct {
		it       *Item
		episodes map[string]string
	}
	shows := map[string]*show{}
	var order []string
	getShow := func(name, id string) *show {
		k := strings.ToLower(name)
		if k == "" {
			k = "id:" + id
		}
		s := shows[k]
		if s == nil {
			s = &show{it: &Item{Type: core.TV, Title: name}, episodes: map[string]string{}}
			if id != "" {
				s.it.AddID("tvdb", id, "")
			}
			shows[k] = s
			order = append(order, k)
		}
		return s
	}
	var movies []Item
	for _, f := range files {
		n := strings.ToLower(lastPath(f.Name))
		if !strings.HasSuffix(n, ".csv") {
			continue
		}
		t, err := ParseCSV(f.Data)
		if err != nil {
			continue
		}
		showCol := []string{"tv_show_name", "show_name", "series_name", "tv show name", "series"}
		movieCol := []string{"movie_name", "movie_title"}
		switch {
		case t.Has(movieCol...) || (t.Has("entity_type") && t.Has("title")):
			for _, r := range t.Rows {
				if t.Has("entity_type") && !strings.Contains(strings.ToLower(t.Get(r, "entity_type")), "movie") {
					continue
				}
				title := t.Get(r, append(movieCol, "title")...)
				if title == "" {
					continue
				}
				day := core.NormDate(t.Get(r, "watched_at", "created_at", "updated_at"))
				it := Item{Type: core.Movie, Title: title, Status: core.Completed, Progress: 1, EndDate: day}
				if strings.Contains(n, "watchlist") || strings.Contains(strings.ToLower(t.Get(r, "type", "list")), "watchlist") {
					it.Status, it.Progress, it.EndDate = core.Planned, 0, ""
				}
				it.AddID("tvdb_movie", t.Get(r, "movie_id", "tvdb_id"), "")
				it.AddID("imdb", t.Get(r, "imdb_id"), "")
				movies = append(movies, it)
			}
		case t.Has(showCol...):
			hasEp := t.Has("episode_number", "episode", "number") && t.Has("episode_season_number", "season_number", "season")
			for _, r := range t.Rows {
				name := t.Get(r, showCol...)
				s := getShow(name, t.Get(r, "tv_show_id", "show_id", "series_id", "tvdb_id"))
				if hasEp {
					se := t.Get(r, "episode_season_number", "season_number", "season")
					ep := t.Get(r, "episode_number", "episode", "number")
					if se == "0" || ep == "" {
						continue
					}
					s.episodes[se+"|"+ep] = core.NormDate(t.Get(r, "watched_at", "created_at", "updated_at"))
				} else if strings.Contains(n, "follow") || strings.Contains(n, "favorite") {
					if strings.Contains(n, "favorite") {
						s.it.Favorite = true
					}
					s.it.AddedAt = firstNonEmpty(s.it.AddedAt, t.Get(r, "created_at"))
				}
			}
		}
	}
	var out []Item
	for _, k := range order {
		s := shows[k]
		it := s.it
		if it.Title == "" {
			continue
		}
		it.Progress = len(s.episodes)
		if it.Progress > 0 {
			it.Status = core.Current
			days := map[string]int{}
			for _, d := range s.episodes {
				if d != "" {
					days[d]++
					if it.StartDate == "" || d < it.StartDate {
						it.StartDate = d
					}
				}
			}
			for d, n := range days {
				it.Activity = append(it.Activity, core.Activity{Day: d, Kind: "import", Amount: n})
			}
		} else {
			it.Status = core.Planned
		}
		out = append(out, *it)
	}
	out = append(out, movies...)
	if len(out) == 0 {
		return nil, fmt.Errorf("no TV Time shows or movies found in the export")
	}
	return out, nil
}

// ---------------- Simkl ----------------

var reSimklEp = regexp.MustCompile(`(?i)s(\d+)\s*e(\d+)`)

func simklStatus(s string) core.Status {
	switch strings.ToLower(strings.ReplaceAll(s, " ", "")) {
	case "watching":
		return core.Current
	case "plantowatch", "plan_to_watch":
		return core.Planned
	case "completed":
		return core.Completed
	case "hold", "onhold":
		return core.Paused
	case "dropped", "notinteresting":
		return core.Dropped
	}
	return core.ParseStatus(s)
}

func parseSimkl(files []File) ([]Item, error) {
	var out []Item
	for _, f := range files {
		n := strings.ToLower(f.Name)
		if strings.HasSuffix(n, ".json") {
			var data map[string][]struct {
				Status        string  `json:"status"`
				UserRating    float64 `json:"user_rating"`
				LastWatchedAt string  `json:"last_watched_at"`
				AddedAt       string  `json:"added_to_watchlist_at"`
				Watched       int     `json:"watched_episodes_count"`
				Total         int     `json:"total_episodes_count"`
				Show          *struct {
					Title string         `json:"title"`
					Year  int            `json:"year"`
					IDs   map[string]any `json:"ids"`
				} `json:"show"`
				Movie *struct {
					Title string         `json:"title"`
					Year  int            `json:"year"`
					IDs   map[string]any `json:"ids"`
				} `json:"movie"`
			}
			if err := json.Unmarshal(f.Data, &data); err != nil {
				continue
			}
			for group, rows := range data {
				for _, r := range rows {
					it := Item{Status: simklStatus(r.Status), Score: ScorePtr(r.UserRating * 10), AddedAt: r.AddedAt}
					var ids map[string]any
					switch {
					case r.Movie != nil:
						it.Type, it.Title, it.Year, ids = core.Movie, r.Movie.Title, r.Movie.Year, r.Movie.IDs
						if it.Status == core.Completed {
							it.Progress = 1
							it.EndDate = core.NormDate(r.LastWatchedAt)
						}
					case r.Show != nil:
						it.Type, it.Title, it.Year, ids = core.TV, r.Show.Title, r.Show.Year, r.Show.IDs
						if group == "anime" {
							it.Type = core.Anime
						}
						it.Progress, it.Total = r.Watched, r.Total
						if it.Status == core.Completed {
							it.EndDate = core.NormDate(r.LastWatchedAt)
						}
					default:
						continue
					}
					addSimklIDs(&it, ids)
					out = append(out, it)
				}
			}
			continue
		}
		if !strings.HasSuffix(n, ".csv") {
			continue
		}
		t, err := ParseCSV(f.Data)
		if err != nil {
			continue
		}
		for _, r := range t.Rows {
			typ := core.ParseType(t.Get(r, "Type", "kind"))
			if typ == "" || !typ.Valid() {
				typ = core.TV
			}
			it := Item{Type: typ, Title: t.Get(r, "Title", "Name"), Year: t.Int(r, "Year"), Status: simklStatus(t.Get(r, "Watchlist", "Status", "List")),
				Score: ScorePtr(t.Float(r, "Rating", "User Rating") * 10), Notes: t.Get(r, "Memo", "Notes"), EndDate: core.NormDate(t.Get(r, "WatchedDate", "Watched Date", "Last Watched"))}
			if m := reSimklEp.FindStringSubmatch(t.Get(r, "LastEpWatched", "Last Episode")); m != nil {
				if s, _ := strconv.Atoi(m[1]); s <= 1 {
					it.Progress, _ = strconv.Atoi(m[2])
				}
			}
			if typ == core.Movie && it.Status == core.Completed {
				it.Progress = 1
			}
			it.AddID("simkl", t.Get(r, "SIMKL_ID", "simkl"), "")
			it.AddID("imdb", t.Get(r, "IMDB", "imdb_id"), "")
			if v := t.Get(r, "TMDB"); v != "" {
				kind := "tv"
				if typ == core.Movie {
					kind = "movie"
				}
				it.AddID("tmdb", kind+":"+v, "")
			}
			it.AddID("tvdb", t.Get(r, "TVDB"), "")
			it.AddID("mal", t.Get(r, "MAL"), "")
			if it.Status == "" {
				it.Status = core.Planned
			}
			out = append(out, it)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no Simkl data found")
	}
	return out, nil
}

func addSimklIDs(it *Item, ids map[string]any) {
	str := func(k string) string {
		switch v := ids[k].(type) {
		case string:
			return v
		case float64:
			return strconv.Itoa(int(v))
		}
		return ""
	}
	it.AddID("simkl", str("simkl"), "")
	it.AddID("imdb", str("imdb"), "")
	it.AddID("mal", str("mal"), "")
	it.AddID("anilist", str("anilist"), "")
	it.AddID("tvdb", str("tvdb"), "")
	if v := str("tmdb"); v != "" {
		kind := "tv"
		if it.Type == core.Movie {
			kind = "movie"
		}
		it.AddID("tmdb", kind+":"+v, "")
	}
}

// ---------------- IMDb ----------------

func parseIMDb(t *CSVTable) ([]Item, error) {
	isWatchlist := !t.Has("Your Rating")
	var out []Item
	for _, r := range t.Rows {
		tt := strings.ToLower(t.Get(r, "Title Type"))
		var typ core.MediaType
		switch {
		case strings.Contains(tt, "episode"):
			continue
		case strings.Contains(tt, "series"):
			typ = core.TV
		case strings.Contains(tt, "game"):
			typ = core.Game
		case strings.Contains(tt, "podcast"):
			typ = core.Podcast
		default:
			typ = core.Movie
		}
		it := Item{Type: typ, Title: t.Get(r, "Title"), OriginalTitle: t.Get(r, "Original Title"), Year: t.Int(r, "Year"), Runtime: t.Int(r, "Runtime (mins)"),
			Genres: splitList(t.Get(r, "Genres"), ","), Creators: splitList(t.Get(r, "Directors"), ","), Notes: t.Get(r, "Description")}
		if typ == core.TV {
			it.Runtime = 0
		}
		id := t.Get(r, "Const")
		it.AddID("imdb", id, "https://www.imdb.com/title/"+id+"/")
		if isWatchlist {
			it.Status = core.Planned
			it.AddedAt = t.Get(r, "Created")
		} else {
			it.Score = ScorePtr(t.Float(r, "Your Rating") * 10)
			it.Status = core.Completed
			if typ == core.TV {
				it.Status = core.Current
			}
			it.EndDate = core.NormDate(t.Get(r, "Date Rated"))
			if typ == core.Movie {
				it.Progress = 1
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// ---------------- Letterboxd ----------------

func parseLetterboxd(files []File) ([]Item, error) {
	items := map[string]*Item{}
	var order []string
	get := func(name string, year int, uri string) *Item {
		k := strings.ToLower(name) + "|" + strconv.Itoa(year)
		it := items[k]
		if it == nil {
			it = &Item{Type: core.Movie, Title: name, Year: year}
			if uri != "" {
				it.AddID("letterboxd", strings.TrimPrefix(uri, "https://boxd.it/"), uri)
			}
			items[k] = it
			order = append(order, k)
		}
		return it
	}
	diaryCount := map[*Item]int{}
	for _, f := range files {
		n := strings.ToLower(lastPath(f.Name))
		if !strings.HasSuffix(n, ".csv") || strings.Contains(f.Name, "deleted/") || strings.Contains(f.Name, "orphaned/") {
			continue
		}
		t, err := ParseCSV(f.Data)
		if err != nil || !t.Has("Name") {
			continue
		}
		for _, r := range t.Rows {
			it := get(t.Get(r, "Name"), t.Int(r, "Year"), t.Get(r, "Letterboxd URI"))
			switch {
			case strings.HasPrefix(n, "watchlist"):
				if it.Status == "" {
					it.Status = core.Planned
					it.AddedAt = t.Get(r, "Date")
				}
			case strings.HasPrefix(n, "diary"):
				day := core.NormDate(t.Get(r, "Watched Date", "Date"))
				it.Status, it.Progress = core.Completed, 1
				diaryCount[it]++
				it.Activity = append(it.Activity, core.Activity{Day: day, Kind: "import", Amount: 1})
				if day > it.EndDate {
					it.EndDate = day
				}
				if s := t.Float(r, "Rating"); s > 0 {
					it.Score = ScorePtr(s * 20)
				}
				if tags := t.Get(r, "Tags"); tags != "" {
					it.Tags = splitList(tags, ",")
				}
			case strings.HasPrefix(n, "ratings"):
				if s := t.Float(r, "Rating"); s > 0 {
					it.Score = ScorePtr(s * 20)
				}
				it.Status, it.Progress = core.Completed, 1
			case strings.HasPrefix(n, "watched"):
				it.Status, it.Progress = core.Completed, 1
				if it.EndDate == "" {
					it.EndDate = core.NormDate(t.Get(r, "Date"))
				}
			case strings.HasPrefix(n, "reviews"):
				it.Notes = t.Get(r, "Review")
			case strings.HasPrefix(n, "likes") || strings.Contains(f.Name, "likes/"):
				it.Favorite = true
			}
		}
	}
	var out []Item
	for _, k := range order {
		it := items[k]
		if c := diaryCount[it]; c > 1 {
			it.Repeats = c - 1
		}
		if it.Status == "" {
			it.Status = core.Completed
			it.Progress = 1
		}
		out = append(out, *it)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no Letterboxd CSV files found")
	}
	return out, nil
}

// ---------------- Goodreads ----------------

func cleanISBN(s string) string { return strings.Trim(s, `="' `) }

func parseGoodreads(t *CSVTable) ([]Item, error) {
	var out []Item
	for _, r := range t.Rows {
		it := Item{Type: core.Book, Title: t.Get(r, "Title"), Year: t.Int(r, "Original Publication Year", "Year Published"), Total: t.Int(r, "Number of Pages"),
			Score: ScorePtr(t.Float(r, "My Rating") * 20), Notes: firstNonEmpty(t.Get(r, "My Review"), t.Get(r, "Private Notes")), AddedAt: core.NormDate(t.Get(r, "Date Added")),
			EndDate: core.NormDate(t.Get(r, "Date Read")), Owned: t.Int(r, "Owned Copies") > 0, OwnedFormat: t.Get(r, "Binding")}
		it.Creators = append([]string{t.Get(r, "Author")}, splitList(t.Get(r, "Additional Authors"), ",")...)
		if rc := t.Int(r, "Read Count"); rc > 1 {
			it.Repeats = rc - 1
		}
		switch t.Get(r, "Exclusive Shelf") {
		case "read":
			it.Status = core.Completed
			it.Progress = it.Total
		case "currently-reading":
			it.Status = core.Current
		case "to-read":
			it.Status = core.Planned
		case "did-not-finish", "dnf", "abandoned":
			it.Status = core.Dropped
		case "on-hold", "paused":
			it.Status = core.Paused
		default:
			it.Status = core.ParseStatus(t.Get(r, "Exclusive Shelf"))
			if it.Status == "" {
				it.Status = core.Planned
			}
		}
		for _, sh := range splitList(t.Get(r, "Bookshelves"), ",") {
			if sh != "read" && sh != "to-read" && sh != "currently-reading" && sh != "owned" {
				it.Lists = append(it.Lists, sh)
			}
		}
		it.AddID("goodreads", t.Get(r, "Book Id"), "https://www.goodreads.com/book/show/"+t.Get(r, "Book Id"))
		it.AddID("isbn", cleanISBN(firstNonEmpty(t.Get(r, "ISBN13"), t.Get(r, "ISBN"))), "")
		out = append(out, it)
	}
	return out, nil
}

// ---------------- StoryGraph ----------------

func parseStoryGraph(t *CSVTable) ([]Item, error) {
	var out []Item
	for _, r := range t.Rows {
		it := Item{Type: core.Book, Title: t.Get(r, "Title"), Creators: splitList(t.Get(r, "Authors"), ","), Score: ScorePtr(t.Float(r, "Star Rating") * 20),
			Notes: t.Get(r, "Review"), AddedAt: core.NormDate(t.Get(r, "Date Added")), EndDate: core.NormDate(t.Get(r, "Last Date Read")),
			Status: core.ParseStatus(strings.ReplaceAll(t.Get(r, "Read Status"), "-", " ")), OwnedFormat: t.Get(r, "Format"),
			Owned: strings.EqualFold(t.Get(r, "Owned?", "Owned"), "yes"), Tags: splitList(t.Get(r, "Tags"), ",")}
		if strings.EqualFold(t.Get(r, "Read Status"), "to-read") {
			it.Status = core.Planned
		}
		if it.Status == "" {
			it.Status = core.Planned
		}
		if rc := t.Int(r, "Read Count"); rc > 1 {
			it.Repeats = rc - 1
		}
		if dates := t.Get(r, "Dates Read"); dates != "" {
			parts := strings.Split(dates, "-")
			if len(parts) >= 1 {
				it.StartDate = core.NormDate(strings.TrimSpace(parts[0]))
			}
		}
		if isbn := cleanISBN(t.Get(r, "ISBN/UID")); len(isbn) >= 10 && isbn[0] >= '0' && isbn[0] <= '9' {
			it.AddID("isbn", isbn, "")
		}
		out = append(out, it)
	}
	return out, nil
}

// ---------------- Generic CSV ----------------

func parseGenericCSV(t *CSVTable, def core.MediaType) ([]Item, error) {
	titleCols := []string{"title", "name", "series_title", "series", "show", "movie", "book", "game", "media title"}
	if !t.Has(titleCols...) {
		return nil, fmt.Errorf("CSV needs a title or name column (found: %s)", strings.Join(t.Header, ", "))
	}
	scoreCols := []string{"score", "rating", "my rating", "your rating", "user rating", "stars"}
	maxScore := 0.0
	for _, r := range t.Rows {
		if f := t.Float(r, scoreCols...); f > maxScore {
			maxScore = f
		}
	}
	mult := 10.0
	switch {
	case maxScore > 10:
		mult = 1
	case maxScore > 0 && maxScore <= 5:
		mult = 20
	}
	var out []Item
	for _, r := range t.Rows {
		typ := core.ParseType(t.Get(r, "type", "media type", "media_type", "category", "kind"))
		if !typ.Valid() {
			typ = def
		}
		if !typ.Valid() {
			typ = core.Movie
		}
		it := Item{Type: typ, Title: t.Get(r, titleCols...), Year: t.Int(r, "year", "release year", "released"), Notes: t.Get(r, "notes", "comment", "comments", "review"),
			Progress: t.Int(r, "progress", "episodes watched", "watched episodes", "chapters read", "pages read", "episodes", "chapters"),
			Total:    t.Int(r, "total", "total episodes", "total_units", "pages", "length"), Cover: t.Get(r, "image", "cover", "poster", "cover_url"),
			StartDate:   core.NormDate(t.Get(r, "start date", "start_date", "started", "date started")),
			EndDate:     core.NormDate(t.Get(r, "end date", "end_date", "finished", "date finished", "finished date", "finish date", "date completed", "completed date", "completed", "watched date", "date read", "date")),
			PlaytimeMin: t.Int(r, "playtime minutes", "playtime_minutes") + t.Int(r, "hours played", "playtime hours", "hours")*60,
			Creators:    splitList(t.Get(r, "author", "authors", "artist", "director", "developer", "creator"), ",;"),
			Owned:       truthy(t.Get(r, "owned", "own")), Favorite: truthy(t.Get(r, "favorite", "favourite", "fav")),
			OwnedFormat: t.Get(r, "format", "platform", "owned format")}
		if f := t.Float(r, scoreCols...); f > 0 {
			it.Score = ScorePtr(f * mult)
		}
		it.Status = core.ParseStatus(t.Get(r, "status", "state", "list", "shelf"))
		if it.Status == "" {
			switch {
			case it.EndDate != "":
				it.Status = core.Completed
			case it.Progress > 0:
				it.Status = core.Current
			default:
				it.Status = core.Planned
			}
		}
		it.AddID("imdb", t.Get(r, "imdb", "imdb_id", "imdb id", "const"), "")
		it.AddID("mal", t.Get(r, "mal", "mal_id", "myanimelist id"), "")
		it.AddID("anilist", t.Get(r, "anilist", "anilist_id", "anilist id"), "")
		it.AddID("steam", t.Get(r, "steam", "steam_id", "appid", "steam appid"), "")
		it.AddID("isbn", cleanISBN(t.Get(r, "isbn", "isbn13")), "")
		if v := t.Get(r, "tmdb", "tmdb_id", "tmdb id"); v != "" {
			kind := "movie"
			if typ != core.Movie {
				kind = "tv"
			}
			it.AddID("tmdb", kind+":"+v, "")
		}
		if typ == core.Movie && it.Status == core.Completed && it.Progress == 0 {
			it.Progress = 1
		}
		out = append(out, it)
	}
	return out, nil
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "yes", "y", "true", "x", "✓", "owned":
		return true
	}
	return false
}
