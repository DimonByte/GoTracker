package web_test

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
	. "gotracker/internal/web"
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

// Clearing history by range keeps older lines.
func TestClearHistoryRange(t *testing.T) {
	c, st, u := newClient(t)
	old := time.Now().AddDate(0, 0, -20).UTC().Format(time.RFC3339)
	_, _ = st.DB.Exec(`INSERT INTO history(user_id,ts,action,source,entry_id,media_id,title,media_type,field,old_value,new_value,detail) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, old, "update", "web", 0, 0, "Old", "movie", "status", "", "", "")
	_, _ = st.DB.Exec(`INSERT INTO history(user_id,ts,action,source,entry_id,media_id,title,media_type,field,old_value,new_value,detail) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.ID, core.Now(), "update", "web", 0, 0, "New", "movie", "status", "", "", "")
	c.do("POST", "/history/clear", url.Values{"range": {"week"}})
	var titles []string
	rows, _ := st.DB.Query(`SELECT title FROM history WHERE user_id=?`, u.ID)
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		titles = append(titles, s)
	}
	rows.Close()
	if strings.Join(titles, ",") != "Old" {
		t.Fatalf("after clearing a week: %v", titles)
	}
	c.do("POST", "/history/clear", url.Values{"range": {"all"}})
	var n int
	_ = st.DB.QueryRow(`SELECT count(*) FROM history WHERE user_id=?`, u.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("clear all left %d", n)
	}
}

// Subtitles named like the video are found anywhere in the folder, and ASS
// subtitles become WebVTT.
func TestNamedSubtitles(t *testing.T) {
	all := []string{"Show/extras/Show S01E02.en.srt", "Show/Show S01E02 [English].ass", "Show/Show S01E03.srt", "Show/Show S01E020.srt"}
	got := MatchNamedSubs("Show S01E02.mkv", nil, all)
	if len(got) != 2 {
		t.Fatalf("matched %v", got)
	}
	for _, g := range got {
		if strings.Contains(g, "E03") || strings.Contains(g, "E020") {
			t.Fatalf("matched another episode: %v", got)
		}
	}
	ass := "[Script Info]\nTitle: x\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.50,0:00:03.00,Default,,0,0,0,,{\\i1}Hello{\\i0}\\Nthere, you\n"
	vtt := AssToVTT(ass)
	if !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "00:00:01.500 --> 00:00:03.000\n<i>Hello</i>\nthere, you") {
		t.Fatalf("vtt:\n%s", vtt)
	}
}

// New themes are saved and used.
func TestDarkClassicTheme(t *testing.T) {
	c, _, _ := newClient(t)
	c.do("POST", "/settings/appearance", url.Values{"theme": {"classic-dark"}})
	if body := c.do("GET", "/", nil).Body.String(); !strings.Contains(body, `data-theme="classic-dark"`) {
		t.Fatal("classic-dark theme not applied")
	}
	if body := c.do("GET", "/settings", nil).Body.String(); !strings.Contains(body, `value="y2k-dark"`) || !strings.Contains(body, `value="terminal"`) {
		t.Fatal("new themes missing from Settings")
	}
}
