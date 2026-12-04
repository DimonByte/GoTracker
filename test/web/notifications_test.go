package web_test

import (
	"context"
	"encoding/json"
	"gotracker/internal/core"
	. "gotracker/internal/web"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A finished sync shows up in the bell; seen and off work; the same upcoming
// release is only announced once.
func TestNotifications(t *testing.T) {
	c, st, u := newClient(t)
	srv := c.srv.(*Server)
	srv.Jobs.Start(u.ID, "Sync: AniList", func(ctx context.Context, j *core.Job) error {
		j.Logf("Imported 3 titles")
		return nil
	})
	var j struct {
		Items  []core.Notification `json:"items"`
		Unseen int                 `json:"unseen"`
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_ = json.Unmarshal(c.do("GET", "/notifications.json", nil).Body.Bytes(), &j)
		if len(j.Items) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(j.Items) != 1 || j.Items[0].Kind != "sync" || !strings.Contains(j.Items[0].Title, "Sync: AniList finished") || j.Unseen != 1 {
		t.Fatalf("no sync notification: %+v", j)
	}
	if !strings.Contains(j.Items[0].Body, "Imported 3 titles") || !strings.HasPrefix(j.Items[0].Link, "/jobs/") {
		t.Fatalf("notification body/link: %+v", j.Items[0])
	}
	// only newer ones after an id
	first := j.Items[0].ID
	j.Items = nil
	_ = json.Unmarshal(c.do("GET", "/notifications.json?after="+itoa(first), nil).Body.Bytes(), &j)
	if len(j.Items) != 0 {
		t.Fatalf("after= returned old notifications")
	}
	c.do("POST", "/notifications", url.Values{"action": {"seen"}})
	if n := st.UnseenNotifications(u.ID); n != 0 {
		t.Fatalf("still %d unseen", n)
	}
	// dedupe: an upcoming release is added once
	for i := 0; i < 2; i++ {
		_, _ = st.AddNotification(u.ID, core.Notification{Kind: "release", Title: "Soon"}, "release:1:0:2030-01-01")
	}
	if got := st.Notifications(u.ID, 0, 50); len(got) != 2 {
		t.Fatalf("expected 2 notifications, got %d", len(got))
	}
	// turned off: nothing new arrives
	set := u.Settings
	set.NotifyOff = true
	_ = st.SaveUserSettings(u.ID, set)
	srv.Jobs.Start(u.ID, "Import: CSV", func(ctx context.Context, j *core.Job) error { return nil })
	time.Sleep(300 * time.Millisecond)
	if got := st.Notifications(u.ID, 0, 50); len(got) != 2 {
		t.Fatalf("notified although notifications are off (%d)", len(got))
	}
	c.do("POST", "/notifications", url.Values{"action": {"clear"}})
	if got := st.Notifications(u.ID, 0, 50); len(got) != 0 {
		t.Fatalf("clear left %d", len(got))
	}
}

// Planned titles coming out within the chosen days are found.
func TestPlannedReleasingSoon(t *testing.T) {
	_, st, u := newClient(t)
	soon := &core.Media{Type: core.Movie, Title: "Out Soon", ReleaseDate: time.Now().AddDate(0, 0, 2).Format("2006-01-02")}
	later := &core.Media{Type: core.Movie, Title: "Out Later", ReleaseDate: time.Now().AddDate(0, 0, 40).Format("2006-01-02")}
	done := &core.Media{Type: core.Movie, Title: "Seen It", ReleaseDate: soon.ReleaseDate}
	for _, m := range []*core.Media{soon, later, done} {
		_ = st.SaveMedia(m)
	}
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: soon.ID, Status: core.Planned})
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: later.ID, Status: core.Planned})
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: done.ID, Status: core.Completed})
	got := st.PlannedReleasingSoon(u.ID, 3)
	if len(got) != 1 || got[0].Title != "Out Soon" {
		t.Fatalf("releasing soon: %+v", got)
	}
}

// The bell's answer counts new errors on their own.
func TestBellErrorCount(t *testing.T) {
	c, st, u := newClient(t)
	_, _ = st.AddNotification(u.ID, core.Notification{Kind: "error", Title: "Broke"}, "a")
	_, _ = st.AddNotification(u.ID, core.Notification{Kind: "sync", Title: "Synced"}, "b")
	var j map[string]any
	_ = json.Unmarshal(c.do("GET", "/notifications.json", nil).Body.Bytes(), &j)
	if j["errors"] != float64(1) || j["unseen"] != float64(2) {
		t.Fatalf("bell: %v", j)
	}
}

// The activity window's data: what is running, and duplicates waiting.
func TestActivityWindowData(t *testing.T) {
	c, _, _ := newClient(t)
	var j map[string]any
	if err := json.Unmarshal(c.do("GET", "/activity.json", nil).Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"busy", "kinds", "duplicates"} {
		if _, ok := j[k]; !ok {
			t.Fatalf("activity.json has no %q: %v", k, j)
		}
	}
	body := c.do("GET", "/", nil).Body.String()
	if !strings.Contains(body, `id="actInd"`) {
		t.Fatal("the activity window isn't on the page")
	}
	if !strings.Contains(body, `href="/data"`) {
		t.Fatal("no Data Providers link in the user menu")
	}
}

// The top bar's activity icon has something to ask.
func TestActivityJSON(t *testing.T) {
	c, _, _ := newClient(t)
	var j map[string]any
	if err := json.Unmarshal(c.do("GET", "/activity.json", nil).Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	if _, ok := j["busy"]; !ok {
		t.Fatalf("activity.json: %v", j)
	}
}
