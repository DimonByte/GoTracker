package web

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Local files scan: walk the admin's media folders, find folders (and loose files)
// with videos/books, guess the title from the name and propose links to the
// user's entries that don't have local files yet. Nothing is linked without approval.

type scanCandidate struct {
	Path   string
	Name   string // folder / file name as found
	Title  string // cleaned-up title guess
	Year   int
	Kind   string // video, audio, epub, pdf, comic
	Files  int
	Artist string // music: from the files' tags
	// the library to add it to: that of an entry with the same title and
	// year in any of your libraries, else a guess from the files
	AddType core.MediaType
	SameAs  *core.Entry
}

type scanMatch struct {
	C          scanCandidate
	E          *core.Entry
	Confidence string // exact | title
}

var (
	reYear      = regexp.MustCompile(`(?:^|[\s.(\[_-])((?:19|20)\d\d)(?:$|[\s.)\]_-])`)
	reParenYear = regexp.MustCompile(`[(\[]((?:19|20)\d\d)[)\]]`)
	reBrackets  = regexp.MustCompile(`\[[^\]]*\]|\{[^}]*\}`)
	reParens    = regexp.MustCompile(`\([^)]*\)`)
	reJunk      = regexp.MustCompile(`(?i)\b(2160p|1080p|720p|480p|4k|uhd|hdr10?|dv|x26[45]|h\.?26[45]|hevc|avc|av1|10bit|8bit|bluray|blu-ray|bdrip|brrip|web-?dl|web-?rip|webrip|hdtv|dvdrip|remux|aac\d?(\.\d)?|ac3|dts(-hd)?|flac|opus|truehd|atmos|dual[ .-]audio|multi[ .-]?subs?|complete|batch|proper|repack|extended|unrated|remastered)\b`)
	reSeasonDir = regexp.MustCompile(`(?i)^(season|series|s)\s*\d{1,2}$|^(specials?|extras?|featurettes?|ova|ovas)$`)
	reEpTail    = regexp.MustCompile(`(?i)(\bs\d{1,2}(e\d{1,4})?\b|\bseason\s*\d+|\s-\s\d{1,4}\b|\bep(isode)?\s*\d+).*$`)
)

// guessTitle turns "[Group] Darling in the FranXX (2018) [BD 1080p x265]" into
// ("Darling in the FranXX", 2018).
func guessTitle(name string, isFile bool) (string, int) {
	if isFile {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	// the year: "(2017)" wins, otherwise the last year-like number ("Blade Runner 2049 2017")
	year := 0
	if m := reParenYear.FindStringSubmatch(name); m != nil {
		year, _ = strconv.Atoi(m[1])
	} else if all := reYear.FindAllStringSubmatch(name, -1); len(all) > 0 {
		year, _ = strconv.Atoi(all[len(all)-1][1])
	}
	s := reBrackets.ReplaceAllString(name, " ")
	s = reParens.ReplaceAllString(s, " ")
	if strings.Count(s, ".")+strings.Count(s, "_") >= 2 && !strings.Contains(s, " ") {
		s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	}
	s = reEpTail.ReplaceAllString(s, "")
	if loc := reJunk.FindStringIndex(s); loc != nil {
		s = s[:loc[0]]
	}
	if year > 0 {
		if i := strings.LastIndex(s, strconv.Itoa(year)); i > 2 {
			s = s[:i]
		}
	}
	s = strings.Trim(strings.Join(strings.Fields(s), " "), " -._")
	return s, year
}

// scanMediaFolders lists candidates under the allowed media folders.
func (s *Server) scanMediaFolders(u *core.User, limit time.Duration) []scanCandidate {
	deadline := time.Now().Add(limit)
	byPath := map[string]*scanCandidate{}
	var order []string
	for _, root := range s.mediaRoots() {
		if !s.pathAllowed(u, root) {
			continue
		}
		root = filepath.Clean(root)
		depth0 := strings.Count(root, string(filepath.Separator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || time.Now().After(deadline) {
				return filepath.SkipDir
			}
			name := d.Name()
			if d.IsDir() {
				if p != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") || subDirNames[strings.ToLower(name)]) {
					return filepath.SkipDir
				}
				if strings.Count(p, string(filepath.Separator))-depth0 > 5 {
					return filepath.SkipDir
				}
				return nil
			}
			kind := mediaKinds[strings.ToLower(filepath.Ext(name))]
			if kind == "" || kind == "other" {
				return nil
			}
			dir := filepath.Dir(p)
			// "Show/Season 1/ep.mkv" belongs to "Show"
			for dir != root && reSeasonDir.MatchString(filepath.Base(dir)) {
				dir = filepath.Dir(dir)
			}
			key, isFile := dir, false
			if dir == root {
				// a loose file directly in a media folder: the file itself (a movie)
				key, isFile = p, true
			}
			c := byPath[key]
			if c == nil {
				t, y := guessTitle(filepath.Base(key), isFile)
				c = &scanCandidate{Path: key, Name: filepath.Base(key), Title: t, Year: y, Kind: kind}
				byPath[key] = c
				order = append(order, key)
			}
			c.Files++
			return nil
		})
	}
	// a folder whose parent is also a candidate (e.g. "Show/Extras") is folded into the parent
	var out []scanCandidate
	for _, k := range order {
		c := byPath[k]
		if parent, ok := byPath[filepath.Dir(k)]; ok && parent != c {
			parent.Files += c.Files
			continue
		}
		out = append(out, *c)
	}
	return out
}

