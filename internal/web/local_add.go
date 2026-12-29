package web

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
	"gotracker/internal/providers/local"
)

// albumInfo reads a music folder's tags: the album, artist, year, genre and
// cover most of its tracks agree on, plus the tracks themselves.
type albumInfo struct {
	Album, Artist, Genre string
	Year, Tracks         int
	Cover                []byte
	CoverMIME            string
	CoverFile            string // folder.jpg / cover.jpg next to the tracks
	Files                []string
}

func readAlbum(dir string, allowed func(string) bool) albumInfo {
	var a albumInfo

	cleanDir, err := filepath.Abs(filepath.Clean(dir))
	if err != nil || cleanDir == "" || !filepath.IsAbs(cleanDir) {
		return a
	}
	if allowed == nil || !allowed(cleanDir) {
		return a
	}

	if fi, err := os.Stat(cleanDir); err == nil && !fi.IsDir() {
		// a single song: its own tags; the "album" is the song's title unless
		// it's tagged with one
		a.Files, a.Tracks = []string{cleanDir}, 1
		if t, err := imports.ReadAudioTags(cleanDir); err == nil && t != nil {
			a.Album = firstNonEmptyStr(t.Album, t.Title, strings.TrimSuffix(filepath.Base(cleanDir), filepath.Ext(cleanDir)))
			a.Artist, a.Genre, a.Year = firstNonEmptyStr(t.Artist, t.AlbumArtist), t.Genre, t.Year
			a.Cover, a.CoverMIME = t.Cover, t.CoverMIME
		}
		return a
	}
	entries, err := os.ReadDir(cleanDir)
	if err != nil {
		return a
	}
	// "CD 1", "Disc 2": their songs belong to this album
	for _, de := range append([]os.DirEntry(nil), entries...) {
		if de.IsDir() && reDiscDir.MatchString(de.Name()) {
			if sub, err := os.ReadDir(filepath.Join(cleanDir, de.Name())); err == nil {
				for _, f := range sub {
					if !f.IsDir() {
						entries = append(entries, discEntry{f, de.Name()})
					}
				}
			}
		}
	}
	albums, artists, genres := map[string]int{}, map[string]int{}, map[string]int{}
	years := map[int]int{}
	read := 0
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		p := filepath.Join(cleanDir, de.Name())
		if dd, ok := de.(discEntry); ok {
			p = filepath.Join(cleanDir, dd.disc, de.Name())
		}
		name := strings.ToLower(de.Name())
		switch {
		case mediaKinds[filepath.Ext(name)] == "audio":
			a.Files = append(a.Files, p)
			a.Tracks++
			if read >= 40 { // enough to agree on the album
				continue
			}
			read++
			t, err := imports.ReadAudioTags(p)
			if err != nil || t == nil {
				continue
			}
			if t.Album != "" {
				albums[t.Album]++
			}
			if ar := firstNonEmptyStr(t.AlbumArtist, t.Artist); ar != "" {
				artists[ar]++
			}
			if t.Genre != "" {
				genres[t.Genre]++
			}
			if t.Year > 0 {
				years[t.Year]++
			}
			if a.Cover == nil && len(t.Cover) > 0 {
				a.Cover, a.CoverMIME = t.Cover, t.CoverMIME
			}
		case a.CoverFile == "" && (name == "cover.jpg" || name == "folder.jpg" || name == "front.jpg" || name == "cover.png" || name == "folder.png" || name == "albumart.jpg"):
			a.CoverFile = p
		}
	}
	top := func(m map[string]int) string {
		best, n := "", 0
		for k, v := range m {
			if v > n || v == n && k < best {
				best, n = k, v
			}
		}
		return best
	}
	a.Album, a.Artist, a.Genre = top(albums), top(artists), top(genres)
	n := 0
	for y, c := range years {
		if c > n {
			a.Year, n = y, c
		}
	}
	sort.Strings(a.Files)
	return a
}

