package web

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// KOReader's progress sync ("Custom sync server"), so a book opened on an
// e-reader and in the browser is at the same place, and the library follows.
// The protocol is KOReader's own: a user name and the MD5 of a key in two
// headers, and a book named by its fingerprint (core.PartialMD5).

func readerError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"code": code, "message": msg})
}

// readerUser checks who an e-reader signs in as. Wrong tries count like wrong
// passwords.
func (s *Server) readerUser(r *http.Request, name, md5key string) (*core.User, int, string) {
	key := clientIP(r) + "|reader:" + strings.ToLower(name)
	if s.tooManyFails(key) {
		return nil, http.StatusTooManyRequests, "Too many failed attempts. Wait 15 minutes"
	}
	u, err := s.Store.ReaderUser(name, md5key)
	if err != nil {
		s.recordFail(key)
		return nil, http.StatusUnauthorized, "Wrong user name or key. Make a key in GoTracker: Settings, Books & e-readers"
	}
	if !u.Can(core.FeatApps) {
		return nil, http.StatusForbidden, offText(core.FeatApps)
	}
	return u, 0, ""
}

// koreader wraps a route KOReader calls.
func (s *Server) koreader(next func(http.ResponseWriter, *http.Request, *core.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.Header.Get("X-Auth-User")
		if name == "" {
			readerError(w, http.StatusUnauthorized, "Sign in first")
			return
		}
		u, code, msg := s.readerUser(r, name, r.Header.Get("X-Auth-Key"))
		if u == nil {
			readerError(w, code, msg)
			return
		}
		next(w, r, u)
	}
}

func (s *Server) koHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"state": "OK"})
}

// koRegister: accounts aren't made from an e-reader.
func (s *Server) koRegister(w http.ResponseWriter, _ *http.Request) {
	readerError(w, http.StatusPaymentRequired, "Choose Login, with your GoTracker user name and the key from Settings, Books & e-readers")
}

func (s *Server) koAuth(w http.ResponseWriter, _ *http.Request, u *core.User) {
	s.Store.ReaderSeen(u.ID, "")
	writeJSON(w, http.StatusOK, map[string]string{"authorized": "OK"})
}

