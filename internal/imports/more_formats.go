package imports

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// More file imports: Backloggd, Serializd, Spotify, RateYourMusic, Kindle
// highlights, Last.fm scrobbles, Discogs, Excel, Notion and plain text lists.

// i18n: text
func init() {
	more := []Format{
		{"backloggd", "Backloggd CSV", "file", "A CSV of your Backloggd games (Backloggd has no export of its own; browser exporters such as “backloggd-exporter” make one). Columns like name/game, status, rating, platform, review are read.", "Games"},
		{"serializd", "Serializd CSV", "file", "Serializd → Settings → Export data (CSV of your diary, watched and watchlist).", "TV"},
		{"spotify", "Spotify data export", "file", "Spotify → Account → Privacy → Download your data: the zip, or its StreamingHistory / Streaming_History_Audio / YourLibrary JSON files. Albums and podcasts become entries with your listening time.", "Music, Podcasts"},
		{"rym", "RateYourMusic CSV", "file", "rateyourmusic.com → your profile → Export your data (the music CSV).", "Music"},
		{"kindle", "Kindle highlights (My Clippings.txt)", "file", "Plug in your Kindle and pick documents/My Clippings.txt. Each book becomes an entry with its highlights and notes in Notes.", "Books"},
		{"lastfmcsv", "Last.fm scrobbles CSV", "file", "A CSV of your scrobbles (e.g. from lastfm-to-csv: artist, album, track, date). Albums become entries with a play for each day.", "Music"},
		{"discogs", "Discogs collection / wantlist CSV", "file", "Discogs → Collection (or Wantlist) → Export. Your collection is marked owned with its format (Vinyl, CD…).", "Music"},
		{"xlsx", "Excel spreadsheet (.xlsx)", "file", "The first sheet, read like a CSV: a title or name column, and any of type, status, score, progress, dates, notes.", "Any"},
		{"notion", "Notion database (CSV)", "file", "In Notion: ⋯ → Export → Markdown & CSV. Star ratings (⭐⭐⭐) and Status / Type columns are read.", "Any"},
		{"txt", "Plain text list", "file", "One title per line. “Title (2019)” sets the year; a line like “# Movies” sets the library for the lines under it.", "Any"},
	}
	// before the generic CSV entry, so the list reads well
	for i, f := range Formats {
		if f.Key == "csv" {
			Formats = append(Formats[:i], append(more, Formats[i:]...)...)
			return
		}
	}
	Formats = append(Formats, more...)
}

// detectMore recognises the formats in this file (called by Detect).
func detectMore(files []File) string {
	for _, f := range files {
		n := strings.ToLower(f.Name)
		base := lastPath(n)
		head := string(f.Data[:min(len(f.Data), 4000)])
		switch {
		case strings.HasSuffix(n, "xl/workbook.xml") || strings.HasPrefix(n, "xl/worksheets/"):
			return "xlsx"
		case base == "my clippings.txt" || (strings.HasSuffix(base, ".txt") && strings.Contains(head, "==========") && strings.Contains(head, "Added on")):
			return "kindle"
		case strings.HasSuffix(base, ".json") && (strings.HasPrefix(base, "streaminghistory") || strings.HasPrefix(base, "streaming_history") || base == "yourlibrary.json"):
			return "spotify"
		case strings.HasSuffix(base, ".json") && strings.Contains(head, `"master_metadata_album_album_name"`):
			return "spotify"
		}
	}
	for _, f := range files {
		base := strings.ToLower(lastPath(f.Name))
		if !strings.HasSuffix(base, ".csv") {
			continue
		}
		t, err := ParseCSV(f.Data)
		if err != nil {
			continue
		}
		switch {
		case t.Has("RYM Album"):
			return "rym"
		case t.Has("release_id") && t.Has("Catalog#"):
			return "discogs"
		case strings.Contains(base, "backloggd"):
			return "backloggd"
		case strings.Contains(base, "serializd"), t.Has("Show Name") && t.Has("Season Number"):
			return "serializd"
		case t.Has("uts", "utc_time") && t.Has("artist") && t.Has("album"), strings.Contains(base, "scrobbles") || strings.Contains(base, "lastfm"):
			return "lastfmcsv"
		case reNotionName.MatchString(base):
			return "notion"
		}
	}
	return ""
}

// a Notion export names each file "<name> <32 hex characters>.csv"
var reNotionName = regexp.MustCompile(`\s[0-9a-f]{32}(_all)?\.csv$`)

