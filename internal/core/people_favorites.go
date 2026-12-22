package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FavPerson is a favourite character, actor, voice actor or staff member.
type FavPerson struct {
	ID         int64
	UserID     int64
	Key        string
	Name       string
	Native     string
	Role       string // "Voice actor", "Director", "Character"…
	Kind       string // character | person
	Image      string
	URL        string
	MediaID    int64
	CreatedAt  string
	MediaTitle string // joined
	EntryID    int64  // joined: the user's entry for that media, if any
	// shown once for a whole series: the other titles of the same character
	Also       []int64 // their media ids
	AlsoIDs    []int64 // the ids of the favourites merged into this one
	AlsoTitles []string
}

// FavKey identifies a favourite. Characters are tied to their title (two shows can
// both have a "Light"); real people are the same person across every title.
func FavKey(kind, name string, mediaID int64) string {
	k := strings.ToLower(strings.TrimSpace(name))
	if kind == "character" {
		return "character|" + k + "|" + strconv.FormatInt(mediaID, 10)
	}
	return "person|" + k
}

// FavPeopleKeys returns the keys of the user's favourites (for star states).
func (s *Store) FavPeopleKeys(userID int64) map[string]bool {
	out := map[string]bool{}
	rows, err := s.DB.Query(`SELECT pkey FROM favorite_people WHERE user_id=?`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			continue
		}
		out[k] = true
	}
	return out
}

// ToggleFavPerson adds or removes a favourite and reports whether it is now on.
func (s *Store) ToggleFavPerson(p FavPerson) (bool, error) {
	if p.Kind != "character" {
		p.Kind = "person"
	}
	p.Key = FavKey(p.Kind, p.Name, p.MediaID)
	res, err := s.DB.Exec(`DELETE FROM favorite_people WHERE user_id=? AND pkey=?`, p.UserID, p.Key)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return false, nil
	}
	var mid any
	if p.MediaID > 0 {
		mid = p.MediaID
	}
	_, err = s.DB.Exec(`INSERT INTO favorite_people(user_id,pkey,name,native,role,kind,image,url,media_id,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		p.UserID, p.Key, p.Name, p.Native, p.Role, p.Kind, p.Image, p.URL, mid, time.Now().UTC().Format("2006-01-02 15:04:05"))
	return err == nil, err
}

// FavPeople lists the user's favourites, newest first.
func (s *Store) FavPeople(userID int64) []FavPerson {
	rows, err := s.DB.Query(`SELECT f.id,f.pkey,f.name,f.native,f.role,f.kind,f.image,f.url,coalesce(f.media_id,0),f.created_at,
		coalesce(m.title,''), coalesce((SELECT e.id FROM entries e WHERE e.user_id=f.user_id AND e.media_id=f.media_id),0)
		FROM favorite_people f LEFT JOIN media m ON m.id=f.media_id WHERE f.user_id=? ORDER BY f.kind, f.created_at DESC`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []FavPerson
	for rows.Next() {
		p := FavPerson{UserID: userID}
		if rows.Scan(&p.ID, &p.Key, &p.Name, &p.Native, &p.Role, &p.Kind, &p.Image, &p.URL, &p.MediaID, &p.CreatedAt, &p.MediaTitle, &p.EntryID) == nil {
			out = append(out, p)
		}
	}
	return out
}

// AddFavPerson adds a favourite unless it is one already; it reports whether it was added.
func (s *Store) AddFavPerson(p FavPerson) (bool, error) {
	if p.Kind != "character" {
		p.Kind = "person"
	}
	p.Key = FavKey(p.Kind, p.Name, p.MediaID)
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM favorite_people WHERE user_id=? AND pkey=?`, p.UserID, p.Key).Scan(&n); err != nil || n > 0 {
		return false, err
	}
	var mid any
	if p.MediaID > 0 {
		mid = p.MediaID
	}
	_, err := s.DB.Exec(`INSERT INTO favorite_people(user_id,pkey,name,native,role,kind,image,url,media_id,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		p.UserID, p.Key, p.Name, p.Native, p.Role, p.Kind, p.Image, p.URL, mid, time.Now().UTC().Format("2006-01-02 15:04:05"))
	return err == nil, err
}

// RemoveFavKey removes one favourite by its key.
func (s *Store) RemoveFavKey(userID int64, key string) error {
	_, err := s.DB.Exec(`DELETE FROM favorite_people WHERE user_id=? AND pkey=?`, userID, key)
	return err
}

// FavTier is where a favourite sits in the favourites' tier list.
type FavTier struct {
	Tier string
	Pos  int
}

// FavTiers maps favourite ids to their tier.
func (s *Store) FavTiers(userID int64) map[int64]FavTier {
	out := map[int64]FavTier{}
	rows, err := s.DB.Query(`SELECT id, tier, tier_pos FROM favorite_people WHERE user_id=? AND tier<>''`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var t FavTier
		if rows.Scan(&id, &t.Tier, &t.Pos) == nil {
			out[id] = t
		}
	}
	return out
}

// SetFavTierRow puts favourites (ids, in order) in a tier; "" takes them off.
func (s *Store) SetFavTierRow(userID int64, tier string, ids []int64) error {
	ok := tier == ""
	for _, t := range TierNames {
		ok = ok || t == tier
	}
	if !ok {
		return fmt.Errorf("unknown tier %q", tier)
	}
	for i, id := range ids {
		if _, err := s.DB.Exec(`UPDATE favorite_people SET tier=?, tier_pos=? WHERE id=? AND user_id=?`, tier, i, id, userID); err != nil {
			return err
		}
	}
	return nil
}