func hexDoc(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (s *Server) koGet(w http.ResponseWriter, r *http.Request, u *core.User) {
	doc := strings.ToLower(r.PathValue("document"))
	p, ok := core.BookPos{}, false
	if hexDoc(doc) {
		p, ok = s.Store.BookPosFor(u.ID, s.Store.SameBook(doc))
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	s.Store.ReaderSeen(u.ID, "")
	writeJSON(w, http.StatusOK, map[string]any{"document": doc, "progress": p.Loc, "percentage": p.Pct, "device": p.Device, "device_id": p.DeviceID, "timestamp": p.Updated})
}

// koPos reads what KOReader sends. Its progress is text for books and a page
// number for PDFs and comics.
func koPos(body []byte) (p core.BookPos, ok bool) {
	var in struct {
		Document   string          `json:"document"`
		Progress   json.RawMessage `json:"progress"`
		Percentage float64         `json:"percentage"`
		Device     string          `json:"device"`
		DeviceID   string          `json:"device_id"`
		Metadata   map[string]any  `json:"metadata"`
	}
	if json.Unmarshal(body, &in) != nil {
		return p, false
	}
	loc := strings.Trim(string(in.Progress), `"`)
	var str string
	if json.Unmarshal(in.Progress, &str) == nil {
		loc = str
	}
	doc := strings.ToLower(in.Document)
	if !hexDoc(doc) || !(in.Percentage >= 0 && in.Percentage <= 1) || (loc != "" && !goodLoc(loc)) {
		return p, false
	}
	title := ""
	for _, k := range []string{"title", "filename", "file"} {
		if v, _ := in.Metadata[k].(string); v != "" {
			title = cut(v[strings.LastIndexAny(v, `/\`)+1:], 300)
			break
		}
	}
	return core.BookPos{Doc: doc, Pct: in.Percentage, Loc: loc, Title: title, Device: cut(in.Device, 64), DeviceID: cut(in.DeviceID, 64)}, true
}

func (s *Server) koPut(w http.ResponseWriter, r *http.Request, u *core.User) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	p, ok := core.BookPos{}, false
	if err == nil {
		p, ok = koPos(body)
	}
	if !ok {
		readerError(w, http.StatusForbidden, "Invalid request")
		return
	}
	sent := p.Doc
	p.Doc, p.Updated = s.Store.SameBook(p.Doc), time.Now().Unix()
	if err := s.Store.SaveBookPos(u.ID, p); err != nil {
		log.Printf("KOReader sync: %v", err)
		readerError(w, http.StatusInternalServerError, "GoTracker couldn't save it")
		return
	}
	s.Store.ReaderSeen(u.ID, p.Device)
	writeJSON(w, http.StatusOK, map[string]any{"document": sent, "timestamp": p.Updated})
	if ReadingDelay == 0 {
		s.linkBook(u, p)
		return
	}
	go s.linkBook(u, p) // KOReader waits two seconds at most
}

// books that were looked for and not found, so a library isn't gone through at
// every page turned
var bookMisses struct {
	sync.Mutex
	at map[string]time.Time
}

// linkBook finds the title an e-reader's book belongs to, and moves it along.
func (s *Server) linkBook(u *core.User, p core.BookPos) {
	defer func() {
		if e := recover(); e != nil {
			log.Printf("KOReader sync: %v", e)
		}
	}()
	key := strconv.FormatInt(u.ID, 10) + "|" + p.Doc
	bookMisses.Lock()
	t, missed := bookMisses.at[key]
	bookMisses.Unlock()
	if missed && ReadingDelay > 0 && time.Since(t) < 10*time.Minute {
		return
	}
	e, f, ok := s.bookByDoc(u, p.Doc)
	bookMisses.Lock()
	if bookMisses.at == nil || len(bookMisses.at) > 5000 {
		bookMisses.at = map[string]time.Time{}
	}
	if ok {
		delete(bookMisses.at, key)
	} else {
		bookMisses.at[key] = time.Now()
	}
	bookMisses.Unlock()
	if !ok {
		return
	}
	if doc, err := s.Store.BookDoc(f.Path); err == nil && doc != p.Doc { // it was sent by its file name
		_ = s.Store.ForgetBookPos(u.ID, p.Doc)
		p.Doc = doc
	}
	p.EntryID = e.ID
	if err := s.Store.SaveBookPos(u.ID, p); err != nil {
		log.Printf("KOReader sync: %v", err)
		return
	}
	s.readingMoved(u.ID, e.ID, f.Path, p.Pct)
}

// bookByDoc finds one of an account's linked files by its fingerprint.
func (s *Server) bookByDoc(u *core.User, doc string) (*core.Entry, MediaFile, bool) {
	entries, _, err := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, HasLocal: true, Types: readTypes(), AgeMax: -1, AgeMin: -1})
	if err != nil {
		return nil, MediaFile{}, false
	}
	for _, e := range entries {
		for _, f := range s.bookFiles(u, e) {
			d, err := s.Store.BookDoc(f.Path)
			if err == nil && (d == doc || core.NameMD5(f.Path) == doc) {
				return e, f, true
			}
		}
	}
	return nil, MediaFile{}, false
}

// bookFiles lists the books and comics linked to an entry that this account may open.
func (s *Server) bookFiles(u *core.User, e *core.Entry) []MediaFile {
	if e.LocalPath == "" || !s.pathAllowed(u, e.LocalPath) {
		return nil
	}
	files, _, err := s.entryMediaFiles(e)
	if err != nil {
		return nil
	}
	var out []MediaFile
	for _, f := range files {
		p, ok := localFile(f.Path)
		if ok && readable(f) {
			f.Path = p
			out = append(out, f)
		}
	}
	return out
}

// readTypes are the libraries that hold things to read.
func readTypes() []core.MediaType {
	var out []core.MediaType
	for _, t := range core.AllTypes() {
		if t.ConsumeWord == "read" && !t.Playtime {
			out = append(out, t.Key)
		}
	}
	return out
}

// ---------- the key (Settings → Books & e-readers) ----------

// readerKeyPost: POST /settings/reader-key — a new key, or delete=1; forget=<doc>
// takes a book off the list.
func (s *Server) readerKeyPost(w http.ResponseWriter, r *http.Request) {
	u, to := s.currentUser(r), "/settings#reading"
	if d := r.FormValue("forget"); d != "" {
		if err := s.Store.ForgetBookPos(u.ID, d); err != nil {
			redirectMsg(w, r, to, "", err.Error())
			return
		}
		redirectMsg(w, r, to, "Removed from the list", "")
		return
	}
	if r.FormValue("delete") == "1" {
		if err := s.Store.DeleteReaderKey(u.ID); err != nil {
			redirectMsg(w, r, to, "", err.Error())
			return
		}
		redirectMsg(w, r, to, "The key no longer works", "")
		return
	}
	key, err := s.Store.NewReaderKey(u.ID)
	if err != nil {
		redirectMsg(w, r, to, "", err.Error())
		return
	}
	putOnce("reader|"+sessionKey(r), key, 2*time.Minute) // shown once, like an API token
	redirect(w, r, to)
}

// readingData is what Settings → Books & e-readers shows.
func (s *Server) readingData(u *core.User, r *http.Request) map[string]any {
	k, on := s.Store.ReaderKeyInfo(u.ID)
	type row struct {
		core.BookPos
		Name string
		When string
	}
	var books []row
	for _, p := range s.Store.BookPositions(u.ID, 50) {
		b := row{BookPos: p, Name: p.Title, When: time.Unix(p.Updated, 0).UTC().Format(time.RFC3339)}
		if p.EntryID > 0 {
			e, err := s.Store.GetEntry(u.ID, p.EntryID)
			if err != nil || e.Media == nil {
				continue // gone, or hidden from this account
			}
			b.Name = e.Media.Title
		}
		books = append(books, b)
	}
	return map[string]any{"Key": k, "On": on, "New": takeOnce("reader|" + sessionKey(r)), "Net": s.networkInfo(), "Books": books, "Here": baseURL(r)}
}

// baseURL is the address the person is using right now.
func baseURL(r *http.Request) string {
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}
