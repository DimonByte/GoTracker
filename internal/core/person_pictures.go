package core

import (
	"strconv"
	"strings"
)

// PersonPicture is what looking up somebody's picture found; an empty URL
// means no site had one when it was checked. Like StudioLogo, it belongs to
// nobody's account: the names come from the titles' public details.
type PersonPicture struct{ URL, Source, CheckedAt string }

// PersonPictureKey is the name a picture is kept under. Characters share names,
// so theirs belongs to one title.
func PersonPictureKey(kind, name string, mediaID int64) string {
	k := kind + "|" + strings.ToLower(strings.TrimSpace(name))
	if kind == "character" {
		k += "|" + strconv.FormatInt(mediaID, 10)
	}
	return k
}

// PersonPictures returns every looked-up picture by PersonPictureKey.
func (s *Store) PersonPictures() map[string]PersonPicture {
	out := map[string]PersonPicture{}
	rows, err := s.DB.Query(`SELECT key, url, source, checked_at FROM person_pictures`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var p PersonPicture
		if rows.Scan(&k, &p.URL, &p.Source, &p.CheckedAt) == nil {
			out[k] = p
		}
	}
	return out
}

// SetPersonPicture keeps what was found.
func (s *Store) SetPersonPicture(key string, p PersonPicture) error {
	_, err := s.DB.Exec(`INSERT INTO person_pictures(key, url, source, checked_at) VALUES(?,?,?,?)
		ON CONFLICT(key) DO UPDATE SET url=excluded.url, source=excluded.source, checked_at=excluded.checked_at`, key, p.URL, p.Source, p.CheckedAt)
	return err
}
