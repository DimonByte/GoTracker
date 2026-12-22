package core

import "strings"

// ---------- a link to watch a title somewhere else ----------

// WatchLink is the page a user opens from an entry's Play button: a title on
// a streaming service, a web reader, anything with an address.
type WatchLink struct {
	URL  string `json:"url"`
	Site string `json:"site"` // the name on the button
}

// WatchLinkOf returns the entry's link, or nil.
func (s *Store) WatchLinkOf(entryID int64) *WatchLink {
	var l WatchLink
	if s.DB.QueryRow(`SELECT url, site FROM watch_links WHERE entry_id=?`, entryID).Scan(&l.URL, &l.Site) != nil || l.URL == "" {
		return nil
	}
	return &l
}

// SetWatchLink saves the entry's link; an empty address removes it.
func (s *Store) SetWatchLink(entryID int64, l WatchLink) error {
	if l.URL == "" {
		_, err := s.DB.Exec(`DELETE FROM watch_links WHERE entry_id=?`, entryID)
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO watch_links(entry_id, url, site) VALUES(?,?,?)
		ON CONFLICT(entry_id) DO UPDATE SET url=excluded.url, site=excluded.site`, entryID, l.URL, l.Site)
	return err
}

// ---------- corrections to an entry's Franchise section ----------

// FranchisePlaces are where a title can be put by hand; "hide" takes it out.
var FranchisePlaces = map[string]bool{"before": true, "after": true, "beside": true, "hide": true}

// FranchiseEdits lists what the user moved, added or took out in an entry's
// Franchise section: the title ("e:12" an entry, "x:anilist:34" a title that
// isn't in the library) → its place.
func (s *Store) FranchiseEdits(entryID int64) map[string]string {
	out := map[string]string{}
	rows, err := s.DB.Query(`SELECT key, place FROM franchise_edits WHERE entry_id=?`, entryID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, p string
		if rows.Scan(&k, &p) == nil {
			out[k] = p
		}
	}
	return out
}

// SetFranchiseEdit puts one title in a place; "" goes back to the automatic one.
func (s *Store) SetFranchiseEdit(entryID int64, key, place string) error {
	if !FranchisePlaces[place] {
		_, err := s.DB.Exec(`DELETE FROM franchise_edits WHERE entry_id=? AND key=?`, entryID, key)
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO franchise_edits(entry_id, key, place) VALUES(?,?,?)
		ON CONFLICT(entry_id, key) DO UPDATE SET place=excluded.place`, entryID, key, place)
	return err
}

// ---------- studio logos ----------

// StudioLogo is what looking up a studio's logo found; an empty URL means no
// source had one when it was checked.
type StudioLogo struct{ URL, Source, CheckedAt string }

// StudioLogos returns every looked-up logo by StudioLogoKey.
func (s *Store) StudioLogos() map[string]StudioLogo {
	out := map[string]StudioLogo{}
	rows, err := s.DB.Query(`SELECT name, url, source, checked_at FROM studio_logos`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		var l StudioLogo
		if rows.Scan(&n, &l.URL, &l.Source, &l.CheckedAt) == nil {
			out[n] = l
		}
	}
	return out
}

// StudioLogoKey is the name a studio's logo is kept under.
func StudioLogoKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// SetStudioLogo keeps what was found for a studio.
func (s *Store) SetStudioLogo(name string, l StudioLogo) error {
	_, err := s.DB.Exec(`INSERT INTO studio_logos(name, url, source, checked_at) VALUES(?,?,?,?)
		ON CONFLICT(name) DO UPDATE SET url=excluded.url, source=excluded.source, checked_at=excluded.checked_at`, StudioLogoKey(name), l.URL, l.Source, Now())
	return err
}
