package web

import (
	"archive/zip"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// The book reader's memory: where each book was left (shared by every browser
// and by e-readers, see koreader.go), bookmarks, highlights and notes, and the
// title's own progress following along.

const (
	maxLoc      = 500  // a place in a book ("/body/DocFragment[3]/body/p[12]/text().40")
	maxPassage  = 4000 // a highlighted passage
	maxBookNote = 8000
	readTo      = 0.98 // this far is the end: what follows is notes and adverts
)

var reLoc = regexp.MustCompile(`^(?:\d{1,6}|/body/DocFragment\[\d{1,5}\][A-Za-z0-9_:.\-\[\]()/]*)$`)

// goodLoc reports a place in a book as KOReader writes it, or a page number.
func goodLoc(s string) bool { return len(s) <= maxLoc && reLoc.MatchString(s) }

// readExts: files that are books or comics, also the ones only an e-reader opens.
func readable(f MediaFile) bool {
	if readerKind(f.Kind) {
		return true
	}
	switch strings.ToLower(filepath.Ext(f.Name)) {
	case ".mobi", ".azw3", ".fb2", ".djvu", ".cbr", ".cb7":
		return true
	}
	return false
}

// readerFile is the book a request is about, with its fingerprint.
func (s *Server) readerFile(w http.ResponseWriter, r *http.Request) (*core.User, *core.Entry, MediaFile, string, bool) {
	u, e, files, ok := s.entryFiles(w, r)
	if !ok {
		return nil, nil, MediaFile{}, "", false
	}
	f, ok := fileAt(files, r)
	if !ok || !readable(f) {
		http.NotFound(w, r)
		return nil, nil, MediaFile{}, "", false
	}
	p, ok := localFile(f.Path)
	if !ok {
		http.NotFound(w, r)
		return nil, nil, MediaFile{}, "", false
	}
	doc, err := s.Store.BookDoc(p)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "the file can't be read"})
		return nil, nil, MediaFile{}, "", false
	}
	return u, e, f, doc, true
}

// bookState: GET /media/{id}/{n}/book — where it was left, and its marks.
func (s *Server) bookState(w http.ResponseWriter, r *http.Request) {
	u, e, _, doc, ok := s.readerFile(w, r)
	if !ok {
		return
	}
	out := map[string]any{"marks": s.Store.BookMarks(u.ID, e.ID, doc)}
	if p, ok := s.Store.BookPosFor(u.ID, doc); ok {
		out["pos"] = p
		out["ago"] = agoText(time.Unix(p.Updated, 0).UTC().Format(time.RFC3339))
	}
	writeJSON(w, http.StatusOK, out)
}

// bookPosSave: POST /media/{id}/{n}/book — pct (0 to 1), loc and device (this browser's id).
func (s *Server) bookPosSave(w http.ResponseWriter, r *http.Request) {
	u, e, f, doc, ok := s.readerFile(w, r)
	if !ok {
		return
	}
	pct, err := strconv.ParseFloat(r.FormValue("pct"), 64)
	loc := r.FormValue("loc")
	if err != nil || !(pct >= 0 && pct <= 1) || (loc != "" && !goodLoc(loc)) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad position"})
		return
	}
	p := core.BookPos{Doc: doc, EntryID: e.ID, Pct: pct, Loc: loc, Device: deviceName(r.UserAgent(), false), DeviceID: cut(r.FormValue("device"), 64)}
	if err := s.Store.SaveBookPos(u.ID, p); err != nil {
		s.fail(w, r, err)
		return
	}
	s.readingMoved(u.ID, e.ID, f.Path, pct)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func cut(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// fail tells an admin what went wrong and everyone else only that it did.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	msg := "That didn't work. Try again"
	if u := s.currentUser(r); u != nil && u.IsAdmin {
		msg = err.Error()
	}
	log.Printf("%s: %v", core.LogSafe(r.URL.Path), err) // #nosec G706 -- LogSafe strips control characters
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": msg})
}

var markColours = []string{"", "yellow", "green", "blue", "pink"}

// bookMarkAdd: POST /media/{id}/{n}/book/marks — chapter, loc, end, body, note, colour.
func (s *Server) bookMarkAdd(w http.ResponseWriter, r *http.Request) {
	u, e, _, doc, ok := s.readerFile(w, r)
	if !ok {
		return
	}
	m := core.BookMark{EntryID: e.ID, Doc: doc, Chapter: clamp(formInt(r, "chapter"), 0, 100000), Loc: r.FormValue("loc"), LocEnd: r.FormValue("end"),
		Body: cut(r.FormValue("body"), maxPassage), Note: cut(r.FormValue("note"), maxBookNote), Colour: r.FormValue("colour")}
	if !goodLoc(m.Loc) || (m.LocEnd != "" && !goodLoc(m.LocEnd)) || !slices.Contains(markColours, m.Colour) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad mark"})
		return
	}
	id, err := s.Store.AddBookMark(u.ID, m)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	m.ID, m.Created = id, core.Now()
	writeJSON(w, http.StatusOK, m)
}

