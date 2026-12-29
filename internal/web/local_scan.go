package web

import (
	"context"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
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
	Artist string // music: from the files' tags (or the folder above the album's)
	files  []string
	// the library to add it to: that of an entry with the same title and
	// year in any of your libraries, else a guess from the files
	AddType core.MediaType
	SameAs  *core.Entry
	// RootType is the library its media folder is set to ("" = any)
	RootType core.MediaType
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
	reDiscDir   = regexp.MustCompile(`(?i)^(cd|disc|disk)\s*\d{1,2}\b`)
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

// scanMediaFolders lists candidates under the allowed media folders, without
// what the person told scans to leave alone.
func (s *Server) scanMediaFolders(u *core.User, limit time.Duration) []scanCandidate {
	deadline := time.Now().Add(limit)
	byPath := map[string]*scanCandidate{}
	var order []string
	rootTypes, excludes := s.mediaRootTypes(), s.mediaExcludes()
	for _, root := range s.mediaRoots() {
		if !s.pathAllowed(u, root) {
			continue
		}
		root = filepath.Clean(root)
		rootType := rootTypes[root]
		depth0 := strings.Count(root, string(filepath.Separator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if time.Now().After(deadline) {
				return filepath.SkipAll
			}
			if err != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir // a folder that can't be read
				}
				return nil // a file that can't be read: the others in its folder still count
			}
			name := d.Name()
			if p != root && len(excludes) > 0 && excludedPath(p, excludes) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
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
			// "Album/CD 1/track.flac" belongs to "Album"
			for dir != root && (reSeasonDir.MatchString(filepath.Base(dir)) || kind == "audio" && reDiscDir.MatchString(filepath.Base(dir))) {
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
				c = &scanCandidate{Path: key, Name: filepath.Base(key), Title: t, Year: y, Kind: kind, RootType: rootType}
				byPath[key] = c
				order = append(order, key)
			}
			c.Files++
			if len(c.files) < 5000 {
				c.files = append(c.files, p)
			}
			return nil
		})
	}
	// music: "Artist/Album/song.mp3" — each album folder is an album of its
	// own. Songs loose in a folder that also holds albums (an artist's
	// folder) are each a single, so the albums aren't swallowed by it.
	hasChild := map[string]bool{}
	for _, k := range order {
		if c := byPath[k]; c.Kind == "audio" {
			if parent, ok := byPath[filepath.Dir(k)]; ok && parent.Kind == "audio" {
				hasChild[parent.Path] = true
			}
		}
	}
	roots := s.mediaRoots()
	var out []scanCandidate
	for _, k := range order {
		c := byPath[k]
		if c.Kind == "audio" {
			if hasChild[k] {
				for _, f := range c.files {
					t, y := guessTitle(filepath.Base(f), true)
					out = append(out, scanCandidate{Path: f, Name: filepath.Base(f), Title: t, Year: y, Kind: "audio", Files: 1, Artist: filepath.Base(k), RootType: c.RootType})
				}
				continue
			}
			// the folder above an album is usually the artist's
			if up := filepath.Dir(k); c.Artist == "" && up != k && !isMediaRoot(roots, k) && !isMediaRoot(roots, up) {
				c.Artist = filepath.Base(up)
			}
			out = append(out, *c)
			continue
		}
		// a folder whose parent is also a candidate (e.g. "Show/Extras") is folded into the parent
		if parent, ok := byPath[filepath.Dir(k)]; ok && parent != c {
			parent.Files += c.Files
			continue
		}
		out = append(out, *c)
	}
	ig := s.scanIgnores(u) // hidden, removed or turned down before
	return slices.DeleteFunc(out, func(c scanCandidate) bool { return ig.path(c.Path) })
}

// isMediaRoot says whether dir is one of the media folders itself.
func isMediaRoot(roots []string, dir string) bool {
	for _, r := range roots {
		if strings.EqualFold(filepath.Clean(r), filepath.Clean(dir)) {
			return true
		}
	}
	return false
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
	forgetMediaLists()
	core.Logf("Scanning the media folders (%s)…", firstNonEmptyStr(r.FormValue("type"), "every library"))
	u := s.currentUser(r)
	if len(s.mediaRoots()) == 0 {
		redirectMsg(w, r, "/local", "", "No media folders are set up yet (Data Providers → Media folders).")
		return
	}
	want := core.MediaType(r.FormValue("type"))
	if !want.Valid() {
		want = ""
	}
	// big folders and slow drives take a while: the scan is a job, and only
	// one that isn't done in a moment shows its progress page
	j := s.Jobs.Start(u.ID, "Look for new files", func(_ context.Context, j *core.Job) error {
		j.SetCurrent("Looking through your media folders")
		res := s.findLocal(u, want, j.SetCurrent)
		j.Logf("Looked through %v files and folders in %v.", res["Scanned"], res["Took"])
		j.Finish(res, "/local/scan/"+j.ID)
		return nil
	})
	if jobSoon(r.Context(), j, 2*time.Second) {
		s.showLocalScan(w, r, j)
		return
	}
	redirect(w, r, "/jobs/"+j.ID)
}

