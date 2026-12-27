package core

import (
	"encoding/json"
	"time"
)

// What a site answered about a title, kept so it is asked once and not every
// time the page is opened (table media_lookups, one row per kind).
const (
	LookupPeople = "people" // the whole cast and staff (MediaPeople)
	LookupThemes = "themes" // opening and ending songs
)

// MediaLookup returns a kept answer and when it was given (zero = it should be
// asked for again, though this one still holds).
func (s *Store) MediaLookup(mediaID int64, kind string) (data string, at time.Time, ok bool) {
	var t string
	if s.DB.QueryRow(`SELECT data, fetched FROM media_lookups WHERE media_id=? AND kind=?`, mediaID, kind).Scan(&data, &t) != nil {
		return "", at, false
	}
	at, _ = time.Parse(time.RFC3339, t)
	return data, at, true
}

func (s *Store) SetMediaLookup(mediaID int64, kind, data string) error {
	_, err := s.DB.Exec(`INSERT INTO media_lookups(media_id,kind,data,fetched) VALUES(?,?,?,?)
		ON CONFLICT(media_id,kind) DO UPDATE SET data=excluded.data, fetched=excluded.fetched`, mediaID, kind, data, time.Now().UTC().Format(time.RFC3339))
	return err
}

// ExpireMediaLookups has a title's answers asked for again the next time they
// are needed. They are shown until then.
func (s *Store) ExpireMediaLookups(mediaID int64) {
	_, _ = s.DB.Exec(`UPDATE media_lookups SET fetched='' WHERE media_id=?`, mediaID)
}

// MediaPeople is everyone a site lists for a title. The title itself keeps
// only the first few, because every list of titles reads those.
type MediaPeople struct {
	Cast  []Person `json:"cast,omitempty"`
	Staff []Person `json:"staff,omitempty"`
}

// MaxPeople is how many of each are kept.
const MaxPeople = 1000

func (s *Store) MediaPeople(mediaID int64) (p MediaPeople, at time.Time, ok bool) {
	d, at, ok := s.MediaLookup(mediaID, LookupPeople)
	_ = json.Unmarshal([]byte(d), &p)
	return p, at, ok
}

// SetMediaPeople keeps a title's whole cast and staff. A nil list wasn't asked
// for: the one already kept stays.
func (s *Store) SetMediaPeople(mediaID int64, cast, staff []Person) error {
	p, _, _ := s.MediaPeople(mediaID)
	if cast != nil {
		p.Cast = cast[:min(len(cast), MaxPeople)]
	}
	if staff != nil {
		p.Staff = staff[:min(len(staff), MaxPeople)]
	}
	return s.SetMediaLookup(mediaID, LookupPeople, js(p))
}
