package imports

import (
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"gotracker/internal/core"
)

// Exports in other trackers' own import formats.
//
//   - MyAnimeList XML (anime / manga): MyAnimeList's import, and also AniList,
//     Kitsu and Simkl, which read the same file. Titles are matched by their
//     MyAnimeList id, so entries without one are left out (and counted).
//   - Letterboxd CSV (films): Letterboxd's "Import" page (diary or watchlist).
//   - Goodreads CSV (books): Goodreads' import, and StoryGraph's.

func clean(s string) string {
	if core.IsEncrypted(s) { // vault-encrypted notes/tags/reviews stay private
		return ""
	}
	return s
}

func dateOr(s, empty string) string {
	if d := core.NormDate(s); len(d) == 10 {
		return d
	}
	return empty
}

func outOf(score *float64, max float64) int {
	if score == nil || *score <= 0 {
		return 0
	}
	return int(math.Max(1, math.Round(*score/100*max)))
}

// ExportMALXML writes a MyAnimeList list export (kind "anime" or "manga") and
// returns how many entries were written and how many had no MyAnimeList id.
func ExportMALXML(st *core.Store, user *core.User, kind string, w io.Writer) (written, skipped int, err error) {
	t := core.Anime
	if kind == "manga" {
		t = core.Manga
	}
	entries, _, err := st.ListEntries(core.EntryFilter{UserID: user.ID, Type: t, Sort: "title"})
	if err != nil {
		return 0, 0, err
	}
	type animeRow struct {
		XMLName  xml.Name `xml:"anime"`
		ID       string   `xml:"series_animedb_id"`
		Title    cdata    `xml:"series_title"`
		Episodes int      `xml:"series_episodes"`
		Watched  int      `xml:"my_watched_episodes"`
		Start    string   `xml:"my_start_date"`
		Finish   string   `xml:"my_finish_date"`
		Score    int      `xml:"my_score"`
		Status   string   `xml:"my_status"`
		Times    int      `xml:"my_times_watched"`
		Re       int      `xml:"my_rewatching"`
		Comments cdata    `xml:"my_comments"`
		Tags     cdata    `xml:"my_tags"`
		Update   int      `xml:"update_on_import"`
	}
	type mangaRow struct {
		XMLName  xml.Name `xml:"manga"`
		ID       string   `xml:"manga_mangadb_id"`
		Title    cdata    `xml:"manga_title"`
		Volumes  int      `xml:"manga_volumes"`
		Chapters int      `xml:"manga_chapters"`
		ReadVol  int      `xml:"my_read_volumes"`
		ReadCh   int      `xml:"my_read_chapters"`
		Start    string   `xml:"my_start_date"`
		Finish   string   `xml:"my_finish_date"`
		Score    int      `xml:"my_score"`
		Status   string   `xml:"my_status"`
		Times    int      `xml:"my_times_read"`
		Re       int      `xml:"my_rereading"`
		Comments cdata    `xml:"my_comments"`
		Tags     cdata    `xml:"my_tags"`
		Update   int      `xml:"update_on_import"`
	}
	exportType := 1
	if t == core.Manga {
		exportType = 2
	}
	if _, err := fmt.Fprintf(w, "<?xml version=\"1.0\" encoding=\"UTF-8\" ?>\n<myanimelist>\n\t<myinfo>\n\t\t<user_name>%s</user_name>\n\t\t<user_export_type>%d</user_export_type>\n\t</myinfo>\n",
		xmlText(user.Username), exportType); err != nil {
		return 0, 0, err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("\t", "\t")
	for _, e := range entries {
		m, _ := st.GetMedia(e.MediaID) // the full title, with its ids
		if m == nil {
			continue
		}
		id := m.ExtID("mal")
		if id == "" {
			skipped++
			continue
		}
		tags := cdata(strings.Join(cleanTags(e.Tags), ", "))
		comments := cdata(clean(e.Notes))
		re := 0
		if e.Status == core.Repeating {
			re = 1
		}
		var row any
		if t == core.Anime {
			row = animeRow{ID: id, Title: cdata(m.Title), Episodes: m.TotalUnits, Watched: e.Progress, Start: dateOr(e.StartDate, "0000-00-00"),
				Finish: dateOr(e.EndDate, "0000-00-00"), Score: outOf(e.Score, 10), Status: malExportStatus(e.Status, false), Times: e.Repeats, Re: re,
				Comments: comments, Tags: tags, Update: 1}
		} else {
			row = mangaRow{ID: id, Title: cdata(m.Title), Chapters: m.TotalUnits, ReadCh: e.Progress, Start: dateOr(e.StartDate, "0000-00-00"),
				Finish: dateOr(e.EndDate, "0000-00-00"), Score: outOf(e.Score, 10), Status: malExportStatus(e.Status, true), Times: e.Repeats, Re: re,
				Comments: comments, Tags: tags, Update: 1}
		}
		if err := enc.Encode(row); err != nil {
			return written, skipped, err
		}
		written++
	}
	if err := enc.Flush(); err != nil {
		return written, skipped, err
	}
	_, err = io.WriteString(w, "\n</myanimelist>\n")
	return written, skipped, err
}

// cdata writes a value as <![CDATA[...]]>, the way MyAnimeList's own exports do.
type cdata string

func (c cdata) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return e.EncodeElement(struct {
		S string `xml:",cdata"`
	}{string(c)}, start)
}