func parseMore(format string, files []File, def core.MediaType) ([]Item, bool, error) {
	switch format {
	case "backloggd":
		items, err := eachCSV(files, parseBackloggd)
		return items, true, err
	case "serializd":
		items, err := eachCSV(files, parseSerializd)
		return items, true, err
	case "spotify":
		items, err := parseSpotify(files)
		return items, true, err
	case "rym":
		items, err := eachCSV(files, parseRYM)
		return items, true, err
	case "kindle":
		items, err := parseKindle(files)
		return items, true, err
	case "lastfmcsv":
		items, err := parseLastfmCSV(files)
		return items, true, err
	case "discogs":
		items, err := eachCSV(files, parseDiscogs)
		return items, true, err
	case "xlsx":
		items, err := parseXLSX(files, def)
		return items, true, err
	case "notion":
		items, err := eachCSV(files, func(t *CSVTable) ([]Item, error) { return parseNotion(t, def) })
		return items, true, err
	case "txt":
		items, err := parseTextList(files, def)
		return items, true, err
	}
	return nil, false, nil
}

// ---------------- Backloggd ----------------

func backloggdStatus(s string) core.Status {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "playing":
		return core.Current
	case "completed", "mastered", "played":
		return core.Completed
	case "retired", "shelved", "on hold", "paused":
		return core.Paused
	case "abandoned", "dropped":
		return core.Dropped
	case "backlog", "wishlist", "plan to play", "want to play":
		return core.Planned
	}
	if st := core.ParseStatus(s); st != "" {
		return st
	}
	return core.Planned
}

// stars reads a 0–5 star or 0–10 rating as 0–100.
func stars(v float64, outOf float64) *float64 {
	if v <= 0 {
		return nil
	}
	if outOf == 0 {
		outOf = 5
		if v > 5 {
			outOf = 10
		}
	}
	return ScorePtr(v / outOf * 100)
}

func parseBackloggd(t *CSVTable) ([]Item, error) {
	if !t.Has("name", "game", "title", "game name") {
		return nil, fmt.Errorf("Backloggd CSV needs a name or game column")
	}
	var out []Item
	for _, r := range t.Rows {
		it := Item{Type: core.Game, Title: t.Get(r, "name", "game", "title", "game name"), Status: backloggdStatus(t.Get(r, "status", "play type", "list")),
			Score: stars(t.Float(r, "rating", "score", "stars"), 0), Notes: t.Get(r, "review", "notes"),
			StartDate: core.NormDate(t.Get(r, "start date", "started", "started on")), EndDate: core.NormDate(t.Get(r, "finish date", "finished", "finished on", "completed on", "date")),
			Year: t.Int(r, "year", "release year")}
		if p := t.Get(r, "platform", "platforms", "played on"); p != "" {
			it.Platforms = splitList(p, ",;")
		}
		if strings.EqualFold(t.Get(r, "status"), "wishlist") {
			it.Lists = []string{"Wishlist"}
		}
		if it.Title != "" {
			out = append(out, it)
		}
	}
	return out, nil
}

// ---------------- Serializd ----------------

func parseSerializd(t *CSVTable) ([]Item, error) {
	byShow := map[string]*Item{}
	var order []string
	for _, r := range t.Rows {
		title := t.Get(r, "show name", "show", "title", "name")
		if title == "" {
			continue
		}
		it := byShow[strings.ToLower(title)]
		if it == nil {
			it = &Item{Type: core.TV, Title: title, Status: core.Completed}
			if id := t.Get(r, "tmdb id", "show id", "tmdb_id"); id != "" {
				it.AddID("tmdb", "tv:"+id, "")
			}
			byShow[strings.ToLower(title)] = it
			order = append(order, strings.ToLower(title))
		}
		kind := strings.ToLower(t.Get(r, "status", "type", "list"))
		switch {
		case strings.Contains(kind, "watchlist"):
			it.Status = core.Planned
		case strings.Contains(kind, "watching"):
			it.Status = core.Current
		case strings.Contains(kind, "dropped"):
			it.Status = core.Dropped
		case strings.Contains(kind, "paused"):
			it.Status = core.Paused
		}
		// Serializd rates in half stars (0.5–5), some exports as 1–10
		if v := t.Float(r, "rating", "score"); v > 0 && t.Get(r, "season number", "season") == "" {
			it.Score = stars(v, 0)
		}
		if rv := t.Get(r, "review", "review text"); rv != "" {
			it.Notes = strings.TrimSpace(it.Notes + "\n\n" + rv)
		}
		if d := core.NormDate(t.Get(r, "date", "logged date", "watched date", "diary date")); d != "" {
			if it.StartDate == "" || d < it.StartDate {
				it.StartDate = d
			}
			if d > it.EndDate {
				it.EndDate = d
			}
		}
	}
	out := make([]Item, 0, len(order))
	for _, k := range order {
		it := byShow[k]
		if it.Status != core.Completed {
			it.EndDate = ""
		}
		out = append(out, *it)
	}
	return out, nil
}

