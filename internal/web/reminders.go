package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Reminders: "Watch this", "Rate this" or your own note, at a time you pick.
// When the time comes the reminder rings in the bell (and as a toast).

// reminderPresets are the ready-made texts on an entry's "Remind me" menu.
// i18n: text
var reminderPresets = []string{"Watch / read / play this", "Rate this", "Continue this", "Write a review", "Check for a new episode"}

// reminderDue works out when a reminder is for: a quick choice ("1h",
// "tonight", "tomorrow", "week") or an exact time from the form. The browser
// sends the exact time with its own UTC offset (due_iso); without it the
// time is read in the server's time zone.
func reminderDue(r *http.Request, now time.Time) (time.Time, bool) {
	local := now.Local()
	at9 := func(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 9, 0, 0, 0, d.Location()) }
	switch r.FormValue("in") {
	case "1h":
		return now.Add(time.Hour), true
	case "3h":
		return now.Add(3 * time.Hour), true
	case "tonight":
		t := time.Date(local.Year(), local.Month(), local.Day(), 20, 0, 0, 0, local.Location())
		if !t.After(local) {
			t = t.Add(24 * time.Hour)
		}
		return t, true
	case "tomorrow":
		return at9(local.AddDate(0, 0, 1)), true
	case "weekend":
		d := local.AddDate(0, 0, 1)
		for d.Weekday() != time.Saturday {
			d = d.AddDate(0, 0, 1)
		}
		return at9(d), true
	case "week":
		return at9(local.AddDate(0, 0, 7)), true
	case "month":
		return at9(local.AddDate(0, 1, 0)), true
	}
	if v := strings.TrimSpace(r.FormValue("due_iso")); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t, true
		}
	}
	if v := strings.TrimSpace(r.FormValue("due")); v != "" {
		for _, f := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02"} {
			if t, err := time.ParseInLocation(f, v, time.Local); err == nil {
				return t, true
			}
		}
	}
	return time.Time{}, false
}

// remindersPage: GET /reminders — everything you set, with what's done.
func (s *Server) remindersPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	all := s.Store.Reminders(u.ID, 0, true)
	var open, done []core.Reminder
	for _, x := range all {
		if x.Done {
			done = append(done, x)
		} else {
			open = append(open, x)
		}
	}
	p := s.page(r, "Reminders", "reminders", map[string]any{"Open": open, "Done": done, "Presets": reminderPresets})
	s.render(w, "reminders", p)
}

// remindersPost: POST /reminders — add, done, undo, snooze, delete, clear-done.
func (s *Server) remindersPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	back := "/reminders"
	if v := r.FormValue("back"); strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") && !strings.HasPrefix(v, "/\\") {
		back = v
	}
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	msg := ""
	var err error
	switch r.FormValue("action") {
	case "add":
		entryID, _ := strconv.ParseInt(r.FormValue("entry"), 10, 64)
		if entryID > 0 {
			if _, gerr := s.Store.GetEntry(u.ID, entryID); gerr != nil {
				http.NotFound(w, r)
				return
			}
		}
		text := strings.TrimSpace(r.FormValue("text"))
		if text == "" || text == "custom" {
			text = strings.TrimSpace(r.FormValue("custom"))
		}
		if text == "" {
			text = "Reminder"
		}
		due, ok := reminderDue(r, time.Now())
		if !ok {
			redirectMsg(w, r, back, "", "Pick when to be reminded")
			return
		}
		if _, err = s.Store.AddReminder(u.ID, entryID, text, due); err == nil {
			msg = "Reminder set for " + due.Local().Format("Mon 2 Jan, 15:04")
		}
	case "done":
		err, msg = s.Store.SetReminderDone(u.ID, id, true), "Marked done"
	case "undo":
		err, msg = s.Store.SetReminderDone(u.ID, id, false), "Back on your list"
	case "snooze":
		due, ok := reminderDue(r, time.Now())
		if !ok {
			due = time.Now().Add(24 * time.Hour)
		}
		err, msg = s.Store.SnoozeReminder(u.ID, id, due), "Snoozed until "+due.Local().Format("Mon 2 Jan, 15:04")
	case "delete":
		err, msg = s.Store.DeleteReminder(u.ID, id), "Reminder removed"
	case "clear-done":
		_, err = s.Store.DB.Exec(`DELETE FROM reminders WHERE user_id=? AND done=1`, u.ID)
		msg = "Removed the finished reminders"
	default:
		redirectMsg(w, r, back, "", "Unknown action")
		return
	}
	if err != nil {
		if wantsJSON(r) {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	if wantsJSON(r) { // the hover card's Remind me
		writeJSON(w, 200, map[string]string{"ok": msg})
		return
	}
	redirectMsg(w, r, back, msg, "")
}

// ringReminders turns reminders that are due into notifications. It runs
// whenever the bell asks for news, so they ring within a minute or so.
func (s *Server) ringReminders(u *core.User) {
	for _, x := range s.Store.DueReminders(u.ID) {
		n := core.Notification{Kind: "reminder", Title: "Reminder: " + x.Text, Link: "/reminders"}
		if x.EntryID > 0 {
			n.Body, n.Link = x.Title, fmt.Sprintf("/entry/%d", x.EntryID)
		}
		if notifyWanted(u, "reminder") {
			_, _ = s.Store.AddNotification(u.ID, n, fmt.Sprintf("reminder:%d:%s", x.ID, x.Due))
		}
	}
}