func xmlText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func cleanTags(tags []string) []string {
	var out []string
	for _, t := range tags {
		if t = strings.TrimSpace(clean(t)); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func malExportStatus(s core.Status, manga bool) string {
	switch s {
	case core.Current, core.Repeating:
		if manga {
			return "Reading"
		}
		return "Watching"
	case core.Completed:
		return "Completed"
	case core.Paused:
		return "On-Hold"
	case core.Dropped:
		return "Dropped"
	}
	if manga {
		return "Plan to Read"
	}
	return "Plan to Watch"
}

// ExportLetterboxdCSV writes films in Letterboxd's import format: the ones you
// watched (with rating, date, rewatch, tags and review), or with watchlist set,
// the ones you plan to watch.
func ExportLetterboxdCSV(st *core.Store, user *core.User, watchlist bool, w io.Writer) (int, error) {
	entries, _, err := st.ListEntries(core.EntryFilter{UserID: user.ID, Type: core.Movie, Sort: "title"})
	if err != nil {
		return 0, err
	}
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Title", "Year", "imdbID", "tmdbID", "Rating10", "WatchedDate", "Rewatch", "Tags", "Review"})
	n := 0
	for _, e := range entries {
		m, _ := st.GetMedia(e.MediaID) // the full title, with its ids
		if m == nil {
			continue
		}
		planned := e.Status == core.Planned
		if planned != watchlist || (!watchlist && e.Status != core.Completed && e.Status != core.Repeating && e.Status != core.Dropped) {
			continue
		}
		rating := ""
		if v := outOf(e.Score, 10); v > 0 && !watchlist {
			rating = fmt.Sprint(v)
		}
		year := ""
		if m.Year > 0 {
			year = fmt.Sprint(m.Year)
		}
		rewatch := ""
		if e.Repeats > 0 && !watchlist {
			rewatch = "Yes"
		}
		watched, review := "", ""
		if !watchlist {
			watched, review = dateOr(e.EndDate, ""), clean(e.Review)
		}
		_ = cw.Write([]string{m.Title, year, m.ExtID("imdb"), m.ExtID("tmdb"), rating, watched, rewatch, strings.Join(cleanTags(e.Tags), ", "), review})
		n++
	}
	cw.Flush()
	return n, cw.Error()
}

// ExportGoodreadsCSV writes books in Goodreads' export/import format (also
// read by StoryGraph): shelves read, currently-reading and to-read.
func ExportGoodreadsCSV(st *core.Store, user *core.User, w io.Writer) (int, error) {
	entries, _, err := st.ListEntries(core.EntryFilter{UserID: user.ID, Type: core.Book, Sort: "title"})
	if err != nil {
		return 0, err
	}
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Title", "Author", "ISBN", "ISBN13", "My Rating", "Number of Pages", "Year Published", "Date Read", "Date Added",
		"Bookshelves", "Exclusive Shelf", "My Review", "Read Count", "Owned Copies"})
	n := 0
	for _, e := range entries {
		m, _ := st.GetMedia(e.MediaID) // the full title, with its ids
		if m == nil {
			continue
		}
		shelf := map[core.Status]string{core.Current: "currently-reading", core.Repeating: "currently-reading", core.Completed: "read",
			core.Planned: "to-read", core.Paused: "to-read", core.Dropped: "read"}[e.Status]
		author := ""
		if len(m.Creators) > 0 {
			author = m.Creators[0].Name
		}
		isbn, isbn13 := "", ""
		if v := strings.ReplaceAll(m.ExtID("isbn"), "-", ""); len(v) == 13 {
			isbn13 = v
		} else {
			isbn = v
		}
		rating, pages, year, owned := "0", "", "", "0"
		if v := outOf(e.Score, 5); v > 0 {
			rating = fmt.Sprint(v)
		}
		if m.TotalUnits > 0 {
			pages = fmt.Sprint(m.TotalUnits)
		}
		if m.Year > 0 {
			year = fmt.Sprint(m.Year)
		}
		if e.Owned {
			owned = "1"
		}
		shelves := strings.Join(cleanTags(e.Tags), ", ")
		if e.Status == core.Dropped {
			shelves = strings.Trim("did-not-finish, "+shelves, ", ")
		}
		readCount := 0
		if e.Status == core.Completed {
			readCount = 1 + e.Repeats
		}
		_ = cw.Write([]string{m.Title, author, isbn, isbn13, rating, pages, year, strings.ReplaceAll(dateOr(e.EndDate, ""), "-", "/"),
			strings.ReplaceAll(dateOr(e.CreatedAt, ""), "-", "/"), shelves, shelf, clean(e.Review), fmt.Sprint(readCount), owned})
		n++
	}
	cw.Flush()
	return n, cw.Error()
}

