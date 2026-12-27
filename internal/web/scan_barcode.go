package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
	"gotracker/internal/providers/openlibrary"
)

// Barcode scanning (most useful on a phone in Server mode): scan a book's
// ISBN to add it to Owned with its format filled in (Open Library). Other
// barcodes (Blu-rays, games) have no free lookup that allows this kind of
// use, so those open a search for the title instead, and the title picked
// there is added as owned in that format.

// isbnOf cleans a scanned code into an ISBN, "" when it isn't one.
func isbnOf(code string) string {
	var d []byte
	for _, c := range strings.ToUpper(code) {
		if (c >= '0' && c <= '9') || (c == 'X' && len(d) == 9) {
			d = append(d, byte(c)) // #nosec G115 -- c is an ASCII digit or X here
		}
	}
	switch len(d) {
	case 13:
		if string(d[:3]) != "978" && string(d[:3]) != "979" {
			return ""
		}
		sum := 0
		for i := 0; i < 12; i++ {
			n := int(d[i] - '0')
			if i%2 == 1 {
				n *= 3
			}
			sum += n
		}
		if (10-sum%10)%10 != int(d[12]-'0') {
			return ""
		}
		return string(d)
	case 10:
		sum := 0
		for i := 0; i < 10; i++ {
			n := int(d[i] - '0')
			if d[i] == 'X' {
				n = 10
			}
			sum += n * (10 - i)
		}
		if sum%11 != 0 {
			return ""
		}
		return string(d)
	}
	return ""
}

func (s *Server) scanPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "scan", s.page(r, "Scan a barcode", "scan", map[string]any{"Secure": r.TLS != nil || isLoopback(r)}))
}

// isLoopback says whether the page was opened on this computer (camera access works there without HTTPS).
func isLoopback(r *http.Request) bool {
	h := r.Host
	if i := strings.LastIndex(h, ":"); i > 0 && !strings.HasSuffix(h, "]") {
		h = h[:i]
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// scanAdd: POST /scan — code, format. A book's ISBN adds it to Owned; for
// anything else the answer says to search by title.
func (s *Server) scanAdd(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	code, format := strings.TrimSpace(r.FormValue("code")), strings.TrimSpace(r.FormValue("format"))
	if len(format) > 60 {
		format = format[:60]
	}
	isbn := isbnOf(code)
	// Blu-rays, DVDs, games, music: no free barcode lookup allows this use,
	// so the title is searched for and added as owned in that format
	if t := scanFormatType(format); t != "" || isbn == "" {
		msg := "That isn't a book's ISBN, and Blu-rays, DVDs and games have no free barcode lookup. Search for the title instead"
		if t != "" {
			msg = format + " barcodes have no free lookup, so search for the title: it's added to Owned as " + format
		} else if format != "" {
			msg += ": it's added to Owned as " + format
		}
		if t == "" {
			t = core.Movie
		}
		search := "/search?type=" + string(t)
		if format != "" {
			search += "&own=" + url.QueryEscape(format)
		}
		writeJSON(w, 200, map[string]any{"ok": false, "isbn": false, "message": msg + ".", "search": search})
		return
	}
	if !meta.On(r.Context(), "openlibrary") {
		writeJSON(w, 200, map[string]any{"ok": false, "isbn": true, "message": "Open Library is off, so an ISBN can't be looked up. Turn it on in Data Providers, or type the title to find it."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	ed, title, edFormat, err := openlibrary.ISBN(ctx, isbn)
	if err != nil || ed == "" {
		writeJSON(w, 200, map[string]any{"ok": false, "isbn": true, "message": "Open Library doesn't know ISBN " + isbn + ". Type the title to find it."})
		return
	}
	if format == "" {
		format = edFormat
	}
	e, err := s.AddFromProvider(ctx, u, "openlibrary", ed, core.Book, core.Planned)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "isbn": true, "message": "Couldn't add “" + title + "”: " + err.Error()})
		return
	}
	e.Owned = true
	if format != "" {
		e.OwnedFormat = format
	}
	if err := s.Store.SaveEntry(e); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "isbn": true, "message": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "title": e.Media.Title, "format": e.OwnedFormat, "url": fmt.Sprintf("/entry/%d", e.ID), "cover": e.Cover()})
}

// scanFormatType is the library a non-book format belongs to ("" for books
// and formats it can't tell).
func scanFormatType(format string) core.MediaType {
	f := strings.ToLower(format)
	has := func(w ...string) bool {
		for _, x := range w {
			if strings.Contains(f, x) {
				return true
			}
		}
		return false
	}
	switch {
	case f == "":
		return ""
	case has("paperback", "hardcover", "hardback", "softcover", "book", "tankobon", "audiobook"):
		return ""
	case has("ps5", "ps4", "ps3", "playstation", "xbox", "switch", "nintendo", "wii", "cartridge", "steam", "game"):
		return core.Game
	case has("vinyl", "cd", "cassette", " lp", "lp ", "record"):
		return core.Music
	case has("blu-ray", "bluray", "blu ray", "dvd", "uhd", "4k", "vhs", "laserdisc", "hd dvd"):
		return core.Movie
	}
	return ""
}
