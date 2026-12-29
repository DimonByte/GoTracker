package web

import (
	"encoding/xml"
	"fmt"
	"html/template"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Getting books onto another device: a catalogue e-reader apps can browse
// (OPDS, signed in with the account's e-reader key), and a short address that
// gives out one file for a quarter of an hour.

const (
	opdsNav  = "application/atom+xml;profile=opds-catalog;kind=navigation"
	opdsAcq  = "application/atom+xml;profile=opds-catalog;kind=acquisition"
	opdsPage = 30
)

type opdsLink struct {
	Rel   string `xml:"rel,attr,omitempty"`
	Href  string `xml:"href,attr"`
	Type  string `xml:"type,attr,omitempty"`
	Title string `xml:"title,attr,omitempty"`
}

type opdsAuthor struct {
	Name string `xml:"name"`
}

type opdsText struct {
	Type string `xml:"type,attr"`
	Body string `xml:",chardata"`
}

type opdsEntry struct {
	Title   string       `xml:"title"`
	ID      string       `xml:"id"`
	Updated string       `xml:"updated"`
	Authors []opdsAuthor `xml:"author"`
	Content *opdsText    `xml:"content"`
	Links   []opdsLink   `xml:"link"`
}

type opdsFeed struct {
	XMLName xml.Name    `xml:"feed"`
	NS      string      `xml:"xmlns,attr"`
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Updated string      `xml:"updated"`
	Links   []opdsLink  `xml:"link"`
	Entries []opdsEntry `xml:"entry"`
}

func writeFeed(w http.ResponseWriter, kind string, f opdsFeed) {
	f.NS, f.Updated = "http://www.w3.org/2005/Atom", core.Now()
	f.Links = append(f.Links, opdsLink{Rel: "start", Href: "/opds", Type: opdsNav}, opdsLink{Rel: "search", Href: "/opds/search.xml", Type: "application/opensearchdescription+xml"})
	w.Header().Set("Content-Type", kind+"; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(f)
}

// opds wraps a route of the catalogue: Basic sign-in with the e-reader key.
func (s *Server) opds(next func(http.ResponseWriter, *http.Request, *core.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name, key, ok := r.BasicAuth()
		if !ok || name == "" {
			w.Header().Set("WWW-Authenticate", `Basic realm="GoTracker", charset="UTF-8"`)
			http.Error(w, "Sign in with your user name and the key from Settings, Books & e-readers", http.StatusUnauthorized)
			return
		}
		u, code, msg := s.readerUser(r, name, core.MD5Key(key))
		if u == nil {
			if code == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Basic realm="GoTracker", charset="UTF-8"`)
			}
			http.Error(w, msg, code)
			return
		}
		if !u.Can(core.FeatPlay) {
			http.Error(w, offText(core.FeatPlay), http.StatusForbidden)
			return
		}
		s.Store.ReaderSeen(u.ID, "")
		next(w, r, u)
	}
}

func (s *Server) bookEntries(u *core.User, f core.EntryFilter) ([]*core.Entry, int) {
	f.UserID, f.HasLocal, f.AgeMax, f.AgeMin, f.NoHidden = u.ID, true, -1, -1, true
	if len(f.Types) == 0 {
		f.Types = readTypes()
	}
	out, n, err := s.Store.ListEntries(f)
	if err != nil {
		return nil, 0
	}
	return out, n
}

func (s *Server) opdsHome(w http.ResponseWriter, _ *http.Request, u *core.User) {
	f := opdsFeed{ID: "gotracker:opds", Title: "GoTracker"}
	add := func(title, about, href string) {
		f.Entries = append(f.Entries, opdsEntry{Title: title, ID: "gotracker:" + href, Updated: core.Now(), Content: &opdsText{"text", about},
			Links: []opdsLink{{Rel: "subsection", Href: href, Type: opdsAcq}}})
	}
	add("Reading now", "What you have started", "/opds/books?status=current")
	add("Newly added", "The last ones first", "/opds/books?sort=added")
	for _, t := range core.AllTypes() {
		for _, k := range readTypes() {
			if k != t.Key {
				continue
			}
			if _, n := s.bookEntries(u, core.EntryFilter{Types: []core.MediaType{k}, Limit: 1}); n > 0 {
				add(t.Name, pluralN(n, "title")+" with files", "/opds/books?type="+url.QueryEscape(string(k)))
			}
		}
	}
	writeFeed(w, opdsNav, f)
}

func (s *Server) opdsBooks(w http.ResponseWriter, r *http.Request, u *core.User) {
	q := r.URL.Query()
	page := max(0, atoi(q.Get("page")))
	f := core.EntryFilter{Limit: opdsPage, Offset: page * opdsPage, Sort: "title", Query: cut(q.Get("q"), 200)}
	if t := core.MediaType(q.Get("type")); t != "" {
		for _, k := range readTypes() {
			if k == t {
				f.Types = []core.MediaType{t}
			}
		}
	}
	if q.Get("status") == "current" {
		f.Status, f.Sort, f.Desc = core.Current, "updated", true
	}
	if q.Get("sort") == "added" {
		f.Sort, f.Desc = "added", true
	}
	entries, total := s.bookEntries(u, f)
	title := "Books"
	if f.Query != "" {
		title = "Search: " + f.Query
	} else if len(f.Types) == 1 {
		title = f.Types[0].Info().Name
	}
	feed := opdsFeed{ID: "gotracker:" + r.URL.RequestURI(), Title: title}
	for _, e := range entries {
		id := strconv.FormatInt(e.ID, 10)
		for _, b := range s.bookFiles(u, e) {
			it := opdsEntry{Title: e.Media.Title, ID: "gotracker:" + id + ":" + b.Rel, Updated: e.UpdatedAt}
			if files := strings.TrimSuffix(b.Name, filepath.Ext(b.Name)); core.NormTitle(files) != core.NormTitle(e.Media.Title) {
				it.Title = e.Media.Title + " (" + files + ")"
			}
			for _, c := range e.Media.Creators {
				it.Authors = append(it.Authors, opdsAuthor{c.Name})
			}
			if e.Media.Description != "" {
				it.Content = &opdsText{"text", cut(e.Media.Description, 600)}
			}
			it.Links = append(it.Links, opdsLink{Rel: "http://opds-spec.org/acquisition", Href: "/opds/file/" + id + "/" + strconv.Itoa(b.Index) + "/" + url.PathEscape(b.Name), Type: bookType(b.Name)})
			if e.Cover() != "" {
				it.Links = append(it.Links, opdsLink{Rel: "http://opds-spec.org/image", Href: "/opds/cover/" + id, Type: "image/jpeg"},
					opdsLink{Rel: "http://opds-spec.org/image/thumbnail", Href: "/opds/cover/" + id, Type: "image/jpeg"})
			}
			feed.Entries = append(feed.Entries, it)
		}
	}
	step := func(rel string, n int) {
		q.Set("page", strconv.Itoa(n))
		feed.Links = append(feed.Links, opdsLink{Rel: rel, Href: "/opds/books?" + q.Encode(), Type: opdsAcq})
	}
	if page > 0 {
		step("previous", page-1)
	}
	if (page+1)*opdsPage < total {
		step("next", page+1)
	}
	writeFeed(w, opdsAcq, feed)
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return min(n, 1000000) }

func (s *Server) opdsSearch(w http.ResponseWriter, _ *http.Request, _ *core.User) {
	w.Header().Set("Content-Type", "application/opensearchdescription+xml; charset=utf-8")
	_, _ = fmt.Fprint(w, xml.Header+`<OpenSearchDescription xmlns="http://a9.com/-/spec/opensearch/1.1/"><ShortName>GoTracker</ShortName><Description>Search your books</Description><Url type="application/atom+xml;profile=opds-catalog;kind=acquisition" template="/opds/books?q={searchTerms}"/></OpenSearchDescription>`)
}

func bookType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".epub", ".kepub":
		return "application/epub+zip"
	case ".pdf":
		return "application/pdf"
	case ".cbz", ".zip":
		return "application/vnd.comicbook+zip"
	case ".cbr":
		return "application/vnd.comicbook-rar"
	case ".mobi", ".azw3":
		return "application/x-mobipocket-ebook"
	case ".fb2":
		return "application/x-fictionbook+xml"
	}
	return "application/octet-stream"
}

// giveBook sends a file to be saved.
func giveBook(w http.ResponseWriter, r *http.Request, f MediaFile) {
	p, ok := localFile(f.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	fh, err := os.Open(p) // #nosec G304 -- localFile: a clean full path; the file comes from the entry's own list
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", bookType(f.Name))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	http.ServeContent(w, r, f.Name, st.ModTime(), fh)
}

func (s *Server) opdsFile(w http.ResponseWriter, r *http.Request, u *core.User) {
	e, err := s.Store.GetEntry(u.ID, pathID(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	for _, f := range s.bookFiles(u, e) {
		if err == nil && f.Index == n {
			giveBook(w, r, f)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) opdsCover(w http.ResponseWriter, r *http.Request, u *core.User) {
	e, err := s.Store.GetEntry(u.ID, pathID(r, "id"))
	if err != nil || e.Cover() == "" {
		http.NotFound(w, r)
		return
	}
	// the same picture the pages show, from the same place
	to, err := url.Parse(cacheImageURL(e.Cover()))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	r2 := r.Clone(userCtx(r.Context(), u))
	r2.URL = to
	switch {
	case strings.HasPrefix(to.Path, "/img/"):
		r2.SetPathValue("name", strings.TrimPrefix(to.Path, "/img/"))
		s.serveImage(w, r2)
	case to.Path == "/cache":
		s.serveCache(w, r2)
	default:
		http.NotFound(w, r)
	}
}

// ---------- a short address for one file ----------

const sendFor = 15 * time.Minute

type sentBook struct {
	file  MediaFile
	title string
	user  int64
	until time.Time
}

var sent struct {
	sync.Mutex
	m map[string]sentBook
}

// bookSend: POST /book/send — entry and f. Answers with the addresses to open
// on the other device.
func (s *Server) bookSend(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	e, err := s.Store.GetEntry(u.ID, pathOrForm(r, "entry"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	n := formInt(r, "f")
	for _, f := range s.bookFiles(u, e) {
		if f.Index != n {
			continue
		}
		code, err := core.RandomCode(7)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		now := time.Now()
		sent.Lock()
		if sent.m == nil {
			sent.m = map[string]sentBook{}
		}
		for k, b := range sent.m {
			if now.After(b.until) {
				delete(sent.m, k)
			}
		}
		sent.m[code] = sentBook{f, e.Media.Title, u.ID, now.Add(sendFor)}
		sent.Unlock()
		net := s.networkInfo()
		urls := net.URLs
		if h := r.Host; !isLoopbackHost(h) { // the address in use already reaches other devices
			urls = []string{baseURL(r)}
		}
		writeJSON(w, http.StatusOK, map[string]any{"code": code, "urls": urls, "path": "/get", "minutes": int(sendFor.Minutes()), "network": net.OnNetwork || !isLoopbackHost(r.Host), "name": f.Name, "ext": strings.TrimPrefix(strings.ToLower(filepath.Ext(f.Name)), ".")})
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "that file can't be sent"})
}

func pathOrForm(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(r.FormValue(name), 10, 64)
	return n
}

func isLoopbackHost(h string) bool {
	h = strings.ToLower(h)
	if i := strings.LastIndex(h, ":"); i > 0 && !strings.HasSuffix(h, "]") {
		h = h[:i]
	}
	return h == "localhost" || strings.HasPrefix(h, "127.") || h == "[::1]"
}

// getPageHTML is as plain as it gets: e-readers' browsers are old.
var getPageHTML = template.Must(template.New("get").Parse(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Get a book</title>
<style>body{font-family:sans-serif;font-size:20px;max-width:26em;margin:2em auto;padding:0 1em}input,button{font-size:26px;padding:.4em;margin:.3em 0;max-width:100%;box-sizing:border-box}</style></head>
<body><h1>Get a book</h1>{{with .Error}}<p><b>{{.}}</b></p>{{end}}
<form action="/get" method="get"><p><label for="c">Type the code GoTracker shows:</label></p><p><input id="c" name="code" size="9" maxlength="9" autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" autofocus></p><p><button>Download</button></p></form></body></html>`))

func getPage(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = getPageHTML.Execute(w, map[string]string{"Error": msg})
}

// bookGet: GET /get and /get/{code} — open to anyone who has the code.
func (s *Server) bookGet(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if code == "" {
		if c := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("code"))); c != "" {
			http.Redirect(w, r, "/get/"+url.PathEscape(c), http.StatusSeeOther)
			return
		}
		getPage(w, http.StatusOK, "")
		return
	}
	key := clientIP(r) + "|get"
	if s.tooManyFails(key) {
		getPage(w, http.StatusTooManyRequests, "Too many wrong codes. Wait 15 minutes.")
		return
	}
	sent.Lock()
	b, ok := sent.m[strings.ToLower(code)]
	sent.Unlock()
	if !ok || time.Now().After(b.until) {
		s.recordFail(key)
		getPage(w, http.StatusNotFound, "That code isn't right, or it has run out.")
		return
	}
	giveBook(w, r, b.file)
}
