// Package imports reads exports from other trackers (and GoTracker's own CSV)
// and pulls/pushes data from online services (sync).
package imports

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1" // #nosec G505 -- used for file names only
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"gotracker/internal/providers/anilist"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Item is one normalised record from any import source.
type Item struct {
	Type          core.MediaType
	Title         string
	OriginalTitle string
	LocalOnly     bool // never look this one up online
	Year          int
	IDs           []core.ExternalID
	Status        core.Status
	Score         *float64 // 0-100
	Progress      int
	Total         int
	Repeats       int
	StartDate     string
	EndDate       string
	Notes         string
	Owned         bool
	OwnedFormat   string
	Favorite      bool
	PlaytimeMin   int
	Cover         string
	Description   string
	Runtime       int
	Creators      []string
	Genres        []string
	Platforms     []string
	AddedAt       string
	Lists         []string
	Tags          []string
	Activity      []core.Activity // dated history (Day, Kind, Amount, Minutes)
	Extras        *Extras         // plays, times through, season scores, comments (GoTracker export)
	Media         *core.Media     // full metadata (GoTracker export)
	IsAdult       bool
	LocalPath     string // media file/folder on this machine (Calibre, local libraries)
	CoverFile     string // local image to use as cover when nothing better is known
	BackdropFile  string // local background image
	AgeRating     string
	Publisher     string
}

// ExtID returns the item's id on a provider ("" if none).
func (it Item) ExtID(p string) string {
	for _, id := range it.IDs {
		if id.Provider == p {
			return id.ID
		}
	}
	return ""
}

// AddID appends an external id.
func (it *Item) AddID(provider, id, url string) {
	id = core.ProviderID(provider, strings.TrimSpace(id), it.Type)
	if id == "" || id == "0" {
		return
	}
	it.IDs = append(it.IDs, core.ExternalID{Provider: provider, ID: id, URL: url})
}

// ScorePtr returns a pointer to v when v > 0.
func ScorePtr(v float64) *float64 {
	if v <= 0 {
		return nil
	}
	if v > 100 {
		v = 100
	}
	return &v
}

// Options control how items are merged into the library.
type Options struct {
	UserID    int64
	Mode      string // merge (default), skip, overwrite
	FetchMeta bool   // fetch full metadata for new titles when an exact external id is known
	ImagesDir string
	OnAdded   func(it Item, e *core.Entry) // called for each entry that is new
}

// Summary counts the outcome of an import.
type Summary struct {
	Added, Updated, Skipped, Failed, Matched int
}

func (s Summary) String() string {
	return fmt.Sprintf("%d added, %d updated, %d unchanged/skipped, %d failed (%d matched to online metadata)", s.Added, s.Updated, s.Skipped, s.Failed, s.Matched)
}

// Apply merges items into the user's library in two phases:
//  1. metadata for new titles is downloaded in parallel (AniList in batches of 25,
//     other providers with a small worker pool; per-host rate limits still apply);
//  2. entries are written to the database one by one.
func Apply(ctx context.Context, st *core.Store, reg *meta.Registry, items []Item, opt Options, job *core.Job) Summary {
	var sum Summary
	if opt.Mode == "" {
		opt.Mode = "merge"
	}
	lists := map[string]int64{}
	for _, l := range st.Lists(opt.UserID) {
		lists[strings.ToLower(l.Name)] = l.ID
	}
	pre := make([]*core.Media, len(items))
	var need []int
	if opt.FetchMeta && reg != nil {
		for i, it := range items {
			if !it.LocalOnly && it.Media == nil && len(it.IDs) > 0 && it.Type.Valid() && findExisting(st, it, opt.UserID) == nil {
				need = append(need, i)
			}
		}
	}
	if job != nil {
		job.SetProgress(0, len(need)+len(items))
	}
	if len(need) > 0 {
		if job != nil {
			job.Logf("Downloading metadata for %d new titles…", len(need))
		}
		prefetch(ctx, reg, items, need, pre, opt.ImagesDir, job)
	}
	for i, it := range items {
		if ctx.Err() != nil {
			break
		}
		if job != nil {
			job.Step()
			job.SetCurrent("Saving: " + it.Title)
		}
		if strings.TrimSpace(it.Title) == "" && len(it.IDs) == 0 && it.Media == nil {
			sum.Skipped++
			continue
		}
		res, err := applyOne(ctx, st, it, pre[i], opt, lists)
		if err != nil {
			sum.Failed++
			if job != nil {
				job.Logf("✗ %s: %v", it.Title, err)
			}
			continue
		}
		switch res {
		case "added":
			sum.Added++
		case "added+meta":
			sum.Added++
			sum.Matched++
		case "updated":
			sum.Updated++
		default:
			sum.Skipped++
		}
		if job != nil && job.Verbose && res != "skipped" {
			job.Logf("%s %s", map[string]string{"added": "+", "added+meta": "+", "updated": "~"}[res], it.Title)
		}
	}
	if job != nil {
		job.Logf("Import finished: %s", sum)
	}
	return sum
}

