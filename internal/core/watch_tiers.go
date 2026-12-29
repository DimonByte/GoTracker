package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// ---------- watch orders ----------

// WatchOrder is a franchise in the order you want to watch it (story order,
// your own), with its titles as entry ids. Release order is worked out from
// the titles' dates when it is shown.
type WatchOrder struct {
	ID        int64
	Name      string
	Items     []int64
	CreatedAt string
}

// WatchOrders lists a user's watch orders, newest first.
func (s *Store) WatchOrders(userID int64) []WatchOrder {
	rows, err := s.DB.Query(`SELECT id, name, items, created_at FROM watch_orders WHERE user_id=? ORDER BY id DESC`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []WatchOrder
	for rows.Next() {
		var w WatchOrder
		var items string
		if rows.Scan(&w.ID, &w.Name, &items, &w.CreatedAt) == nil {
			_ = json.Unmarshal([]byte(items), &w.Items)
			out = append(out, w)
		}
	}
	return out
}

// WatchOrderFor returns the watch order holding an entry, or nil.
func (s *Store) WatchOrderFor(userID, entryID int64) *WatchOrder {
	for _, w := range s.WatchOrders(userID) {
		for _, id := range w.Items {
			if id == entryID {
				w := w
				return &w
			}
		}
	}
	return nil
}

// SaveWatchOrder adds (ID 0) or replaces one of a user's watch orders and
// returns its id. An order with fewer than two titles is removed.
func (s *Store) SaveWatchOrder(userID int64, w WatchOrder) (int64, error) {
	seen := map[int64]bool{}
	var items []int64
	for _, id := range w.Items {
		if id > 0 && !seen[id] && s.entryOwnedBy(userID, id) {
			seen[id] = true
			items = append(items, id)
		}
	}
	if len(items) < 2 {
		if w.ID > 0 {
			return 0, s.DeleteWatchOrder(userID, w.ID)
		}
		return 0, fmt.Errorf("a watch order needs at least two titles")
	}
	// one title belongs to one order: take it out of the others
	for _, o := range s.WatchOrders(userID) {
		if o.ID == w.ID {
			continue
		}
		var keep []int64
		for _, id := range o.Items {
			if !seen[id] {
				keep = append(keep, id)
			}
		}
		if len(keep) != len(o.Items) {
			o.Items = keep
			if _, err := s.SaveWatchOrder(userID, o); err != nil && len(keep) >= 2 {
				return 0, err
			}
		}
	}
	data, _ := json.Marshal(items)
	if w.ID > 0 {
		_, err := s.DB.Exec(`UPDATE watch_orders SET name=?, items=? WHERE id=? AND user_id=?`, w.Name, string(data), w.ID, userID)
		return w.ID, err
	}
	res, err := s.DB.Exec(`INSERT INTO watch_orders(user_id, name, items, created_at) VALUES(?,?,?,?)`, userID, w.Name, string(data), Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteWatchOrder removes one of a user's watch orders.
func (s *Store) DeleteWatchOrder(userID, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM watch_orders WHERE id=? AND user_id=?`, id, userID)
	return err
}

func (s *Store) entryOwnedBy(userID, entryID int64) bool {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM entries WHERE id=? AND user_id=?`, entryID, userID).Scan(&n)
	return n > 0
}

// ---------- tier list ----------

// TierNames are the tier list's rows, best first.
var TierNames = []string{"S", "A", "B", "C", "D"}

// TierRank is where an entry sits on the tier list.
type TierRank struct {
	Tier string
	Pos  int
}

// Tiers returns a user's tier list: entry id → tier and place in its row.
func (s *Store) Tiers(userID int64) map[int64]TierRank {
	rows, err := s.DB.Query(`SELECT entry_id, tier, pos FROM tiers WHERE user_id=?`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[int64]TierRank{}
	for rows.Next() {
		var id int64
		var r TierRank
		if rows.Scan(&id, &r.Tier, &r.Pos) == nil {
			out[id] = r
		}
	}
	return out
}

// SetTierRow puts the given entries, in this order, in a tier ("" takes them
// off the list). Entries not in ids keep their place.
func (s *Store) SetTierRow(userID int64, tier string, ids []int64) error {
	ok := tier == ""
	for _, t := range TierNames {
		ok = ok || t == tier
	}
	if !ok {
		return fmt.Errorf("unknown tier %q", tier)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, id := range ids {
		// checked inside the transaction: the database has one connection
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM entries WHERE id=? AND user_id=?`, id, userID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		if tier == "" {
			_, err = tx.Exec(`DELETE FROM tiers WHERE user_id=? AND entry_id=?`, userID, id)
		} else {
			_, err = tx.Exec(`INSERT INTO tiers(user_id, entry_id, tier, pos) VALUES(?,?,?,?)
				ON CONFLICT(user_id, entry_id) DO UPDATE SET tier=excluded.tier, pos=excluded.pos`, userID, id, tier, i)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------- backlog cleanup ----------

// BacklogKept returns the planned titles you chose to keep, with the date
// until which they stay out of the cleanup.
func (s *Store) BacklogKept(userID int64) map[int64]string {
	rows, err := s.DB.Query(`SELECT entry_id, until FROM backlog_keep WHERE user_id=?`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var until string
		if rows.Scan(&id, &until) == nil {
			out[id] = until
		}
	}
	return out
}

// KeepBacklog keeps a planned title out of the cleanup until the given day.
func (s *Store) KeepBacklog(userID, entryID int64, until time.Time) error {
	if !s.entryOwnedBy(userID, entryID) {
		return sql.ErrNoRows
	}
	_, err := s.DB.Exec(`INSERT INTO backlog_keep(user_id, entry_id, until) VALUES(?,?,?)
		ON CONFLICT(user_id, entry_id) DO UPDATE SET until=excluded.until`, userID, entryID, until.Format("2006-01-02"))
	return err
}

// ---------- on this day ----------

// ActivityOnThisDay returns a user's activity on the same month and day in
// earlier years (newest year first).
func (s *Store) ActivityOnThisDay(userID int64, today time.Time) []Activity {
	rows, err := s.DB.Query(`SELECT a.id,a.entry_id,a.media_id,a.day,a.kind,a.amount,a.minutes,a.detail,a.created_at,coalesce(m.title,''),coalesce(m.type,''),coalesce(m.cover_local,''),coalesce(m.cover_url,'')
		FROM activity a LEFT JOIN media m ON m.id=a.media_id
		WHERE`+ageOKActivity+`AND a.user_id=? AND substr(a.day,5,6)=? AND a.day<? AND a.kind<>'score'
		ORDER BY a.day DESC, a.id DESC LIMIT 200`, userID, today.Format("-01-02"), today.Format("2006")+"-01-01")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Activity
	for rows.Next() {
		var a Activity
		var eid sql.NullInt64
		var cl, cu string
		if rows.Scan(&a.ID, &eid, &a.MediaID, &a.Day, &a.Kind, &a.Amount, &a.Minutes, &a.Detail, &a.CreatedAt, &a.Title, &a.Type, &cl, &cu) != nil {
			continue
		}
		a.EntryID, a.Cover = eid.Int64, cu
		if cl != "" {
			a.Cover = "/img/" + cl
		}
		out = append(out, a)
	}
	return out
}
