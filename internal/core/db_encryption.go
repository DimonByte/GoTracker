package core

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/scrypt"
)

// Whole-database encryption ("encrypted database").
//
// The per-user vault encrypts private text (notes, reviews, tokens) but leaves the
// library itself readable so search, sorting and statistics work in SQL. With the
// encrypted database turned on, the ENTIRE database — every user's titles, statuses,
// scores, dates, history, activity, episode ratings, favourites, profiles and settings —
// is stored on disk as gotracker.db.enc (AES-256-GCM, key from the passphrase via
// scrypt). At start-up GoTracker decrypts it into memory; every change is written back
// encrypted within a couple of seconds and on shutdown. Backups are encrypted too.
// Nothing unencrypted is written to disk (except briefly while restoring a backup).
//
// File format: "GTDBENC1" | salt (16) | nonce (12) | AES-256-GCM(database bytes) — the
// magic is authenticated as additional data. Key: scrypt(passphrase, salt, 32768, 8, 1, 32).

// EncryptedDBName is the encrypted database file in the data folder.
const EncryptedDBName = "gotracker.db.enc"

var dbMagic = []byte("GTDBENC1")

// ErrWrongPassphrase is returned when the database passphrase is wrong.
var ErrWrongPassphrase = errors.New("wrong passphrase (or the encrypted database is damaged)")

type dbCrypt struct {
	mu   sync.Mutex
	key  []byte
	salt []byte
	pass string // kept in memory to open encrypted backups made with an older salt
	path string
	last int64 // total_changes() at the last save
	stop chan struct{}
	// closed is set (under mu) once the database is closing: a save the timer
	// starts after that is skipped instead of running on a closed database
	closed bool
	saved  time.Time
	err    error
}

// IsEncryptedDB reports whether the data folder holds an encrypted database.
func IsEncryptedDB(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, EncryptedDBName))
	return err == nil
}

func dbKey(pass string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(pass), salt, 32768, 8, 1, 32)
}

func sealDB(key, salt, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(dbMagic)+len(salt)+len(nonce)+len(plain)+gcm.Overhead())
	out = append(out, dbMagic...)
	out = append(out, salt...)
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, plain, dbMagic), nil
}

// openDB decrypts an encrypted database file, returning the plaintext, salt and key.
func openDB(data []byte, pass string) (plain, salt, key []byte, err error) {
	if len(data) < len(dbMagic)+16+12+16 || !bytes.Equal(data[:len(dbMagic)], dbMagic) {
		return nil, nil, nil, errors.New("not a GoTracker encrypted database")
	}
	salt = append([]byte(nil), data[len(dbMagic):len(dbMagic)+16]...)
	key, err = dbKey(pass, salt)
	if err != nil {
		return nil, nil, nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, nil, err
	}
	off := len(dbMagic) + 16
	nonce := data[off : off+gcm.NonceSize()]
	plain, err = gcm.Open(nil, nonce, data[off+gcm.NonceSize():], dbMagic)
	if err != nil {
		return nil, nil, nil, ErrWrongPassphrase
	}
	return plain, salt, key, nil
}

// DecryptDBFile decrypts an encrypted database (or encrypted backup) file.
func DecryptDBFile(path, pass string) ([]byte, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the encrypted database or one of its backups
	if err != nil {
		return nil, err
	}
	plain, _, _, err := openDB(data, pass)
	return plain, err
}

const memDSN = "file:gotracker-mem?mode=memory&_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_txlock=immediate"

