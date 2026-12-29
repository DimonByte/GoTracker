package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"gotracker/internal/core"
)

// The Play button can hold a link: the title's page on Netflix, Crunchyroll,
// a web reader… With files as well, the button is split: Play stays the main
// part and the link is a small part beside it.

// watchLinkView is the link as the entry page shows it.
type watchLinkView struct {
	core.WatchLink
	Verb string // "Watch on"
}

// i18n: text
func linkVerb(t core.MediaType) string {
	switch t.Info().ConsumeWord {
	case "read":
		return "Read on"
	case "play":
		return "Play on"
	case "listen":
		return "Listen on"
	}
	return "Watch on"
}

func (s *Server) watchLinkFor(e *core.Entry) *watchLinkView {
	l := s.Store.WatchLinkOf(e.ID)
	if l == nil {
		return nil
	}
	return &watchLinkView{WatchLink: *l, Verb: linkVerb(e.Media.Type)}
}

// cleanWatchURL checks a pasted address: a web page, https:// added when left out.
func cleanWatchURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !strings.Contains(u.Hostname(), ".") && u.Hostname() != "localhost" || len(raw) > 2000 {
		return nil, errors.New("That isn't a web address. Copy it from the browser's address bar, for example https://www.netflix.com/title/80182123")
	}
	if u.User != nil {
		return nil, errors.New("Leave the user name and password out of the address")
	}
	return u, nil
}

// siteName is what to call the site an address is on: "Netflix", or its host.
func siteName(u *url.URL) string {
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	base := func(h string) string { // "play.max.com" → "max.com"
		p := strings.Split(h, ".")
		if len(p) > 2 && !(len(p[len(p)-1]) == 2 && len(p[len(p)-2]) <= 3) {
			return strings.Join(p[len(p)-2:], ".")
		}
		return h
	}
	if strings.HasPrefix(host, "amazon.") || base(host) == "primevideo.com" {
		return "Prime Video"
	}
	for _, exact := range []bool{true, false} {
		for _, t := range core.AllTypes() {
			for _, site := range searchSites[t.Key] {
				su, err := url.Parse(site[1])
				if err != nil {
					continue
				}
				h := strings.TrimPrefix(su.Hostname(), "www.")
				if h == host || !exact && base(h) == base(host) {
					return site[0]
				}
			}
		}
	}
	return host
}

// entryWatchLink: POST /entry/{id}/watch-link — url and site (the name on the
// button, made from the address when empty); remove=1 takes the link off.
func (s *Server) entryWatchLink(w http.ResponseWriter, r *http.Request) {
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	back := fmt.Sprintf("/entry/%d", e.ID)
	if r.FormValue("remove") == "1" {
		if err := s.Store.SetWatchLink(e.ID, core.WatchLink{}); err != nil {
			redirectMsg(w, r, back, "", err.Error())
			return
		}
		redirectMsg(w, r, back, "Link removed", "")
		return
	}
	u, err := cleanWatchURL(r.FormValue("url"))
	if err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	site := strings.TrimSpace(r.FormValue("site"))
	if site == "" {
		site = siteName(u)
	}
	if rs := []rune(site); len(rs) > 40 {
		site = string(rs[:40])
	}
	if err := s.Store.SetWatchLink(e.ID, core.WatchLink{URL: u.String(), Site: site}); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	redirectMsg(w, r, back, linkVerb(e.Media.Type)+" "+site+" is on the button now", "")
}