// findExisting looks up media already in the database for an item.
func findExisting(st *core.Store, it Item, userID int64) *core.Media {
	probe := &core.Media{Type: it.Type, IDs: it.IDs}
	if it.Media != nil {
		probe.IDs = append(probe.IDs, it.Media.IDs...)
	}
	if m, err := st.FindMediaAny(probe); err == nil {
		return m
	}
	// the same title in another library: only when it's this user's own entry
	// (they moved it, e.g. a Calibre book to Fanfiction), so a re-sync updates
	// it where it is instead of adding it again
	if userID > 0 && len(probe.IDs) > 0 {
		if m, err := st.FindMediaAny(&core.Media{IDs: probe.IDs}); err == nil {
			if e, err := st.GetEntryByMedia(userID, m.ID); err == nil && e != nil {
				return m
			}
		}
	}
	if it.Title == "" {
		return nil
	}
	m, err := st.FindMediaByTitle(it.Type, it.Title, it.Year)
	if err != nil {
		return nil
	}
	// Titles match but ids conflict for the same provider → different titles (e.g. remakes).
	for _, a := range it.IDs {
		if b := m.ExtID(a.Provider); b != "" && core.ProviderID(a.Provider, b, it.Type) != core.ProviderID(a.Provider, a.ID, it.Type) {
			return nil
		}
	}
	return m
}

func itemID(it Item, provider string) string {
	for _, id := range it.IDs {
		if id.Provider == provider {
			return id.ID
		}
	}
	return ""
}

// prefetch downloads metadata + images for items[need[...]] into pre.
func prefetch(ctx context.Context, reg *meta.Registry, items []Item, need []int, pre []*core.Media, imagesDir string, job *core.Job) {
	step := func(s string) {
		if job != nil {
			job.SetCurrent(s)
		}
	}
	done := func() {
		if job != nil {
			job.Step()
		}
	}
	// 1) AniList batch for anime/manga with AniList or MAL ids
	var rest []int
	batched := map[int]bool{}
	for _, t := range []core.MediaType{core.Anime, core.Manga} {
		if !meta.On(ctx, "anilist") {
			break // off: the sites that are on are asked one title at a time
		}
		var al, mal []int
		var idx []int
		for _, i := range need {
			it := items[i]
			if it.Type != t {
				continue
			}
			if v, err := strconv.Atoi(itemID(it, "anilist")); err == nil {
				al = append(al, v)
				idx = append(idx, i)
			} else if v, err := strconv.Atoi(itemID(it, "mal")); err == nil {
				mal = append(mal, v)
				idx = append(idx, i)
			}
		}
		if len(idx) == 0 {
			continue
		}
		step(fmt.Sprintf("Downloading metadata: %d %s titles from AniList (25 per request)", len(idx), t))
		got, err := anilist.Batch(ctx, t, al, mal)
		if err != nil && job != nil {
			job.Logf("AniList batch lookup failed (%v) — falling back to one-by-one", err)
		}
		for _, i := range idx {
			it := items[i]
			if m := got["anilist:"+itemID(it, "anilist")]; m != nil && itemID(it, "anilist") != "" {
				pre[i], batched[i] = m, true
			} else if m := got["mal:"+itemID(it, "mal")]; m != nil && itemID(it, "mal") != "" {
				pre[i], batched[i] = m, true
			}
		}
	}
	for _, i := range need {
		if pre[i] == nil {
			rest = append(rest, i)
		}
	}
	// 2) everything else: small worker pool
	work := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				it := items[i]
				step("Downloading metadata: " + it.Title)
				probe := &core.Media{Type: it.Type, Title: it.Title, IDs: it.IDs}
				c, cancel := context.WithTimeout(ctx, 60*time.Second)
				if m, err := reg.FetchByIDs(c, probe); err == nil && m.Type == it.Type {
					pre[i] = m
				} else if err != nil && job != nil && job.Verbose {
					job.Logf("· no online metadata for %s: %v", it.Title, err)
				}
				cancel()
			}
		}()
	}
	for _, i := range rest {
		if ctx.Err() != nil {
			break
		}
		work <- i
	}
	close(work)
	wg.Wait()
	// 3) images, also in parallel
	if imagesDir != "" {
		work = make(chan int)
		for w := 0; w < 6; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range work {
					m := pre[i]
					if m != nil {
						c, cancel := context.WithTimeout(ctx, 60*time.Second)
						if batched[i] {
							step("Fetching extra ratings & age rating: " + m.Title)
							reg.Enrich(c, m)
						}
						step("Downloading cover & background: " + m.Title)
						meta.CacheImages(c, m, imagesDir)
						cancel()
					}
					done()
				}
			}()
		}
		for _, i := range need {
			if ctx.Err() != nil {
				break
			}
			work <- i
		}
		close(work)
		wg.Wait()
	} else {
		for range need {
			done()
		}
	}
}