// localAdd adds the folders and files the user ticked on the scan page to one
// library (POST /local/add), optionally looking each up online and, for
// music, writing what was found into the files' tags.
func (s *Server) localAdd(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	t := core.MediaType(r.FormValue("type"))
	if !t.Valid() {
		redirectMsg(w, r, "/local", "", "Choose which library to add them to")
		return
	}
	var paths []string
	byType := map[core.MediaType][]string{}
	linked := 0
	var notes, errs []string
	for _, p := range r.Form["add"] {
		// a full path inside a media folder the admin allowed; no ".." anywhere
		absP, err := filepath.Abs(filepath.Clean(p))
		if err != nil || !filepath.IsAbs(absP) || strings.Contains(absP, "..") || !s.pathAllowed(u, absP) {
			continue
		}
		// "Link to" an entry you already have instead of adding a new one
		if id := linkToID(r.FormValue("to:" + p)); id > 0 {
			e, err := s.Store.GetEntry(u.ID, id)
			if err != nil {
				errs = append(errs, "No entry #"+strconv.FormatInt(id, 10))
				continue
			}
			note, err := s.linkFolder(u, e, absP)
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			if note != "" {
				notes = append(notes, note)
			}
			linked++
			continue
		}
		paths = append(paths, absP)
		pt := core.MediaType(r.FormValue("type:" + p))
		if !pt.Valid() {
			pt = t
		}
		byType[pt] = append(byType[pt], absP)
	}
	msg := ""
	if linked > 0 {
		msg = fmt.Sprintf("Linked %d %s to entries you have", linked, plural(linked, "folder", "folders"))
		if len(notes) > 0 {
			msg += ". " + strings.Join(notes, ". ")
		}
	}
	if len(paths) == 0 {
		if linked == 0 && len(errs) == 0 {
			errs = append(errs, "Tick at least one item to add")
		}
		redirectMsg(w, r, "/local", msg, strings.Join(errs, "; "))
		return
	}
	job := s.addLocalJob(u, byType, r.FormValue("fetch") == "on", r.FormValue("write_tags") == "on")
	redirectMsg(w, r, "/jobs/"+job.ID, msg, strings.Join(errs, "; "))
}

// addLocalJob adds folders / files to the libraries given, as a job.
func (s *Server) addLocalJob(u *core.User, byType map[core.MediaType][]string, fetch, wantTags bool) *core.Job {
	name := "Add from media folders"
	if len(byType) == 1 {
		for k := range byType {
			name = "Add from media folders: " + k.Info().Name
		}
	}
	return s.Jobs.Start(u.ID, name, func(ctx context.Context, j *core.Job) error {
		meta.ResetDown()
		before := s.scannedNow(u)
		for _, ti := range core.AllTypes() {
			ps := byType[ti.Key]
			if len(ps) == 0 {
				continue
			}
			sum := s.addLocalItems(ctx, u, ti.Key, ps, fetch, wantTags && ti.Key == core.Music, j)
			s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "import", Source: "local", Detail: "Media folders (" + ti.Name + "): " + sum.String()})
		}
		if n := s.digitalCopyPass(u); n > 0 {
			j.Logf("Added a Digital copy to %d entries whose local files are complete", n)
		}
		s.scannedNext(u, j, before)
		return nil
	})
}

