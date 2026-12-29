package web

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gotracker/internal/core"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGameExecutableKeepsRealGames(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("looks for .exe files")
	}
	for title, c := range map[string]struct {
		files []string
		want  string
	}{
		"Observer":        {[]string{"Observer.exe", "unins000.exe", "UnityCrashHandler64.exe"}, "Observer.exe"}, // "server"
		"Crash Bandicoot": {[]string{"CrashBandicoot.exe", "CrashReportClient.exe"}, "CrashBandicoot.exe"},
		"Undertale":       {[]string{"UNDERTALE.exe", "setup.exe", "dxwebsetup.exe"}, "UNDERTALE.exe"},
		"Only tools":      {[]string{"unins000.exe", "vcredist_x64.exe"}, ""},
	} {
		dir := filepath.Join(t.TempDir(), strings.ReplaceAll(title, " ", ""))
		files := map[string]string{}
		for _, f := range c.files {
			files[f] = "MZ"
		}
		writeFiles(t, dir, files)
		got := gameExecutable(dir, title)
		if c.want == "" && got != "" || c.want != "" && filepath.Base(got) != c.want {
			t.Errorf("%s: %q, want %q", title, got, c.want)
		}
	}
	// a GOG game names its own program
	dir := filepath.Join(t.TempDir(), "Some Game")
	writeFiles(t, dir, map[string]string{"Some Game.exe": "MZ", "bin/real.exe": "MZ",
		"goggame-1.info": `{"gameId":"1","rootGameId":"1","name":"Some Game","playTasks":[{"category":"game","isPrimary":true,"path":"bin\\real.exe","type":"FileTask"}]}`})
	if got := gameExecutable(dir, "Some Game"); filepath.Base(got) != "real.exe" {
		t.Errorf("GOG play task: %q", got)
	}
}

func TestGameLaunchFollowsTheOwnedCopy(t *testing.T) {
	e := &core.Entry{Media: &core.Media{Type: core.Game}}
	e.Media.AddID("steam", "620", "")
	e.Media.AddID("epic", "ns:item:App", "")
	for format, want := range map[string]string{
		"":            "steam://rungameid/620",
		"Steam":       "steam://rungameid/620",
		"Epic":        "com.epicgames.launcher://apps/ns%3Aitem%3AApp?action=launch&silent=true",
		"GOG":         "",
		"PlayStation": "",
	} {
		e.OwnedFormat = format
		if got := gameLaunchURL(e); got != want {
			t.Errorf("%q: %q, want %q", format, got, want)
		}
	}
}

func TestEpubReader(t *testing.T) {
	file := filepath.Join(t.TempDir(), "b.epub")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{
		"META-INF/container.xml":  `<?xml version="1.0"?><container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`,
		"META-INF/encryption.xml": `<encryption><EncryptedData><EncryptionMethod Algorithm="http://www.idpf.org/2008/embedding"/></EncryptedData></encryption>`,
		"OEBPS/content.opf": `<?xml version="1.0" encoding="iso-8859-1"?><package><metadata><title>A&nbsp;B</title><meta property="x">y</meta></metadata><manifest>
			<item id="n" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
			<item id="a" href="Text/Chapter%201.xhtml" media-type="application/xhtml+xml"/>
			<item id="b" href="Text/100%25.XHTML" media-type="application/xhtml+xml"/></manifest>
			<spine toc="n"><itemref idref="a"/><itemref idref="b"/></spine></package>`,
		"OEBPS/toc.ncx":              `<ncx><navMap><navPoint><navLabel><text>The Lighthouse</text></navLabel><content src="Text/Chapter%201.xhtml#top"/></navPoint></navMap></ncx>`,
		"OEBPS/Text/chapter 1.xhtml": `<html/>`,
	} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	_ = f.Close()
	ch, err := epubChapters(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(ch) != 2 || ch[0].Path != "OEBPS/Text/Chapter 1.xhtml" || ch[0].Title != "The Lighthouse" || ch[1].Path != "OEBPS/Text/100%.XHTML" || ch[1].Title != "100%" {
		t.Fatalf("%+v", ch)
	}
	zr, _ := zip.OpenReader(file)
	defer zr.Close()
	if zipFind(&zr.Reader, ch[0].Path) == nil {
		t.Error("a page whose name differs only in capitals wasn't found")
	}
}

func TestBookPageClosesEmptyTags(t *testing.T) {
	in := `<?xml version="1.0" encoding="windows-1252"?><html><head><title/><link href="a.css"/></head><body><!-- <i/> --><a id="x>y"/><p title='a/'>1<br/>2</p><div class="c" /></body></html>`
	want := `<?xml version="1.0" encoding="windows-1252"?><html><head><title></title><link href="a.css"/></head><body><!-- <i/> --><a id="x>y"></a><p title='a/'>1<br/>2</p><div class="c" ></div></body></html>`
	got, cs := bookPage([]byte(in))
	if string(got) != want || cs != "windows-1252" {
		t.Fatalf("%s\n%s", cs, got)
	}
	for _, s := range []string{"", "<", "a < b", "<p", "<!-- open", "</p>", "<>"} { // damaged pages come through unchanged
		if got, _ := bookPage([]byte(s)); string(got) != s {
			t.Errorf("%q became %q", s, got)
		}
	}
}