// bookMarkEdit: POST /book/marks/{mid} — note and colour, or delete=1.
func (s *Server) bookMarkEdit(w http.ResponseWriter, r *http.Request) {
	u, id := s.currentUser(r), pathID(r, "mid")
	var err error
	if r.FormValue("delete") == "1" {
		err = s.Store.DeleteBookMark(u.ID, id)
	} else if c := r.FormValue("colour"); slices.Contains(markColours, c) {
		err = s.Store.EditBookMark(u.ID, id, cut(r.FormValue("note"), maxBookNote), c)
	}
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "that mark isn't there any more"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// bookSearch: GET /media/{id}/{n}/search?q= — where the words are in the book.
func (s *Server) bookSearch(w http.ResponseWriter, r *http.Request) {
	_, _, files, ok := s.entryFiles(w, r)
	if !ok {
		return
	}
	f, ok := fileAt(files, r)
	p, ok2 := localFile(f.Path)
	if !ok || !ok2 || f.Kind != "epub" {
		http.NotFound(w, r)
		return
	}
	chs, err := epubChapters(p)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	z, err := zip.OpenReader(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer z.Close()
	hits, more := searchBook(&z.Reader, chs, cut(r.URL.Query().Get("q"), 200))
	if hits == nil {
		hits = []bookHit{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits, "more": more})
}

// ---------- the title's progress follows the reading ----------

// ReadingDelay is how long reading has to rest before the title's own progress
// moves, so a chapter read isn't fifty lines of history. 0: at once (tests).
var ReadingDelay = 90 * time.Second

var readingTimers struct {
	sync.Mutex
	m map[int64]*time.Timer
}

// readingMoved notes how far a file has been read.
func (s *Server) readingMoved(userID, entryID int64, file string, pct float64) {
	move := func() { s.followReading(userID, entryID, file, pct) }
	readingTimers.Lock()
	defer readingTimers.Unlock()
	if t := readingTimers.m[entryID]; t != nil {
		t.Stop()
		delete(readingTimers.m, entryID)
	}
	if ReadingDelay == 0 || pct >= readTo {
		move()
		return
	}
	if readingTimers.m == nil {
		readingTimers.m = map[int64]*time.Timer{}
	}
	readingTimers.m[entryID] = time.AfterFunc(ReadingDelay, move)
}

func (s *Server) followReading(userID, entryID int64, file string, pct float64) {
	u, err := s.Store.GetUser(userID)
	if err != nil || u.Settings.NoReadProgress {
		return
	}
	e, err := s.Store.GetEntry(userID, entryID)
	if err != nil || e.Media == nil {
		return
	}
	files, err := s.entryFileList(e)
	if err != nil {
		return
	}
	if !readingProgress(e, files, file, pct) {
		return
	}
	if err := s.Store.UpdateEntry(e); err != nil {
		log.Printf("reading progress: %v", err)
		return
	}
	s.bumpRev(userID)
	s.afterUpdate(u, e)
}

// readingProgress works out what having read pct of a file means for a title,
// and reports a change. Progress only moves forward, and only where the file
// says what it holds: a whole book, or one numbered chapter or issue.
func readingProgress(e *core.Entry, files []MediaFile, file string, pct float64) bool {
	was, wasStatus := e.Progress, e.Status
	if e.Status == core.Completed || e.Status == core.Dropped {
		return false
	}
	if e.Status == core.Planned || e.Status == core.Paused {
		if pct < 0.005 { // only opened
			return false
		}
		e.Status, e.CustomStatus = core.Current, ""
	}
	var cur MediaFile
	works := map[string]bool{} // the same book as EPUB and PDF is one
	for _, f := range files {
		if f.Path == file {
			cur = f
		}
		if readable(f) {
			works[strings.ToLower(strings.TrimSuffix(f.Name, filepath.Ext(f.Name)))] = true
		}
	}
	base := e.Media.Type.Info().Like
	if base == "" {
		base = e.Media.Type
	}
	total := e.Media.TotalUnits
	switch whole := len(works) == 1 && cur.Name != ""; {
	case (base == core.Book || base == core.Fanfic) && whole:
		n := int(pct * float64(total))
		if pct >= readTo {
			n = total
			if total == 0 {
				e.Status = core.Completed
			}
		}
		e.Progress = max(e.Progress, n)
	case base != core.Book && cur.Episode > 0 && pct >= readTo:
		e.Progress = max(e.Progress, cur.Episode)
	}
	return e.Progress != was || e.Status != wasStatus
}
