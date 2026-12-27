package web_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// The internet switch and who can connect are separate.
func TestOnlineSwitch(t *testing.T) {
	c, st, _ := newClient(t)
	t.Cleanup(func() { meta.SetOffline(false) })
	status := func() (out struct {
		Mode   string
		Online bool
	}) {
		if err := json.Unmarshal(c.do("GET", "/net/status", nil).Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := status()
	if !before.Online {
		t.Fatal("should start online")
	}
	c.do("POST", "/net/online", url.Values{}) // an unticked box sends nothing
	if now := status(); now.Online || now.Mode != before.Mode || !meta.Offline() {
		t.Fatalf("off: %+v", now)
	}
	if b := c.do("GET", "/", nil).Body.String(); !strings.Contains(b, `data-online="0"`) {
		t.Error("the button doesn't show it")
	}
	c.do("POST", "/net/mode", url.Values{"mode": {"offline"}}) // the old third choice
	c.do("POST", "/net/online", url.Values{"online": {"1"}})
	if now := status(); !now.Online || meta.Offline() {
		t.Fatalf("on: %+v", now)
	}
	o, _ := secondUser(t, c, st, "mika", false)
	o.do("POST", "/net/online", url.Values{})
	if meta.Offline() {
		t.Error("someone who isn't an admin turned it off")
	}
}

// Only plain numbered series are accepted unseen.
func TestAcceptSureOrders(t *testing.T) {
	c, st, u := newClient(t)
	add := func(typ core.MediaType, title, date string) {
		m := &core.Media{Type: typ, Title: title, ReleaseDate: date}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range [][2]string{
		{"ONIMAI", "2021-01-01"}, {"ONIMAI 2", "2022-01-01"}, {"ONIMAI 3", "2023-01-01"}, // sure
		{"Gapfall 1", "2011-01-01"}, {"Gapfall 3", "2013-01-01"}, // 2 is missing
		{"Backwards 1", "2015-01-01"}, {"Backwards 2", "2012-01-01"}, // came out the other way round
		{"Spicy Season 1", "2008-01-01"}, {"Spicy Season 2", "2009-01-01"}, {"Spicy OVA", "2010-01-01"}, // an extra
	} {
		add(core.Anime, x[0], x[1])
	}
	if b := c.do("GET", "/watch-orders", nil).Body.String(); !strings.Contains(b, "Accept 1 sure one<") {
		t.Error("the button should offer one")
	}
	c.do("POST", "/watch-orders/accept-sure", url.Values{})
	os := st.WatchOrders(u.ID)
	if len(os) != 1 || os[0].Name != "ONIMAI" || len(os[0].Items) != 3 {
		t.Fatalf("accepted: %+v", os)
	}
	if b := c.do("GET", "/watch-orders", nil).Body.String(); strings.Contains(b, "accept-sure") {
		t.Error("the button stays with nothing left to accept")
	}
}

// Refreshing one panel answers in words, without sending the page elsewhere.
func TestRefreshOnePart(t *testing.T) {
	c, st, u := newClient(t)
	e := addTitle(t, st, u, "No Links", nil, core.Current, 0)
	w := c.do("POST", "/entry/"+itoa(e.ID)+"/refresh", url.Values{})
	if w.Header().Get("Location") != "" || !strings.Contains(w.Body.String(), "no linked source") {
		t.Errorf("%d %s %s", w.Code, w.Header().Get("Location"), w.Body)
	}
	if b := c.do("GET", "/entry/"+itoa(e.ID), nil).Body.String(); !strings.Contains(b, `data-part="spread"`) {
		t.Error("nothing for the script to replace")
	}
}

// The quick links stay in a library without a background picture.
func TestQuickLinksWithoutBanner(t *testing.T) {
	c, st, u := newClient(t)
	addTitle(t, st, u, "Plain", nil, core.Current, 0)
	if b := c.do("GET", "/library/anime", nil).Body.String(); !strings.Contains(b, `class="lib-quick"`) {
		t.Error("no quick links")
	}
}
