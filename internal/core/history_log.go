package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// HistoryEvent is one line of the audit log ("rating 5.5 → 10 via web").
type HistoryEvent struct {
	ID        int64
	UserID    int64
	TS        string
	Action    string // add, update, delete, import, sync, metadata, merge, backup, restore, settings
	Source    string // web, api, webhook, sync:anilist, import, scanner, system
	EntryID   int64
	MediaID   int64
	Title     string
	MediaType MediaType
	Field     string
	Old       string
	New       string
	Detail    string
	Cover     string // the title's cover, when it is still in the library
}

// LogHistory appends an event.
func (s *Store) LogHistory(ev HistoryEvent) {
	if ev.TS == "" {
		ev.TS = Now()
	}
	if ev.Source == "" {
		ev.Source = "web"
	}
	var eid, mid any
	if ev.EntryID > 0 {
		eid = ev.EntryID
	}
	if ev.MediaID > 0 {
		mid = ev.MediaID
	}
	_, _ = s.DB.Exec(`INSERT INTO history(user_id,ts,action,source,entry_id,media_id,title,media_type,field,old_value,new_value,detail) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		ev.UserID, ev.TS, ev.Action, ev.Source, eid, mid, ev.Title, ev.MediaType, ev.Field, ev.Old, ev.New, ev.Detail)
}

// HistoryFilter selects history rows.
type HistoryFilter struct {
	UserID  int64
	Action  string
	Source  string
	Type    MediaType
	Query   string
	EntryID int64
	Day     string // YYYY-MM-DD (local)
	Limit   int
	Offset  int
}

// ListHistory returns events newest first plus the total count.
func (s *Store) ListHistory(f HistoryFilter) ([]HistoryEvent, int) {
	where := []string{ageOKHistory, "user_id=?"}
	args := []any{f.UserID}
	if f.Action != "" {
		where = append(where, "action=?")
		args = append(args, f.Action)
	}
	if f.Source != "" {
		where = append(where, "source LIKE ?")
		args = append(args, f.Source+"%")
	}
	if f.Type != "" {
		where = append(where, "media_type=?")
		args = append(args, f.Type)
	}
	if d, err := time.ParseInLocation("2006-01-02", f.Day, time.Local); err == nil {
		where = append(where, "ts >= ? AND ts < ?")
		args = append(args, d.UTC().Format(time.RFC3339), d.AddDate(0, 0, 1).UTC().Format(time.RFC3339))
	}
	if f.EntryID > 0 {
		where = append(where, "entry_id=?")
		args = append(args, f.EntryID)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, "(title LIKE ? OR detail LIKE ?)")
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	w := strings.Join(where, " AND ")
	var total int
	_ = s.DB.QueryRow(`SELECT count(*) FROM history WHERE `+w, args...).Scan(&total) // #nosec G202 -- w joins only the fixed conditions above; values are ? arguments
	if f.Limit <= 0 {
		f.Limit = 100
	}
	rows, err := s.DB.Query(`SELECT id,user_id,ts,action,source,coalesce(entry_id,0),coalesce(media_id,0),title,media_type,field,old_value,new_value,detail,
		coalesce((SELECT CASE WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END FROM media m WHERE m.id=history.media_id),'')
		FROM history WHERE `+w+fmt.Sprintf(` ORDER BY ts DESC, id DESC LIMIT %d OFFSET %d`, f.Limit, f.Offset), args...) // #nosec G202 -- filters use ? placeholders
	if err != nil {
		return nil, 0
	}
	defer rows.Close()
	var out []HistoryEvent
	for rows.Next() {
		var e HistoryEvent
		if err := rows.Scan(&e.ID, &e.UserID, &e.TS, &e.Action, &e.Source, &e.EntryID, &e.MediaID, &e.Title, &e.MediaType, &e.Field, &e.Old, &e.New, &e.Detail, &e.Cover); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, total
}

// ClearHistory deletes a user's audit log.
func (s *Store) ClearHistory(userID int64) {
	_, _ = s.DB.Exec(`DELETE FROM history WHERE user_id=?`, userID)
}

// ClearHistorySince removes the history lines written since t (the last
// hour, today, this week…) and returns how many went.
func (s *Store) ClearHistorySince(userID int64, t time.Time) int64 {
	res, err := s.DB.Exec(`DELETE FROM history WHERE user_id=? AND ts>=?`, userID, t.UTC().Format(time.RFC3339))
	if err != nil {
		return 0
	}
	n, _ := res.RowsAffected()
	return n
}

func fstr(f *float64) string {
	if f == nil {
		return ""
	}
	return strconv.FormatFloat(*f, 'f', 1, 64)
}

func bstr(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// logEntryDiff writes one history row per changed field.
func (s *Store) logEntryDiff(old, e *Entry) {
	title, typ := "", MediaType("")
	if e.Media != nil {
		title, typ = e.Media.Title, e.Media.Type
	}
	base := HistoryEvent{UserID: e.UserID, EntryID: e.ID, MediaID: e.MediaID, Title: title, MediaType: typ, Source: e.Source}
	if old == nil {
		ev := base
		ev.Action, ev.Field, ev.New = "add", "status", string(e.Status)
		s.LogHistory(ev)
		return
	}
	ch := func(field, a, b string) {
		if a != b {
			ev := base
			ev.Action, ev.Field, ev.Old, ev.New = "update", field, a, b
			s.LogHistory(ev)
		}
	}
	ch("status", string(old.Status), string(e.Status))
	ch("score", fstr(old.Score), fstr(e.Score))
	ch("progress", strconv.Itoa(old.Progress), strconv.Itoa(e.Progress))
	ch("repeats", strconv.Itoa(old.Repeats), strconv.Itoa(e.Repeats))
	ch("start_date", old.StartDate, e.StartDate)
	ch("end_date", old.EndDate, e.EndDate)
	ch("owned", bstr(old.Owned), bstr(e.Owned))
	ch("owned_format", old.OwnedFormat, e.OwnedFormat)
	ch("favorite", bstr(old.Favorite), bstr(e.Favorite))
	ch("playtime", strconv.Itoa(old.PlaytimeMin), strconv.Itoa(e.PlaytimeMin))
	ch("local_path", old.LocalPath, e.LocalPath)
	ch("tags", strings.Join(old.Tags, ", "), strings.Join(e.Tags, ", "))
	if old.Notes != e.Notes {
		ev := base
		ev.Action, ev.Field, ev.Detail = "update", "notes", "notes edited"
		s.LogHistory(ev)
	}
}
