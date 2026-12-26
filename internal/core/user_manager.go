package core

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// SessionTTL is how long a login lasts.
const SessionTTL = 30 * 24 * time.Hour

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// RandomToken returns a URL-safe random token.
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("no secure random numbers: " + err.Error()) // never hand out a guessable token
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// ValidateUsername checks usernames.
func ValidateUsername(u string) error {
	if len(u) < 2 || len(u) > 32 {
		return errors.New("username must be 2-32 characters")
	}
	for _, r := range u {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return errors.New("username may only contain letters, digits, _ - .")
		}
	}
	return nil
}

// ValidatePassword checks password strength.
func ValidatePassword(p string) error {
	if len(p) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if len(p) > 72 {
		return errors.New("password must be at most 72 characters")
	}
	return nil
}

// UserCount returns the number of accounts.
func (s *Store) UserCount() int {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM users`).Scan(&n)
	return n
}

// CreateUser creates an account.
func (s *Store) CreateUser(username, password string, admin bool) (*User, error) {
	username = strings.TrimSpace(username)
	if err := ValidateUsername(username); err != nil {
		return nil, err
	}
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return nil, err
	}
	st := DefaultUserSettings()
	sj, _ := json.Marshal(st)
	res, err := s.DB.Exec(`INSERT INTO users(username,password_hash,is_admin,settings,created_at) VALUES(?,?,?,?,?)`, username, string(h), admin, string(sj), Now())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, errors.New("that username is taken")
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetUser(id)
}

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	var sj, pj string
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.IsAdmin, &sj, &u.CreatedAt, &pj); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	_ = json.Unmarshal([]byte(sj), &u.Settings)
	_ = json.Unmarshal([]byte(pj), &u.Profile)
	u.Settings.Normalize()
	return u, nil
}

const userCols = `id,username,password_hash,is_admin,settings,created_at,profile`

// GetUser loads a user by id.
func (s *Store) GetUser(id int64) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id))
}

// GetUserByName loads a user by username.
func (s *Store) GetUserByName(name string) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT `+userCols+` FROM users WHERE username=?`, name))
}

// ListUsers returns all users.
func (s *Store) ListUsers() ([]*User, error) {
	rows, err := s.DB.Query(`SELECT ` + userCols + ` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

// dummyHash is used to equalise timing for unknown usernames.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("gotracker-dummy-password"), 12)

// Authenticate checks credentials.
func (s *Store) Authenticate(username, password string) (*User, error) {
	u, err := s.GetUserByName(strings.TrimSpace(username))
	if err != nil {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return nil, errors.New("invalid username or password")
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, errors.New("invalid username or password")
	}
	return u, nil
}

// SetPassword changes a password and logs out other sessions.
func (s *Store) SetPassword(userID int64, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(`UPDATE users SET password_hash=? WHERE id=?`, string(h), userID); err != nil {
		return err
	}
	_, err = s.DB.Exec(`DELETE FROM sessions WHERE user_id=?`, userID)
	return err
}

// SetAdmin toggles admin rights.
func (s *Store) SetAdmin(userID int64, admin bool) error {
	_, err := s.DB.Exec(`UPDATE users SET is_admin=? WHERE id=?`, admin, userID)
	return err
}

// DeleteUser removes a user and all their data.
func (s *Store) DeleteUser(userID int64) error {
	_, err := s.DB.Exec(`DELETE FROM users WHERE id=?`, userID)
	if err == nil {
		_, _ = s.DB.Exec(`DELETE FROM media WHERE id NOT IN (SELECT media_id FROM entries)`)
	}
	return err
}

// SaveUserSettings stores preferences.
func (s *Store) SaveUserSettings(userID int64, st UserSettings) error {
	st.Normalize()
	b, _ := json.Marshal(st)
	_, err := s.DB.Exec(`UPDATE users SET settings=? WHERE id=?`, string(b), userID)
	return err
}

// CreateSession starts a login session and returns the raw cookie token.
func (s *Store) CreateSession(userID int64, ua string) (string, error) {
	return s.CreateSessionTTL(userID, ua, SessionTTL)
}

// CreateSessionTTL starts a login session that lasts ttl.
func (s *Store) CreateSessionTTL(userID int64, ua string, ttl time.Duration) (string, error) {
	tok := RandomToken(32)
	if len(ua) > 200 {
		ua = ua[:200]
	}
	_, err := s.DB.Exec(`INSERT INTO sessions(token_hash,user_id,created_at,expires_at,user_agent) VALUES(?,?,?,?,?)`,
		hashToken(tok), userID, Now(), time.Now().UTC().Add(ttl).Format("2006-01-02 15:04:05"), ua)
	return tok, err
}

// SessionUser resolves a session cookie token.
func (s *Store) SessionUser(tok string) (*User, error) {
	var uid int64
	err := s.DB.QueryRow(`SELECT user_id FROM sessions WHERE token_hash=? AND expires_at > datetime('now')`, hashToken(tok)).Scan(&uid)
	if err != nil {
		return nil, ErrNotFound
	}
	return s.GetUser(uid)
}

// DeleteSession logs out.
func (s *Store) DeleteSession(tok string) {
	_, _ = s.DB.Exec(`DELETE FROM sessions WHERE token_hash=?`, hashToken(tok))
}

// APIToken is a personal access token (only the prefix is shown after creation).
type APIToken struct {
	ID        int64
	Name      string
	Prefix    string
	CreatedAt string
	LastUsed  string
}

// CreateAPIToken returns the raw token (shown once).
func (s *Store) CreateAPIToken(userID int64, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		name = "API token"
	}
	tok := "gt_" + RandomToken(30)
	_, err := s.DB.Exec(`INSERT INTO api_tokens(user_id,name,token_hash,prefix,created_at) VALUES(?,?,?,?,?)`, userID, name, hashToken(tok), tok[:10], Now())
	return tok, err
}

// ListAPITokens lists a user's tokens.
func (s *Store) ListAPITokens(userID int64) []APIToken {
	rows, err := s.DB.Query(`SELECT id,name,prefix,created_at,last_used FROM api_tokens WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []APIToken
	for rows.Next() {
		var t APIToken
		if err := rows.Scan(&t.ID, &t.Name, &t.Prefix, &t.CreatedAt, &t.LastUsed); err != nil {
			continue
		}
		out = append(out, t)
	}
	return out
}

// DeleteAPIToken revokes a token.
func (s *Store) DeleteAPIToken(userID, id int64) {
	_, _ = s.DB.Exec(`DELETE FROM api_tokens WHERE id=? AND user_id=?`, id, userID)
}

// APITokenUser resolves a bearer token.
func (s *Store) APITokenUser(tok string) (*User, error) {
	var uid, id int64
	if err := s.DB.QueryRow(`SELECT id,user_id FROM api_tokens WHERE token_hash=?`, hashToken(tok)).Scan(&id, &uid); err != nil {
		return nil, ErrNotFound
	}
	_, _ = s.DB.Exec(`UPDATE api_tokens SET last_used=? WHERE id=?`, Now(), id)
	return s.GetUser(uid)
}
