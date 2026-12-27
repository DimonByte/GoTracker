package web

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"gotracker/internal/apis"
	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// pushChange sends a saved change to every service the user linked with Push
// ticked: Trakt, Simkl, MDBList, a webhook. In the background, one at a time.
func (s *Server) pushChange(old, e *core.Entry) {
	if e == nil || e.Media == nil {
		return
	}
	s.bumpRev(e.UserID)
	c := apis.PushChange{}
	cp := *e
	c.Entry = &cp
	if old != nil {
		c.OldStatus, c.OldProgress, c.OldScore = old.Status, old.Progress, old.Score
		if old.Status == e.Status && old.Progress == e.Progress && sameScore(old.Score, e.Score) {
			return // nothing a service keeps changed
		}
	}
	var accs []core.SyncAccount
	for _, a := range s.Store.SyncAccounts(e.UserID) {
		switch a.Provider {
		case "traktonline", "simkl", "mdblist", "webhook":
			if a.Push && !core.IsEncrypted(a.Token) { // locked notes: the token can't be read until you sign in
				accs = append(accs, a)
			}
		}
	}
	if len(accs) == 0 {
		return
	}
	go func() {
		pushMu.Lock()
		defer pushMu.Unlock()
		for _, a := range accs {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			var err error
			switch a.Provider {
			case "traktonline":
				err = s.withTrakt(ctx, a, func(tok string) error {
					return apis.TraktPush(ctx, s.Store.GetSetting("trakt_client_id"), tok, c)
				})
			case "simkl":
				err = apis.SimklPush(ctx, s.Store.GetSetting("simkl_client_id"), a.Token, c)
			case "mdblist":
				err = apis.MDBListPush(ctx, a.Token, c)
			case "webhook":
				err = apis.WebhookPush(ctx, a.Username, c)
			}
			cancel()
			if err != nil {
				log.Printf("push to %s (%s): %s", a.Provider, core.LogSafe(c.Entry.Media.Title), core.LogSafe(err.Error())) // #nosec G706 -- LogSafe strips control characters
				s.Store.MarkSynced(a.UserID, a.Provider, "push failed: "+err.Error())
			}
		}
	}()
}

var pushMu sync.Mutex

var traktMu sync.Mutex // one renewal at a time: a refresh token works once

// withTrakt runs do with the account's Trakt token. When Trakt says the sign-in
// has run out, it is renewed with the refresh token, saved, and do runs again.
func (s *Server) withTrakt(ctx context.Context, a core.SyncAccount, do func(token string) error) error {
	err := do(a.Token)
	if a.Token == "" || !apis.SignInExpired(err) {
		return err
	}
	traktMu.Lock()
	defer traktMu.Unlock()
	now, gerr := s.Store.GetSyncAccount(a.UserID, a.Provider)
	if gerr != nil || core.IsEncrypted(now.Token) || core.IsEncrypted(now.Refresh) {
		return err
	}
	if now.Token != a.Token { // renewed by another push meanwhile
		return do(now.Token)
	}
	old := fmt.Sprintf("trakt_refresh_%d", a.UserID)
	if now.Refresh == "" {
		now.Refresh = s.Store.GetSetting(old) // where it was kept before
	}
	tok, next, rerr := apis.TraktRefresh(ctx, s.Store.GetSetting("trakt_client_id"), s.Store.GetSetting("trakt_client_secret"), now.Refresh)
	if rerr != nil {
		return rerr
	}
	now.Token = tok
	if next != "" {
		now.Refresh = next
	}
	if serr := s.Store.SaveSyncAccount(now); serr != nil {
		return serr
	}
	_ = s.Store.SetSetting(old, "")
	return do(tok)
}