func kindFits(kind string, t core.MediaType) bool {
	if like := t.Info().Like; like != "" { // a custom library takes what its model library takes
		t = like
	} else if t.Info().Custom {
		return kind == "video" || kind == "audio" || kind == "epub" || kind == "pdf" || kind == "comic"
	}
	switch kind {
	case "video":
		return t == core.Movie || t == core.TV || t == core.Anime || t == core.Theatre || t == core.Course
	case "audio":
		return t == core.Music || t == core.Podcast || t == core.Book || t == core.Course
	case "epub", "pdf":
		return t == core.Book || t == core.Comic || t == core.Manga || t == core.VN || t == core.Fanfic || t == core.Course
	case "comic":
		return t == core.Comic || t == core.Manga
	}
	return false
}

// matchCandidates pairs candidates with the user's entries that have no files yet.
func matchCandidates(cands []scanCandidate, entries []*core.Entry) (matches []scanMatch, unmatched []scanCandidate) {
	idx := map[string][]*core.Entry{}
	addKey := func(t string, e *core.Entry) {
		if k := core.NormTitle(t); len(k) >= 2 {
			idx[k] = append(idx[k], e)
		}
	}
	for _, e := range entries {
		if e.LocalPath != "" {
			continue
		}
		m := e.Media
		for _, t := range append([]string{m.Title, m.OriginalTitle}, m.AltTitles...) {
			addKey(t, e)
			// "Title: Subtitle" also matches a folder named just "Title"
			if i := strings.Index(t, ":"); i > 3 {
				addKey(t[:i], e)
			}
		}
	}
	used := map[int64]bool{}
	for _, c := range cands {
		var best *core.Entry
		conf := ""
		for _, e := range idx[core.NormTitle(c.Title)] {
			if used[e.ID] || !kindFits(c.Kind, e.Media.Type) {
				continue
			}
			if c.Year > 0 && e.Media.Year > 0 {
				if abs(c.Year-e.Media.Year) <= 1 {
					best, conf = e, "exact"
					break
				}
				continue // same title, different year: a different work
			}
			if best == nil {
				best, conf = e, "title"
			}
		}
		if best != nil {
			used[best.ID] = true
			matches = append(matches, scanMatch{C: c, E: best, Confidence: conf})
		} else {
			unmatched = append(unmatched, c)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return strings.ToLower(matches[i].E.Media.Title) < strings.ToLower(matches[j].E.Media.Title)
	})
	sort.SliceStable(unmatched, func(i, j int) bool { return strings.ToLower(unmatched[i].Title) < strings.ToLower(unmatched[j].Title) })
	return matches, unmatched
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// localScan runs the scan and shows the proposals (POST /local/scan).
func (s *Server) localScan(w http.ResponseWriter, r *http.Request) {
	core.Logf("Scanning the media folders (%s)…", firstNonEmptyStr(r.FormValue("type"), "every library"))
	u := s.currentUser(r)
	if len(s.mediaRoots()) == 0 {
		redirectMsg(w, r, "/local", "", "No media folders are set up yet (Admin → Media folders).")
		return
	}
	started := time.Now()
	want := core.MediaType(r.FormValue("type"))
	if !want.Valid() {
		want = ""
	}
	cands := s.scanMediaFolders(u, 60*time.Second)
	if want != "" { // only what fits the chosen library
		kept := cands[:0]
		for _, c := range cands {
			if kindFits(c.Kind, want) {
				kept = append(kept, c)
			}
		}
		cands = kept
	}
	if want == core.Music { // name albums by their tags, not their folder
		for i := range cands {
			if time.Since(started) > 90*time.Second {
				break
			}
			if a := readAlbum(cands[i].Path, func(p string) bool { return s.pathAllowed(u, p) }); a.Album != "" {
				cands[i].Title, cands[i].Artist = a.Album, a.Artist
				if a.Year > 0 {
					cands[i].Year = a.Year
				}
			}
		}
	}
	f := core.EntryFilter{UserID: u.ID, Limit: 100000, Sort: "title"}
	if want != "" {
		f.Type = want
	}
	entries, _, _ := s.Store.ListEntries(f)
	matches, unmatched := matchCandidates(cands, entries)
	if len(unmatched) > 500 {
		unmatched = unmatched[:500]
	}
	if len(unmatched) > 0 {
		all := entries
		if want != "" {
			all, _, _ = s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Limit: 100000, Sort: "title"})
		}
		suggestLibraries(unmatched, all, want)
	}
	data := map[string]any{"Matches": matches, "Unmatched": unmatched, "Scanned": len(cands), "Took": time.Since(started).Round(100 * time.Millisecond).String(),
		"Want": want}
	s.render(w, "localscan", s.page(r, "Scan local files", "local", data))
}