// openMemory opens an in-memory database and loads plain into it.
func openMemory(plain []byte) (*sql.DB, error) {
	db, err := sql.Open("sqlite", memDSN)
	if err != nil {
		return nil, err
	}
	// one connection that never closes: closing it would drop the in-memory database
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	if len(plain) > 0 {
		// a database saved in WAL mode can't be opened in memory: switch the header
		// (file format bytes 18/19) back to the rollback journal
		if len(plain) > 20 && (plain[18] == 2 || plain[19] == 2) {
			plain[18], plain[19] = 1, 1
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			_ = db.Close()
			return nil, err
		}
		err = conn.Raw(func(dc any) error {
			d, ok := dc.(interface{ Deserialize([]byte) error })
			if !ok {
				return errors.New("this SQLite driver can't load a database into memory")
			}
			return d.Deserialize(plain)
		})
		_ = conn.Close()
		if err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// serialize returns the current database as bytes.
func (s *Store) serialize() ([]byte, error) {
	conn, err := s.DB.Conn(context.Background())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var out []byte
	err = conn.Raw(func(dc any) error {
		d, ok := dc.(interface{ Serialize() ([]byte, error) })
		if !ok {
			return errors.New("this SQLite driver can't serialize the database")
		}
		out, err = d.Serialize()
		return err
	})
	return out, err
}

// OpenEncrypted unlocks gotracker.db.enc with the passphrase and opens it in memory.
func OpenEncrypted(dataDir, pass string) (*Store, error) {
	for _, d := range []string{dataDir, filepath.Join(dataDir, "images"), filepath.Join(dataDir, "backups")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(dataDir, EncryptedDBName)
	plain, salt, key, err := openEncFile(path, pass)
	if err != nil {
		// a crash while saving, or a damaged file: the previous copy, if it opens
		// with the same passphrase (a wrong passphrase fails for both)
		p2, s2, k2, err2 := openEncFile(path+".prev", pass)
		if err2 != nil {
			if errors.Is(err2, ErrWrongPassphrase) {
				return nil, err2 // the previous copy is fine: the passphrase is what's wrong
			}
			return nil, err
		}
		log.Printf("database: %s could not be opened (%v); using the previous copy", EncryptedDBName, err)
		RecordError("The encrypted database file could not be opened after a crash, so the copy saved just before it was used. The last few seconds of changes may be missing.")
		if _, serr := os.Stat(path); serr == nil {
			_ = os.Rename(path, path+".damaged-"+time.Now().Format("20060102-150405"))
		}
		plain, salt, key = p2, s2, k2
	}
	db, err := openMemory(plain)
	for i := range plain {
		plain[i] = 0
	}
	if err != nil {
		return nil, err
	}
	s := &Store{DataDir: dataDir, Path: path, DB: db, enc: &dbCrypt{key: key, salt: salt, pass: pass, path: path, stop: make(chan struct{})}}
	if err := s.Migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	s.loadFolders()
	s.loadAllVaults()
	s.OrganizeImages()
	s.NormalizeAges()
	s.enc.last = s.totalChanges()
	go s.autosave()
	return s, nil
}

// Encrypted reports whether the whole database is encrypted.
func (s *Store) Encrypted() bool { return s.enc != nil }

// EncryptionStatus describes the last encrypted save, for Admin → Database.
func (s *Store) EncryptionStatus() (saved time.Time, err error) {
	if s.enc == nil {
		return time.Time{}, nil
	}
	s.enc.mu.Lock()
	defer s.enc.mu.Unlock()
	return s.enc.saved, s.enc.err
}

func (s *Store) totalChanges() int64 {
	var n int64
	_ = s.DB.QueryRow(`SELECT total_changes()`).Scan(&n)
	return n
}

// autosave writes the encrypted file a couple of seconds after changes.
func (s *Store) autosave() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.enc.stop:
			return
		case <-t.C:
			s.enc.mu.Lock()
			last, closed := s.enc.last, s.enc.closed
			s.enc.mu.Unlock()
			if closed {
				return
			}
			if n := s.totalChanges(); n != last {
				if err := s.Persist(); err != nil {
					log.Printf("saving encrypted database: %v", err)
				}
			}
		}
	}
}

