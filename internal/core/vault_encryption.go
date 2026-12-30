package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"

	"golang.org/x/crypto/scrypt"
)

// Per-user vault: when a user enables it, their private data (entry notes, tags
// and linked-account tokens) is stored encrypted with AES-256-GCM using a key
// derived from their password (scrypt). Other users are never affected.
// The key only lives in memory while the user is signed in; if the password is
// lost (or an admin resets it) the encrypted data cannot be recovered.

const encPrefix = "enc:v1:"

// ErrVaultLocked means the user's key is not in memory (sign in again / unlock).
var ErrVaultLocked = errors.New("your private vault is locked — unlock it in Settings → Privacy")

type vaultInfo struct {
	Enabled bool   `json:"enabled"`
	Salt    string `json:"salt"`
	Check   string `json:"check"`
}

type vaultKeys struct {
	mu      sync.RWMutex
	keys    map[int64][]byte
	enabled map[int64]bool
}

var vault = &vaultKeys{keys: map[int64][]byte{}, enabled: map[int64]bool{}}

func deriveKey(password string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(password), salt, 1<<15, 8, 1, 32)
}

func seal(key []byte, plain string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	ct := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return encPrefix + base64.RawStdEncoding.EncodeToString(ct), nil
}

func unseal(key []byte, s string) (string, error) {
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(s, encPrefix))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	pt, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	return string(pt), err
}

// IsEncrypted reports whether a stored value is vault ciphertext.
func IsEncrypted(s string) bool { return strings.HasPrefix(s, encPrefix) }

// encField encrypts a value for the user if their vault is enabled and unlocked.
// Values that are already ciphertext (read while locked) pass through untouched.
func encField(userID int64, v string) string {
	if v == "" || IsEncrypted(v) {
		return v
	}
	vault.mu.RLock()
	en, key := vault.enabled[userID], vault.keys[userID]
	vault.mu.RUnlock()
	if !en || key == nil {
		return v
	}
	if out, err := seal(key, v); err == nil {
		return out
	}
	return v
}

// decField decrypts a value when the key is available; otherwise it is returned as-is.
func decField(userID int64, v string) string {
	if !IsEncrypted(v) {
		return v
	}
	vault.mu.RLock()
	key := vault.keys[userID]
	vault.mu.RUnlock()
	if key == nil {
		return v
	}
	if out, err := unseal(key, v); err == nil {
		return out
	}
	return v
}

func (s *Store) loadVault(userID int64) vaultInfo {
	var raw string
	_ = s.DB.QueryRow(`SELECT vault FROM users WHERE id=?`, userID).Scan(&raw)
	var vi vaultInfo
	_ = json.Unmarshal([]byte(raw), &vi)
	vault.mu.Lock()
	vault.enabled[userID] = vi.Enabled
	vault.mu.Unlock()
	return vi
}

// loadAllVaults caches which users have a vault (called on open).
func (s *Store) loadAllVaults() {
	rows, err := s.DB.Query(`SELECT id FROM users`)
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			continue
		}
		ids = append(ids, id)
	}
	_ = rows.Close()
	for _, id := range ids {
		s.loadVault(id)
	}
}

// VaultState reports whether the user's vault is on and whether it is unlocked.
func (s *Store) VaultState(userID int64) (enabled, unlocked bool) {
	vault.mu.RLock()
	defer vault.mu.RUnlock()
	return vault.enabled[userID], vault.keys[userID] != nil
}

// UnlockVault checks the password and keeps the key in memory.
func (s *Store) UnlockVault(userID int64, password string) error {
	vi := s.loadVault(userID)
	if !vi.Enabled {
		return nil
	}
	salt, _ := base64.RawStdEncoding.DecodeString(vi.Salt)
	key, err := deriveKey(password, salt)
	if err != nil {
		return err
	}
	if pt, err := unseal(key, vi.Check); err != nil || pt != "gotracker-vault" {
		return errors.New("wrong password for the vault")
	}
	vault.mu.Lock()
	vault.keys[userID] = key
	vault.mu.Unlock()
	// anything saved while the vault was locked (an import or sync running in
	// the background) could only be stored as it came: encrypt it now
	if err := s.recryptUser(userID, true); err != nil {
		log.Printf("vault: encrypting data saved while locked failed: %v", err)
	}
	return nil
}

// forgetVault drops what memory holds about an account's vault, so a new
// account never gets the key of a deleted one that had the same number.
func forgetVault(userID int64) {
	vault.mu.Lock()
	delete(vault.enabled, userID)
	delete(vault.keys, userID)
	vault.mu.Unlock()
}

// LockVault forgets the key (on sign-out).
func (s *Store) LockVault(userID int64) {
	vault.mu.Lock()
	delete(vault.keys, userID)
	vault.mu.Unlock()
}

