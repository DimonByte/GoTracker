package web_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
)

func TestSubscriptions(t *testing.T) {
	c, st, u := newClient(t)
	soon := time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	add := func(v url.Values) int {
		v.Set("action", "save")
		return c.do("POST", "/subscriptions", v).Code
	}
	if add(url.Values{"name": {"Netflix <b>"}, "price": {"12,99"}, "currency": {"eur"}, "every": {"1"}, "unit": {"month"}, "renews": {soon}, "remind": {"3"}, "for": {"movie", "tv", "nonsense"}, "url": {"www.netflix.com/account"}, "notes": {"shared"}}) >= 400 {
		t.Fatal("not saved")
	}
	for _, bad := range []url.Values{{"name": {""}}, {"name": {"x"}, "url": {"javascript:alert(1)"}}, {"name": {"x"}, "price": {"NaN"}}, {"name": {"x"}, "renews": {"tomorrow"}}} {
		add(bad)
	}
	l := st.Subscriptions(u.ID)
	if len(l) != 1 || *l[0].Price != 12.99 || l[0].Currency != "EUR" || len(l[0].For) != 2 || l[0].URL != "https://www.netflix.com/account" {
		t.Fatalf("%+v", l)
	}
	b := c.do("GET", "/subscriptions", nil).Body.String()
	if !strings.Contains(b, "12.99 EUR") || strings.Contains(b, "Netflix <b>") {
		t.Error("the page is wrong")
	}
	// one reminder for each renewal
	for range 2 {
		b = c.do("GET", "/notifications.json", nil).Body.String()
	}
	if n := strings.Count(b, "renews on "+soon); n != 1 {
		t.Error("reminders:", n, b)
	}
	// another account sees and changes nothing
	o, _ := st.CreateUser("other", "password123", false)
	if len(st.Subscriptions(o.ID)) != 0 || st.DeleteSubscription(o.ID, l[0].ID) != nil || len(st.Subscriptions(u.ID)) != 1 {
		t.Error("another account reached it")
	}
	x := *l[0]
	x.UserID = o.ID
	if st.SaveSubscription(&x) == nil {
		t.Error("another account changed it")
	}

	// first among a movie's links, and not for a book
	_ = st.SaveSubscription(&core.Subscription{UserID: u.ID, Name: "Crunchyroll", For: []core.MediaType{core.Anime}, Remind: -1})
	page := func(k core.MediaType) string {
		m := &core.Media{Type: k, Title: "Paper Moons", Extra: map[string]string{"links": `[{"site":"Crunchyroll","url":"https://www.crunchyroll.com/series/1","type":"streaming"}]`}}
		_ = st.SaveMedia(m)
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
		_ = st.UpdateEntry(e)
		return c.do("GET", "/entry/"+itoa(e.ID), nil).Body.String()
	}
	if b := page(core.Anime); !strings.Contains(b, "Your subscriptions") || strings.Count(b, `href="https://www.crunchyroll.com/series/1"`) != 1 {
		t.Error("the anime doesn't show Crunchyroll once")
	}
	if strings.Contains(page(core.Book), "Your subscriptions") {
		t.Error("a book offers Netflix")
	}
	if b := c.do("GET", "/export/subscriptions", nil).Body.String(); !strings.Contains(b, "12.99,EUR,1,month") {
		t.Error(b)
	}
}