// stopAutosave ends the autosave loop and makes later Persist calls no-ops; it
// waits for a save that is already running, so the database can be closed after.
func (s *Store) stopAutosave() {
	s.enc.mu.Lock()
	defer s.enc.mu.Unlock()
	if !s.enc.closed {
		s.enc.closed = true
		close(s.enc.stop)
	}
}

// Persist writes the in-memory database to disk, encrypted (no-op when not encrypted).
func (s *Store) Persist() error {
	if s.enc == nil {
		return nil
	}
	s.enc.mu.Lock()
	defer s.enc.mu.Unlock()
	if s.enc.closed {
		return nil
	}
	n := s.totalChanges()
	err := s.writeEncrypted(s.enc.path)
	s.enc.err = err
	if err == nil {
		s.enc.last, s.enc.saved = n, time.Now()
	}
	return err
}

// writeEncrypted serializes, encrypts and atomically writes the database to path.
func (s *Store) writeEncrypted(path string) error {
	plain, err := s.serialize()
	if err != nil {
		return err
	}
	out, err := sealDB(s.enc.key, s.enc.salt, plain)
	for i := range plain {
		plain[i] = 0
	}
	if err != nil {
		return err
	}
	if path == s.enc.path {
		// the live database: keep the last good copy as .prev, so a crash in the
		// middle of saving (or a damaged file) can still be recovered at startup
		if err := writeFileSynced(path+".next", out, 0o600); err != nil {
			return err
		}
		if _, err := os.Stat(path); err == nil {
			if err := os.Rename(path, path+".prev"); err != nil {
				return err
			}
		}
		if err := os.Rename(path+".next", path); err != nil {
			return err
		}
		syncDir(filepath.Dir(path))
		return nil
	}
	return writeFileSynced(path, out, 0o600)
}

// EncryptDatabase turns on whole-database encryption: the database is written to
// gotracker.db.enc and the unencrypted file (and, if asked, the unencrypted backups)
// are deleted. GoTracker must restart afterwards.
func (s *Store) EncryptDatabase(pass string, deleteOldBackups bool) error {
	if s.enc != nil {
		return errors.New("the database is already encrypted")
	}
	if len(pass) < 10 {
		return errors.New("use a passphrase of at least 10 characters")
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return err
	}
	key, err := dbKey(pass, salt)
	if err != nil {
		return err
	}
	_, _ = s.DB.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	plain, err := s.serialize()
	if err != nil {
		return err
	}
	out, err := sealDB(key, salt, plain)
	if err != nil {
		return err
	}
	encPath := filepath.Join(s.DataDir, EncryptedDBName)
	if err := writeFileSynced(encPath+".partial", out, 0o600); err != nil {
		return err
	}
	// verify before deleting anything
	check, _, _, err := openDB(out, pass)
	if err != nil || !bytes.Equal(check, plain) {
		_ = os.Remove(encPath + ".partial")
		return errors.New("verification of the encrypted copy failed — nothing was changed")
	}
	if err := os.Rename(encPath+".partial", encPath); err != nil {
		return err
	}
	_ = s.DB.Close()
	for _, suf := range []string{"", "-wal", "-shm"} {
		wipeFile(s.Path + suf)
	}
	if deleteOldBackups {
		ents, _ := os.ReadDir(s.BackupsDir())
		for _, e := range ents {
			if !e.IsDir() && filepath.Ext(e.Name()) == ".db" {
				wipeFile(filepath.Join(s.BackupsDir(), e.Name()))
			}
		}
	}
	return nil
}