// ---------------- Spotify ----------------

type spotifyPlay struct {
	TS        string `json:"ts"`
	EndTime   string `json:"endTime"`
	MsPlayed  int    `json:"ms_played"`
	MsPlayed2 int    `json:"msPlayed"`
	Album     string `json:"master_metadata_album_album_name"`
	Artist    string `json:"master_metadata_album_artist_name"`
	Track     string `json:"master_metadata_track_name"`
	Show      string `json:"episode_show_name"`
	Artist2   string `json:"artistName"`
	Track2    string `json:"trackName"`
	Podcast2  string `json:"podcastName"`
}

func parseSpotify(files []File) ([]Item, error) {
	type agg struct {
		it    Item
		ms    int
		days  map[string]int // minutes a day
		first string
		last  string
	}
	all := map[string]*agg{}
	var order []string
	add := func(t core.MediaType, title, artist, day string, ms int) {
		if title == "" {
			return
		}
		k := string(t) + "|" + strings.ToLower(artist) + "|" + strings.ToLower(title)
		a := all[k]
		if a == nil {
			a = &agg{it: Item{Type: t, Title: title, Status: core.Completed}, days: map[string]int{}}
			if artist != "" {
				a.it.Creators = []string{artist}
			}
			all[k] = a
			order = append(order, k)
		}
		a.ms += ms
		if day != "" {
			a.days[day] += ms / 60000
			if a.first == "" || day < a.first {
				a.first = day
			}
			if day > a.last {
				a.last = day
			}
		}
	}
	for _, f := range files {
		base := strings.ToLower(lastPath(f.Name))
		if !strings.HasSuffix(base, ".json") {
			continue
		}
		if base == "yourlibrary.json" {
			var lib struct {
				Albums []struct {
					Artist string `json:"artist"`
					Album  string `json:"album"`
				} `json:"albums"`
				Shows []struct {
					Name      string `json:"name"`
					Publisher string `json:"publisher"`
				} `json:"shows"`
			}
			if json.Unmarshal(f.Data, &lib) == nil {
				for _, a := range lib.Albums {
					add(core.Music, a.Album, a.Artist, "", 0)
				}
				for _, s := range lib.Shows {
					add(core.Podcast, s.Name, s.Publisher, "", 0)
				}
			}
			continue
		}
		var plays []spotifyPlay
		if json.Unmarshal(f.Data, &plays) != nil {
			continue
		}
		for _, p := range plays {
			day := core.NormDate(p.TS)
			if day == "" && len(p.EndTime) >= 10 {
				day = p.EndTime[:10]
			}
			ms := max(p.MsPlayed, p.MsPlayed2)
			if ms < 30000 { // skips
				continue
			}
			switch {
			case p.Show != "":
				add(core.Podcast, p.Show, "", day, ms)
			case p.Podcast2 != "":
				add(core.Podcast, p.Podcast2, "", day, ms)
			case p.Album != "":
				add(core.Music, p.Album, p.Artist, day, ms)
			}
			// the short history has no album names: those plays are skipped
		}
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("no albums or podcasts found — the short StreamingHistory files have no album names; ask Spotify for the “Extended streaming history”")
	}
	out := make([]Item, 0, len(order))
	for _, k := range order {
		a := all[k]
		a.it.PlaytimeMin = a.ms / 60000
		a.it.StartDate, a.it.EndDate = a.first, a.last
		days := make([]string, 0, len(a.days))
		for d := range a.days {
			days = append(days, d)
		}
		sort.Strings(days)
		for _, d := range days {
			a.it.Activity = append(a.it.Activity, core.Activity{Day: d, Kind: "progress", Amount: 1, Minutes: a.days[d]})
		}
		out = append(out, a.it)
	}
	return out, nil
}