// EnableVault turns encryption on for one user and encrypts their existing private data.
func (s *Store) EnableVault(userID int64, password string) error {
	u, err := s.GetUser(userID)
	if err != nil {
		return err
	}
	if _, err := s.Authenticate(u.Username, password); err != nil {
		return errors.New("wrong password")
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := deriveKey(password, salt)
	if err != nil {
		return err
	}
	check, _ := seal(key, "gotracker-vault")
	vi := vaultInfo{Enabled: true, Salt: base64.RawStdEncoding.EncodeToString(salt), Check: check}
	b, _ := json.Marshal(vi)
	if _, err := s.Backup("pre-vault-" + u.Username); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`UPDATE users SET vault=? WHERE id=?`, string(b), userID); err != nil {
		return err
	}
	vault.mu.Lock()
	vault.enabled[userID], vault.keys[userID] = true, key
	vault.mu.Unlock()
	return s.recryptUser(userID, true)
}

// DisableVault decrypts the user's data and turns encryption off.
func (s *Store) DisableVault(userID int64, password string) error {
	if err := s.UnlockVault(userID, password); err != nil {
		return err
	}
	if err := s.recryptUser(userID, false); err != nil {
		return err
	}
	_, _ = s.DB.Exec(`UPDATE users SET vault='' WHERE id=?`, userID)
	vault.mu.Lock()
	vault.enabled[userID] = false
	delete(vault.keys, userID)
	vault.mu.Unlock()
	return nil
}