// DecryptDatabase turns whole-database encryption off again (GoTracker restarts).
func (s *Store) DecryptDatabase(pass string) error {
	if s.enc == nil {
		return errors.New("the database is not encrypted")
	}
	data, err := os.ReadFile(s.enc.path)
	if err != nil {
		return err
	}
	if _, _, _, err := openDB(data, pass); err != nil {
		return err
	}
	if err := s.Persist(); err != nil {
		return err
	}
	plainPath := filepath.Join(s.DataDir, "gotracker.db")
	_ = os.Remove(plainPath)
	if _, err := s.DB.Exec(`VACUUM INTO ?`, plainPath); err != nil {
		return err
	}
	if err := syncFile(plainPath); err != nil {
		return err
	}
	s.stopAutosave()
	_ = s.DB.Close()
	wipeFile(s.enc.path + ".prev")
	return os.Rename(s.enc.path, s.enc.path+".disabled-"+time.Now().Format("20060102-150405"))
}

// ChangeDatabasePassphrase re-encrypts the database with a new passphrase.
func (s *Store) ChangeDatabasePassphrase(oldPass, newPass string) error {
	if s.enc == nil {
		return errors.New("the database is not encrypted")
	}
	if len(newPass) < 10 {
		return errors.New("use a passphrase of at least 10 characters")
	}
	data, err := os.ReadFile(s.enc.path)
	if err != nil {
		return err
	}
	if _, _, _, err := openDB(data, oldPass); err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return err
	}
	key, err := dbKey(newPass, salt)
	if err != nil {
		return err
	}
	s.enc.mu.Lock()
	oldKey, oldSalt, oldPass := s.enc.key, s.enc.salt, s.enc.pass
	s.enc.key, s.enc.salt, s.enc.pass = key, salt, newPass
	s.enc.mu.Unlock()
	if err := s.Persist(); err != nil {
		s.enc.mu.Lock()
		s.enc.key, s.enc.salt, s.enc.pass = oldKey, oldSalt, oldPass
		s.enc.mu.Unlock()
		return err
	}
	// the previous copy kept for crash recovery still opens with the old passphrase
	wipeFile(s.enc.path + ".prev")
	// re-encrypt the encrypted backups so they open with the new passphrase
	ents, _ := os.ReadDir(s.BackupsDir())
	for _, e := range ents {
		if e.IsDir() || filepath.Ext(e.Name()) != ".enc" {
			continue
		}
		p := filepath.Join(s.BackupsDir(), e.Name())
		plain, err := DecryptDBFile(p, oldPass)
		if err != nil {
			log.Printf("backup %s: not re-encrypted: %v", e.Name(), err)
			continue
		}
		out, err := sealDB(key, salt, plain)
		if err == nil {
			err = writeFileSynced(p, out, 0o600)
		}
		if err != nil {
			log.Printf("backup %s: re-encrypting failed: %v", e.Name(), err)
		}
	}
	return nil
}

// wipeFile overwrites a file with zeros before deleting it (best effort: SSDs and
// copy-on-write file systems may keep old blocks).
func wipeFile(p string) {
	f, err := os.OpenFile(p, os.O_WRONLY, 0) // #nosec G304 -- a GoTracker database file being wiped
	if err == nil {
		if fi, err := f.Stat(); err == nil {
			zero := make([]byte, 64*1024)
			for left := fi.Size(); left > 0; left -= int64(len(zero)) {
				n := int64(len(zero))
				if left < n {
					n = left
				}
				_, _ = f.Write(zero[:n])
			}
			_ = f.Sync()
		}
		_ = f.Close()
	}
	_ = os.Remove(p)
}

// Passphrase returns the database passphrase held in memory ("" when not encrypted).
// Used to restart GoTracker without asking again and to verify a moved copy.
func (s *Store) Passphrase() string {
	if s.enc == nil {
		return ""
	}
	s.enc.mu.Lock() // ChangeDatabasePassphrase swaps it under the lock
	defer s.enc.mu.Unlock()
	return s.enc.pass
}

// openEncFile reads and decrypts an encrypted database file.
func openEncFile(path, pass string) (plain, salt, key []byte, err error) {
	data, err := os.ReadFile(path) // #nosec G304 -- gotracker.db.enc (or its previous copy) in the data folder
	if err != nil {
		return nil, nil, nil, err
	}
	return openDB(data, pass)
}
