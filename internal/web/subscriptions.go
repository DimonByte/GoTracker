package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/providers/tmdb"
)

// Subscriptions: the services you pay for, what they cost and when they renew.
// They are typed in by you: GoTracker signs in nowhere and asks no site.
// The ones you have come first in "Where to watch" and in an entry's links.

// subService is a well-known service: its account page, a search there (the
// title goes at the end) and what it is for.
type subService struct {
	Name, Account, Search string
	For                   []core.MediaType
}

var (
	subScreen = []core.MediaType{core.Movie, core.TV, core.Anime}
	subAnime  = []core.MediaType{core.Anime}
	subMusic  = []core.MediaType{core.Music, core.Podcast}
	subBooks  = []core.MediaType{core.Book}
	subComics = []core.MediaType{core.Comic, core.Manga}
	subGames  = []core.MediaType{core.Game}
)

var subServices = []subService{
	{"Netflix", "https://www.netflix.com/account", "https://www.netflix.com/search?q=", subScreen},
	{"Amazon Prime Video", "https://www.primevideo.com/settings", "https://www.primevideo.com/search?phrase=", subScreen},
	{"Disney+", "https://www.disneyplus.com/account", "", subScreen},
	{"HBO Max", "https://www.hbomax.com", "", subScreen},
	{"Hulu", "https://secure.hulu.com/account", "https://www.hulu.com/search?q=", subScreen},
	{"Apple TV+", "https://tv.apple.com", "https://tv.apple.com/search?term=", subScreen},
	{"Paramount+", "https://www.paramountplus.com/account", "", subScreen},
	{"Peacock", "https://www.peacocktv.com/account", "", subScreen},
	{"MUBI", "https://mubi.com", "https://mubi.com/search/films?query=", []core.MediaType{core.Movie}},
	{"Crunchyroll", "https://www.crunchyroll.com/account", "https://www.crunchyroll.com/search?q=", subAnime},
	{"HIDIVE", "https://www.hidive.com", "", subAnime},
	{"YouTube Premium", "https://www.youtube.com/paid_memberships", "https://www.youtube.com/results?search_query=", []core.MediaType{core.Music, core.Podcast}},
	{"Spotify", "https://www.spotify.com/account", "https://open.spotify.com/search/", subMusic},
	{"Apple Music", "https://music.apple.com", "https://music.apple.com/search?term=", []core.MediaType{core.Music}},
	{"Audible", "https://www.audible.com/account", "https://www.audible.com/search?keywords=", subBooks},
	{"Kindle Unlimited", "https://www.amazon.com/kindle-dbs/ku/ku-central", "", subBooks},
	{"Kobo Plus", "https://www.kobo.com", "https://www.kobo.com/search?query=", subBooks},
	{"Marvel Unlimited", "https://www.marvel.com/unlimited", "", []core.MediaType{core.Comic}},
	{"DC Universe Infinite", "https://www.dcuniverseinfinite.com", "", []core.MediaType{core.Comic}},
	{"BookWalker", "https://bookwalker.jp", "", subComics},
	{"Xbox Game Pass", "https://account.microsoft.com/services", "https://www.xbox.com/search?q=", subGames},
	{"PlayStation Plus", "https://store.playstation.com", "https://store.playstation.com/search/", subGames},
	{"Nintendo Switch Online", "https://accounts.nintendo.com", "", subGames},
	{"EA Play", "https://www.ea.com/ea-play", "", subGames},
}

// serviceKey makes the names of one service alike: TMDB says "Disney Plus" or
// "Netflix Standard with Ads" where you wrote "Disney+" or "Netflix". A channel
// bought inside another service is a subscription of its own.
func serviceKey(name string) string {
	n := strings.ToLower(name)
	channel := ""
	for _, c := range []string{"amazon channel", "apple tv channel", "roku premium channel"} {
		if strings.Contains(n, c) {
			n, channel = strings.Replace(n, c, "", 1), c
		}
	}
	n = strings.ReplaceAll(n, "+", " plus ")
	var words []string
	for _, w := range strings.FieldsFunc(n, func(r rune) bool { return !('a' <= r && r <= 'z' || '0' <= r && r <= '9' || r > 127) }) {
		switch w {
		case "standard", "basic", "premium", "essential", "with", "ads", "the", "subscription":
			continue
		}
		words = append(words, w)
	}
	k := strings.Join(words, "")
	switch k {
	case "primevideo", "amazonprime", "prime":
		k = "amazonprimevideo"
	case "max":
		k = "hbomax"
	case "appletv":
		k = "appletvplus"
	}
	if k == "" {
		k = strings.ToLower(strings.TrimSpace(name))
	}
	return k + channel
}

