package core

import (
	"crypto/md5" // #nosec G501 -- KOReader names files by their MD5 and sends keys as MD5; nothing is protected by it here
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Reading: where each book was left, what was highlighted in it, and the key
// an account's e-readers sign in with.

// BookPos is where a book was left. Loc is written the way KOReader writes it
// ("/body/DocFragment[3]/body/p[12]/text().40"; a page number for comics and
// PDFs), so an e-reader and the browser understand each other.
type BookPos struct {
	Doc      string  `json:"doc"`
	EntryID  int64   `json:"entry"`
	Pct      float64 `json:"pct"` // 0 to 1
	Loc      string  `json:"loc"`
	Title    string  `json:"title,omitempty"` // as the e-reader called it, when it belongs to no title here
	Device   string  `json:"device"`
	DeviceID string  `json:"device_id"`
	Updated  int64   `json:"updated"`
}

const bookPosCols = `doc, coalesce(entry_id,0), pct, loc, title, device, device_id, updated`

func scanBookPos(row interface{ Scan(...any) error }) (p BookPos, err error) {
	err = row.Scan(&p.Doc, &p.EntryID, &p.Pct, &p.Loc, &p.Title, &p.Device, &p.DeviceID, &p.Updated)
	return p, err
}

// BookPosFor is where an account left one file.
func (s *Store) BookPosFor(userID int64, doc string) (BookPos, bool) {
	p, err := scanBookPos(s.DB.QueryRow(`SELECT `+bookPosCols+` FROM book_positions WHERE user_id=? AND doc=?`, userID, doc))
	return p, err == nil
}

// SaveBookPos remembers it. An entry already known for the file is kept.
func (s *Store) SaveBookPos(userID int64, p BookPos) error {
	if p.Updated == 0 {
		p.Updated = time.Now().Unix()
	}
	var entry any
	if p.EntryID > 0 {
		entry = p.EntryID
	}
	_, err := s.DB.Exec(`INSERT INTO book_positions(user_id, doc, entry_id, pct, loc, title, device, device_id, updated) VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id, doc) DO UPDATE SET entry_id=coalesce(excluded.entry_id, entry_id), pct=excluded.pct, loc=excluded.loc,
		title=CASE WHEN excluded.title<>'' THEN excluded.title ELSE title END, device=excluded.device, device_id=excluded.device_id, updated=excluded.updated`,
		userID, p.Doc, entry, p.Pct, p.Loc, p.Title, p.Device, p.DeviceID, p.Updated)
	return err
}

// BookPositions lists an account's books, the last read first.
func (s *Store) BookPositions(userID int64, limit int) []BookPos {
	rows, err := s.DB.Query(`SELECT `+bookPosCols+` FROM book_positions WHERE user_id=? ORDER BY updated DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []BookPos
	for rows.Next() {
		if p, err := scanBookPos(rows); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// ForgetBookPos removes one remembered position.
func (s *Store) ForgetBookPos(userID int64, doc string) error {
	_, err := s.DB.Exec(`DELETE FROM book_positions WHERE user_id=? AND doc=?`, userID, doc)
	return err
}

// ---------- bookmarks, highlights and notes ----------

// BookMark is a bookmark (no Body) or a highlighted passage, with an optional note.
type BookMark struct {
	ID      int64  `json:"id"`
	EntryID int64  `json:"entry"`
	Doc     string `json:"doc"`
	Chapter int    `json:"chapter"`
	Loc     string `json:"loc"`
	LocEnd  string `json:"end"`
	Body    string `json:"body"`
	Note    string `json:"note"`
	Colour  string `json:"colour"`
	Created string `json:"created"`
}

// BookMarks lists an account's marks in a file ("" for the whole entry), in
// the order of the book.
func (s *Store) BookMarks(userID, entryID int64, doc string) []BookMark {
	rows, err := s.DB.Query(`SELECT id, entry_id, doc, chapter, loc, loc_end, body, note, colour, created_at FROM book_marks
		WHERE user_id=? AND entry_id=? AND (?='' OR doc=?) ORDER BY doc, chapter, id`, userID, entryID, doc, doc)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []BookMark{}
	for rows.Next() {
		var m BookMark
		if rows.Scan(&m.ID, &m.EntryID, &m.Doc, &m.Chapter, &m.Loc, &m.LocEnd, &m.Body, &m.Note, &m.Colour, &m.Created) != nil {
			continue
		}
		m.Body, m.Note = decField(userID, m.Body), decField(userID, m.Note)
		if IsEncrypted(m.Body) {
			m.Body = "Locked: sign in again to read it"
		}
		if IsEncrypted(m.Note) {
			m.Note = ""
		}
		out = append(out, m)
	}
	return out
}

const maxBookMarks = 5000 // in one title

func (s *Store) AddBookMark(userID int64, m BookMark) (int64, error) {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM book_marks WHERE user_id=? AND entry_id=?`, userID, m.EntryID).Scan(&n)
	if n >= maxBookMarks {
		return 0, errors.New("this book has too many marks already")
	}
	res, err := s.DB.Exec(`INSERT INTO book_marks(user_id, entry_id, doc, chapter, loc, loc_end, body, note, colour, created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		userID, m.EntryID, m.Doc, m.Chapter, m.Loc, m.LocEnd, encField(userID, m.Body), encField(userID, m.Note), m.Colour, Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) EditBookMark(userID, id int64, note, colour string) error {
	return oneRow(s.DB.Exec(`UPDATE book_marks SET note=?, colour=? WHERE id=? AND user_id=?`, encField(userID, note), colour, id, userID))
}

func (s *Store) DeleteBookMark(userID, id int64) error {
	return oneRow(s.DB.Exec(`DELETE FROM book_marks WHERE id=? AND user_id=?`, id, userID))
}

func oneRow(res interface{ RowsAffected() (int64, error) }, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("not found")
	}
	return nil
}

// ---------- which file is which ----------

// PartialMD5 is KOReader's fingerprint of a file: the MD5 of 1 KB pieces at
// growing distances, so a big file costs a dozen small reads.
func PartialMD5(r io.ReaderAt) (string, error) {
	h := md5.New() // #nosec G401 -- a fingerprint to tell files apart, fixed by KOReader
	buf := make([]byte, 1024)
	for i := -1; i <= 10; i++ {
		at := int64(256)
		if i >= 0 {
			at = 1024 << (2 * i)
		}
		n, err := r.ReadAt(buf, at)
		h.Write(buf[:n])
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// NameMD5 is KOReader's other way to name a file: by its file name alone.
func NameMD5(path string) string {
	h := md5.Sum([]byte(filepath.Base(path))) // #nosec G401 -- see PartialMD5
	return hex.EncodeToString(h[:])
}

// BookDoc is a file's fingerprint, kept until the file changes. The caller has
// checked the path.
func (s *Store) BookDoc(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	stamp := fmt.Sprintf("%x-%x", st.Size(), st.ModTime().UnixNano())
	var was, doc string
	if s.DB.QueryRow(`SELECT stamp, doc FROM book_files WHERE path=?`, path).Scan(&was, &doc) == nil && was == stamp {
		return doc, nil
	}
	f, err := os.Open(path) // #nosec G304 -- callers pass a file from an entry's own list, checked with localFile
	if err != nil {
		return "", err
	}
	defer f.Close()
	if doc, err = PartialMD5(f); err != nil {
		return "", err
	}
	_, err = s.DB.Exec(`INSERT INTO book_files(path, stamp, doc) VALUES(?,?,?) ON CONFLICT(path) DO UPDATE SET stamp=excluded.stamp, doc=excluded.doc`, path, stamp, doc)
	return doc, err
}

// SameBook turns a file-name fingerprint into the file's own, when a book of
// that name is known; anything else comes back as it was.
func (s *Store) SameBook(doc string) string {
	rows, err := s.DB.Query(`SELECT path, doc FROM book_files`)
	if err != nil {
		return doc
	}
	defer rows.Close()
	out := doc
	for rows.Next() {
		var p, d string
		if rows.Scan(&p, &d) != nil {
			continue
		}
		if d == doc {
			return doc
		}
		if NameMD5(p) == doc {
			out = d
		}
	}
	return out
}

// ---------- the key e-readers sign in with ----------

// ReaderKey describes an account's key; the key itself isn't kept.
type ReaderKey struct{ Created, LastUsed, Device string }

const readerKeyLetters = "abcdefghjkmnpqrstuvwxyz23456789" // nothing that looks like something else

// NewReaderKey makes a new key (the old one stops working) and returns it once.
func (s *Store) NewReaderKey(userID int64) (string, error) {
	key, err := randomCode(16)
	if err != nil {
		return "", err
	}
	_, err = s.DB.Exec(`INSERT INTO reader_keys(user_id, hash, created_at) VALUES(?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET hash=excluded.hash, created_at=excluded.created_at, last_used='', device=''`, userID, readerHash(MD5Key(key)), Now())
	return key, err
}

// randomCode is n letters and digits that are easy to type on an e-reader.
func randomCode(n int) (string, error) {
	out := make([]byte, 0, n)
	b := make([]byte, 1)
	for len(out) < n {
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		if int(b[0]) < 256/len(readerKeyLetters)*len(readerKeyLetters) { // the rest would favour some letters
			out = append(out, readerKeyLetters[int(b[0])%len(readerKeyLetters)])
		}
	}
	return string(out), nil
}

// RandomCode is a short code for a link typed by hand.
func RandomCode(n int) (string, error) { return randomCode(n) }

// MD5Key is what KOReader sends in place of the key.
func MD5Key(key string) string {
	h := md5.Sum([]byte(key)) // #nosec G401 -- KOReader's protocol; the key is 16 random letters, and what is kept is a SHA-256
	return hex.EncodeToString(h[:])
}

func readerHash(md5key string) string {
	h := sha256.Sum256([]byte("reader:" + strings.ToLower(md5key)))
	return hex.EncodeToString(h[:])
}

func (s *Store) DeleteReaderKey(userID int64) error {
	_, err := s.DB.Exec(`DELETE FROM reader_keys WHERE user_id=?`, userID)
	return err
}

func (s *Store) ReaderKeyInfo(userID int64) (ReaderKey, bool) {
	var k ReaderKey
	err := s.DB.QueryRow(`SELECT created_at, last_used, device FROM reader_keys WHERE user_id=?`, userID).Scan(&k.Created, &k.LastUsed, &k.Device)
	return k, err == nil
}

// ReaderUser is the account an e-reader signs in to, from its name and the MD5 of its key.
func (s *Store) ReaderUser(name, md5key string) (*User, error) {
	bad := errors.New("wrong user name or key")
	u, err := s.GetUserByName(strings.TrimSpace(name))
	if err != nil {
		return nil, bad
	}
	var hash string
	if s.DB.QueryRow(`SELECT hash FROM reader_keys WHERE user_id=?`, u.ID).Scan(&hash) != nil {
		return nil, bad
	}
	if subtle.ConstantTimeCompare([]byte(hash), []byte(readerHash(md5key))) != 1 {
		return nil, bad
	}
	return u, nil
}

// ReaderSeen notes when the key was last used, at most once a minute.
func (s *Store) ReaderSeen(userID int64, device string) {
	_, _ = s.DB.Exec(`UPDATE reader_keys SET last_used=?, device=CASE WHEN ?<>'' THEN ? ELSE device END WHERE user_id=? AND (last_used<? OR (?<>'' AND device<>?))`,
		Now(), device, device, userID, time.Now().UTC().Add(-time.Minute).Format(time.RFC3339), device, device)
}
