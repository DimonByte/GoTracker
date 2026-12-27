package web_test

import (
	"bytes"
	"crypto/sha1" // #nosec G505 -- the names pictures are stored under
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

func jpegOf(t *testing.T, shade uint8) []byte {
	t.Helper()
	m := image.NewGray(image.Rect(0, 0, 60, 90))
	for i := range m.Pix {
		m.Pix[i] = shade
	}
	m.Set(3, 3, color.Black)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A picture that is already saved as a cover isn't fetched or kept a second
// time, identical ones share a file, and people's own files stay as they are.
func TestDuplicates(t *testing.T) {
	c, st, u := newClient(t)
	const cover, hero, actor, other = "https://s4.anilist.co/c.jpg", "https://s4.anilist.co/hero.jpg", "https://s4.anilist.co/actor.jpg", "https://s4.anilist.co/other.jpg"
	key := func(u string) string { h := sha1.Sum([]byte(u)); return hex.EncodeToString(h[:6]) } // #nosec G401 -- see above
	put := func(p string, b []byte) string {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cached := func(u string) string { return filepath.Join(st.CacheDir(), key(u)[:2], "x-"+key(u)+".jpg") }
	art, face, alone := jpegOf(t, 90), jpegOf(t, 160), jpegOf(t, 220)
	rel := core.ImageRel("c-" + key(cover) + ".jpg")
	saved := put(filepath.Join(st.ImagesDir(), filepath.FromSlash(rel)), art)
	long := strings.Repeat("The same long description. ", 20)
	people := []core.Person{{Name: "Same Person", Character: "Hero", Image: hero, ActorImage: actor}}
	lookupTitle(t, st, u, &core.Media{Type: core.Anime, Title: "Twice One", CoverURL: cover, CoverLocal: rel, Description: long, Cast: people})
	lookupTitle(t, st, u, &core.Media{Type: core.Anime, Title: "Twice Two", Description: long, Cast: people})

	// the saved cover is shown by its address, and nothing is downloaded
	rec := recordRequests(t)
	if w := c.do("GET", "/cache?u="+url.QueryEscape(cover), nil); !bytes.Equal(w.Body.Bytes(), art) {
		t.Errorf("the saved cover isn't shown: %d", w.Code)
	}
	if h := rec.take(); len(h) > 0 {
		t.Errorf("asked %v", h)
	}
	if _, err := os.Stat(cached(cover)); err == nil {
		t.Error("a second copy was made")
	}

	// as an older version left it
	put(cached(cover), art)
	put(cached(hero), face)
	put(cached(actor), face)
	put(cached(other), alone)
	mine := []string{put(filepath.Join(st.ImagesDir(), "uploads", "1", "u-1.jpg"), face), put(filepath.Join(st.ImagesDir(), "uploads", "2", "u-1.jpg"), face)}
	same := func(a, b string) bool {
		x, err1 := os.Stat(a)
		y, err2 := os.Stat(b)
		return err1 == nil && err2 == nil && os.SameFile(x, y)
	}
	table := func() string {
		_, after, _ := strings.Cut(c.do("GET", "/admin", nil).Body.String(), `id="duplicates"`)
		s, _, _ := strings.Cut(after, "All copies together")
		return s
	}
	copies := func(html, what, n string) {
		t.Helper()
		_, row, ok := strings.Cut(html, "<td>"+what+"</td>")
		row, _, _ = strings.Cut(row, "</tr>")
		if !ok || !strings.HasPrefix(row, `<td class="num">`+n) {
			t.Errorf("%s: want %s in %q", what, n, row)
		}
	}
	c.do("POST", "/admin/duplicates", url.Values{})
	html := table()
	copies(html, "Covers and backgrounds also in the cache", "1<")
	copies(html, "Uploads, attachments and screenshots", "1<")
	copies(html, "Long texts", "1<")
	copies(html, "People on several titles", "1<")
	if !strings.Contains(html, "Clean up duplicate pictures") {
		t.Error("no button to clean up")
	}
	if _, err := os.Stat(cached(cover)); err != nil || same(cached(hero), cached(actor)) {
		t.Fatal("checking changed something")
	}

	c.do("POST", "/admin/duplicates", url.Values{"fix": {"1"}})
	if _, err := os.Stat(cached(cover)); err == nil {
		t.Error("the second copy of the cover is still there")
	}
	if _, err := os.Stat(saved); err != nil {
		t.Error("the saved cover is gone")
	}
	if !same(cached(hero), cached(actor)) || same(cached(hero), cached(other)) {
		t.Error("identical pictures don't share a file, or different ones do")
	}
	if same(mine[0], mine[1]) {
		t.Error("people's own files were changed")
	}
	for _, u := range []string{hero, actor} {
		if w := c.do("GET", "/cache?u="+url.QueryEscape(u), nil); !bytes.Equal(w.Body.Bytes(), face) {
			t.Errorf("%s isn't shown any more", u)
		}
	}
	html = table()
	copies(html, "Covers and backgrounds also in the cache", "<span")
	copies(html, "Voice actor pictures", "<span")
	if strings.Contains(html, "Clean up duplicate pictures") {
		t.Error("nothing left to clean up, but the button is there")
	}

	// a damaged saved cover doesn't cost the good copy
	put(saved, []byte("broken"))
	put(cached(cover), art)
	if _, err := c.srv.(*Server).Cleanup(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cached(cover)); err != nil {
		t.Error("the only good copy was removed")
	}
}
