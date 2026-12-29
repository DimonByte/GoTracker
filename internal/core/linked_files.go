package core

import (
	"errors"
	"path/filepath"
	"strings"
)

// An entry has one place for its files. Linking a scanned entry to another one
// gives that one more of them: a second folder (the dubbed episodes next to the
// subbed ones) or an installed game. Scans know these belong to the entry, so
// they don't come back as an entry of their own. No file is moved.

// EntryLink is one more folder, file or installed game of an entry.
type EntryLink struct {
	ID, EntryID int64
	Key, Path   string // as in ScanItem; Path is empty for a game without a folder
	Label       string // what its files are listed under: the folder's name, once per entry
	At          string
}

const entryLinkCols = `SELECT id,entry_id,key,path,label,at FROM entry_links WHERE user_id=?`

// EntryLinks lists what was linked to an entry (entryID 0: to any of the account's).
func (s *Store) EntryLinks(userID, entryID int64) []EntryLink {
	q, args := entryLinkCols, []any{userID}
	if entryID > 0 {
		q, args = q+` AND entry_id=?`, append(args, entryID)
	}
	rows, err := s.DB.Query(q+` ORDER BY id`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []EntryLink
	for rows.Next() {
		var l EntryLink
		if rows.Scan(&l.ID, &l.EntryID, &l.Key, &l.Path, &l.Label, &l.At) == nil {
			out = append(out, l)
		}
	}
	return out
}

// RemoveEntryLink takes a linked folder or game off an entry again; the next
// scan may find it as something new.
func (s *Store) RemoveEntryLink(userID, entryID, id int64) error {
	res, err := s.DB.Exec(`DELETE FROM entry_links WHERE id=? AND user_id=? AND entry_id=?`, id, userID, entryID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearEntryLinks takes everything linked to an entry off it again.
func (s *Store) ClearEntryLinks(userID, entryID int64) error {
	_, err := s.DB.Exec(`DELETE FROM entry_links WHERE user_id=? AND entry_id=?`, userID, entryID)
	return err
}

// AddEntryLink gives an entry that has files one more folder or file.
func (s *Store) AddEntryLink(userID, entryID int64, path string) error {
	if _, err := s.GetEntry(userID, entryID); err != nil {
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO entry_links(user_id,entry_id,key,path,label,at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(user_id,key) DO UPDATE SET entry_id=excluded.entry_id,path=excluded.path,label=excluded.label`,
		userID, entryID, ScanPathKey(path), path, s.linkLabels(userID, entryID)(path), Now())
	return err
}

// linkLabels names what gets linked to an entry after its folder or file, each
// name once.
func (s *Store) linkLabels(userID, entryID int64) func(path string) string {
	taken := map[string]bool{}
	for _, l := range s.EntryLinks(userID, entryID) {
		taken[strings.ToLower(l.Label)] = true
	}
	return func(p string) string {
		base := filepath.Base(filepath.Clean(p))
		if ext := filepath.Ext(base); len(ext) > 1 && len(ext) <= 5 { // a single file: its name
			base = strings.TrimSuffix(base, ext)
		}
		out := base
		for i := 2; taken[strings.ToLower(out)]; i++ {
			out = base + " (" + itoa(i) + ")"
		}
		taken[strings.ToLower(out)] = true
		return out
	}
}

// Errors of LinkEntry a person can do something about.
// i18n: text
var (
	ErrLinkSelf   = errors.New("Pick another title than the one you are linking")
	ErrLinkKinds  = errors.New("A game can only be linked to a game, and other titles to those")
	ErrLinkLocked = errors.New("Unlock your vault first: both titles have notes to join")
)

// LinkEntry folds the entry from into the entry to: its files (and the
// installed games given by their keys) become to's, along with your progress,
// notes, plays, copies, screenshots and lists. to keeps its own details. from
// is gone afterwards.
func (s *Store) LinkEntry(userID, fromID, toID int64, games ...string) error {
	if fromID == toID {
		return ErrLinkSelf
	}
	from, err := s.GetEntry(userID, fromID)
	if err != nil {
		return err
	}
	to, err := s.GetEntry(userID, toID)
	if err != nil {
		return err
	}
	if from.Media == nil || to.Media == nil {
		return ErrNotFound
	}
	if GameType(from.Media.Type) != GameType(to.Media.Type) {
		return ErrLinkKinds
	}
	if from.Notes != "" && to.Notes != "" && (IsEncrypted(from.Notes) || IsEncrypted(to.Notes)) {
		return ErrLinkLocked
	}
	combineEntry(to, from)

	// what moves: the place of its files, folders linked to it before, its games
	same := func(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }
	label := s.linkLabels(userID, toID)
	type move struct{ old, now string } // how its files were listed, and how they are now
	var moves []move
	var add []EntryLink
	keep := map[int64]bool{} // links that are to's own files already
	if p := from.LocalPath; p != "" {
		switch {
		case to.LocalPath == "":
			to.LocalPath = p
		case !same(p, to.LocalPath):
			l := EntryLink{Key: ScanPathKey(p), Path: p, Label: label(p)}
			add, moves = append(add, l), append(moves, move{"", l.Label + "/"})
		}
	}
	for _, l := range s.EntryLinks(userID, fromID) {
		if l.Path != "" && same(l.Path, to.LocalPath) {
			keep[l.ID] = true
			continue
		}
		n := l
		n.Label = label(l.Label)
		add = append(add, n)
		if n.Label != l.Label {
			moves = append(moves, move{l.Label + "/", n.Label + "/"})
		}
	}
	for _, it := range s.ScanItemsOf(userID, fromID) {
		games = append(games, it.Key)
	}
	for _, k := range games {
		if strings.HasPrefix(k, "game:") {
			add = append(add, EntryLink{Key: k})
		}
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	run := func(q string, args ...any) {
		if err == nil {
			_, err = tx.Exec(q, args...)
		}
	}
	run(`DELETE FROM entry_links WHERE entry_id=? AND user_id=?`, fromID, userID)
	for _, l := range add {
		run(`INSERT INTO entry_links(user_id,entry_id,key,path,label,at) VALUES(?,?,?,?,?,?)
			ON CONFLICT(user_id,key) DO UPDATE SET entry_id=excluded.entry_id,path=excluded.path,label=excluded.label`,
			userID, toID, l.Key, l.Path, l.Label, Now())
	}
	// an item that was being left alone is wanted now
	run(`DELETE FROM scan_items WHERE user_id=? AND entry_id=?`, userID, fromID)
	for _, m := range moves {
		// (the old prefix is cut off by its length, so nothing in a name matters)
		if m.old == "" {
			run(`UPDATE play_positions SET file=?||file WHERE user_id=? AND entry_id=?`, m.now, userID, fromID)
			run(`UPDATE file_prefs SET rel=?||rel WHERE entry_id=? AND rel<>''`, m.now, fromID)
			run(`UPDATE shots SET file=?||file WHERE user_id=? AND entry_id=? AND file<>''`, m.now, userID, fromID)
			continue
		}
		n := len([]rune(m.old))
		run(`UPDATE play_positions SET file=?||substr(file,?) WHERE user_id=? AND entry_id=? AND substr(file,1,?)=?`, m.now, n+1, userID, fromID, n, m.old)
		run(`UPDATE file_prefs SET rel=?||substr(rel,?) WHERE entry_id=? AND substr(rel,1,?)=?`, m.now, n+1, fromID, n, m.old)
		run(`UPDATE shots SET file=?||substr(file,?) WHERE user_id=? AND entry_id=? AND substr(file,1,?)=?`, m.now, n+1, userID, fromID, n, m.old)
	}
	// what you made: moved where to has nothing in the same place
	for _, t := range []string{"play_positions", "file_prefs", "inventory", "attachments", "episode_ratings", "reminders", "shots", "plays", "rewatches", "season_ratings",
		"tiers", "backlog_keep", "watch_links", "book_positions", "book_marks"} {
		run(`UPDATE OR IGNORE `+t+` SET entry_id=? WHERE entry_id=?`, toID, fromID) // #nosec G202 -- the table names above
	}
	run(`UPDATE activity SET entry_id=?, media_id=? WHERE entry_id=?`, toID, to.MediaID, fromID)
	run(`INSERT OR IGNORE INTO list_items(list_id,entry_id,added_at) SELECT list_id,?,added_at FROM list_items WHERE entry_id=?`, toID, fromID)
	run(`DELETE FROM entries WHERE id=? AND user_id=?`, fromID, userID)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.LogHistory(HistoryEvent{UserID: userID, Action: "merge", EntryID: toID, MediaID: to.MediaID, Title: to.Media.Title, MediaType: to.Media.Type,
		Detail: "linked “" + from.Media.Title + "” to this entry"})
	s.DeleteMediaIfUnused(from.MediaID)
	return s.SaveEntry(to)
}
