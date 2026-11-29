package core

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 TOTP is defined with HMAC-SHA1 (every authenticator app uses it); HMAC-SHA1 is not affected by SHA-1 collisions
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Two-factor authentication with an authenticator app (TOTP, RFC 6238:
// HMAC-SHA1, 30-second steps, 6 digits) plus one-time recovery codes.

// TOTPState is stored in users.totp.
type TOTPState struct {
	Secret   string   `json:"secret,omitempty"`   // base32
	Enabled  bool     `json:"enabled,omitempty"`  // false while being set up
	Recovery []string `json:"recovery,omitempty"` // sha256 hex of unused recovery codes
	LastStep int64    `json:"last_step,omitempty"`
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret returns a random 160-bit secret in base32.
func NewTOTPSecret() string {
	b := make([]byte, 20)
	rand.Read(b)
	return b32.EncodeToString(b)
}

func totpAt(secret string, step int64) (string, error) {
	if step < 0 {
		return "", fmt.Errorf("invalid time step")
	}
	key, err := b32.DecodeString(strings.ToUpper(strings.ReplaceAll(secret, " ", "")))
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step)) // #nosec G115 -- step is checked to be non-negative above
	h := hmac.New(sha1.New, key)
	h.Write(msg[:])
	sum := h.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000), nil
}

// TOTPCode returns the current code (used by tests).
func TOTPCode(secret string, t time.Time) string {
	c, _ := totpAt(secret, t.Unix()/30)
	return c
}

// checkTOTP verifies a code within ±1 step and returns the matched step.
func checkTOTP(secret, code string, now time.Time) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	step := now.Unix() / 30
	for _, d := range []int64{0, -1, 1} {
		if c, err := totpAt(secret, step+d); err == nil && subtle.ConstantTimeCompare([]byte(c), []byte(code)) == 1 {
			return step + d, true
		}
	}
	return 0, false
}

// TOTPURI is the otpauth:// link authenticator apps understand (also as a QR code).
func TOTPURI(secret, account string) string {
	return "otpauth://totp/" + url.PathEscape("GoTracker:"+account) + "?secret=" + secret + "&issuer=GoTracker&algorithm=SHA1&digits=6&period=30"
}

func hashCode(c string) string {
	c = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(c), "-", ""), " ", ""))
	h := sha256.Sum256([]byte("gotracker-recovery:" + c))
	return hex.EncodeToString(h[:])
}

// GetTOTP loads a user's two-factor state.
func (s *Store) GetTOTP(userID int64) TOTPState {
	var raw string
	_ = s.DB.QueryRow(`SELECT totp FROM users WHERE id=?`, userID).Scan(&raw)
	var st TOTPState
	_ = json.Unmarshal([]byte(raw), &st)
	return st
}

func (s *Store) saveTOTP(userID int64, st TOTPState) error {
	raw := ""
	if st.Secret != "" {
		b, _ := json.Marshal(st) // #nosec G117 -- the TOTP secret must be stored to verify codes; it lives in the (optionally encrypted) database only
		raw = string(b)
	}
	_, err := s.DB.Exec(`UPDATE users SET totp=? WHERE id=?`, raw, userID)
	return err
}

// TOTPEnabled reports whether two-factor login is on for the user.
func (s *Store) TOTPEnabled(userID int64) bool { return s.GetTOTP(userID).Enabled }

// StartTOTP creates a new (not yet active) secret for setup.
func (s *Store) StartTOTP(userID int64) (string, error) {
	st := s.GetTOTP(userID)
	if st.Enabled {
		return "", fmt.Errorf("two-factor login is already on")
	}
	st = TOTPState{Secret: NewTOTPSecret()}
	return st.Secret, s.saveTOTP(userID, st)
}

// ConfirmTOTP activates two-factor login when code matches the pending secret and
// returns fresh recovery codes (shown to the user once).
func (s *Store) ConfirmTOTP(userID int64, code string) ([]string, error) {
	st := s.GetTOTP(userID)
	if st.Secret == "" || st.Enabled {
		return nil, fmt.Errorf("start the setup first")
	}
	step, ok := checkTOTP(st.Secret, code, time.Now())
	if !ok {
		return nil, fmt.Errorf("that code didn't match — check the time on your phone and try again")
	}
	codes := make([]string, 8)
	st.Recovery = nil
	for i := range codes {
		b := make([]byte, 5)
		rand.Read(b)
		c := strings.ToLower(b32.EncodeToString(b))
		codes[i] = c[:4] + "-" + c[4:]
		st.Recovery = append(st.Recovery, hashCode(codes[i]))
	}
	st.Enabled, st.LastStep = true, step
	return codes, s.saveTOTP(userID, st)
}

// VerifyTOTP checks a login code or a recovery code (which is then used up).
func (s *Store) VerifyTOTP(userID int64, code string) bool {
	st := s.GetTOTP(userID)
	if !st.Enabled {
		return false
	}
	if step, ok := checkTOTP(st.Secret, code, time.Now()); ok {
		if step <= st.LastStep {
			return false // each code works once
		}
		st.LastStep = step
		_ = s.saveTOTP(userID, st)
		return true
	}
	h := hashCode(code)
	for i, r := range st.Recovery {
		if subtle.ConstantTimeCompare([]byte(r), []byte(h)) == 1 {
			st.Recovery = append(st.Recovery[:i], st.Recovery[i+1:]...)
			_ = s.saveTOTP(userID, st)
			return true
		}
	}
	return false
}

// RecoveryCodesLeft counts unused recovery codes.
func (s *Store) RecoveryCodesLeft(userID int64) int { return len(s.GetTOTP(userID).Recovery) }

// DisableTOTP turns two-factor login off (admin reset, or the user with a code).
func (s *Store) DisableTOTP(userID int64) error { return s.saveTOTP(userID, TOTPState{}) }
