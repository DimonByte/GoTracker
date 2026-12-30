package web_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gotracker/internal/cast"
	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// A TV gets one file through its own address, without an account, and only
// while casting lasts.
func TestCastToTV(t *testing.T) {
	c, st, u := newClient(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Film.mp4"), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &core.Media{Type: core.Movie, Title: "Film"}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current, LocalPath: dir}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	host := httptest.NewServer(c.srv)
	defer host.Close()
	was := ListenAddr
	ListenAddr = strings.TrimPrefix(host.URL, "http://")
	defer func() { ListenAddr = was }()

	link := regexp.MustCompile(`<CurrentURI>([^<]+)</CurrentURI>`)
	got, addr := "", ""
	tv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `<root><device><friendlyName>TV</friendlyName><UDN>tv</UDN><serviceList><service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><controlURL>/c</controlURL></service></serviceList></device></root>`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		if x := link.FindSubmatch(b); x != nil {
			addr = string(x[1])
			req, _ := http.NewRequest(http.MethodGet, addr, nil)
			req.Header.Set("Range", "bytes=2-4")
			if res, err := http.DefaultClient.Do(req); err == nil {
				b, _ := io.ReadAll(res.Body)
				_ = res.Body.Close()
				got = strconv.Itoa(res.StatusCode) + " " + string(b)
			}
		}
	}))
	defer tv.Close()
	dev, err := cast.Describe(context.Background(), tv.URL, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"device": {"tv"}, "entry": {strconv.FormatInt(e.ID, 10)}, "f": {"0"}}
	if w := c.do("POST", "/cast/play", form); w.Code != 404 {
		t.Error("a device nobody found was used", w.Code)
	}
	CastFound(dev)
	if w := c.do("POST", "/cast/play", form); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if got != "206 234" {
		t.Errorf("the TV got %q", got)
	}
	if h, _, _ := net.SplitHostPort(strings.TrimPrefix(strings.SplitAfter(addr, "/cast")[0], "http://")); h != "127.0.0.1" {
		t.Error(addr)
	}
	open := func(a string) int {
		res, err := http.Get(a) // #nosec G107 -- the test's own server
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	if x := open(host.URL + "/cast/file/abc/video.mp4"); x != 404 {
		t.Error("a wrong code opened something", x)
	}
	// an admin takes something away while the TV plays: the file stops
	_ = st.SetSetting("media_roots", dir)
	if x := open(addr); x != 200 {
		t.Fatal("the TV can't open it", x)
	}
	if _, err := st.DB.Exec(`UPDATE users SET is_admin=0 WHERE id=?`, u.ID); err != nil {
		t.Fatal(err)
	}
	for name, l := range map[string]core.Limits{"no playing": {MaxAge: -1, Off: map[string]bool{core.FeatPlay: true}}, "an age limit": {MaxAge: 6, HideUnrated: true}} {
		if err := st.SetLimits(u.ID, l); err != nil {
			t.Fatal(err)
		}
		if x := open(addr); x != 404 {
			t.Errorf("%s: the TV still gets the file (%d)", name, x)
		}
		if w := c.do("POST", "/cast/do", url.Values{"action": {"play"}}); w.Code < 300 {
			t.Errorf("%s: casting went on: %d", name, w.Code)
		}
	}
	if w := c.do("POST", "/cast/play", form); w.Code < 300 {
		t.Error("the age limit doesn't stop casting", w.Code)
	}
	_ = st.SetLimits(u.ID, core.Limits{MaxAge: -1})
	if x := open(addr); x != 200 {
		t.Error("nothing is limited any more", x)
	}
	_ = st.SetSetting("media_roots", "")
	if x := open(addr); x != 404 {
		t.Error("the folder isn't theirs any more, but the TV gets the file", x)
	}
	if _, err := st.DB.Exec(`UPDATE users SET is_admin=1 WHERE id=?`, u.ID); err != nil {
		t.Fatal(err)
	}
	// from another address than the TV's
	r := httptest.NewRequest("GET", strings.TrimPrefix(addr, host.URL), nil)
	r.RemoteAddr = "192.168.1.50:1234"
	w := httptest.NewRecorder()
	c.srv.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Error("another device opened the TV's address", w.Code)
	}
	if w := c.do("POST", "/cast/do", url.Values{"action": {"stop"}}); w.Code != 200 {
		t.Error(w.Code, w.Body)
	}
	if x := open(addr); x != 404 {
		t.Error("the address still works after casting stopped", x)
	}
	_ = st.SetSetting("cast_off", "1")
	if w := c.do("GET", "/cast/devices", nil); w.Code != 403 {
		t.Error("casting is off, but devices are looked for", w.Code)
	}
}