// addLocalItems adds folders / files from the media folders to one library.
func (s *Server) addLocalItems(ctx context.Context, u *core.User, t core.MediaType, paths []string, fetch, writeTags bool, j *core.Job) imports.Summary {
	opt := imports.Options{UserID: u.ID, Mode: "merge", FetchMeta: fetch, ImagesDir: s.Store.ImagesDir(),
		OnAdded: func(it imports.Item, e *core.Entry) {
			s.noteScanned(u, core.ScanPathKey(it.LocalPath), it.LocalPath, e)
		}}
	var items []imports.Item
	var tmpCovers []string
	fresh := false // the local sources were read again for this run
	defer func() {
		for _, f := range tmpCovers {
			_ = os.Remove(f)
		}
	}()
	for i, p := range paths {
		if ctx.Err() != nil {
			return imports.Summary{}
		}
		absP, err := filepath.Abs(filepath.Clean(p))
		if err != nil || strings.Contains(absP, "..") {
			j.Logf("skipped %s: path not allowed", p)
			continue
		}
		resolvedP := absP
		if rp, err := filepath.EvalSymlinks(absP); err == nil {
			resolvedP = rp
		}
		if strings.Contains(resolvedP, "..") || !s.pathAllowed(u, resolvedP) {
			j.Logf("skipped %s: path not allowed", p)
			continue
		}
		j.SetCurrent(fmt.Sprintf("Reading %d of %d: %s", i+1, len(paths), filepath.Base(resolvedP)))
		st, err := os.Stat(resolvedP) // #nosec G703 -- validated with pathAllowed immediately before use
		if err != nil {
			j.Logf("skipped %s: %v", resolvedP, err)
			continue
		}
		title, year := guessTitle(filepath.Base(resolvedP), !st.IsDir())
		it := imports.Item{Type: t, Title: title, Year: year, LocalPath: resolvedP, Owned: true, OwnedFormat: "Digital", Status: core.Planned}
		var album albumInfo
		if t == core.Music && st.IsDir() {
			album = readAlbum(resolvedP, func(p string) bool { return s.pathAllowed(u, p) })
			if album.Album != "" {
				it.Title = album.Album
			}
			if album.Year > 0 {
				it.Year = album.Year
			}
			if album.Artist != "" {
				it.Creators = []string{album.Artist}
			}
			if album.Genre != "" {
				it.Genres = []string{album.Genre}
			}
			it.Total = album.Tracks
			it.CoverFile = album.CoverFile
			if it.CoverFile == "" && len(album.Cover) > 0 {
				if f, err := os.CreateTemp("", "gotracker-cover-*"+coverExt(album.CoverMIME)); err == nil {
					_, _ = f.Write(album.Cover)
					_ = f.Close()
					it.CoverFile = f.Name()
					tmpCovers = append(tmpCovers, f.Name())
				}
			}
			j.Logf("%s — %s (%d tracks%s)", firstNonEmptyStr(album.Artist, "unknown artist"), it.Title, album.Tracks, map[bool]string{true: ", cover in the files", false: ""}[len(album.Cover) > 0])
		}
		if s.localOnlyPath(resolvedP) {
			// this folder takes its details from this computer only
			it.LocalOnly = true
			if !fresh {
				local.Forget()
				fresh = true
			}
			s.fillFromComputer(ctx, &it, j)
		} else if fetch {
			if m := s.lookupLocal(ctx, it); m != nil {
				for _, id := range m.IDs {
					it.AddID(id.Provider, id.ID, id.URL)
				}
				j.Logf("  matched online: %s", m.Title)
				if writeTags && len(album.Files) > 0 {
					s.fillTags(ctx, album, m, j)
				}
			} else {
				j.Logf("  no online match for %q", it.Title)
			}
		}
		items = append(items, it)
	}
	return imports.Apply(ctx, s.Store, s.Reg, items, opt, j)
}

// fillFromComputer gives a scanned item the details its own files have (.nfo,
// ComicInfo, EPUB) or the ones Calibre, Playnite or a game launcher keeps.
func (s *Server) fillFromComputer(ctx context.Context, it *imports.Item, j *core.Job) {
	m := local.AtPath(ctx, it.LocalPath, it.Type, func(key string) bool {
		p := s.Reg.Get(key)
		return p != nil && s.Reg.Enabled(ctx, p)
	})
	if m == nil {
		j.Logf("  no details on this computer for %q: added by its name", it.Title)
		return
	}
	takeLocalPath(m)
	s.keepLocalCover(ctx, m)
	if m.CoverLocal != "" && it.CoverFile == "" {
		it.CoverFile = filepath.Join(s.Store.ImagesDir(), filepath.FromSlash(m.CoverLocal))
	}
	it.Media, it.Title = m, m.Title
	if m.Year > 0 {
		it.Year = m.Year
	}
	j.Logf("  details from this computer: %s", m.Title)
}

