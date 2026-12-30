package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
)

// Notification kinds a user can mute one by one (Settings → Notifications).
// i18n: text
var notifyKinds = []struct{ Key, Name string }{
	{"error", "Errors (admins only)"},
	{"sync", "A sync with another site finished"},
	{"import", "An import or scan finished"},
	{"release", "Something I plan to watch / read comes out soon"},
	{"radar", "A studio or person I follow has something new (Release radar)"},
	{"reminder", "A reminder I set is due"},
	{"subscription", "A subscription renews or ends soon"},
	{"reply", "Someone replied to a comment of mine"},
	{"badge", "I earned an achievement badge"},
	{"stalled", "Something I'm in the middle of hasn't moved in a month"},
}

// notifyWanted says whether a user wants this kind of notification.
func notifyWanted(u *core.User, kind string) bool {
	return u != nil && !u.Settings.NotifyOff && !u.Settings.NotifyMute[kind]
}

// notify stores a notification for one user, if they want it.
func (s *Server) notify(userID int64, n core.Notification, dedupe string) {
	u, err := s.Store.GetUser(userID)
	if err != nil || !notifyWanted(u, n.Kind) {
		return
	}
	_, _ = s.Store.AddNotification(userID, n, dedupe)
}

// jobKind sorts finished jobs: syncs, imports and scans get a notification.
func jobKind(name string) string {
	switch {
	case strings.HasPrefix(name, "Sync: "):
		return "sync"
	case strings.HasPrefix(name, "Import: "), strings.HasPrefix(name, "Add from media folders"), name == "Add installed games", name == "Metadata scan":
		return "import"
	}
	return ""
}

// jobFinished turns a finished sync or import into a notification.
func (s *Server) jobFinished(j *core.Job) {
	snap := j.Snapshot()
	kind := jobKind(snap.Name)
	if kind == "" && snap.Status != "failed" {
		return // other jobs (compressing pictures…) only tell you when they fail
	}
	if kind == "" {
		kind = "error"
	}
	title := uiText(snap.Name + " finished")
	switch snap.Status {
	case "failed":
		title = uiText(snap.Name + " failed")
	case "cancelled":
		title = uiText(snap.Name + " was cancelled")
	}
	body := ""
	if len(snap.Log) > 0 {
		body = snap.Log[len(snap.Log)-1]
	}
	if r := []rune(body); len(r) > 1000 {
		body = string(r[:1000]) + "…"
	}
	s.notify(j.UserID, core.Notification{Kind: kind, Title: title, Body: body, Link: "/jobs/" + snap.ID}, "")
}

// errNotify passes problems GoTracker records on to the admins, at most one
// a minute each so a burst of errors doesn't bury everything else.
func (s *Server) errNotify(text string) {
	errNotifyMu.Lock()
	if time.Since(errNotifyLast) < time.Minute {
		errNotifyMu.Unlock()
		return
	}
	errNotifyLast = time.Now()
	errNotifyMu.Unlock()
	if r := []rune(text); len(r) > 2000 {
		text = string(r[:2000]) + "…"
	}
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		if u.IsAdmin {
			s.notify(u.ID, core.Notification{Kind: "error", Title: "Something went wrong", Body: text, Link: "/errors"}, "")
		}
	}
}

var (
	errNotifyMu   sync.Mutex
	errNotifyLast time.Time
)

// releaseNotices tells each user about planned titles coming out within the
// days they chose (once per title and date).
func (s *Server) releaseNotices() {
	users, _ := s.Store.ListUsers()
	for _, u := range users {
		if !notifyWanted(u, "release") {
			continue
		}
		days := u.Settings.NotifyDays
		if days <= 0 {
			days = 3
		}
		for _, r := range s.Store.PlannedReleasingSoon(u.ID, days) {
			day := r.When[:min(10, len(r.When))]
			when := "on " + day
			if t, err := time.Parse("2006-01-02", day); err == nil {
				switch d := int(time.Until(t).Hours() / 24); {
				case day == time.Now().Format("2006-01-02"):
					when = "today"
				case d <= 0:
					when = "tomorrow"
				default:
					when = fmt.Sprintf("in %d days (%s)", d+1, t.Format("Jan 2"))
				}
			}
			title := r.Title + " comes out " + when
			if r.Episode > 0 {
				title = fmt.Sprintf("%s episode %d airs %s", r.Title, r.Episode, when)
			}
			_, _ = s.Store.AddNotification(u.ID, core.Notification{Kind: "release", Title: title, Link: fmt.Sprintf("/entry/%d", r.EntryID)},
				fmt.Sprintf("release:%d:%d:%s", r.MediaID, r.Episode, day))
		}
	}
}

// notificationsJSON: GET /notifications.json?after=ID — new ones for the
// toasts, plus the unseen count for the bell.
func (s *Server) notificationsJSON(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	s.ringReminders(u)
	s.ringSubscriptions(u)
	list := s.Store.Notifications(u.ID, after, 30)
	if list == nil {
		list = []core.Notification{}
	}
	writeJSON(w, 200, map[string]any{"items": list, "unseen": s.Store.UnseenNotifications(u.ID), "errors": s.Store.UnseenErrors(u.ID), "off": u.Settings.NotifyOff})
}

// notificationsPost: POST /notifications with action=seen|clear.
func (s *Server) notificationsPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	switch r.FormValue("action") {
	case "seen":
		s.Store.MarkNotificationsSeen(u.ID)
	case "clear":
		s.Store.ClearNotifications(u.ID)
	default:
		writeJSON(w, 400, map[string]string{"error": "unknown action"})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": "done"})
}
