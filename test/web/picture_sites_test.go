package web_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// pictures answers every request with a picture, or sends it on to another site.
type pictures struct {
	asked
	sendTo atomic.Value // string
}

func (p *pictures) RoundTrip(r *http.Request) (*http.Response, error) {
	_, _ = p.asked.RoundTrip(r)
	h, code := http.Header{"Content-Type": {"image/jpeg"}}, 200
	if to, _ := p.sendTo.Load().(string); to != "" && !strings.HasPrefix(to, "https://"+r.URL.Host) {
		h.Set("Location", to)
		code = 302
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 500))), Request: r}, nil
}

func servePictures(t *testing.T) *pictures {
	p := &pictures{}
	useWeb(t, p)
	return p
}

// Every site with titles of its own says where its pictures are, so none can
// be asked for them while it is off.
func TestEverySiteHasItsPictureServers(t *testing.T) {
	_, st, _ := newClient(t)
	known := map[string]bool{"ao3": true, "omdb": true} // no pictures come from these
	for _, u := range []string{"https://cdn.anidb.net/x", "https://s4.anilist.co/x", "https://m.media-amazon.com/x", "https://cf.geekdo-images.com/x",
		"https://comicvine.gamespot.com/x", "https://www.giantbomb.com/x", "https://books.google.com/x", "https://assets.hardcover.app/x", "https://images.igdb.com/x",
		"https://is1-ssl.mzstatic.com/x", "https://cdn.myanimelist.net/x", "https://media.kitsu.app/x", "https://cdn-images-1.listennotes.com/x", "https://cdn.mangabaka.org/x",
		"https://uploads.mangadex.org/x", "https://cdn.mangaupdates.com/x", "https://static.metron.cloud/x", "https://cdn.modrinth.com/x", "https://coverartarchive.org/x",
		"https://covers.openlibrary.org/x", "https://images.pcgamingwiki.com/x", "https://media.rawg.io/x", "https://i.scdn.co/x", "https://shared.akamai.steamstatic.com/x",
		"https://cdn2.steamgriddb.com/x", "https://image.tmdb.org/x", "https://media.trakt.tv/x", "https://artworks.thetvdb.com/x", "https://static.tvmaze.com/x", "https://t.vndb.org/x",
		"https://upload.wikimedia.org/x", "https://lain.bgm.tv/x"} {
		keys := meta.PictureSites(u)
		if len(keys) == 0 {
			t.Errorf("%s belongs to no site", u)
		}
		for _, k := range keys {
			known[k] = true
		}
	}
	for _, p := range meta.NewRegistry(st.GetSetting).All() {
		if _, local := p.(interface{ Local() string }); !local && !known[p.Key()] {
			t.Errorf("%s has no picture servers in meta/picture_sites.go", p.Key())
		}
	}
	for _, u := range []string{"https://example.com/x", "https://notanilist.co/x", "https://anilist.co.example.com/x", "::"} {
		if k := meta.PictureSites(u); k != nil {
			t.Errorf("%s belongs to %v", u, k)
		}
	}
}

// A saved title's pictures aren't fetched again from a site that was turned
// off since; the copies already here are still shown.
func TestPicturesOfASiteThatIsOff(t *testing.T) {
	c, st, u := newClient(t)
	const cover, face = "https://s4.anilist.co/cover.jpg", "https://s4.anilist.co/face.jpg"
	at := addSaved(t, st, u, cover, face)
	pics, dir, ctx := servePictures(t), t.TempDir(), context.Background()
	get := func(ctx context.Context, u string) error { _, err := meta.DownloadImage(ctx, u, dir, "c"); return err }
	quiet := func(why string) {
		t.Helper()
		if h := pics.take(); len(h) > 0 {
			t.Errorf("%s: asked %v", why, h)
		}
	}
	if err := get(ctx, cover); err != nil || len(pics.take()) != 1 {
		t.Fatalf("on: %v", err)
	}
	_ = os.MkdirAll(st.CacheDir(), 0o750)
	// a copy that is already here
	have, err := meta.DownloadImage(ctx, face, st.CacheDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	pics.take()

	_ = st.SetSetting("provider_disabled_anilist", "1")
	if get(ctx, cover) == nil {
		t.Error("downloaded while off")
	}
	m := &core.Media{CoverURL: cover, BackdropURL: cover}
	meta.CacheImages(ctx, m, dir)
	if w := c.do("GET", "/cache?u="+url.QueryEscape(face), nil); w.Body.Len() != 500 {
		t.Errorf("the copy that is here isn't shown: %d", w.Code)
	}
	if w := c.do("GET", "/cache?strict=1&u="+url.QueryEscape(cover), nil); w.Code != 404 {
		t.Errorf("a missing picture: %d", w.Code)
	}
	c.do("GET", at, nil)
	for _, job := range []string{"/admin/cache/refresh", "/admin/images/cache-all"} {
		c.do("POST", job, url.Values{})
	}
	time.Sleep(500 * time.Millisecond)
	quiet("off for the server")
	if _, err := os.Stat(filepath.Join(st.CacheDir(), filepath.FromSlash(have))); err != nil {
		t.Error("a refresh lost the old copy")
	}
	// sent on to the site by another one
	pics.sendTo.Store(cover)
	if get(ctx, "https://example.com/a.jpg") == nil {
		t.Error("followed to a site that is off")
	}
	if h := pics.take(); len(h) != 1 || h[0] != "example.com" {
		t.Errorf("redirect: asked %v", h)
	}
	pics.sendTo.Store("")

	// off for one person only; a shared server needs one of its sites on
	_ = st.SetSetting("provider_disabled_anilist", "0")
	mine := meta.WithUser(ctx, nil, map[string]bool{"anilist": true, "mal": true})
	if get(mine, cover) == nil || get(ctx, cover) != nil {
		t.Error("a person's own switch")
	}
	_ = st.SetSetting("provider_disabled_jikan", "0")
	if get(mine, "https://cdn.myanimelist.net/a.jpg") != nil {
		t.Error("Jikan is on, so MyAnimeList's pictures are allowed")
	}
}

func addSaved(t *testing.T, st *core.Store, u *core.User, cover, face string) string {
	return lookupTitle(t, st, u, &core.Media{Type: core.Anime, Title: "Saved before", CoverURL: cover, Cast: []core.Person{{Name: "A", Image: face}}})
}

// With the picture cache off the browser asks the sites itself: not one that
// is off, for the server or for the person.
func TestCacheOffKeepsToTheSwitches(t *testing.T) {
	c, st, u := newClient(t)
	const face = "https://s4.anilist.co/face.jpg"
	at := addSaved(t, st, u, "", face)
	servePictures(t)
	c.do("POST", "/admin/cache", url.Values{"cache_keep_library": {"on"}}) // cache off
	t.Cleanup(func() { c.do("POST", "/admin/cache", url.Values{"image_cache": {"on"}}) })
	direct := func() bool { return strings.Contains(c.do("GET", at, nil).Body.String(), `src="`+face) }
	if !direct() {
		t.Fatal("on: the browser should load it itself")
	}
	_ = st.SetSetting("provider_disabled_anilist", "1")
	if direct() {
		t.Error("off for the server, but the page sends the browser there")
	}
	_ = st.SetSetting("provider_disabled_anilist", "0")
	c.do("POST", "/settings/providers", url.Values{}) // every site off for me
	if direct() {
		t.Error("off for me, but the page sends the browser there")
	}
}