// localLink applies the approved matches (POST /local/link).
func (s *Server) localLink(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm() // errors surface as missing form values below
	n := 0
	var errs []string
	for _, v := range r.Form["link"] {
		i := strings.Index(v, "|")
		if i < 0 {
			continue
		}
		id, err := strconv.ParseInt(v[:i], 10, 64)
		p := v[i+1:]
		if err != nil || !s.pathAllowed(u, p) {
			continue
		}
		e, err := s.Store.GetEntry(u.ID, id)
		if err != nil {
			continue
		}
		e.LocalPath = p
		if err := s.Store.UpdateEntry(e); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		s.ensureDigitalCopy(u, e)
		n++
	}
	msg := fmt.Sprintf("Linked %d %s to their files", n, plural(n, "entry", "entries"))
	if len(errs) > 0 {
		redirectMsg(w, r, "/local", msg, strings.Join(errs, "; "))
		return
	}
	redirectMsg(w, r, "/local", msg, "")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// libraryRandom opens a random entry from the current tab ("what should I watch
// next?"); with no status it picks from Planning.
func (s *Server) libraryRandom(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	f, _ := s.libraryFilter(r, u)
	if t := core.MediaType(r.PathValue("type")); t.Valid() {
		f.Type = t
	}
	if r.URL.Query().Get("status") == "" {
		f.Status = core.Planned
	}
	f.Limit, f.Offset = 5000, 0
	entries, _, _ := s.Store.ListEntries(f)
	if len(entries) == 0 {
		redirectMsg(w, r, "/library/"+r.PathValue("type"), "", "Nothing to pick from in that list.")
		return
	}
	e := entries[rand.IntN(len(entries))] // #nosec G404 -- "pick one for me", not security
	redirect(w, r, fmt.Sprintf("/entry/%d", e.ID))
}

// suggestLibraries picks the "Add to" library for each new item: the library
// of an entry with the same title and year (in any library), else the one
// chosen for the scan, else a guess from the files.
func suggestLibraries(cands []scanCandidate, entries []*core.Entry, want core.MediaType) {
	idx := map[string][]*core.Entry{}
	for _, e := range entries {
		m := e.Media
		if m == nil {
			continue
		}
		for _, t := range append([]string{m.Title, m.OriginalTitle}, m.AltTitles...) {
			if k := core.NormTitle(t); len(k) >= 2 {
				idx[k] = append(idx[k], e)
			}
		}
	}
	for i := range cands {
		c := &cands[i]
		for _, e := range idx[core.NormTitle(c.Title)] {
			if c.Year > 0 && e.Media.Year > 0 && abs(c.Year-e.Media.Year) > 1 {
				continue // same name, another year: a different work
			}
			c.AddType, c.SameAs = e.Media.Type, e
			if c.Year > 0 && e.Media.Year > 0 {
				break // title and year: the best match
			}
		}
		if c.AddType != "" {
			continue
		}
		switch {
		case want != "":
			c.AddType = want
		case c.Kind == "video" && c.Files > 1:
			c.AddType = core.TV
		case c.Kind == "video":
			c.AddType = core.Movie
		case c.Kind == "audio":
			c.AddType = core.Music
		case c.Kind == "comic":
			c.AddType = core.Comic
		default:
			c.AddType = core.Book
		}
	}
}
