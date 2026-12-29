package core

import "time"

// Notification is one message in the bell at the top right.
type Notification struct {
	ID    int64  `json:"id"`
	TS    string `json:"ts"`
	Kind  string `json:"kind"` // error, sync, import, release, job
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link"`
	Seen  bool   `json:"seen"`
}

// AddNotification stores a notification. With a dedupe key, the same
// notification is only ever added once per user (an upcoming release).
func (s *Store) AddNotification(userID int64, n Notification, dedupe string) (bool, error) {
	if n.TS == "" {
		n.TS = Now()
	}
	res, err := s.DB.Exec(`INSERT OR IGNORE INTO notifications(user_id,ts,kind,title,body,link,dedupe) VALUES(?,?,?,?,?,?,?)`,
		userID, n.TS, n.Kind, n.Title, n.Body, n.Link, dedupe)
	if err != nil {
		return false, err
	}
	k, _ := res.RowsAffected()
	// keep the last 200
	_, _ = s.DB.Exec(`DELETE FROM notifications WHERE user_id=? AND id NOT IN (SELECT id FROM notifications WHERE user_id=? ORDER BY id DESC LIMIT 200)`, userID, userID)
	return k > 0, nil
}

// Notifications returns the newest notifications (after an id, when given).
func (s *Store) Notifications(userID, after int64, limit int) []Notification {
	rows, err := s.DB.Query(`SELECT id,ts,kind,title,body,link,seen FROM notifications WHERE user_id=? AND id>? ORDER BY id DESC LIMIT ?`, userID, after, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Notification
	for rows.Next() {
		var n Notification
		if rows.Scan(&n.ID, &n.TS, &n.Kind, &n.Title, &n.Body, &n.Link, &n.Seen) == nil {
			out = append(out, n)
		}
	}
	return out
}

// UnseenNotifications counts what the user hasn't looked at yet.
func (s *Store) UnseenNotifications(userID int64) int {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM notifications WHERE user_id=? AND seen=0`, userID).Scan(&n)
	return n
}

// UnseenErrors counts the unseen ones that are errors (the bell's red number).
func (s *Store) UnseenErrors(userID int64) int {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM notifications WHERE user_id=? AND seen=0 AND kind='error'`, userID).Scan(&n)
	return n
}

// MarkNotificationsSeen marks them all as seen.
func (s *Store) MarkNotificationsSeen(userID int64) {
	_, _ = s.DB.Exec(`UPDATE notifications SET seen=1 WHERE user_id=? AND seen=0`, userID)
}

// ClearNotifications removes them all.
func (s *Store) ClearNotifications(userID int64) {
	_, _ = s.DB.Exec(`DELETE FROM notifications WHERE user_id=?`, userID)
}

// UpcomingRelease is a planned title that comes out (or airs) soon.
type UpcomingRelease struct {
	EntryID int64
	MediaID int64
	Title   string
	Type    MediaType
	When    string // YYYY-MM-DD or an RFC 3339 time
	Episode int
}

// PlannedReleasingSoon lists entries the user plans to watch (or is waiting
// for) that are released, or get a new episode, within the next days.
func (s *Store) PlannedReleasingSoon(userID int64, days int) []UpcomingRelease {
	now := time.Now()
	from, to := now.Format("2006-01-02"), now.AddDate(0, 0, days).Format("2006-01-02")
	rows, err := s.DB.Query(`SELECT e.id, m.id, m.title, m.type, m.release_date, m.next_air_at, m.next_episode FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+`
		WHERE e.user_id=? AND e.status IN ('planned','current','paused')
		AND ((m.release_date>=? AND m.release_date<=?) OR (m.next_air_at<>'' AND substr(m.next_air_at,1,10)>=? AND substr(m.next_air_at,1,10)<=?))
		ORDER BY m.title LIMIT 100`, userID, from, to, from, to)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []UpcomingRelease
	for rows.Next() {
		var r UpcomingRelease
		var rel, next string
		if rows.Scan(&r.EntryID, &r.MediaID, &r.Title, &r.Type, &rel, &next, &r.Episode) != nil {
			continue
		}
		if next != "" && next[:min(10, len(next))] >= from && next[:min(10, len(next))] <= to {
			r.When = next
		} else {
			r.When, r.Episode = rel, 0
		}
		out = append(out, r)
	}
	return out
}
