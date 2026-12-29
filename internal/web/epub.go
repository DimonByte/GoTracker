package web

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The EPUB reader's files: which chapters a book has, what they're called, and
// its pages turned into what a browser reads as HTML.

type epubChapter struct {
	Path  string `json:"p"` // inside the archive
	Title string `json:"t"`
	Size  int64  `json:"s"` // how long it is, to work out how far into the book you are
}

// epubHeading is a line of the book's own table of contents. A chapter's file
// can hold several (Anchor says where).
type epubHeading struct {
	Title  string `json:"t"`
	Path   string `json:"p"`
	Anchor string `json:"a,omitempty"`
	Depth  int    `json:"d,omitempty"`
}

type epubBook struct {
	Chapters []epubChapter
	Contents []epubHeading
}

const epubPageLimit = 32 << 20

// zipFind finds a file in an archive by name; books made on Windows sometimes
// differ in capitals or slashes from what their own index says.
func zipFind(zr *zip.Reader, name string) *zip.File {
	var near *zip.File
	for _, f := range zr.File {
		if f.Name == name {
			return f
		}
		if near == nil && strings.EqualFold(strings.ReplaceAll(f.Name, `\`, "/"), name) {
			near = f
		}
	}
	return near
}

func zipRead(zr *zip.Reader, name string, limit int64) ([]byte, error) {
	f := zipFind(zr, name)
	if f == nil {
		return nil, fs.ErrNotExist
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

// looseXML reads XML the way books are written: HTML entities, stray tags and
// old character sets don't stop it.
func looseXML(b []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(charset string, in io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "iso-8859-1", "latin1", "windows-1252", "us-ascii":
			raw, err := io.ReadAll(in)
			if err != nil {
				return nil, err
			}
			var out strings.Builder
			for _, c := range raw {
				out.WriteRune(rune(c))
			}
			return strings.NewReader(out.String()), nil
		}
		return in, nil
	}
	return d
}

// epubHref turns a link in the book's index into a name in the archive: links
// are written as addresses ("Chapter%201.xhtml#start"), names aren't.
func epubHref(base, href string) string {
	href, _, _ = strings.Cut(href, "#")
	if u, err := url.PathUnescape(href); err == nil {
		href = u
	}
	if href == "" {
		return ""
	}
	return strings.TrimPrefix(path.Clean("/"+path.Join(base, href)), "/")
}

var reEncAlgo = regexp.MustCompile(`EncryptionMethod[^>]*Algorithm\s*=\s*["']([^"']+)["']`)

// epubLocked reports copy protection. Scrambled fonts are listed in the same
// file and don't count: the text is readable without them.
func epubLocked(zr *zip.Reader) bool {
	b, err := zipRead(zr, "META-INF/encryption.xml", 8<<20)
	if err != nil {
		return false
	}
	for _, m := range reEncAlgo.FindAllSubmatch(b, -1) {
		switch string(m[1]) {
		case "http://www.idpf.org/2008/embedding", "http://ns.adobe.com/pdf/enc#RC":
		default:
			return true
		}
	}
	return false
}

func epubChapters(file string) ([]epubChapter, error) {
	b, err := openEpub(file)
	return b.Chapters, err
}

func openEpub(file string) (epubBook, error) {
	var none epubBook
	z, err := zip.OpenReader(file)
	if err != nil {
		return none, err
	}
	defer z.Close()
	zr := &z.Reader
	if epubLocked(zr) {
		return none, errors.New("the book is copy-protected (DRM), so only the shop's own app can open it")
	}
	data, err := zipRead(zr, "META-INF/container.xml", 8<<20)
	if err != nil {
		return none, errors.New("it has no container.xml, so this isn't a complete EPUB")
	}
	var c struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := looseXML(data).Decode(&c); err != nil || len(c.Rootfiles) == 0 {
		return none, errors.New("its container.xml names no book")
	}
	opfPath := epubHref("", c.Rootfiles[0].FullPath)
	data, err = zipRead(zr, opfPath, 8<<20)
	if err != nil {
		return none, errors.New("its index (" + opfPath + ") is missing")
	}
	var opf struct {
		Items []struct {
			ID    string `xml:"id,attr"`
			Href  string `xml:"href,attr"`
			Type  string `xml:"media-type,attr"`
			Props string `xml:"properties,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err := looseXML(data).Decode(&opf); err != nil {
		return none, err
	}
	base := path.Dir(opfPath)
	hrefs := map[string]string{}
	nav, ncx := "", ""
	for _, it := range opf.Items {
		p := epubHref(base, it.Href)
		hrefs[it.ID] = p
		if strings.Contains(" "+it.Props+" ", " nav ") {
			nav = p
		} else if it.Type == "application/x-dtbncx+xml" {
			ncx = p
		}
	}
	titles := map[string]string{}
	var contents []epubHeading
	for _, toc := range []string{nav, ncx} {
		if toc == "" || len(titles) > 0 {
			continue
		}
		if b, err := zipRead(zr, toc, 8<<20); err == nil {
			contents = tocList(b, path.Dir(toc))
			titles = map[string]string{}
			for _, h := range contents { // the first name for a file wins
				if k := strings.ToLower(h.Path); titles[k] == "" {
					titles[k] = h.Title
				}
			}
		}
	}
	var out []epubChapter
	for _, sp := range opf.Spine {
		p := hrefs[sp.IDRef]
		if p == "" {
			continue
		}
		t := titles[strings.ToLower(p)]
		if t == "" {
			t = strings.TrimSuffix(path.Base(p), path.Ext(p))
			t = strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(t))
		}
		size := int64(1)
		if f := zipFind(zr, p); f != nil {
			size = int64(min(f.UncompressedSize64, epubPageLimit)) + 1 // #nosec G115 -- at most epubPageLimit
		}
		out = append(out, epubChapter{p, t, size})
	}
	if len(out) == 0 {
		return none, errors.New("its index lists no chapters")
	}
	return epubBook{out, contents}, nil
}

// maxContents is more lines than any real table of contents has.
const maxContents = 5000

// tocList reads a book's table of contents, in order: EPUB 3's nav page
// (<a href>Name</a>) or EPUB 2's toc.ncx (<text>Name</text><content src>).
func tocList(b []byte, base string) []epubHeading {
	var out []epubHeading
	depth := 0
	add := func(href, title string) {
		p := epubHref(base, href)
		if title = strings.Join(strings.Fields(title), " "); p == "" || title == "" || len(out) >= maxContents {
			return
		}
		_, anchor, _ := strings.Cut(href, "#")
		if a, err := url.PathUnescape(anchor); err == nil {
			anchor = a
		}
		out = append(out, epubHeading{title, p, anchor, max(0, depth-1)})
	}
	attr := func(t xml.StartElement, name string) string {
		for _, a := range t.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
		return ""
	}
	d := looseXML(b)
	var text strings.Builder
	href, label, inA := "", "", false
	for {
		tok, err := d.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "ol", "navPoint":
				depth++
			case "a":
				href, inA = attr(t, "href"), true
				text.Reset()
			case "text":
				text.Reset()
			case "content":
				add(attr(t, "src"), label)
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			switch t.Name.Local {
			case "ol", "navPoint":
				depth--
			case "a":
				if inA {
					add(href, text.String())
				}
				inA = false
			case "text":
				label = text.String()
			case "nav": // the contents come first; page lists and landmarks follow
				if len(out) > 0 {
					return out
				}
			}
		}
	}
}