// ---------------- RateYourMusic ----------------

func parseRYM(t *CSVTable) ([]Item, error) {
	var out []Item
	for _, r := range t.Rows {
		title := t.Get(r, "Title")
		if title == "" {
			continue
		}
		artist := strings.TrimSpace(t.Get(r, "First Name") + " " + t.Get(r, "Last Name"))
		if loc := strings.TrimSpace(t.Get(r, "First Name localized") + " " + t.Get(r, "Last Name localized")); artist == "" {
			artist = loc
		}
		it := Item{Type: core.Music, Title: title, Year: t.Int(r, "Release_Date", "Release Date"), Notes: t.Get(r, "Review"), Status: core.Completed}
		if artist != "" {
			it.Creators = []string{artist}
		}
		if v := t.Float(r, "Rating"); v > 0 { // half stars as 1–10
			it.Score = ScorePtr(v * 10)
		}
		switch strings.ToLower(t.Get(r, "Ownership")) {
		case "o":
			it.Owned, it.OwnedFormat = true, t.Get(r, "Media Type")
		case "w":
			it.Status, it.Lists = core.Planned, []string{"Wishlist"}
		}
		if id := t.Get(r, "RYM Album"); id != "" {
			it.AddID("rym", id, "")
		}
		out = append(out, it)
	}
	return out, nil
}

// ---------------- Kindle "My Clippings.txt" ----------------

var reClipTitle = regexp.MustCompile(`^(.*?)\s*\(([^()]*)\)\s*$`)

func clipDate(line string) string {
	i := strings.Index(line, "Added on ")
	if i < 0 {
		return ""
	}
	s := strings.TrimSpace(line[i+len("Added on "):])
	if j := strings.Index(s, ", "); j > 0 && j < 12 { // drop the weekday
		s = s[j+2:]
	}
	for _, l := range []string{"January 2, 2006 3:04:05 PM", "2 January 2006 15:04:05", "January 2, 2006", "2 January 2006", "January 2, 2006 15:04:05"} {
		if t, err := time.Parse(l, s); err == nil {
			return t.Format("2006-01-02")
		}
		if len(s) > len(l) {
			if t, err := time.Parse(l, s[:len(l)]); err == nil {
				return t.Format("2006-01-02")
			}
		}
	}
	return ""
}

func parseKindle(files []File) ([]Item, error) {
	type book struct {
		it    Item
		clips []string
	}
	books := map[string]*book{}
	var order []string
	for _, f := range files {
		text := strings.ReplaceAll(string(bytes.TrimPrefix(f.Data, []byte("\xef\xbb\xbf"))), "\r\n", "\n")
		for _, block := range strings.Split(text, "==========") {
			lines := strings.Split(strings.Trim(block, "\nFeff "), "\n")
			if len(lines) < 2 {
				continue
			}
			head := strings.TrimSpace(strings.TrimPrefix(lines[0], "Feff"))
			title, author := head, ""
			if m := reClipTitle.FindStringSubmatch(head); m != nil {
				title, author = strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
			}
			if title == "" {
				continue
			}
			k := strings.ToLower(title)
			b := books[k]
			if b == nil {
				b = &book{it: Item{Type: core.Book, Title: title, Status: core.Current}}
				if author != "" {
					b.it.Creators = splitList(author, ";")
				}
				books[k] = b
				order = append(order, k)
			}
			meta := lines[1]
			if d := clipDate(meta); d != "" {
				if b.it.StartDate == "" || d < b.it.StartDate {
					b.it.StartDate = d
				}
			}
			body := strings.TrimSpace(strings.Join(lines[2:], "\n"))
			if body == "" || strings.Contains(strings.ToLower(meta), "bookmark") {
				continue
			}
			if strings.Contains(strings.ToLower(meta), "note") {
				b.clips = append(b.clips, "Note: "+body)
			} else {
				b.clips = append(b.clips, "“"+body+"”")
			}
		}
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("no highlights found — pick the “My Clippings.txt” file from your Kindle's documents folder")
	}
	out := make([]Item, 0, len(order))
	for _, k := range order {
		b := books[k]
		if len(b.clips) > 0 {
			b.it.Notes = "Kindle highlights:\n\n" + strings.Join(b.clips, "\n\n")
		}
		out = append(out, b.it)
	}
	return out, nil
}

// ---------------- Last.fm scrobbles CSV ----------------