func serviceOf(name string) *subService {
	k := serviceKey(name)
	for i := range subServices {
		if serviceKey(subServices[i].Name) == k {
			return &subServices[i]
		}
	}
	return nil
}

// subView is a subscription as the page shows it.
type subView struct {
	*core.Subscription
	Date   string
	Days   int    // until it renews or ends
	Search string // the service's search page
	Over   bool
	Soon   bool
}

func viewSubs(list []*core.Subscription, now time.Time) []subView {
	out := make([]subView, 0, len(list))
	for _, x := range list {
		v := subView{Subscription: x, Over: x.Ended(now)}
		if d := x.Next(now); !d.IsZero() {
			v.Date = d.Format("2006-01-02")
			t := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			v.Days = int(d.Sub(t).Hours() / 24)
			v.Soon = v.Days <= max(x.Remind, 3)
		}
		out = append(out, v)
	}
	return out
}

type subSum struct {
	Currency    string
	Month, Year float64
}

// subsPage: GET /subscriptions
func (s *Server) subsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	views := viewSubs(s.Store.Subscriptions(u.ID), time.Now())
	// what comes first is at the top; the ones without a day follow, then the ended ones
	rank := func(v subView) int {
		switch {
		case v.Over:
			return 2
		case v.Date == "":
			return 1
		}
		return 0
	}
	sort.SliceStable(views, func(i, j int) bool {
		if a, b := rank(views[i]), rank(views[j]); a != b {
			return a < b
		}
		return views[i].Date < views[j].Date
	})
	per := map[string]float64{}
	active := 0
	var next *subView
	for i, v := range views {
		if !v.Over {
			active++
		}
		if m := v.Monthly(); m > 0 {
			per[v.Currency] += m
		}
		if next == nil && v.Date != "" {
			next = &views[i]
		}
	}
	var sums []subSum
	for c, m := range per {
		sums = append(sums, subSum{c, m, m * 12})
	}
	sort.Slice(sums, func(i, j int) bool { return sums[i].Currency < sums[j].Currency })
	s.render(w, "subscriptions", s.page(r, "Subscriptions", "subscriptions", map[string]any{
		"Subs": views, "Active": active, "Sums": sums, "Next": next, "Services": subServices, "Blank": &core.Subscription{Every: 1, Unit: "month", Remind: 3, Currency: u.Settings.Currency}}))
}

// subsPost: POST /subscriptions — action save (id 0 = a new one) or delete.
func (s *Server) subsPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	const back = "/subscriptions"
	switch r.FormValue("action") {
	case "delete":
		if err := s.Store.DeleteSubscription(u.ID, id); err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		redirectMsg(w, r, back, "Subscription removed", "")
	case "save":
		x := &core.Subscription{UserID: u.ID}
		if id > 0 {
			var err error
			if x, err = s.Store.Subscription(u.ID, id); err != nil {
				http.NotFound(w, r)
				return
			}
		}
		x.Name, x.Plan = clipText(r.FormValue("name"), 80), clipText(r.FormValue("plan"), 80)
		x.Every, x.Unit = formInt(r, "every"), r.FormValue("unit")
		x.Ends = r.FormValue("ends") == "1"
		x.Remind = -1
		if v, err := strconv.Atoi(r.FormValue("remind")); err == nil {
			x.Remind = v
		}
		x.Price = nil
		if v := strings.ReplaceAll(strings.TrimSpace(r.FormValue("price")), ",", "."); v != "" {
			p, err := strconv.ParseFloat(v, 64)
			if err != nil || !(p >= 0 && p < 1e9) {
				redirectMsg(w, r, back, "", "The price has to be a number")
				return
			}
			x.Price = &p
		}
		x.Currency = strings.ToUpper(clipText(r.FormValue("currency"), 3))
		if x.Currency == "" {
			x.Currency = u.Settings.Currency
		}
		x.Renews = strings.TrimSpace(r.FormValue("renews"))
		if x.Renews != "" {
			if d, err := time.Parse("2006-01-02", x.Renews); err != nil || d.Year() < 1990 || d.Year() > 2200 {
				redirectMsg(w, r, back, "", "That isn't a date")
				return
			}
		}
		x.For = nil
		for _, k := range r.Form["for"] {
			if t := core.MediaType(k); t.Valid() {
				x.For = append(x.For, t)
			}
		}
		// (left out of the form while they are locked in the vault)
		if _, ok := r.Form["url"]; ok {
			x.URL = strings.TrimSpace(r.FormValue("url"))
			if x.URL != "" && !strings.Contains(x.URL, "://") {
				x.URL = "https://" + x.URL
			}
			if p, err := url.Parse(x.URL); x.URL != "" && (err != nil || p.Host == "" || p.Scheme != "https" && p.Scheme != "http" || len(x.URL) > 1000) {
				redirectMsg(w, r, back, "", "The link has to be a web address")
				return
			}
		}
		if _, ok := r.Form["notes"]; ok {
			x.Notes = clipText(r.FormValue("notes"), 2000)
		}
		if err := s.Store.SaveSubscription(x); err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		redirectMsg(w, r, back, "Saved", "")
	default:
		redirectMsg(w, r, back, "", "Unknown action")
	}
}

