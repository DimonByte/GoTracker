package web

import (
	"context"
	apis "gotracker/internal/apis"
	"gotracker/internal/core"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (s *Server) anilistRedirect(r *http.Request) string {
	if v := strings.TrimSpace(s.Store.GetSetting("anilist_redirect_url")); v != "" {
		return v
	}
	scheme := "http"
	if isHTTPS(r) { // also behind a reverse proxy, where the address AniList sends you back to must match
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/oauth/anilist/callback"
}

func (s *Server) anilistStart(w http.ResponseWriter, r *http.Request) {
	id := s.Store.GetSetting("anilist_client_id")
	if id == "" || s.Store.GetSetting("anilist_client_secret") == "" {
		redirectMsg(w, r, "/data#sync", "", "An admin needs to add the AniList API client (ID + secret) in Data Providers → My sync & accounts → Account sync for everyone first.")
		return
	}
	state := core.RandomToken(18)
	// the state ties the AniList reply to this signed-in user (CSRF protection)
	putOnce("oauth|"+state, itoa(s.currentUser(r).ID), 10*time.Minute)
	q := url.Values{"client_id": {id}, "redirect_uri": {s.anilistRedirect(r)}, "response_type": {"code"}, "state": {state}}
	http.Redirect(w, r, "https://anilist.co/api/v2/oauth/authorize?"+q.Encode(), http.StatusSeeOther)
}

func (s *Server) anilistCallback(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if st := r.URL.Query().Get("state"); st == "" || takeOnce("oauth|"+st) != itoa(u.ID) {
		redirectMsg(w, r, "/data#sync", "", "AniList login expired or was tampered with — try again.")
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		redirectMsg(w, r, "/data#sync", "", "AniList: "+e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	tok, name, err := apis.AniListExchangeCode(ctx, s.Store.GetSetting("anilist_client_id"), s.Store.GetSetting("anilist_client_secret"), s.anilistRedirect(r), r.URL.Query().Get("code"))
	if err != nil {
		redirectMsg(w, r, "/data#sync", "", err.Error())
		return
	}
	acc := &core.SyncAccount{UserID: u.ID, Provider: "anilist", Username: name, Token: tok, Push: true}
	if old, err := s.Store.GetSyncAccount(u.ID, "anilist"); err == nil && name == "" {
		acc.Username = old.Username
	}
	_ = s.Store.SaveSyncAccount(acc)
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Detail: "connected AniList account " + name})
	redirectMsg(w, r, "/data#sync", "Connected to AniList as "+name+" — two-way sync is on.", "")
}
