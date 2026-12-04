package web_test

import (
	"encoding/json"
	"gotracker/internal/core"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Accounts are set up in one place: My sync & accounts. "Save & sync now"
// links the account and starts the sync (Playnite here: it fails at once,
// with no network).
func TestSyncCardSaveAndRun(t *testing.T) {
	c, st, u := newClient(t)
	rr := c.do("POST", "/sync", url.Values{"provider": {"playnite"}, "username": {"Z:/nowhere/playnite-export.json"}, "run": {"1"}, "mode": {"skip"}})
	if loc := rr.Header().Get("Location"); !strings.HasPrefix(loc, "/jobs/") {
		t.Fatalf("Save & sync now went to %q", loc)
	}
	if a, err := st.GetSyncAccount(u.ID, "playnite"); err != nil || a.Username == "" {
		t.Fatalf("account not saved: %v %v", a, err)
	}
	body := c.do("GET", "/data", nil).Body.String()
	if strings.Contains(body, `action="/import/online" class="stack">`) && strings.Contains(body, `name="provider" value="anilist" checked`) {
		t.Fatal("the online-account import grid is still there next to My sync & accounts")
	}
	if !strings.Contains(body, "Save &amp; sync now") {
		t.Fatal("no Save & sync now")
	}
}

// Admins save the account-sync keys from My sync & accounts without touching
// the metadata sites' keys; the update check saves from Updates on its own.
func TestAccountKeysAndUpdateSwitch(t *testing.T) {
	c, st, _ := newClient(t)
	_ = st.SetSetting("tmdb_api_key", "keep-me")
	_ = st.SetSetting("enrich_ratings", "1")
	c.do("POST", "/admin/providers", url.Values{"scope": {"accounts"}, "steam_api_key": {"steamkey"}, "media_servers_users": {"on"}})
	if st.GetSetting("steam_api_key") != "steamkey" || st.GetSetting("media_servers_users") != "1" || st.GetSetting("tmdb_api_key") != "keep-me" {
		t.Fatal("account keys")
	}
	c.do("POST", "/admin/providers", url.Values{"scope": {"global"}, "youtube_api_key": {"AIzaTest"}})
	if st.GetSetting("youtube_api_key") != "AIzaTest" || st.GetSetting("steam_api_key") != "steamkey" {
		t.Fatal("saving Global metadata lost the YouTube key or wiped the Steam key")
	}
	c.do("POST", "/admin/media", url.Values{"part": {"updates"}})
	if st.GetSetting("update_check") != "0" || st.GetSetting("enrich_ratings") != "1" {
		t.Fatalf("update switch: update %q enrich %q", st.GetSetting("update_check"), st.GetSetting("enrich_ratings"))
	}
}

// The native file dialog is only for a browser on the same computer.
func TestNativePickerOnlyLocal(t *testing.T) {
	c, _, _ := newClient(t)
	var j map[string]any
	_ = json.Unmarshal(c.do("POST", "/fs/native", url.Values{"kind": {"folder"}}).Body.Bytes(), &j)
	if j["unavailable"] != true {
		t.Fatalf("a remote browser got the native dialog: %v", j)
	}
}

// A local source's Test counts what is in the path typed, saved or not.
func TestLocalProviderSelfTest(t *testing.T) {
	c, _, _ := newClient(t)
	dir := t.TempDir()
	var j map[string]any
	_ = json.Unmarshal(c.do("POST", "/admin/providers/test", url.Values{"key": {"calibrelocal"}, "path": {dir}}).Body.Bytes(), &j)
	msg, _ := json.Marshal(j)
	if strings.Contains(string(msg), "Dune") {
		t.Fatalf("still searching for a title: %s", msg)
	}
	if _, err := os.Stat(filepath.Join(dir, "metadata.db")); err == nil {
		t.Fatal("unexpected")
	}
	if !strings.Contains(strings.ToLower(string(msg)), "metadata.db") && !strings.Contains(strings.ToLower(string(msg)), "calibre") {
		t.Fatalf("no useful answer for a folder without a library: %s", msg)
	}
}

// Media folders are saved from Data Providers → This computer, and local
// sources with scope=local don't touch the metadata sites' keys.
func TestMediaRootsAndScopes(t *testing.T) {
	c, st, u := newClient(t)
	dir := t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {dir}})
	if got := st.GetSetting("media_roots"); !strings.Contains(got, dir) {
		t.Fatalf("media roots: %q", got)
	}
	_ = st.SetSetting("tmdb_api_key", "keep-me")
	c.do("POST", "/admin/providers", url.Values{"scope": {"local"}, "calibre_library": {dir}})
	if st.GetSetting("tmdb_api_key") != "keep-me" {
		t.Fatal("saving local sources wiped a site key")
	}
	if b := c.do("GET", "/data", nil).Body.String(); !strings.Contains(b, `id="computer"`) {
		t.Fatal("no This computer section")
	}
	// local-only metadata for syncs is a saved choice
	c.do("POST", "/data/autoscan", url.Values{"sync_local_meta": {"on"}, "auto_sync_hours": {"24"}})
	if got, _ := st.GetUser(u.ID); !got.Settings.SyncLocalMeta || got.Settings.AutoSyncHours != 24 {
		t.Fatalf("automatic scans & sync: local %v, hours %d", got.Settings.SyncLocalMeta, got.Settings.AutoSyncHours)
	}
}

// About lists the metadata services and their terms.
func TestAboutServices(t *testing.T) {
	c, _, _ := newClient(t)
	b := c.do("GET", "/about", nil).Body.String()
	for _, s := range []string{"data-services", "TMDB", "MusicBrainz", "YouTube"} {
		if !strings.Contains(b, s) {
			t.Fatalf("About is missing %s", s)
		}
	}
}

// The first-time setup page renders, saves preferences and the admin's
// keys (empty boxes keep what's saved), and remembers it was finished.
func TestWelcomePage(t *testing.T) {
	c, st, u := newClient(t)
	body := c.do("GET", "/welcome", nil).Body.String()
	for _, want := range []string{`id="step-prefs"`, `id="step-meta"`, `id="step-import"`, `name="media_roots"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("%q missing from /welcome", want)
		}
	}
	c.do("POST", "/welcome", url.Values{"step": {"prefs"}, "rating_system": {"10"}, "region": {"gb"}, "types": {"anime", "movie"}})
	got, _ := st.GetUser(u.ID)
	if got.Settings.Region != "GB" || !got.Settings.TypeHidden(core.Game) || got.Settings.TypeHidden(core.Anime) {
		t.Fatalf("prefs: region %q hidden %v", got.Settings.Region, got.Settings.HiddenTypes)
	}
	_ = st.SetSetting("tmdb_api_key", "keep-me")
	c.do("POST", "/welcome", url.Values{"step": {"keys"}, "tmdb_api_key": {""}, "youtube_api_key": {"yt-key"}})
	if st.GetSetting("tmdb_api_key") != "keep-me" || st.GetSetting("youtube_api_key") != "yt-key" {
		t.Fatal("keys step overwrote a saved key or missed a new one")
	}
	c.do("POST", "/welcome", url.Values{"step": {"done"}})
	if st.GetSetting("welcome_done:"+itoa(u.ID)) != "1" {
		t.Fatal("not marked done")
	}
}