func applyOne(ctx context.Context, st *core.Store, it Item, pre *core.Media, opt Options, lists map[string]int64) (string, error) {
	if !it.Type.Valid() {
		return "", fmt.Errorf("unknown media type %q", it.Type)
	}
	media := findExisting(st, it, opt.UserID)
	result := "added"
	if media == nil {
		var m *core.Media
		if it.Media != nil {
			cp := *it.Media
			cp.ID, cp.CoverLocal, cp.BackdropLocal = 0, "", ""
			m = &cp
		} else if pre != nil {
			m = pre
			result = "added+meta"
		}
		if m == nil {
			m = &core.Media{Type: it.Type, Title: it.Title, OriginalTitle: it.OriginalTitle, Year: it.Year, CoverURL: it.Cover, Description: meta.CleanText(it.Description),
				Runtime: it.Runtime, TotalUnits: it.Total, Genres: it.Genres, Platforms: it.Platforms, IsAdult: it.IsAdult}
			for _, c := range it.Creators {
				if c != "" {
					m.Creators = append(m.Creators, core.Person{Name: c})
				}
			}
			if it.Type == core.Movie && m.TotalUnits == 0 {
				m.TotalUnits = 1
			}
		}
		if m.Title == "" {
			m.Title = it.Title
		}
		if it.CoverFile != "" && m.CoverLocal == "" && opt.ImagesDir != "" && (m.CoverURL == "" || pre == nil) {
			if name, err := copyCover(it.CoverFile, opt.ImagesDir); err == nil {
				m.CoverLocal = name
				m.SetSource("cover", "Local file", "")
			}
		}
		if it.BackdropFile != "" && m.BackdropLocal == "" && opt.ImagesDir != "" && (m.BackdropURL == "" || pre == nil) {
			if name, err := copyCover(it.BackdropFile, opt.ImagesDir); err == nil {
				m.BackdropLocal = name
				m.SetSource("backdrop", "Local file", "")
			}
		}
		if it.AgeRating != "" {
			m.SetAge(it.AgeRating, "Import", "")
		}
		if it.Publisher != "" && len(m.Studios) == 0 {
			m.Studios = []string{it.Publisher}
		}
		for _, id := range it.IDs {
			if m.ExtID(id.Provider) == "" {
				m.AddID(id.Provider, id.ID, id.URL)
			}
		}
		if opt.ImagesDir != "" && it.Media != nil {
			meta.CacheImages(ctx, m, opt.ImagesDir)
		}
		if err := st.SaveMedia(m); err != nil {
			return "", err
		}
		media = m
	} else {
		// fill gaps on existing media from the import
		changed := false
		for _, id := range it.IDs {
			if media.ExtID(id.Provider) == "" {
				media.AddID(id.Provider, id.ID, id.URL)
				changed = true
			}
		}
		if media.TotalUnits == 0 && it.Total > 0 {
			media.TotalUnits, changed = it.Total, true
		}
		if media.Runtime == 0 && it.Runtime > 0 {
			media.Runtime, changed = it.Runtime, true
		}
		if media.CoverURL == "" && media.CoverLocal == "" && it.Cover != "" {
			media.CoverURL, changed = it.Cover, true
		}
		if changed {
			_ = st.SaveMedia(media)
		}
	}

	existing, _ := st.GetEntryByMedia(opt.UserID, media.ID)
	e := existing
	isNew := e == nil
	oldProgress := 0
	if isNew {
		e = &core.Entry{UserID: opt.UserID, MediaID: media.ID}
	} else {
		oldProgress = e.Progress
		if opt.Mode == "skip" {
			return "skipped", nil
		}
		result = "updated"
	}
	before := *e
	if isNew || opt.Mode == "overwrite" {
		if it.Status != "" {
			e.Status = it.Status
		} else if e.Status == "" {
			e.Status = core.Planned
		}
		e.Score = it.Score
		e.Progress, e.Repeats = it.Progress, it.Repeats
		e.StartDate, e.EndDate = it.StartDate, it.EndDate
		e.Notes = it.Notes
		e.Owned, e.OwnedFormat, e.Favorite = it.Owned, it.OwnedFormat, it.Favorite
		e.PlaytimeMin = it.PlaytimeMin
		if len(it.Tags) > 0 {
			e.Tags = it.Tags
		}
	} else { // merge
		if it.Progress > e.Progress {
			e.Progress = it.Progress
		}
		if it.Status != "" && (core.StatusRank(it.Status) > core.StatusRank(e.Status) || e.Status == core.Planned) {
			e.Status = it.Status
		}
		if e.Score == nil && it.Score != nil {
			e.Score = it.Score
		}
		if e.StartDate == "" || (it.StartDate != "" && it.StartDate < e.StartDate) {
			if it.StartDate != "" {
				e.StartDate = it.StartDate
			}
		}
		if it.EndDate > e.EndDate {
			e.EndDate = it.EndDate
		}
		if it.Repeats > e.Repeats {
			e.Repeats = it.Repeats
		}
		if it.PlaytimeMin > e.PlaytimeMin {
			e.PlaytimeMin = it.PlaytimeMin
		}
		if reCountNote.MatchString(it.Notes) { // "412 plays on Last.fm": the new count replaces the old one
			var keep []string
			for _, l := range strings.Split(e.Notes, "\n") {
				if !reCountNote.MatchString(l) || countNoteKey(l) != countNoteKey(it.Notes) {
					keep = append(keep, l)
				}
			}
			e.Notes = strings.TrimSpace(strings.Join(keep, "\n"))
		}
		if it.Notes != "" && !strings.Contains(e.Notes, it.Notes) {
			if e.Notes != "" {
				e.Notes += "\n"
			}
			e.Notes += it.Notes
		}
		e.Owned = e.Owned || it.Owned
		e.Favorite = e.Favorite || it.Favorite
		if e.OwnedFormat == "" {
			e.OwnedFormat = it.OwnedFormat
		}
	}
	if e.Status == "" {
		e.Status = core.Planned
	}
	if it.LocalPath != "" && (e.LocalPath == "" || opt.Mode == "overwrite") {
		e.LocalPath = it.LocalPath
	}
	if e.Status == core.Completed && media.TotalUnits > 0 && e.Progress == 0 {
		e.Progress = media.TotalUnits
	}
	if !isNew && it.Owned && core.GameType(media.Type) { // the same game from another store: both copies are kept
		st.AddStoreCopy(&before, it.OwnedFormat)
	}
	if !isNew && entrySame(&before, e) {
		applyExtras(st, opt.UserID, e.ID, media.ID, it.Extras)
		return "skipped", nil
	}
	if err := st.SaveEntry(e); err != nil {
		return "", err
	}
	applyExtras(st, opt.UserID, e.ID, media.ID, it.Extras)
	if isNew && it.AddedAt != "" {
		st.SetCreatedAt(e.ID, it.AddedAt)
	}
	// history
	e.Media = media
	if isNew && opt.OnAdded != nil {
		opt.OnAdded(it, e)
	}
	if len(it.Activity) > 0 && isNew {
		for _, a := range it.Activity {
			a.UserID, a.EntryID, a.MediaID = opt.UserID, e.ID, media.ID
			if a.Kind == "" {
				a.Kind = "import"
			}
			if a.Minutes == 0 && a.Amount > 0 {
				if media.Type.Info().Unit == "" {
					a.Minutes = media.Runtime
				} else {
					a.Minutes = a.Amount * media.Runtime
				}
			}
			st.AddActivity(a)
		}
	} else if delta := e.Progress - oldProgress; delta > 0 || (isNew && (e.Status == core.Completed || e.PlaytimeMin > 0)) {
		day := core.NormDate(firstNonEmpty(e.EndDate, e.StartDate, it.AddedAt))
		if day == "" {
			day = core.Today()
		}
		amount := delta
		if amount <= 0 {
			amount = 1
		}
		mins := amount * media.Runtime
		if media.Type.Info().Unit == "" {
			mins = media.Runtime * (1 + e.Repeats)
		}
		if e.PlaytimeMin > 0 {
			mins = e.PlaytimeMin
		}
		st.AddActivity(core.Activity{UserID: opt.UserID, EntryID: e.ID, MediaID: media.ID, Day: day, Kind: "import", Amount: amount, Minutes: mins, Detail: "imported"})
	}
	for _, ln := range it.Lists {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		id, ok := lists[strings.ToLower(ln)]
		if !ok {
			l := &core.List{UserID: opt.UserID, Name: ln}
			if st.SaveList(l) == nil {
				id = l.ID
				lists[strings.ToLower(ln)] = id
			}
		}
		if id > 0 {
			_ = st.SetListMembership(opt.UserID, id, e.ID, true)
		}
	}
	return result, nil
}