func coverExt(mime string) string {
	if strings.Contains(mime, "png") {
		return ".png"
	}
	return ".jpg"
}

// lookupLocal finds the best online match for a scanned item (same artist
// for music), and fetches its full record.
func (s *Server) lookupLocal(ctx context.Context, it imports.Item) *core.Media {
	results := s.Reg.BestMatch(ctx, it.Title, it.Year, it.Type, false)
	artist := ""
	if len(it.Creators) > 0 {
		artist = core.NormTitle(it.Creators[0])
	}
	for i, res := range results {
		if i >= 8 {
			break
		}
		if artist != "" && res.Creator != "" && !strings.Contains(core.NormTitle(res.Creator), artist) && !strings.Contains(artist, core.NormTitle(res.Creator)) {
			continue
		}
		m, err := s.Reg.Fetch(ctx, res.Provider, res.ID, it.Type)
		if err == nil && m != nil {
			return m
		}
	}
	return nil
}

// fillTags writes the album, artist, year, genre and cover found online into
// tracks that don't have them yet (MP3 and FLAC). Existing tags are kept.
func (s *Server) fillTags(ctx context.Context, a albumInfo, m *core.Media, j *core.Job) {
	var cover []byte
	mime := ""
	if a.Cover == nil && m.CoverURL != "" {
		if b, err := meta.Do(ctx, "GET", m.CoverURL, nil, map[string]string{"Accept": "image/*"}); err == nil && len(b) < 8<<20 {
			cover, mime = b, "image/jpeg"
			if len(b) > 4 && b[0] == 0x89 && b[1] == 'P' {
				mime = "image/png"
			}
		}
	}
	artist := ""
	for _, c := range m.Creators {
		artist = c.Name
		break
	}
	genre := ""
	if len(m.Genres) > 0 {
		genre = m.Genres[0]
	}
	n := 0
	for _, f := range a.Files {
		if !imports.CanWriteTags(f) {
			continue
		}
		cur, err := imports.ReadAudioTags(f)
		if err != nil {
			continue
		}
		var want imports.AudioTags
		changed := false
		if cur.Album == "" && m.Title != "" {
			want.Album, changed = m.Title, true
		}
		if cur.Artist == "" && cur.AlbumArtist == "" && artist != "" {
			want.Artist, want.AlbumArtist, changed = artist, artist, true
		}
		if cur.Year == 0 && m.Year > 0 {
			want.Year, changed = m.Year, true
		}
		if cur.Genre == "" && genre != "" {
			want.Genre, changed = genre, true
		}
		if cur.Cover == nil && cover != nil {
			want.Cover, want.CoverMIME, changed = cover, mime, true
		}
		if !changed {
			continue
		}
		if err := imports.WriteAudioTags(f, want); err != nil {
			j.Logf("  could not write tags to %s: %v", filepath.Base(f), err)
			continue
		}
		n++
	}
	if n > 0 {
		j.Logf("  wrote missing tags into %d file(s)", n)
	}
}