func parseLastfmCSV(files []File) ([]Item, error) {
	type agg struct {
		it   Item
		days map[string]int
	}
	all := map[string]*agg{}
	var order []string
	for _, f := range files {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".csv") && len(files) > 1 {
			continue
		}
		data := bytes.TrimPrefix(f.Data, []byte("\xef\xbb\xbf"))
		rd := csv.NewReader(bytes.NewReader(data))
		rd.FieldsPerRecord, rd.LazyQuotes = -1, true
		rows, err := rd.ReadAll()
		if err != nil || len(rows) == 0 {
			continue
		}
		ia, ib, id := 0, 1, 3 // artist, album, (track,) date — lastfm-to-csv has no header
		if h := strings.ToLower(strings.Join(rows[0], ",")); strings.Contains(h, "artist") && strings.Contains(h, "album") {
			for i, c := range rows[0] {
				switch strings.ToLower(strings.TrimSpace(c)) {
				case "artist", "artist_name":
					ia = i
				case "album", "album_name":
					ib = i
				case "date", "utc_time", "uts", "timestamp":
					if c != "uts" || id == 3 {
						id = i
					}
				}
			}
			rows = rows[1:]
		}
		for _, r := range rows {
			if len(r) <= max(ia, ib) {
				continue
			}
			artist, album := strings.TrimSpace(r[ia]), strings.TrimSpace(r[ib])
			if album == "" {
				continue
			}
			day := ""
			if id < len(r) {
				day = scrobbleDay(r[id])
			}
			k := strings.ToLower(artist + "|" + album)
			a := all[k]
			if a == nil {
				a = &agg{it: Item{Type: core.Music, Title: album, Status: core.Completed}, days: map[string]int{}}
				if artist != "" {
					a.it.Creators = []string{artist}
				}
				all[k] = a
				order = append(order, k)
			}
			if day != "" {
				a.days[day]++
				if a.it.StartDate == "" || day < a.it.StartDate {
					a.it.StartDate = day
				}
				if day > a.it.EndDate {
					a.it.EndDate = day
				}
			}
		}
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("no scrobbles with album names found")
	}
	out := make([]Item, 0, len(order))
	for _, k := range order {
		a := all[k]
		days := make([]string, 0, len(a.days))
		for d := range a.days {
			days = append(days, d)
		}
		sort.Strings(days)
		for _, d := range days {
			a.it.Activity = append(a.it.Activity, core.Activity{Day: d, Kind: "progress", Amount: a.days[d]})
		}
		out = append(out, a.it)
	}
	return out, nil
}