// reCountNote matches the one-line notes syncs write with a count that grows.
var reCountNote = regexp.MustCompile(`^(?:\d+ plays on (?:Last\.fm|ListenBrainz)|Listened \d+% in Audiobookshelf|Read \d+ of \d+ books in Komga|Read \d+% in Kavita)$`)

// countNoteKey is such a note without its number (one per service).
func countNoteKey(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return -1
		}
		return r
	}, s)
}

func entrySame(a, b *core.Entry) bool {
	sa, sb := -1.0, -1.0
	if a.Score != nil {
		sa = *a.Score
	}
	if b.Score != nil {
		sb = *b.Score
	}
	return a.Status == b.Status && sa == sb && a.Progress == b.Progress && a.Repeats == b.Repeats && a.StartDate == b.StartDate && a.EndDate == b.EndDate &&
		a.Notes == b.Notes && a.Owned == b.Owned && a.Favorite == b.Favorite && a.PlaytimeMin == b.PlaytimeMin && a.OwnedFormat == b.OwnedFormat && a.LocalPath == b.LocalPath
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// ---------- file helpers ----------

// File is an uploaded file (possibly extracted from a zip).
type File struct {
	Name string
	Data []byte
}

// Expand unpacks zip and gzip uploads into their contained files. A zip
// inside a zip is opened too, but only two levels deep and up to 1 GB in all,
// so a crafted archive (one that contains itself, or a "zip bomb") can't
// run the server out of memory or stack.
func Expand(name string, data []byte) []File {
	return ExpandUpTo(name, data, 1<<30)
}

// ExpandUpTo is Expand with another limit in bytes.
func ExpandUpTo(name string, data []byte, budget int64) []File {
	return expand(name, data, 0, &budget)
}

func expand(name string, data []byte, depth int, budget *int64) []File {
	if depth > 2 {
		return nil
	}
	lname := strings.ToLower(name)
	if strings.HasSuffix(lname, ".gz") {
		if r, err := gzip.NewReader(bytes.NewReader(data)); err == nil {
			lim := min(int64(512<<20), *budget)
			if b, err := io.ReadAll(io.LimitReader(r, lim)); err == nil {
				*budget -= int64(len(b))
				return []File{{strings.TrimSuffix(name, ".gz"), b}}
			}
		}
	}
	if strings.HasSuffix(lname, ".zip") || bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err == nil {
			var out []File
			for _, f := range zr.File {
				if f.FileInfo().IsDir() || f.UncompressedSize64 > 512<<20 {
					continue
				}
				if *budget <= 0 || int64(f.UncompressedSize64) > *budget {
					break
				}
				rc, err := f.Open()
				if err != nil {
					continue
				}
				// the reader stops at the size the zip declares
				b, _ := io.ReadAll(io.LimitReader(rc, int64(f.UncompressedSize64)))
				_ = rc.Close()
				*budget -= int64(len(b))
				out = append(out, expand(f.Name, b, depth+1, budget)...)
			}
			return out
		}
	}
	return []File{{name, data}}
}