// entryDuplicate makes a second, independent copy of an entry (POST
// /entry/{id}/duplicate): the same details and your tracking data, on its own
// media record, e.g. to track another edition or a separate rewatch. The copy
// is not linked to the online sources (one title can only be linked once).
func (s *Server) entryDuplicate(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	m, err := s.Store.GetMedia(e.MediaID)
	if err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "", err.Error())
		return
	}
	cp := *m
	cp.ID, cp.IDs, cp.Manual = 0, nil, true
	cp.Title = strings.TrimSpace(r.FormValue("title"))
	if cp.Title == "" {
		cp.Title = m.Title + " (copy)"
	}
	cp.Extra = map[string]string{}
	for k, v := range m.Extra {
		cp.Extra[k] = v
	}
	if err := s.Store.SaveMedia(&cp); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "", err.Error())
		return
	}
	ne := *e
	ne.ID, ne.MediaID, ne.Media = 0, cp.ID, &cp
	if r.FormValue("tracking") != "on" { // a fresh entry, not your progress
		ne.Status, ne.Progress, ne.Score, ne.StartDate, ne.EndDate, ne.Repeats, ne.Review = core.Planned, 0, nil, "", "", 0, ""
	}
	if err := s.Store.SaveEntry(&ne); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "", err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "add", Source: "web", EntryID: ne.ID, MediaID: cp.ID, Title: cp.Title, MediaType: cp.Type, Detail: "duplicate of " + m.Title})
	redirectMsg(w, r, fmt.Sprintf("/entry/%d", ne.ID), "Duplicated — this is the copy", "")
}

// entryListsJSON lists the user's lists and whether this entry is in each
// (GET /entry/{id}/lists.json, for the card's "add to list" menu). With
// POST ?list=ID&in=1|0 it adds or removes the entry.
func (s *Server) entryListsJSON(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodPost {
		id, _ := strconv.ParseInt(r.FormValue("list"), 10, 64)
		if name := strings.TrimSpace(r.FormValue("new_list")); name != "" {
			l := &core.List{UserID: u.ID, Name: name}
			if err := s.Store.SaveList(l); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			id = l.ID
		}
		if err := s.Store.SetListMembership(u.ID, id, e.ID, r.FormValue("in") != "0"); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	in := s.Store.EntryListIDs(e.ID)
	type row struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		In   bool   `json:"in"`
	}
	out := []row{}
	for _, l := range s.Store.Lists(u.ID) {
		out = append(out, row{l.ID, l.Name, in[l.ID]})
	}
	writeJSON(w, 200, map[string]any{"lists": out, "favorite": e.Favorite})
}

// autoAddMedia looks through the media folders for one library: folders that
// match an entry without files are linked, new ones are added (and looked up
// online). Used by the automatic scans.
func (s *Server) autoAddMedia(ctx context.Context, u *core.User, t core.MediaType, j *core.Job, only map[string]bool) {
	var cands []scanCandidate
	for _, c := range s.scanMediaFolders(u, 2*time.Minute) {
		if only != nil && !only[c.Path] {
			continue // not in the chosen media folders, or meant for another library
		}
		if only != nil || fitsLibrary(c, t) {
			cands = append(cands, c)
		}
	}
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Limit: 100000, Sort: "title"})
	known := map[string]bool{} // in any library: a folder can be linked to an entry of another one
	placed, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true, Limit: 100000})
	for _, e := range placed {
		known[e.LocalPath] = true
	}
	links := s.linkedPaths(u)
	var fresh []scanCandidate
	for _, c := range cands {
		if !known[c.Path] && !links.path(c.Path) {
			fresh = append(fresh, c)
		}
	}
	matches, unmatched := matchCandidates(fresh, entries)
	linked := 0
	for _, m := range matches {
		if m.Confidence != "exact" || !s.pathAllowed(u, m.C.Path) {
			continue
		}
		m.E.LocalPath = m.C.Path
		if s.Store.UpdateEntry(m.E) == nil {
			linked++
			s.queueEntryIntros(u, m.E, false)
		}
	}
	var paths []string
	for _, c := range unmatched {
		if s.pathAllowed(u, c.Path) {
			paths = append(paths, c.Path)
		}
	}
	j.Logf("%s: %d in the media folders, %d linked to entries, %d new", t.Info().Name, len(cands), linked, len(paths))
	if len(paths) > 0 {
		sum := s.addLocalItems(ctx, u, t, paths, true, false, j)
		s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "import", Source: "local", Detail: "Automatic scan (" + t.Info().Name + "): " + sum.String()})
	}
}

// discEntry is a file inside an album's "CD 1" / "Disc 2" folder.
type discEntry struct {
	os.DirEntry
	disc string
}