// ExportYamtrackCSV writes entries in Yamtrack's CSV layout (one row per
// title), for Yamtrack's own CSV import. t limits it to one library ("" = all).
func ExportYamtrackCSV(st *core.Store, user *core.User, t core.MediaType, w io.Writer) (int, error) {
	entries, _, err := st.ListEntries(core.EntryFilter{UserID: user.ID, Type: t, Sort: "title", Limit: 1000000})
	if err != nil {
		return 0, err
	}
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"media_id", "source", "media_type", "title", "image", "season_number", "episode_number", "score", "status", "notes", "start_date", "end_date", "progress", "repeats", "created_at"})
	n := 0
	for _, e := range entries {
		m, err := st.GetMedia(e.MediaID)
		if err != nil || m == nil {
			continue
		}
		source, id := yamSource(m)
		score := ""
		if e.Score != nil {
			score = fmt.Sprintf("%.1f", *e.Score/10)
		}
		status := map[core.Status]string{core.Completed: "Completed", core.Current: "In progress", core.Repeating: "In progress", core.Planned: "Planning",
			core.Paused: "Paused", core.Dropped: "Dropped"}[e.Status]
		_ = cw.Write([]string{id, source, yamType(m.Type), m.Title, m.CoverURL, "", "", score, status, e.Notes, e.StartDate, e.EndDate,
			fmt.Sprint(e.Progress), fmt.Sprint(e.Repeats), e.CreatedAt})
		n++
	}
	cw.Flush()
	return n, cw.Error()
}

func yamType(t core.MediaType) string {
	switch t {
	case core.Comic:
		return "comic"
	case core.BoardGame:
		return "boardgame"
	case core.VN, core.Mod:
		return "game"
	case core.Music, core.Podcast:
		return string(t)
	}
	return string(t)
}

// yamSource picks the id Yamtrack understands best for a title.
func yamSource(m *core.Media) (string, string) {
	for _, p := range []string{"tmdb", "mal", "igdb", "openlibrary", "hardcover", "mangaupdates", "comicvine", "bgg"} {
		if id := m.ExtID(p); id != "" {
			if p == "tmdb" { // GoTracker stores "movie:603"
				if _, after, ok := strings.Cut(id, ":"); ok {
					id = after
				}
			}
			return p, id
		}
	}
	return "manual", fmt.Sprint(m.ID)
}

// ExportLetterboxdDiaryCSV writes one row per time a film was watched (the
// first watch, each rewatch and each logged play, with its date), in the
// columns Letterboxd's importer reads, so the diary comes across as a diary.
func ExportLetterboxdDiaryCSV(st *core.Store, user *core.User, w io.Writer) (int, error) {
	entries, _, err := st.ListEntries(core.EntryFilter{UserID: user.ID, Type: core.Movie, Sort: "title"})
	if err != nil {
		return 0, err
	}
	type watch struct {
		day   string
		score *float64
	}
	var rows [][]string
	for _, e := range entries {
		m, _ := st.GetMedia(e.MediaID)
		if m == nil {
			continue
		}
		seen := map[string]bool{}
		var ws []watch
		add := func(d string, sc *float64) {
			d = dateOr(d, "")
			if d == "" || seen[d] {
				return
			}
			seen[d] = true
			ws = append(ws, watch{d, sc})
		}
		add(e.EndDate, e.Score)
		for _, rw := range st.Rewatches(user.ID, e.ID) {
			sc := rw.Score
			if sc == nil {
				sc = e.Score
			}
			add(rw.Finished, sc)
		}
		for _, p := range st.Plays(core.PlayFilter{UserID: user.ID, EntryID: e.ID, Limit: 500}) {
			if p.Unit == 0 && len(p.PlayedAt) >= 10 {
				add(p.PlayedAt[:10], e.Score)
			}
		}
		if len(ws) == 0 {
			continue
		}
		sort.Slice(ws, func(i, j int) bool { return ws[i].day < ws[j].day })
		year := ""
		if m.Year > 0 {
			year = fmt.Sprint(m.Year)
		}
		for i, x := range ws {
			rating, rewatch, review := "", "", ""
			if v := outOf(x.score, 10); v > 0 {
				rating = fmt.Sprint(v)
			}
			if i > 0 {
				rewatch = "Yes"
			}
			if i == len(ws)-1 {
				review = clean(e.Review)
			}
			rows = append(rows, []string{x.day, m.Title, year, m.ExtID("imdb"), strings.TrimPrefix(m.ExtID("tmdb"), "movie:"), rating, x.day, rewatch, strings.Join(cleanTags(e.Tags), ", "), review})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i][0] < rows[j][0] })
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Date", "Title", "Year", "imdbID", "tmdbID", "Rating10", "WatchedDate", "Rewatch", "Tags", "Review"})
	for _, r := range rows {
		_ = cw.Write(r)
	}
	cw.Flush()
	return len(rows), cw.Error()
}