func sameScore(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// ---------- signing in to Trakt (device code) and Simkl (PIN) ----------

type deviceLogin struct {
	Provider, DeviceCode, UserCode, VerifyURL string
	Interval                                  int
	Expires                                   time.Time
}

var (
	loginMu sync.Mutex
	logins  = map[int64]*deviceLogin{} // user → the sign-in in progress
)

// syncConnect: GET /sync/{provider}/connect — asks the service for a code
// and shows it with the address to enter it at; the page then waits.
func (s *Server) syncConnect(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	prov := r.PathValue("provider")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	dl := &deviceLogin{Provider: prov}
	switch prov {
	case "traktonline":
		id := s.Store.GetSetting("trakt_client_id")
		if id == "" || s.Store.GetSetting("trakt_client_secret") == "" {
			redirectMsg(w, r, "/data#sync", "", "An admin needs to add the Trakt client ID (Data Providers) and secret (Account sync for everyone) first")
			return
		}
		var res struct {
			DeviceCode string `json:"device_code"`
			UserCode   string `json:"user_code"`
			URL        string `json:"verification_url"`
			Expires    int    `json:"expires_in"`
			Interval   int    `json:"interval"`
		}
		if err := meta.PostJSON(ctx, "https://api.trakt.tv/oauth/device/code", map[string]string{"client_id": id}, &res, map[string]string{"Content-Type": "application/json"}); err != nil {
			redirectMsg(w, r, "/data#sync", "", "Trakt: "+err.Error())
			return
		}
		dl.DeviceCode, dl.UserCode, dl.VerifyURL, dl.Interval, dl.Expires = res.DeviceCode, res.UserCode, res.URL, res.Interval, time.Now().Add(time.Duration(res.Expires)*time.Second)
	case "simkl":
		id := s.Store.GetSetting("simkl_client_id")
		if id == "" {
			redirectMsg(w, r, "/data#sync", "", "An admin needs to add a Simkl client ID first (Account sync for everyone)")
			return
		}
		var res struct {
			UserCode string `json:"user_code"`
			URL      string `json:"verification_url"`
			Expires  int    `json:"expires_in"`
			Interval int    `json:"interval"`
		}
		if err := meta.GetJSON(ctx, "https://api.simkl.com/oauth/pin?client_id="+url.QueryEscape(id), &res, nil); err != nil {
			redirectMsg(w, r, "/data#sync", "", "Simkl: "+err.Error())
			return
		}
		dl.UserCode, dl.VerifyURL, dl.Interval, dl.Expires = res.UserCode, res.URL, res.Interval, time.Now().Add(time.Duration(res.Expires)*time.Second)
	default:
		http.NotFound(w, r)
		return
	}
	if dl.Interval < 2 {
		dl.Interval = 5
	}
	if !strings.HasPrefix(dl.VerifyURL, "https://") {
		dl.VerifyURL = map[string]string{"traktonline": "https://trakt.tv/activate", "simkl": "https://simkl.com/pin"}[prov]
	}
	loginMu.Lock()
	logins[u.ID] = dl
	loginMu.Unlock()
	name := map[string]string{"traktonline": "Trakt", "simkl": "Simkl"}[prov]
	s.render(w, "connect", s.page(r, "Connect "+name, "data", map[string]any{"Name": name, "Login": dl}))
}

// syncConnectPoll: POST /sync/{provider}/connect/poll — has the user entered
// the code yet? Saves the token on the account when they have.
func (s *Server) syncConnectPoll(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	loginMu.Lock()
	dl := logins[u.ID]
	loginMu.Unlock()
	if dl == nil || dl.Provider != r.PathValue("provider") || time.Now().After(dl.Expires) {
		writeJSON(w, 410, map[string]string{"error": "the code ran out; start again"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	token, refresh := "", ""
	switch dl.Provider {
	case "traktonline":
		body := map[string]string{"code": dl.DeviceCode, "client_id": s.Store.GetSetting("trakt_client_id"), "client_secret": s.Store.GetSetting("trakt_client_secret")}
		var res struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		}
		if err := meta.PostJSON(ctx, "https://api.trakt.tv/oauth/device/token", body, &res, map[string]string{"Content-Type": "application/json"}); err != nil || res.AccessToken == "" {
			writeJSON(w, 200, map[string]any{"waiting": true}) // 400 = not yet
			return
		}
		token, refresh = res.AccessToken, res.RefreshToken
	case "simkl":
		var res struct {
			Result      string `json:"result"`
			AccessToken string `json:"access_token"`
		}
		data, err := meta.Do(ctx, "GET", "https://api.simkl.com/oauth/pin/"+url.PathEscape(dl.UserCode)+"?client_id="+url.QueryEscape(s.Store.GetSetting("simkl_client_id")), nil, nil)
		if err != nil || json.Unmarshal(data, &res) != nil || res.AccessToken == "" {
			writeJSON(w, 200, map[string]any{"waiting": true})
			return
		}
		token = res.AccessToken
	}
	a, err := s.Store.GetSyncAccount(u.ID, dl.Provider)
	if err != nil {
		a = &core.SyncAccount{UserID: u.ID, Provider: dl.Provider}
	}
	a.Token, a.Refresh, a.Push = token, refresh, true
	if err := s.Store.SaveSyncAccount(a); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	_ = s.Store.SetSetting(fmt.Sprintf("trakt_refresh_%d", u.ID), "") // where it was kept before
	loginMu.Lock()
	delete(logins, u.ID)
	loginMu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}
