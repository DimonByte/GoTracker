// Package imports reads exports from other trackers (and GoTracker's own CSV)
// and pulls/pushes data from online services (sync).
package imports

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// Item is one normalised record from any import source.
type Item struct {
	Type          core.MediaType
	Title         string
	OriginalTitle string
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
	Media         *core.Media     // full metadata (GoTracker export)
	IsAdult       bool
}

// AddID appends an external id.
func (it *Item) AddID(provider, id, url string) {
	id = strings.TrimSpace(id)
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
}

// Summary counts the outcome of an import.
type Summary struct {
	Added, Updated, Skipped, Failed, Matched int
}

func (s Summary) String() string {
	return fmt.Sprintf("%d added, %d updated, %d unchanged/skipped, %d failed (%d matched to online metadata)", s.Added, s.Updated, s.Skipped, s.Failed, s.Matched)
}

// Apply merges items into the user's library.
func Apply(ctx context.Context, st *core.Store, reg *meta.Registry, items []Item, opt Options, job *core.Job) Summary {
	var sum Summary
	if opt.Mode == "" {
		opt.Mode = "merge"
	}
	lists := map[string]int64{}
	for _, l := range st.Lists(opt.UserID) {
		lists[strings.ToLower(l.Name)] = l.ID
	}
	if job != nil {
		job.SetProgress(0, len(items))
	}
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		if job != nil {
			job.Step()
		}
		if strings.TrimSpace(it.Title) == "" && len(it.IDs) == 0 && it.Media == nil {
			sum.Skipped++
			continue
		}
		res, err := applyOne(ctx, st, reg, it, opt, lists)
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
	}
	if job != nil {
		job.Logf("Import finished: %s", sum)
	}
	return sum
}

func applyOne(ctx context.Context, st *core.Store, reg *meta.Registry, it Item, opt Options, lists map[string]int64) (string, error) {
	if !it.Type.Valid() {
		return "", fmt.Errorf("unknown media type %q", it.Type)
	}
	probe := &core.Media{Type: it.Type, IDs: it.IDs}
	if it.Media != nil {
		probe.IDs = append(probe.IDs, it.Media.IDs...)
	}
	media, err := st.FindMediaAny(probe)
	if err != nil && it.Title != "" {
		media, err = st.FindMediaByTitle(it.Type, it.Title, it.Year)
		if err == nil && len(it.IDs) > 0 && len(media.IDs) > 0 {
			// Titles match but ids conflict for the same provider → different titles (e.g. remakes).
			for _, a := range it.IDs {
				if b := media.ExtID(a.Provider); b != "" && b != a.ID {
					err = core.ErrNotFound
					media = nil
					break
				}
			}
		}
	}
	result := "added"
	if media == nil {
		var m *core.Media
		if it.Media != nil {
			cp := *it.Media
			cp.ID, cp.CoverLocal, cp.BackdropLocal = 0, "", ""
			m = &cp
		} else if opt.FetchMeta && reg != nil && len(it.IDs) > 0 {
			if fm, ferr := reg.FetchByIDs(ctx, probe); ferr == nil && fm.Type == it.Type {
				m = fm
				result = "added+meta"
			}
		}
		if m == nil {
			m = &core.Media{Type: it.Type, Title: it.Title, OriginalTitle: it.OriginalTitle, Year: it.Year, CoverURL: it.Cover, Description: it.Description,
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
		for _, id := range it.IDs {
			if m.ExtID(id.Provider) == "" {
				m.AddID(id.Provider, id.ID, id.URL)
			}
		}
		if opt.ImagesDir != "" && (result == "added+meta" || it.Media != nil) {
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
			st.SaveMedia(media)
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
	if e.Status == core.Completed && media.TotalUnits > 0 && e.Progress == 0 {
		e.Progress = media.TotalUnits
	}
	if !isNew && entrySame(&before, e) {
		return "skipped", nil
	}
	if err := st.SaveEntry(e); err != nil {
		return "", err
	}
	if isNew && it.AddedAt != "" {
		st.SetCreatedAt(e.ID, it.AddedAt)
	}
	// history
	e.Media = media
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
			st.SetListMembership(opt.UserID, id, e.ID, true)
		}
	}
	return result, nil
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
		a.Notes == b.Notes && a.Owned == b.Owned && a.Favorite == b.Favorite && a.PlaytimeMin == b.PlaytimeMin && a.OwnedFormat == b.OwnedFormat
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

// Expand unpacks zip and gzip uploads into their contained files.
func Expand(name string, data []byte) []File {
	lname := strings.ToLower(name)
	if strings.HasSuffix(lname, ".gz") {
		if r, err := gzip.NewReader(bytes.NewReader(data)); err == nil {
			if b, err := io.ReadAll(io.LimitReader(r, 512<<20)); err == nil {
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
				rc, err := f.Open()
				if err != nil {
					continue
				}
				b, _ := io.ReadAll(rc)
				rc.Close()
				out = append(out, Expand(f.Name, b)...)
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