func clipText(v string, n int) string {
	v = strings.TrimSpace(v)
	if r := []rune(v); len(r) > n {
		v = string(r[:n])
	}
	return v
}

// ringSubscriptions tells about subscriptions that renew or end soon (with
// the reminders, whenever the bell asks for news).
func (s *Server) ringSubscriptions(u *core.User) {
	if !notifyWanted(u, "subscription") {
		return
	}
	now := time.Now()
	for _, v := range viewSubs(s.Store.SubscriptionsToAnnounce(u.ID, now), now) {
		title := fmt.Sprintf(uiText("%s renews on %s"), v.Name, v.Date)
		if v.Ends {
			title = fmt.Sprintf(uiText("%s ends on %s"), v.Name, v.Date)
		}
		n := core.Notification{Kind: "subscription", Title: title, Link: "/subscriptions"}
		if v.Price != nil && !v.Ends {
			n.Body = fmt.Sprintf("%.2f %s", *v.Price, v.Currency)
		}
		_, _ = s.Store.AddNotification(u.ID, n, fmt.Sprintf("subscription:%d:%s", v.ID, v.Date))
	}
}

// mySubs lists the services somebody has for a title: a link the metadata gave
// for it, else the service's own search. known holds the title's links.
func (s *Server) mySubs(u *core.User, m *core.Media, known []extLink) []extLink {
	var out []extLink
	now := time.Now()
	for _, x := range s.Store.Subscriptions(u.ID) {
		if !x.Has(m.Type) || x.Ended(now) {
			continue
		}
		l := extLink{Site: x.Name, Kind: "search"}
		k := serviceKey(x.Name)
		for _, o := range known {
			if serviceKey(o.Site) == k {
				l.URL, l.Kind = o.URL, "streaming"
				break
			}
		}
		if sv := serviceOf(x.Name); l.URL == "" && sv != nil && sv.Search != "" {
			if q := url.QueryEscape(m.Title); strings.HasSuffix(sv.Search, "/") {
				l.URL = sv.Search + url.PathEscape(m.Title)
			} else {
				l.URL = sv.Search + q
			}
		}
		if l.URL == "" && !core.IsEncrypted(x.URL) {
			l.URL, l.Kind = x.URL, "account"
		}
		if l.URL != "" {
			out = append(out, l)
		}
	}
	return out
}

// myProviders are the places TMDB lists for a title that you subscribe to.
func (s *Server) myProviders(u *core.User, m *core.Media, list []tmdb.WatchProvider) []map[string]string {
	var links []map[string]string
	_ = json.Unmarshal([]byte(m.Extra["links"]), &links)
	var known []extLink
	for _, l := range links {
		if strings.HasPrefix(l["url"], "https://") || strings.HasPrefix(l["url"], "http://") {
			known = append(known, extLink{l["site"], l["url"], l["type"]})
		}
	}
	out := []map[string]string{}
	for _, mine := range s.mySubs(u, m, known) {
		for _, p := range list {
			if (p.Kind == "stream" || p.Kind == "free" || p.Kind == "ads") && serviceKey(p.Name) == serviceKey(mine.Site) {
				out = append(out, map[string]string{"Name": mine.Site, "Logo": p.Logo, "URL": mine.URL})
				break
			}
		}
	}
	return out
}
