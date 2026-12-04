package core

// File choices for an entry's local files: when one episode has two files
// (subbed and dubbed, say), you either hide one or keep both under a name
// of your own, which the player offers as "Episode type".

// FilePref is your choice for one file of an entry (by its path inside the
// entry's folder). The row with Rel "" holds the preferred episode type.
type FilePref struct {
	Rel    string
	Hidden bool
	Label  string
}

// FilePrefs returns an entry's file choices by relative path.
func (s *Store) FilePrefs(entryID int64) map[string]FilePref {
	out := map[string]FilePref{}
	rows, err := s.DB.Query(`SELECT rel, hidden, label FROM file_prefs WHERE entry_id=?`, entryID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p FilePref
		if rows.Scan(&p.Rel, &p.Hidden, &p.Label) == nil {
			out[p.Rel] = p
		}
	}
	return out
}

// SetFilePref saves the choice for one file ("" = the preferred type).
func (s *Store) SetFilePref(entryID int64, p FilePref) error {
	_, err := s.DB.Exec(`INSERT INTO file_prefs(entry_id,rel,hidden,label) VALUES(?,?,?,?)
		ON CONFLICT(entry_id,rel) DO UPDATE SET hidden=excluded.hidden, label=excluded.label`, entryID, p.Rel, p.Hidden, p.Label)
	return err
}