// localScanResult shows what a finished scan found (GET /local/scan/{id}).
func (s *Server) localScanResult(w http.ResponseWriter, r *http.Request) {
	j := s.Jobs.Get(s.currentUser(r).ID, r.PathValue("id"))
	if j == nil {
		redirectMsg(w, r, "/local", "", "That scan is no longer kept. Scan again to see what's new.")
		return
	}
	s.showLocalScan(w, r, j)
}

func (s *Server) showLocalScan(w http.ResponseWriter, r *http.Request, j *core.Job) {
	res, ok := j.Found().(map[string]any)
	if !ok {
		redirect(w, r, "/jobs/"+j.ID)
		return
	}
	s.render(w, "localscan", s.page(r, "Scan local files", "local", res))
}

// findLocal looks through the media folders for what isn't linked to an entry
// yet, and pairs it with the entries it fits.
func (s *Server) findLocal(u *core.User, want core.MediaType, say func(string)) map[string]any {
	started := time.Now()
	cands := s.scanMediaFolders(u, 60*time.Second)
	if want != "" { // only what fits the chosen library
		kept := cands[:0]
		for _, c := range cands {
			if fitsLibrary(c, want) {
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
				cands[i].Title, cands[i].Artist = a.Album, firstNonEmptyStr(a.Artist, cands[i].Artist)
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
	// what's already added (linked to an entry) isn't offered again
	linked := map[string]bool{}
	if allLinked, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true, Limit: 100000}); err == nil {
		for _, e := range allLinked {
			linked[strings.ToLower(filepath.Clean(e.LocalPath))] = true
		}
	}
	for _, l := range s.Store.EntryLinks(u.ID, 0) { // and what was linked to one later
		if l.Path != "" {
			linked[strings.ToLower(filepath.Clean(l.Path))] = true
		}
	}
	// a folder inside a linked folder is part of that entry's files too
	// ("Season 1/Dubbed" under a linked show), except under a media root
	roots := map[string]bool{}
	for _, r := range s.mediaRoots() {
		roots[strings.ToLower(filepath.Clean(r))] = true
	}
	isLinked := func(p string) bool {
		p = strings.ToLower(filepath.Clean(p))
		for {
			if linked[p] && !roots[p] {
				return true
			}
			up := filepath.Dir(p)
			if up == p {
				return false
			}
			p = up
		}
	}
	kept := cands[:0]
	for _, c := range cands {
		if !isLinked(c.Path) {
			kept = append(kept, c)
		}
	}
	cands = kept
	say("Matching what was found with your library")
	matches, unmatched := matchCandidates(cands, entries)
	if len(unmatched) > 3000 {
		unmatched = unmatched[:3000]
	}
	all := entries
	if want != "" {
		all, _, _ = s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Limit: 100000, Sort: "title"})
	}
	if len(unmatched) > 0 {
		suggestLibraries(unmatched, all, want)
	}
	// every entry, for "Link to": a folder can go to any of them
	return map[string]any{"Matches": matches, "Unmatched": unmatched, "Scanned": len(cands), "Took": time.Since(started).Round(100 * time.Millisecond).String(),
		"Want": want, "Entries": all}
}

// reLinkTo is the entry picked in a "Link to" box: "Title (2018) #123".
var reLinkTo = regexp.MustCompile(`#(\d+)\s*$`)

// linkToID reads a "Link to" box: the entry's id, or 0 for a new entry.
func linkToID(v string) int64 {
	if m := reLinkTo.FindStringSubmatch(strings.TrimSpace(v)); m != nil {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		return id
	}
	return 0
}