// isBookPage reports whether a file in a book is a page of text.
func isBookPage(name string, head []byte) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".xhtml", ".html", ".htm":
		return true
	case ".xml", "":
		return bytes.Contains(bytes.ToLower(head[:min(len(head), 2048)]), []byte("<html"))
	}
	return false
}

var bookTypes = map[string]string{".otf": "font/otf", ".ttf": "font/ttf", ".woff": "font/woff", ".woff2": "font/woff2", ".css": "text/css; charset=utf-8",
	".svg": "image/svg+xml", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif"}

var voidTags = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}

var reXMLCharset = regexp.MustCompile(`^\s*<\?xml[^>]*encoding\s*=\s*["']([A-Za-z0-9_-]+)["']`)

// bookPage makes a book's XHTML page safe to read as HTML, and says its
// character set. XHTML may write an empty tag as <title/> or <a id="x"/>;
// HTML ignores that slash, so the rest of the page would end up inside it.
func bookPage(b []byte) ([]byte, string) {
	charset := "utf-8"
	if m := reXMLCharset.FindSubmatch(b[:min(len(b), 512)]); m != nil {
		charset = strings.ToLower(string(m[1]))
	}
	if strings.HasPrefix(charset, "utf-16") { // written in two-byte letters: leave it to the browser
		return b, charset
	}
	var out bytes.Buffer
	out.Grow(len(b) + 256)
	for i := 0; i < len(b); {
		if b[i] != '<' {
			n := bytes.IndexByte(b[i:], '<')
			if n < 0 {
				n = len(b) - i
			}
			out.Write(b[i : i+n])
			i += n
			continue
		}
		rest := b[i:]
		if skip := markupEnd(rest); skip > 0 { // comments and CDATA as they are
			out.Write(rest[:skip])
			i += skip
			continue
		}
		end := tagEnd(rest)
		if end < 0 {
			out.Write(rest)
			break
		}
		tag := rest[:end+1]
		n := 1
		for n < len(tag) && (tag[n] >= 'a' && tag[n] <= 'z' || tag[n] >= 'A' && tag[n] <= 'Z' || n > 1 && (tag[n] >= '0' && tag[n] <= '9' || tag[n] == ':' || tag[n] == '-')) {
			n++
		}
		name := string(tag[1:n])
		if name != "" && tag[len(tag)-2] == '/' && !voidTags[strings.ToLower(name)] {
			out.Write(tag[:len(tag)-2])
			out.WriteString("></" + name + ">")
		} else {
			out.Write(tag)
		}
		i += end + 1
	}
	return out.Bytes(), charset
}