func scrobbleDay(s string) string {
	s = strings.TrimSpace(s)
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 1e8 {
		return time.Unix(n, 0).UTC().Format("2006-01-02")
	}
	for _, l := range []string{"02 Jan 2006 15:04", "2 Jan 2006 15:04", "02 Jan 2006, 15:04", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(l, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return core.NormDate(s)
}

// ---------------- Discogs ----------------

func parseDiscogs(t *CSVTable) ([]Item, error) {
	owned := t.Has("CollectionFolder", "Collection Media Condition")
	var out []Item
	for _, r := range t.Rows {
		title := t.Get(r, "Title")
		if title == "" {
			continue
		}
		it := Item{Type: core.Music, Title: title, Year: t.Int(r, "Released"), Notes: t.Get(r, "Collection Notes", "Notes"), Status: core.Planned,
			AddedAt: core.NormDate(t.Get(r, "Date Added"))}
		if a := t.Get(r, "Artist"); a != "" {
			it.Creators = []string{regexp.MustCompile(`\s\(\d+\)$`).ReplaceAllString(a, "")}
		}
		if v := t.Float(r, "Rating"); v > 0 {
			it.Score, it.Status = ScorePtr(v*20), core.Completed
		}
		if owned {
			it.Owned = true
			it.OwnedFormat = strings.TrimSpace(strings.Split(t.Get(r, "Format"), ",")[0])
		} else {
			it.Lists = []string{"Wishlist"}
		}
		if id := t.Get(r, "release_id"); id != "" {
			it.AddID("discogs", id, "https://www.discogs.com/release/"+id)
		}
		out = append(out, it)
	}
	return out, nil
}

// ---------------- Excel (.xlsx) ----------------

type xlsxSST struct {
	SI []struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

type xlsxSheet struct {
	Rows []struct {
		C []struct {
			R  string `xml:"r,attr"`
			T  string `xml:"t,attr"`
			V  string `xml:"v"`
			IS struct {
				T string `xml:"t"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

func xlsxCol(ref string) int {
	n := 0
	for _, c := range ref {
		if c < 'A' || c > 'Z' {
			break
		}
		n = n*26 + int(c-'A'+1)
	}
	return n - 1
}

// xlsxTable reads the first sheet of an unpacked .xlsx into a CSV table.
func xlsxTable(files []File) (*CSVTable, error) {
	var strs []string
	var sheet []byte
	first := ""
	for _, f := range files {
		n := strings.ToLower(f.Name)
		switch {
		case strings.HasSuffix(n, "xl/sharedstrings.xml"):
			var s xlsxSST
			if xml.Unmarshal(f.Data, &s) == nil {
				for _, si := range s.SI {
					v := si.T
					for _, r := range si.R {
						v += r.T
					}
					strs = append(strs, v)
				}
			}
		case strings.Contains(n, "xl/worksheets/sheet") && strings.HasSuffix(n, ".xml"):
			if first == "" || n < first {
				first, sheet = n, f.Data
			}
		}
	}
	if sheet == nil {
		return nil, fmt.Errorf("no sheet found in the spreadsheet")
	}
	var sh xlsxSheet
	if err := xml.Unmarshal(sheet, &sh); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, row := range sh.Rows {
		var cells []string
		for i, c := range row.C {
			col := i
			if c.R != "" {
				col = xlsxCol(c.R)
			}
			for len(cells) < col {
				cells = append(cells, "")
			}
			v := c.V
			switch c.T {
			case "s":
				if k, err := strconv.Atoi(c.V); err == nil && k >= 0 && k < len(strs) {
					v = strs[k]
				}
			case "inlineStr":
				v = c.IS.T
			}
			if col < len(cells) {
				cells[col] = v
			} else {
				cells = append(cells, v)
			}
		}
		_ = w.Write(cells)
	}
	w.Flush()
	return ParseCSV(buf.Bytes())
}

func parseXLSX(files []File, def core.MediaType) ([]Item, error) {
	t, err := xlsxTable(files)
	if err != nil {
		return nil, err
	}
	// Excel stores dates as day numbers since 1899-12-30
	for _, r := range t.Rows {
		for i, h := range t.Header {
			if i < len(r) && strings.Contains(strings.ToLower(h), "date") {
				if n, err := strconv.ParseFloat(r[i], 64); err == nil && n > 20000 && n < 80000 {
					r[i] = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(n)).Format("2006-01-02")
				}
			}
		}
	}
	return parseGenericCSV(t, def)
}

// ---------------- Notion ----------------

func parseNotion(t *CSVTable, def core.MediaType) ([]Item, error) {
	// ⭐⭐⭐ / ★★★☆☆ ratings become numbers out of 5
	for _, r := range t.Rows {
		for i, h := range t.Header {
			if i >= len(r) {
				continue
			}
			lh := strings.ToLower(h)
			if strings.Contains(lh, "rating") || strings.Contains(lh, "score") || strings.Contains(lh, "stars") {
				if n := strings.Count(r[i], "⭐") + strings.Count(r[i], "★"); n > 0 {
					r[i] = strconv.Itoa(n * 2) // out of 10
				}
			}
		}
	}
	return parseGenericCSV(t, def)
}

// ---------------- plain text ----------------

var reTitleYear = regexp.MustCompile(`^(.*?)\s*[\(\[](\d{4})[\)\]]\s*$`)

func parseTextList(files []File, def core.MediaType) ([]Item, error) {
	if def == "" {
		def = core.Movie
	}
	var out []Item
	for _, f := range files {
		typ := def
		text := strings.ReplaceAll(string(bytes.TrimPrefix(f.Data, []byte("\xef\xbb\xbf"))), "\r\n", "\n")
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			line = strings.TrimLeft(line, "-*•·0123456789. \t")
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "#") { // "# Movies" picks the library
				if t := core.ParseType(strings.TrimSpace(strings.TrimLeft(line, "# "))); t != "" {
					typ = t
				}
				continue
			}
			it := Item{Type: typ, Title: line, Status: core.Planned}
			if m := reTitleYear.FindStringSubmatch(line); m != nil {
				it.Title = m[1]
				it.Year, _ = strconv.Atoi(m[2])
			}
			if it.Title != "" && len(it.Title) <= 300 {
				out = append(out, it)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the file has no titles")
	}
	return out, nil
}
