package web

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

// Fuzz tests: broken and hostile input for the code that reads what strangers
// wrote. The examples below run with every test; for random input see
// SECURITY.md.

func FuzzBookPage(f *testing.F) {
	for _, s := range []string{"", "<", "<p", "<title/>x", `<a id="x"/>text`, "<!-- a", "<![CDATA[ x ]]>", `<?xml version="1.0" encoding="latin1"?><html/>`, `<img alt="a>b"/>`, "<a:b/>", "</", "<br/><p/>"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		out, charset := bookPage(b)
		if charset == "" {
			t.Fatal("no character set")
		}
		if len(out) > 8*len(b)+64 {
			t.Fatalf("%d bytes became %d", len(b), len(out))
		}
		pageText(b)
		isBookPage("a.xml", b)
	})
}

func FuzzBookContents(f *testing.F) {
	f.Add([]byte(`<nav><ol><li><a href="../../x.html#a">One</a></li></ol></nav>`))
	f.Add([]byte(`<ncx><navPoint><navLabel><text>One</text></navLabel><content src="/%2e%2e/%2e%2e/y.html"/></navPoint></ncx>`))
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, h := range tocList(b, "OEBPS") {
			if strings.HasPrefix(h.Path, "/") || h.Path == ".." || strings.HasPrefix(h.Path, "../") || h.Depth < 0 {
				t.Fatalf("a chapter outside the book: %+v", h)
			}
		}
	})
}

func FuzzSubtitles(f *testing.F) {
	f.Add("1\n00:00:01,000 --> 00:00:02,000\n<i>Hello</i> {\\an8}there\n")
	f.Add("[Events]\nFormat: Layer, Start, End, Style, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,{\\b1}Hi\\Nyou\n")
	f.Add("Format:\nDialogue: ,,,,")
	f.Fuzz(func(t *testing.T, s string) {
		SrtStyled(s)
		if out := AssToVTT(s); !strings.HasPrefix(out, "WEBVTT") {
			t.Fatalf("not subtitles: %q", out)
		}
	})
}

func FuzzLocalPath(f *testing.F) {
	for _, s := range []string{"", "/", "/library/movie?x=1#y", "//evil.example", `/\evil.example`, "https://evil.example/", "javascript:alert(1)", "/\t/evil.example", "/%2f/evil.example", "/a\r\nSet-Cookie: x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p := localPath(s)
		if p == "" {
			return
		}
		// browsers drop tabs and line ends, and read \ as /
		seen := strings.ReplaceAll(strings.NewReplacer("\t", "", "\r", "", "\n", "").Replace(p), `\`, "/")
		if !strings.HasPrefix(seen, "/") || strings.HasPrefix(seen, "//") {
			t.Fatalf("%q leads to another site as %q", s, p)
		}
		if u, err := url.Parse(p); err == nil && u.Host != "" {
			t.Fatalf("%q has a host: %q", s, u.Host)
		}
	})
}

func FuzzReaderPosition(f *testing.F) {
	f.Add([]byte(`{"document":"0123456789abcdef0123456789abcdef","progress":"/body/DocFragment[3]/body/p[2]/text().0","percentage":0.4,"device":"Kobo"}`))
	f.Add([]byte(`{"document":"0123456789abcdef0123456789abcdef","progress":12,"percentage":1e309}`))
	f.Add([]byte(`{"document":"../../x","percentage":-1,"metadata":{"title":3,"filename":"C:\\a\\b.epub"}}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		p, ok := koPos(b)
		if !ok {
			return
		}
		if !hexDoc(p.Doc) || !(p.Pct >= 0 && p.Pct <= 1) || p.Loc != "" && !goodLoc(p.Loc) {
			t.Fatalf("a bad position got through: %+v", p)
		}
		if !utf8.ValidString(p.Title) || !utf8.ValidString(p.Device) {
			t.Fatalf("cut in the middle of a letter: %q %q", p.Title, p.Device)
		}
		if _, err := json.Marshal(p); err != nil {
			t.Fatal(err)
		}
	})
}
