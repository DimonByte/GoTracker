package core

import (
	"strings"
	"time"
)

// Reminder is a note to yourself that shows up in the bell at a set time
// ("Watch this", "Rate this"), optionally about one entry.
type Reminder struct {
	ID      int64
	EntryID int64
	Text    string
	Due     string // RFC3339, UTC
	Done    bool
	Created string
	Title   string // the entry's title, when there is one
}

// DueTime parses Due.
func (r Reminder) DueTime() time.Time {
	t, _ := time.Parse(time.RFC3339, r.Due)
	return t
}

// Overdue reports whether the reminder's time has passed and it isn't done.
func (r Reminder) Overdue() bool { return !r.Done && time.Now().After(r.DueTime()) }

// AddReminder saves a reminder.
func (s *Store) AddReminder(userID, entryID int64, text string, due time.Time) (int64, error) {
	text = strings.TrimSpace(text)
	if len(text) > 300 {
		text = text[:300]
	}
	var eid any
	if entryID > 0 {
		eid = entryID
	}
	res, err := s.DB.Exec(`INSERT INTO reminders(user_id,entry_id,text,due,created_at) VALUES(?,?,?,?,?)`, userID, eid, text, due.UTC().Format(time.RFC3339), Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Reminders lists your reminders, soonest first (done ones last). With
// entryID set, only that entry's.
func (s *Store) Reminders(userID, entryID int64, withDone bool) []Reminder {
	q := `SELECT r.id, coalesce(r.entry_id,0), r.text, r.due, r.done, r.created_at, coalesce(m.title,'')
		FROM reminders r LEFT JOIN entries e ON e.id=r.entry_id LEFT JOIN media m ON m.id=e.media_id WHERE` + ageOKReminder + `AND r.user_id=?`
	args := []any{userID}
	if entryID > 0 {
		q += ` AND r.entry_id=?`
		args = append(args, entryID)
	}
	if !withDone {
		q += ` AND r.done=0`
	}
	q += ` ORDER BY r.done, r.due LIMIT 500`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Reminder
	for rows.Next() {
		var r Reminder
		if rows.Scan(&r.ID, &r.EntryID, &r.Text, &r.Due, &r.Done, &r.Created, &r.Title) == nil {
			out = append(out, r)
		}
	}
	return out
}

// DueReminders returns the reminders whose time has come and that haven't
// rung yet, and marks them as rung (so each one rings once).
func (s *Store) DueReminders(userID int64) []Reminder {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := s.DB.Query(`SELECT r.id, coalesce(r.entry_id,0), r.text, r.due, coalesce(m.title,'')
		FROM reminders r LEFT JOIN entries e ON e.id=r.entry_id LEFT JOIN media m ON m.id=e.media_id
		WHERE`+ageOKReminder+`AND r.user_id=? AND r.done=0 AND r.announced=0 AND r.due<=? ORDER BY r.due LIMIT 50`, userID, now)
	if err != nil {
		return nil
	}
	var out []Reminder
	for rows.Next() {
		var r Reminder
		if rows.Scan(&r.ID, &r.EntryID, &r.Text, &r.Due, &r.Title) == nil {
			out = append(out, r)
		}
	}
	_ = rows.Close()
	for _, r := range out {
		_, _ = s.DB.Exec(`UPDATE reminders SET announced=1 WHERE id=? AND user_id=?`, r.ID, userID)
	}
	return out
}

// SetReminderDone marks a reminder done (or not).
func (s *Store) SetReminderDone(userID, id int64, done bool) error {
	_, err := s.DB.Exec(`UPDATE reminders SET done=? WHERE id=? AND user_id=?`, done, id, userID)
	return err
}

// SnoozeReminder moves a reminder to a new time and lets it ring again.
func (s *Store) SnoozeReminder(userID, id int64, due time.Time) error {
	_, err := s.DB.Exec(`UPDATE reminders SET due=?, done=0, announced=0 WHERE id=? AND user_id=?`, due.UTC().Format(time.RFC3339), id, userID)
	return err
}

// DeleteReminder removes a reminder.
func (s *Store) DeleteReminder(userID, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM reminders WHERE id=? AND user_id=?`, id, userID)
	return err
}