// ChangeVaultPassword re-encrypts with a key from the new password (old must be unlocked).
func (s *Store) ChangeVaultPassword(userID int64, newPassword string) error {
	en, unlocked := s.VaultState(userID)
	if !en {
		return nil
	}
	if !unlocked {
		return ErrVaultLocked
	}
	if err := s.recryptUser(userID, false); err != nil {
		return err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := deriveKey(newPassword, salt)
	if err != nil {
		return err
	}
	check, _ := seal(key, "gotracker-vault")
	b, _ := json.Marshal(vaultInfo{Enabled: true, Salt: base64.RawStdEncoding.EncodeToString(salt), Check: check})
	_, _ = s.DB.Exec(`UPDATE users SET vault=? WHERE id=?`, string(b), userID)
	vault.mu.Lock()
	vault.keys[userID] = key
	vault.mu.Unlock()
	return s.recryptUser(userID, true)
}

// WipeVault is used when an admin resets a password: encrypted data is unrecoverable,
// so it is removed and the vault turned off.
func (s *Store) WipeVault(userID int64) int {
	_, _ = s.DB.Exec(`UPDATE entries SET review='' WHERE user_id=? AND review LIKE 'enc:v1:%'`, userID)
	res, _ := s.DB.Exec(`UPDATE entries SET notes=CASE WHEN notes LIKE 'enc:v1:%' THEN '' ELSE notes END,
		tags=CASE WHEN tags LIKE 'enc:v1:%' THEN '[]' ELSE tags END WHERE user_id=?`, userID)
	_, _ = s.DB.Exec(`UPDATE sync_accounts SET token='', refresh='' WHERE user_id=? AND (token LIKE 'enc:v1:%' OR refresh LIKE 'enc:v1:%')`, userID)
	_, _ = s.DB.Exec(`UPDATE inventory SET location=CASE WHEN location LIKE 'enc:v1:%' THEN '' ELSE location END,
		store=CASE WHEN store LIKE 'enc:v1:%' THEN '' ELSE store END,
		notes=CASE WHEN notes LIKE 'enc:v1:%' THEN '' ELSE notes END,
		lent_to=CASE WHEN lent_to LIKE 'enc:v1:%' THEN '' ELSE lent_to END WHERE user_id=?`, userID)
	_, _ = s.DB.Exec(`UPDATE subscriptions SET url=CASE WHEN url LIKE 'enc:v1:%' THEN '' ELSE url END,
		notes=CASE WHEN notes LIKE 'enc:v1:%' THEN '' ELSE notes END WHERE user_id=?`, userID)
	_, _ = s.DB.Exec(`UPDATE book_marks SET note=CASE WHEN note LIKE 'enc:v1:%' THEN '' ELSE note END,
		body=CASE WHEN body LIKE 'enc:v1:%' THEN '' ELSE body END WHERE user_id=?`, userID)
	_, _ = s.DB.Exec(`UPDATE users SET vault='' WHERE id=?`, userID)
	vault.mu.Lock()
	vault.enabled[userID] = false
	delete(vault.keys, userID)
	vault.mu.Unlock()
	n, _ := res.RowsAffected()
	return int(n)
}

// recryptUser rewrites the user's private columns encrypted (on=true) or in plain text.
func (s *Store) recryptUser(userID int64, on bool) error {
	vault.mu.RLock()
	key := vault.keys[userID]
	vault.mu.RUnlock()
	if key == nil {
		return ErrVaultLocked
	}
	conv := func(v string) (string, error) {
		if v == "" || v == "[]" {
			return v, nil
		}
		if on {
			if IsEncrypted(v) {
				return v, nil
			}
			return seal(key, v)
		}
		if !IsEncrypted(v) {
			return v, nil
		}
		return unseal(key, v)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT id, notes, tags, review FROM entries WHERE user_id=?`, userID)
	if err != nil {
		return err
	}
	type row struct {
		id                  int64
		notes, tags, review string
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.notes, &r.tags, &r.review); err != nil {
			continue
		}
		all = append(all, r)
	}
	_ = rows.Close()
	for _, r := range all {
		n, err1 := conv(r.notes)
		t, err2 := conv(r.tags)
		rv, err3 := conv(r.review)
		if err1 != nil || err2 != nil || err3 != nil {
			return errors.New("could not convert an entry — nothing was changed")
		}
		if _, err := tx.Exec(`UPDATE entries SET notes=?, tags=?, review=? WHERE id=?`, n, t, rv, r.id); err != nil {
			return err
		}
	}
	rows, err = tx.Query(`SELECT id, token, refresh FROM sync_accounts WHERE user_id=?`, userID)
	if err != nil {
		return err
	}
	var toks [][3]string
	for rows.Next() {
		var id, tok, ref string
		if err := rows.Scan(&id, &tok, &ref); err != nil {
			continue
		}
		toks = append(toks, [3]string{id, tok, ref})
	}
	_ = rows.Close()
	for _, t := range toks {
		v, err1 := conv(t[1])
		ref, err2 := conv(t[2])
		if err1 != nil || err2 != nil {
			return errors.New("could not convert a linked account — nothing was changed")
		}
		if _, err := tx.Exec(`UPDATE sync_accounts SET token=?, refresh=? WHERE id=?`, v, ref, t[0]); err != nil {
			return err
		}
	}
	// inventory: where a copy is kept, where it was bought, private notes, who has it
	rows, err = tx.Query(`SELECT id, location, store, notes, lent_to FROM inventory WHERE user_id=?`, userID)
	if err != nil {
		return err
	}
	var inv [][5]string
	for rows.Next() {
		var r [5]string
		if err := rows.Scan(&r[0], &r[1], &r[2], &r[3], &r[4]); err != nil {
			continue
		}
		inv = append(inv, r)
	}
	_ = rows.Close()
	for _, r := range inv {
		l, e1 := conv(r[1])
		st, e2 := conv(r[2])
		n, e3 := conv(r[3])
		who, e4 := conv(r[4])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
			return errors.New("could not convert an inventory item — nothing was changed")
		}
		if _, err := tx.Exec(`UPDATE inventory SET location=?, store=?, notes=?, lent_to=? WHERE id=?`, l, st, n, who, r[0]); err != nil {
			return err
		}
	}
	// subscriptions: the account page and private notes
	rows, err = tx.Query(`SELECT id, url, notes FROM subscriptions WHERE user_id=?`, userID)
	if err != nil {
		return err
	}
	var subs [][3]string
	for rows.Next() {
		var r [3]string
		if err := rows.Scan(&r[0], &r[1], &r[2]); err != nil {
			continue
		}
		subs = append(subs, r)
	}
	_ = rows.Close()
	for _, r := range subs {
		u, e1 := conv(r[1])
		n, e2 := conv(r[2])
		if e1 != nil || e2 != nil {
			return errors.New("could not convert a subscription — nothing was changed")
		}
		if _, err := tx.Exec(`UPDATE subscriptions SET url=?, notes=? WHERE id=?`, u, n, r[0]); err != nil {
			return err
		}
	}
	// highlights and notes in books
	rows, err = tx.Query(`SELECT id, body, note FROM book_marks WHERE user_id=?`, userID)
	if err != nil {
		return err
	}
	var marks [][3]string
	for rows.Next() {
		var r [3]string
		if err := rows.Scan(&r[0], &r[1], &r[2]); err != nil {
			continue
		}
		marks = append(marks, r)
	}
	_ = rows.Close()
	for _, r := range marks {
		b, e1 := conv(r[1])
		n, e2 := conv(r[2])
		if e1 != nil || e2 != nil {
			return errors.New("could not convert a highlight — nothing was changed")
		}
		if _, err := tx.Exec(`UPDATE book_marks SET body=?, note=? WHERE id=?`, b, n, r[0]); err != nil {
			return err
		}
	}
	return tx.Commit()
}