// CSVTable is a parsed CSV with case-insensitive header lookup.
type CSVTable struct {
	Header []string
	Rows   [][]string
	idx    map[string]int
}

// ParseCSV parses CSV data (handles BOM, ; or tab separators).
func ParseCSV(data []byte) (*CSVTable, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		// assume Windows-1252/Latin-1
		var b strings.Builder
		for _, c := range data {
			b.WriteRune(rune(c))
		}
		data = []byte(b.String())
	}
	firstLine := string(data)
	if i := strings.IndexByte(firstLine, '\n'); i >= 0 {
		firstLine = firstLine[:i]
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		r.Comma = ';'
	} else if strings.Count(firstLine, "\t") > strings.Count(firstLine, ",") {
		r.Comma = '\t'
	}
	recs, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("empty CSV")
	}
	t := &CSVTable{Header: recs[0], Rows: recs[1:], idx: map[string]int{}}
	for i, h := range t.Header {
		k := normKey(h)
		if _, ok := t.idx[k]; !ok {
			t.idx[k] = i
		}
	}
	return t, nil
}

func normKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Has reports whether any of the columns exist.
func (t *CSVTable) Has(cols ...string) bool {
	for _, c := range cols {
		if _, ok := t.idx[normKey(c)]; ok {
			return true
		}
	}
	return false
}

