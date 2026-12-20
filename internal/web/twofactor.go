package web

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Two-factor login. After the password is accepted for a user with 2FA on, the
// browser gets a short-lived "pending" cookie and is asked for the 6-digit code
// (or a recovery code). The password is held in memory only until then, so the
// personal vault can still be unlocked at sign-in.

type pending2FA struct {
	userID   int64
	password string
	next     string
	remember string
	expires  time.Time
}

var (
	pendMu  sync.Mutex
	pending = map[string]*pending2FA{}
)

const twoFACookie = "gt_2fa"

func addPending(p *pending2FA) string {
	pendMu.Lock()
	defer pendMu.Unlock()
	for k, v := range pending {
		if time.Now().After(v.expires) {
			delete(pending, k)
		}
	}
	tok := core.RandomToken(24)
	pending[tok] = p
	return tok
}

func takePending(tok string, remove bool) *pending2FA {
	pendMu.Lock()
	defer pendMu.Unlock()
	p := pending[tok]
	if p == nil || time.Now().After(p.expires) {
		delete(pending, tok)
		return nil
	}
	if remove {
		delete(pending, tok)
	}
	return p
}

// begin2FA is called by loginPost when the account has two-factor login on.
func (s *Server) begin2FA(w http.ResponseWriter, r *http.Request, u *core.User, password, next string) {
	tok := addPending(&pending2FA{userID: u.ID, password: password, next: next, remember: r.FormValue("remember"), expires: time.Now().Add(5 * time.Minute)})
	http.SetCookie(w, &http.Cookie{Name: twoFACookie, Value: tok, Path: "/login", HttpOnly: true, SameSite: http.SameSiteStrictMode, // #nosec G124 -- Secure is set whenever the site is served over HTTPS; a local http:// install would never get a Secure cookie back
		Secure: isHTTPS(r), MaxAge: 300})
	redirect(w, r, "/login/2fa")
}

func (s *Server) login2FAPage(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(twoFACookie)
	if err != nil || takePending(c.Value, false) == nil {
		redirectMsg(w, r, "/login", "", "Sign in again — the two-factor step expired.")
		return
	}
	p := s.page(r, "Two-factor sign-in", "", nil)
	p.Bare = true
	s.render(w, "login2fa", p)
}

func (s *Server) login2FAPost(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		http.Error(w, "bad origin", 403)
		return
	}
	c, err := r.Cookie(twoFACookie)
	if err != nil {
		redirect(w, r, "/login")
		return
	}
	p := takePending(c.Value, false)
	if p == nil {
		redirectMsg(w, r, "/login", "", "Sign in again — the two-factor step expired.")
		return
	}
	key := "2fa|" + clientIP(r) + "|" + itoa(p.userID)
	if s.tooManyFails(key) {
		takePending(c.Value, true)
		redirectMsg(w, r, "/login", "", "Too many wrong codes — wait 15 minutes and sign in again.")
		return
	}
	if !s.Store.VerifyTOTP(p.userID, r.FormValue("code")) {
		s.recordFail(key)
		redirectMsg(w, r, "/login/2fa", "", "That code didn't work. Use the current code from your authenticator app, or one of your recovery codes.")
		return
	}
	takePending(c.Value, true)
	http.SetCookie(w, &http.Cookie{Name: twoFACookie, Value: "", Path: "/login", MaxAge: -1, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode}) // #nosec G124 -- Secure is set whenever the site is served over HTTPS; a local http:// install would never get a Secure cookie back
	u, err := s.Store.GetUser(p.userID)
	if err != nil {
		redirect(w, r, "/login")
		return
	}
	if err := s.setSessionFor(w, r, u, p.remember); err != nil {
		core.RecordError(err.Error())
		http.Error(w, genericErr, 500)
		return
	}
	_ = s.Store.UnlockVault(u.ID, p.password)
	if left := s.Store.RecoveryCodesLeft(u.ID); left <= 2 {
		redirectMsg(w, r, "/settings#account", "", "You have only "+itoa(int64(left))+" recovery codes left — create new ones in Settings → Account.")
		return
	}
	redirect(w, r, p.next)
}

// ---------- settings ----------

func (s *Server) settings2FAStart(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if _, err := s.Store.StartTOTP(u.ID); err != nil {
		redirectMsg(w, r, "/settings#account", "", err.Error())
		return
	}
	redirect(w, r, "/settings?2fa=setup#account")
}

func (s *Server) settings2FAConfirm(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	codes, err := s.Store.ConfirmTOTP(u.ID, r.FormValue("code"))
	if err != nil {
		redirectMsg(w, r, "/settings?2fa=setup#account", "", err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "web", Detail: "turned on two-factor login"})
	p := s.page(r, "Recovery codes", "settings", map[string]any{"Codes": codes})
	s.render(w, "recovery", p)
}

func (s *Server) settings2FADisable(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if _, err := s.Store.Authenticate(u.Username, r.FormValue("password")); err != nil {
		redirectMsg(w, r, "/settings#account", "", "Wrong password.")
		return
	}
	if s.Store.TOTPEnabled(u.ID) && !s.Store.VerifyTOTP(u.ID, r.FormValue("code")) {
		redirectMsg(w, r, "/settings#account", "", "That code didn't work.")
		return
	}
	_ = s.Store.DisableTOTP(u.ID)
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "web", Detail: "turned off two-factor login"})
	redirectMsg(w, r, "/settings#account", "Two-factor login is off.", "")
}

// settings2FAData is merged into the settings page data.
func (s *Server) settings2FAData(u *core.User, r *http.Request) map[string]any {
	st := s.Store.GetTOTP(u.ID)
	d := map[string]any{"On": st.Enabled, "Left": len(st.Recovery)}
	if !st.Enabled && st.Secret != "" && r.URL.Query().Get("2fa") == "setup" {
		// group the secret in fours so it's easy to type into an app
		var b strings.Builder
		for i, c := range st.Secret {
			if i > 0 && i%4 == 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(c)
		}
		d["Setup"] = true
		d["Secret"] = b.String()
		d["URI"] = core.TOTPURI(st.Secret, u.Username)
		d["URIEsc"] = url.QueryEscape(core.TOTPURI(st.Secret, u.Username))
	}
	return d
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// ---------- short-lived server-side values (instead of cookies) ----------

type onceVal struct {
	v   string
	exp time.Time
}

var (
	onceMu sync.Mutex
	once   = map[string]onceVal{}
)

// putOnce stores a value that can be read once within ttl.
func putOnce(key, v string, ttl time.Duration) {
	onceMu.Lock()
	defer onceMu.Unlock()
	for k, x := range once {
		if time.Now().After(x.exp) {
			delete(once, k)
		}
	}
	once[key] = onceVal{v, time.Now().Add(ttl)}
}

// takeOnce returns and forgets a value stored with putOnce ("" if missing/expired).
func takeOnce(key string) string {
	onceMu.Lock()
	defer onceMu.Unlock()
	x, ok := once[key]
	delete(once, key)
	if !ok || time.Now().After(x.exp) {
		return ""
	}
	return x.v
}

// sessionKey identifies the browser session (a hash, never the token itself).
func sessionKey(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	h := sha256.Sum256([]byte(c.Value))
	return hex.EncodeToString(h[:])
}
