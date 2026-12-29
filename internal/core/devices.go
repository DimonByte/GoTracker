package core

import "strings"

// Signed-in devices (Settings → Account): every session a person has open,
// when it was last used and from where, so old ones can be signed out; and a
// short history of sign-ins, failed ones included.

// DeviceSession is one signed-in browser or app.
type DeviceSession struct {
	ID        string // the start of the token's hash (never the token)
	Created   string
	Expires   string
	LastSeen  string
	IP        string
	UserAgent string
}

// SignIn is one sign-in attempt.
type SignIn struct {
	At        string
	OK        bool
	IP        string
	UserAgent string
}

const sessionIDLen = 16

// SessionID is the ID ListSessions shows for a raw session token.
func SessionID(tok string) string {
	h := hashToken(tok)
	if len(h) > sessionIDLen {
		h = h[:sessionIDLen]
	}
	return h
}

// ListSessions are the user's sessions that haven't expired, the most recently used first.
func (s *Store) ListSessions(userID int64) []DeviceSession {
	rows, err := s.DB.Query(`SELECT substr(token_hash,1,?), created_at, expires_at, last_seen, ip, user_agent FROM sessions
		WHERE user_id=? AND expires_at > datetime('now') ORDER BY CASE WHEN last_seen='' THEN created_at ELSE last_seen END DESC`, sessionIDLen, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []DeviceSession
	for rows.Next() {
		var d DeviceSession
		if rows.Scan(&d.ID, &d.Created, &d.Expires, &d.LastSeen, &d.IP, &d.UserAgent) == nil {
			if d.LastSeen == "" {
				d.LastSeen = d.Created
			}
			out = append(out, d)
		}
	}
	return out
}

// SessionSeen records that a session was just used, and from where.
func (s *Store) SessionSeen(tok, ip string) {
	_, _ = s.DB.Exec(`UPDATE sessions SET last_seen=?, ip=? WHERE token_hash=?`, Now(), ip, hashToken(tok))
}

// EndSession signs one of the user's sessions out, by its ID.
func (s *Store) EndSession(userID int64, id string) bool {
	if len(id) != sessionIDLen || strings.Trim(id, "0123456789abcdef") != "" {
		return false
	}
	res, err := s.DB.Exec(`DELETE FROM sessions WHERE user_id=? AND substr(token_hash,1,?)=?`, userID, sessionIDLen, id)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

// EndOtherSessions signs the user out everywhere but the session keepTok.
func (s *Store) EndOtherSessions(userID int64, keepTok string) int64 {
	res, err := s.DB.Exec(`DELETE FROM sessions WHERE user_id=? AND token_hash<>?`, userID, hashToken(keepTok))
	if err != nil {
		return 0
	}
	n, _ := res.RowsAffected()
	return n
}

// RecordSignIn adds to the user's sign-in history (the last 200 are kept).
func (s *Store) RecordSignIn(userID int64, ok bool, ip, ua string) {
	if len(ua) > 200 {
		ua = ua[:200]
	}
	_, _ = s.DB.Exec(`INSERT INTO sign_ins(user_id, at, ok, ip, user_agent) VALUES(?,?,?,?,?)`, userID, Now(), boolInt(ok), ip, ua)
	_, _ = s.DB.Exec(`DELETE FROM sign_ins WHERE user_id=? AND id NOT IN (SELECT id FROM sign_ins WHERE user_id=? ORDER BY id DESC LIMIT 200)`, userID, userID)
}

// SignIns is the user's sign-in history, the newest first.
func (s *Store) SignIns(userID int64, limit int) []SignIn {
	rows, err := s.DB.Query(`SELECT at, ok, ip, user_agent FROM sign_ins WHERE user_id=? ORDER BY id DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []SignIn
	for rows.Next() {
		var x SignIn
		var ok int
		if rows.Scan(&x.At, &ok, &x.IP, &x.UserAgent) == nil {
			x.OK = ok == 1
			out = append(out, x)
		}
	}
	return out
}

// DeviceName is a short name for a browser's user agent: "Firefox on Windows".
// i18n: text
func DeviceName(ua string) string {
	l := strings.ToLower(ua)
	browser := ""
	switch {
	case ua == "":
		return "Unknown device"
	case strings.Contains(l, "edg/"):
		browser = "Edge"
	case strings.Contains(l, "opr/") || strings.Contains(l, "opera"):
		browser = "Opera"
	case strings.Contains(l, "firefox/"):
		browser = "Firefox"
	case strings.Contains(l, "chrome/") || strings.Contains(l, "crios/"):
		browser = "Chrome"
	case strings.Contains(l, "safari/"):
		browser = "Safari"
	case strings.Contains(l, "curl/") || strings.Contains(l, "go-http") || strings.Contains(l, "python"):
		browser = "A script"
	default:
		browser = "A browser"
	}
	osName := ""
	switch {
	case strings.Contains(l, "tizen") || strings.Contains(l, "web0s") || strings.Contains(l, "smart-tv") || strings.Contains(l, "smarttv") || strings.Contains(l, "aft"):
		osName = "a TV"
	case strings.Contains(l, "android"):
		osName = "Android"
	case strings.Contains(l, "iphone"):
		osName = "iPhone"
	case strings.Contains(l, "ipad"):
		osName = "iPad"
	case strings.Contains(l, "windows"):
		osName = "Windows"
	case strings.Contains(l, "mac os") || strings.Contains(l, "macintosh"):
		osName = "Mac"
	case strings.Contains(l, "cros"):
		osName = "ChromeOS"
	case strings.Contains(l, "linux"):
		osName = "Linux"
	}
	if osName == "" {
		return browser
	}
	return browser + " on " + osName
}