// Get returns the first non-empty value among the named columns.
func (t *CSVTable) Get(row []string, cols ...string) string {
	for _, c := range cols {
		if i, ok := t.idx[normKey(c)]; ok && i < len(row) {
			if v := strings.TrimSpace(row[i]); v != "" {
				return v
			}
		}
	}
	return ""
}

// Int returns an integer column.
func (t *CSVTable) Int(row []string, cols ...string) int {
	v := t.Get(row, cols...)
	v = strings.Trim(v, `="`)
	n, err := strconv.Atoi(v)
	if err != nil {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return 0
		}
		return int(f)
	}
	return n
}

// Float returns a float column.
func (t *CSVTable) Float(row []string, cols ...string) float64 {
	v := strings.Replace(t.Get(row, cols...), ",", ".", 1)
	f, _ := strconv.ParseFloat(v, 64)
	return f
}

func splitList(s string, seps string) []string {
	f := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(seps, r) })
	var out []string
	for _, x := range f {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// copyCover copies a local image into the images folder.
// Only image files are accepted (by extension and content), so an import file
// can't make GoTracker copy some other file from the computer into images/.
func copyCover(src, dir string) (string, error) {
	src, err := core.CleanAbs(src)
	if err != nil || strings.Contains(src, "..") {
		return "", core.ErrUnsafePath
	}
	ext := strings.ToLower(filepath.Ext(src))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp", ".avif":
	default:
		return "", fmt.Errorf("not an image file: %s", filepath.Base(src))
	}
	fi, err := os.Stat(src)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() < 100 || fi.Size() > 25<<20 {
		return "", fmt.Errorf("unreadable cover %s", filepath.Base(src))
	}
	data, err := os.ReadFile(src) // #nosec G304 -- an image file named by the user's own Calibre/Playnite export, checked above
	if err != nil {
		return "", fmt.Errorf("unreadable cover %s", filepath.Base(src))
	}
	if ct := http.DetectContentType(data); !strings.HasPrefix(ct, "image/") && ext != ".avif" {
		return "", fmt.Errorf("not an image file: %s", filepath.Base(src))
	}
	h := sha1.Sum(data) // #nosec G401 -- content-addressed file name, not security
	rel := core.ImageRel("l-" + hex.EncodeToString(h[:8]) + ext)
	dst, err := core.SafeJoin(dir, rel)
	if err != nil {
		return "", err
	}
	_ = os.MkdirAll(filepath.Dir(dst), 0o750)  // #nosec G703 -- dst comes from SafeJoin inside the images folder
	return rel, os.WriteFile(dst, data, 0o600) // #nosec G703 -- dst comes from SafeJoin inside the images folder
}
