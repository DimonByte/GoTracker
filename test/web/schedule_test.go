package web_test

import (
	"net/url"
	"strings"
	"testing"
)

// Scheduled jobs: the page lists the jobs, and saving one job's timing
// changes only that job.
func TestScheduledJobs(t *testing.T) {
	c, st, me := newClient(t)
	w := c.do("GET", "/schedule", nil)
	if w.Code != 200 {
		t.Fatalf("page: %d", w.Code)
	}
	for _, want := range []string{"Automatic scan", "Sync linked accounts", "Back up the database", "Run now"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("page lacks %q", want)
		}
	}
	c.do("POST", "/schedule/save", url.Values{"job": {"backup"}, "auto_backup_hours": {"48"}})
	if got := st.GetSetting("auto_backup_hours"); got != "48" {
		t.Fatalf("backup hours = %q", got)
	}
	c.do("POST", "/schedule/save", url.Values{"job": {"backup"}, "auto_backup_hours": {"-3"}})
	if got := st.GetSetting("auto_backup_hours"); got != "48" {
		t.Fatalf("a bad number was saved: %q", got)
	}
	c.do("POST", "/schedule/save", url.Values{"job": {"datacheck"}})
	if st.GetSetting("data_check_weekly") != "0" || st.GetSetting("auto_backup_hours") != "48" {
		t.Fatalf("datacheck=%q backup=%q", st.GetSetting("data_check_weekly"), st.GetSetting("auto_backup_hours"))
	}
	// the scan timing, from this page, leaves the metadata choice alone
	c.do("POST", "/data/autoscan", url.Values{"part": {"meta"}, "sync_local_meta": {"on"}})
	c.do("POST", "/data/autoscan", url.Values{"part": {"sync"}, "auto_sync_hours": {"24"}})
	u, _ := st.GetUser(me.ID)
	if u == nil || !u.Settings.SyncLocalMeta || u.Settings.AutoSyncHours != 24 {
		t.Fatalf("settings after saving: %+v", u)
	}
}

// Settings → Video player and Previews & sounds each save only their own fields.
func TestPlaybackSettingsSplit(t *testing.T) {
	c, st, u := newClient(t)
	c.do("POST", "/settings/playback", url.Values{"part": {"previews"}, "sounds": {"on"}, "hover_trailer": {"on"}})
	c.do("POST", "/settings/playback", url.Values{"part": {"player"}, "player_fullscreen": {"on"}, "player_skip": {"85"}, "credits_auto": {"on"}})
	got, err := st.GetUser(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := got.Settings
	if !s.Sounds || !s.HoverTrailer || !s.PlayerFullscreen || s.PlayerSkip != 85 || !s.CreditsAutoSkip {
		t.Fatalf("sounds=%v hover=%v fullscreen=%v skip=%d credits=%v", s.Sounds, s.HoverTrailer, s.PlayerFullscreen, s.PlayerSkip, s.CreditsAutoSkip)
	}
}
