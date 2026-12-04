package web_test

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
)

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

// Characters & People starts on characters, pages, and filters by library.
func TestPeoplePaging(t *testing.T) {
	c, st, u := newClient(t)
	var cast []core.Person
	for i := 0; i < 30; i++ {
		cast = append(cast, core.Person{Name: "Actor " + itoa(int64(i)), Character: "Char " + itoa(int64(i))})
	}
	m := &core.Media{Type: core.Anime, Title: "Big Cast", Cast: cast}
	_ = st.SaveMedia(m)
	_ = st.UpdateEntry(&core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current})
	body := c.do("GET", "/people?per=24", nil).Body.String()
	if !strings.Contains(body, "Char 1") || strings.Contains(body, `class="people-tile k-person"`) {
		t.Fatal("the default view isn't characters")
	}
	if !strings.Contains(body, "Page 1 of 2") {
		t.Fatal("no pager")
	}
	if b := c.do("GET", "/people?per=24&page=2", nil).Body.String(); !strings.Contains(b, "Page 2 of 2") {
		t.Fatal("page 2")
	}
	if b := c.do("GET", "/people?kind=character&type=movie", nil).Body.String(); strings.Contains(b, "Char 1") {
		t.Fatal("the library filter let an anime character through")
	}
	// the entry page sends cast names to their page, not to a search
	_ = st.SaveMedia(m)
	e, _, _ := st.ListEntries(core.EntryFilter{UserID: u.ID})
	if b := c.do("GET", "/entry/"+itoa(e[0].ID)+"?tab=cast", nil).Body.String(); !strings.Contains(b, "/people/view?kind=character&amp;name=Char") {
		t.Fatal("cast links don't go to the character page")
	}
}

// A library's banner can rotate; 0 keeps one picture.
func TestBannerRotateSetting(t *testing.T) {
	c, st, u := newClient(t)
	c.do("POST", "/settings/appearance", url.Values{"banner_rotate": {"2"}, "banner_rotate_unit": {"min"}})
	if got, _ := st.GetUser(u.ID); got.Settings.BannerRotate != 120 {
		t.Fatalf("2 minutes saved as %d s", got.Settings.BannerRotate)
	}
	c.do("POST", "/settings/appearance", url.Values{"banner_rotate": {"0"}})
	if got, _ := st.GetUser(u.ID); got.Settings.BannerRotate != 0 {
		t.Fatalf("0 saved as %d", got.Settings.BannerRotate)
	}
}

// Lists: deleting keeps the entries unless asked; merge and empty work.
func TestListManagement(t *testing.T) {
	c, st, u := newClient(t)
	var ids []int64
	for _, n := range []string{"One", "Two"} {
		m := &core.Media{Type: core.Movie, Title: n}
		_ = st.SaveMedia(m)
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
		_ = st.UpdateEntry(e)
		ids = append(ids, e.ID)
	}
	a := &core.List{UserID: u.ID, Name: "A"}
	b := &core.List{UserID: u.ID, Name: "B"}
	_ = st.SaveList(a)
	_ = st.SaveList(b)
	_ = st.SetListMembership(u.ID, a.ID, ids[0], true)
	_ = st.SetListMembership(u.ID, b.ID, ids[1], true)

	c.do("POST", "/lists/manage", url.Values{"id": {itoa(a.ID)}, "op": {"merge"}, "into": {itoa(b.ID)}})
	if _, err := st.GetList(u.ID, a.ID); err == nil {
		t.Fatal("merged list still there")
	}
	if n := len(st.ListEntryIDs(u.ID, b.ID)); n != 2 {
		t.Fatalf("merged list has %d entries", n)
	}
	c.do("POST", "/lists/manage", url.Values{"id": {itoa(b.ID)}, "op": {"rename"}, "name": {"Bee"}})
	if l, _ := st.GetList(u.ID, b.ID); l.Name != "Bee" {
		t.Fatalf("rename: %q", l.Name)
	}
	c.do("POST", "/lists/manage", url.Values{"id": {itoa(b.ID)}, "op": {"clear"}})
	if n := len(st.ListEntryIDs(u.ID, b.ID)); n != 0 {
		t.Fatalf("emptied list has %d", n)
	}
	_ = st.SetListMembership(u.ID, b.ID, ids[0], true)
	c.do("POST", "/lists/"+itoa(b.ID)+"/delete", url.Values{"entries": {"keep"}})
	if _, err := st.GetEntry(u.ID, ids[0]); err != nil {
		t.Fatal("deleting a list deleted its entry")
	}
	d := &core.List{UserID: u.ID, Name: "D"}
	_ = st.SaveList(d)
	_ = st.SetListMembership(u.ID, d.ID, ids[1], true)
	c.do("POST", "/lists/"+itoa(d.ID)+"/delete", url.Values{"entries": {"delete"}})
	if _, err := st.GetEntry(u.ID, ids[1]); err == nil {
		t.Fatal("“delete its entries too” kept the entry")
	}
	if _, err := st.GetEntry(u.ID, ids[0]); err != nil {
		t.Fatal("an entry outside the list was deleted")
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

// Wrapped can be narrowed to one library.
func TestWrappedPerLibrary(t *testing.T) {
	c, _, _ := newClient(t)
	if code := c.do("GET", "/wrapped?type=anime", nil).Code; code != 200 {
		t.Fatalf("wrapped per library: %d", code)
	}
	if code := c.do("GET", "/wrapped?type=nonsense", nil).Code; code != 200 {
		t.Fatalf("wrapped bad type: %d", code)
	}
}
