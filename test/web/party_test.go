package web_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// Everybody stands still while one page loads, and goes on when it's ready,
// when somebody presses play, or when it leaves.
func TestPartyWaits(t *testing.T) {
	c, st, u := newClient(t)
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "film.mp4"), []byte("x"), 0o600)
	st.SetSetting("media_roots", dir)
	m := &core.Media{Type: core.Movie, Title: "Harbour Film"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, LocalPath: dir}
	_ = st.UpdateEntry(e)
	var room struct{ Code string }
	w := c.do("POST", "/party", url.Values{"entry": {itoa(e.ID)}, "f": {"0"}})
	if json.Unmarshal(w.Body.Bytes(), &room) != nil || room.Code == "" {
		t.Fatal(w.Code, w.Body.String())
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { c.srv.ServeHTTP(w, r) }))
	defer srv.Close()
	type event struct {
		Type, Page    string
		Playing, Held bool
		Waiting       []string
	}
	join := func() (chan event, string, func()) {
		req, _ := http.NewRequest("GET", srv.URL+"/party/"+room.Code+"/events", nil)
		req.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != 200 {
			t.Fatal(err, res)
		}
		ch := make(chan event, 50)
		go func() {
			sc := bufio.NewScanner(res.Body)
			for sc.Scan() {
				if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
					var v event
					_ = json.Unmarshal([]byte(d), &v)
					ch <- v
				}
			}
		}()
		return ch, (<-ch).Page, func() { _ = res.Body.Close() }
	}
	ev, a, leaveA := join()
	defer leaveA()
	_, b, leaveB := join()
	expect := func(kind string, held bool) {
		t.Helper()
		for {
			select {
			case v := <-ev:
				if v.Type != kind {
					continue
				}
				if v.Held != held || held && len(v.Waiting) == 0 {
					t.Errorf("%+v", v)
				}
				return
			case <-time.After(5 * time.Second):
				t.Fatal("no ", kind)
			}
		}
	}
	state := func(do string) {
		c.do("POST", "/party/"+room.Code+"/state", url.Values{"action": {do}, "pos": {"5"}, "file": {"0"}})
	}
	wait := func(page, on string) int {
		return c.do("POST", "/party/"+room.Code+"/wait", url.Values{"page": {page}, "on": {on}}).Code
	}
	state("play")
	expect("play", false)
	wait(b, "1")
	expect("wait", true)
	wait(b, "0")
	expect("ready", false)
	wait(b, "1")
	expect("wait", true)
	state("play") // without them
	expect("play", false)
	wait(b, "0")
	wait(b, "1")
	expect("wait", true)
	leaveB()
	expect("ready", false)
	if wait("nobody", "1") != 404 || a == b {
		t.Error("a made-up page was accepted")
	}
}