// linkFolder links a folder (or file) to an entry. An entry has one place
// for its files, so when it's already linked elsewhere it moves up to the
// folder that holds both — "Season 1" and "Season 1 (Dubbed)" side by side —
// when that folder is close by and isn't a whole media folder; otherwise
// the new one becomes a second folder of the entry (see core/linked_files.go).
func (s *Server) linkFolder(u *core.User, e *core.Entry, p string) (string, error) {
	p = filepath.Clean(p)
	old := filepath.Clean(e.LocalPath)
	inside := func(child, parent string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	to := p
	switch {
	case e.LocalPath == "" || strings.EqualFold(old, p):
	case inside(p, old):
		return "already part of the files linked to " + e.Media.Title, nil
	case inside(old, p):
		// the new folder holds the old one
	default:
		c := old
		for !inside(p, c) {
			n := filepath.Dir(c)
			if n == c {
				c = ""
				break
			}
			c = n
		}
		depth := func(x string) int {
			rel, _ := filepath.Rel(c, x)
			return len(strings.Split(rel, string(filepath.Separator)))
		}
		isRoot := false
		for _, r := range s.mediaRoots() {
			if strings.EqualFold(filepath.Clean(r), c) {
				isRoot = true
			}
		}
		if c == "" || isRoot || filepath.Dir(c) == c || depth(p) > 3 || depth(old) > 3 || !s.pathAllowed(u, c) {
			// nowhere near each other, or only the media folder holds both: a second folder of the title
			if err := s.Store.AddEntryLink(u.ID, e.ID, p); err != nil {
				return "", err
			}
			forgetMediaLists()
			go s.queueEntryIntros(u, e, false)
			return "", nil
		}
		to = c
	}
	e.LocalPath = to
	if err := s.Store.UpdateEntry(e); err != nil {
		return "", err
	}
	s.ensureDigitalCopy(u, e)
	go s.queueEntryIntros(u, e, false)
	if to != p {
		return fmt.Sprintf("%s is now linked to %s, which holds both folders", e.Media.Title, to), nil
	}
	return "", nil
}

// localLink applies the approved matches (POST /local/link). A row's "Link
// to" box can send its folder to another entry, or to a new one.
func (s *Server) localLink(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm() // errors surface as missing form values below
	n := 0
	var errs, notes []string
	byType := map[core.MediaType][]string{}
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
		if to, has := r.Form["to:"+p]; has && len(to) > 0 {
			if pick := linkToID(to[0]); pick > 0 {
				id = pick
			} else if strings.TrimSpace(to[0]) == "" || strings.EqualFold(strings.TrimSpace(to[0]), "new") || strings.HasPrefix(to[0], "+") {
				// a new entry, in the matched entry's library
				if e, err := s.Store.GetEntry(u.ID, id); err == nil {
					byType[e.Media.Type] = append(byType[e.Media.Type], p)
				}
				continue
			}
		}
		e, err := s.Store.GetEntry(u.ID, id)
		if err != nil {
			continue
		}
		note, err := s.linkFolder(u, e, p)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if note != "" {
			notes = append(notes, note)
		}
		n++
	}
	msg := fmt.Sprintf("Linked %d %s to their files", n, plural(n, "entry", "entries"))
	if len(notes) > 0 {
		msg += ". " + strings.Join(notes, ". ")
	}
	if len(byType) > 0 {
		job := s.addLocalJob(u, byType, true, false)
		if n == 0 {
			msg = ""
		}
		redirectMsg(w, r, "/jobs/"+job.ID, msg, strings.Join(errs, "; "))
		return
	}
	redirectMsg(w, r, "/local", msg, strings.Join(errs, "; "))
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
	again := "/library/" + url.PathEscape(r.PathValue("type")) + "/random?" + r.URL.RawQuery
	redirect(w, r, fmt.Sprintf("/entry/%d?picked=%s", e.ID, url.QueryEscape(again)))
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
			if c.RootType != "" && e.Media.Type != c.RootType {
				continue // its folder is set to another library
			}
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
		case c.RootType != "":
			c.AddType = c.RootType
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

// libraryArt: GET /library/{type}/art.json — up to 16 random pictures
// (backgrounds, else covers) of the user's titles in a library, for the moving
// art behind the open library's sidebar button. Hidden and (unless shown)
// adult titles are left out.
func (s *Server) libraryArt(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.PathValue("type"))
	if !t.Valid() {
		writeJSON(w, 200, []string{})
		return
	}
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Limit: 2000, NoHidden: true, NoAdult: !u.Settings.ShowAdult})
	rand.Shuffle(len(entries), func(i, j int) { entries[i], entries[j] = entries[j], entries[i] }) // #nosec G404 -- decoration
	out := []string{}
	for _, e := range entries {
		if e.Visibility == "blur" {
			continue
		}
		p := e.Backdrop()
		if p == "" {
			p = e.Cover()
		}
		if p != "" {
			out = append(out, cacheImageURL(p))
		}
		if len(out) >= 16 {
			break
		}
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	writeJSON(w, 200, out)
}