// tagEnd is where the tag a page's text starts with closes ('>' inside quotes
// doesn't count), or -1.
func tagEnd(b []byte) int {
	quote := byte(0)
	for j := 1; j < len(b); j++ {
		c := b[j]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
		} else if c == '"' || c == '\'' {
			quote = c
		} else if c == '>' {
			return j
		}
	}
	return -1
}

func markupEnd(b []byte) int {
	for _, m := range [][2]string{{"<!--", "-->"}, {"<![CDATA[", "]]>"}} {
		if bytes.HasPrefix(b, []byte(m[0])) {
			if n := bytes.Index(b, []byte(m[1])); n >= 0 {
				return n + len(m[1])
			}
			return len(b)
		}
	}
	return 0
}

// ---------- searching inside a book ----------

// pageText is a book page's text the way the reader counts it: everything
// inside <body> except styles and scripts, white space squeezed to one space.
func pageText(b []byte) string {
	page, _ := bookPage(b)
	var out strings.Builder
	body, skip, space := false, "", true
	for i := 0; i < len(page); {
		rest := page[i:]
		if rest[0] != '<' {
			n := bytes.IndexByte(rest, '<')
			if n < 0 {
				n = len(rest)
			}
			i += n
			if !body || skip != "" {
				continue
			}
			for _, c := range html.UnescapeString(string(rest[:n])) {
				if unicode.IsSpace(c) {
					if !space {
						out.WriteByte(' ')
					}
					space = true
					continue
				}
				out.WriteRune(c)
				space = false
			}
			continue
		}
		if n := markupEnd(rest); n > 0 {
			i += n
			continue
		}
		end := tagEnd(rest)
		if end < 0 {
			break
		}
		name := strings.ToLower(string(rest[1:min(len(rest), 9)]))
		name = strings.TrimRight(firstWord(name), "/")
		switch {
		case skip != "":
			if name == "/"+skip {
				skip = ""
			}
		case name == "body":
			body = true
		case name == "style" || name == "script":
			skip = name
		}
		i += end + 1
	}
	return out.String()
}

// bookHit is one place a search found: the N-th match (from 0) in a chapter.
type bookHit struct {
	Chapter int    `json:"c"`
	N       int    `json:"n"`
	Before  string `json:"b"`
	Match   string `json:"m"`
	After   string `json:"a"`
}

const maxBookHits = 300

// searchBook looks for words in every chapter, ignoring capitals.
func searchBook(zr *zip.Reader, chs []epubChapter, q string) (hits []bookHit, more bool) {
	want := lowerRunes(strings.Join(strings.Fields(q), " "))
	if len(want) == 0 {
		return nil, false
	}
	for c, ch := range chs {
		b, err := zipRead(zr, ch.Path, epubPageLimit)
		if err != nil {
			continue
		}
		text := []rune(pageText(b))
		low := make([]rune, len(text))
		for i, r := range text {
			low[i] = unicode.ToLower(r)
		}
		n := 0
		for i := 0; i+len(want) <= len(low); i++ {
			if low[i] != want[0] || !slices.Equal(low[i:i+len(want)], want) {
				continue
			}
			if len(hits) >= maxBookHits {
				return hits, true
			}
			end := i + len(want)
			hits = append(hits, bookHit{c, n, string(text[max(0, i-50):i]), string(text[i:end]), string(text[end:min(len(text), end+70)])})
			n++
			i = end - 1
		}
	}
	return hits, false
}

func lowerRunes(s string) []rune {
	out := []rune(s)
	for i, r := range out {
		out[i] = unicode.ToLower(r)
	}
	return out
}

func firstWord(s string) string {
	if i := strings.IndexFunc(s, func(c rune) bool { return unicode.IsSpace(c) || c == '>' }); i >= 0 {
		return s[:i]
	}
	return s
}
