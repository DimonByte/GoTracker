package web_test

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// Each media folder keeps its own "only this computer's details" tick, and
// saving paths alone (an older form) doesn't lose it.
func TestMediaFolderLocalOnly(t *testing.T) {
	c, st, _ := newClient(t)
	a, b := t.TempDir(), t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"root_path": {a, "", b}, "root_type": {"", "", "book"}, "root_local": {"0", "0", "1"}})
	var got []string
	_ = json.Unmarshal([]byte(st.GetSetting("media_root_local")), &got)
	if len(got) != 1 || got[0] != filepath.Clean(b) {
		t.Fatalf("ticked: %v", got)
	}
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {b}})
	if !strings.Contains(st.GetSetting("media_root_local"), filepath.Base(b)) || !strings.Contains(st.GetSetting("media_root_types"), "book") {
		t.Fatalf("lost: %s %s", st.GetSetting("media_root_local"), st.GetSetting("media_root_types"))
	}
	page := c.do("GET", "/data", nil).Body.String()
	for _, id := range []string{`id="computer"`, `id="computer-sources"`, `id="computer-import"`, `name="root_local" value="1"`} {
		if !strings.Contains(page, id) {
			t.Errorf("%s missing from Data Providers", id)
		}
	}
}

// The old one-switch-per-person choice becomes a tick on every folder, once.
func TestLocalMetaMovesToFolders(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("reader", "password123", true)
	u.Settings.SyncLocalMeta = true
	_ = st.SaveUserSettings(u.ID, u.Settings)
	dir := t.TempDir()
	_ = st.SetSetting("media_roots", dir)
	if _, err := New(st); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.GetSetting("media_root_local"), filepath.Base(dir)) {
		t.Fatalf("not ticked: %q", st.GetSetting("media_root_local"))
	}
}

func addGame(t *testing.T, st *core.Store, u *core.User, m *core.Media, format, dir string) *core.Entry {
	t.Helper()
	m.Type = core.Game
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned, Owned: true, OwnedFormat: format, LocalPath: dir}
	if err := st.SaveEntry(e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestGameLibrary(t *testing.T) {
	c, st, u := newClient(t)
	dir := filepath.Join(t.TempDir(), "Undertale")
	_ = os.MkdirAll(dir, 0o750)
	portal := &core.Media{Title: "Portal 2", Studios: []string{"Valve"}, Platforms: []string{"PC (Microsoft Windows)", "Mac"}}
	portal.AddID("steam", "620", "")
	p := addGame(t, st, u, portal, "Steam", "")
	ut := addGame(t, st, u, &core.Media{Title: "Undertale", Platforms: []string{"Windows"},
		Creators: []core.Person{{Name: "Toby Fox", Role: "Developer"}, {Name: "8-4 & Co", Role: "Publisher"}}}, "GOG", dir)
	addGame(t, st, u, &core.Media{Title: "Bloodborne", Platforms: []string{"PlayStation 4"}, Studios: []string{"FromSoftware"}}, "PlayStation", "")

	list := func(f core.EntryFilter) string {
		f.UserID, f.Type, f.Sort = u.ID, core.Game, "title"
		es, _, err := st.ListEntries(f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range es {
			out = append(out, e.Media.Title)
		}
		return strings.Join(out, ",")
	}
	for name, x := range map[string]struct{ got, want string }{
		"store":     {list(core.EntryFilter{Store: "steam"}), "Portal 2"},
		"no store":  {list(core.EntryFilter{Store: "nope"}), ""},
		"platform":  {list(core.EntryFilter{Platform: "PC"}), "Portal 2,Undertale"},
		"developer": {list(core.EntryFilter{Studio: "toby fox"}), "Undertale"},
		"publisher": {list(core.EntryFilter{Studio: "8-4 & Co"}), "Undertale"},
		"studio":    {list(core.EntryFilter{Studio: "Valve"}), "Portal 2"},
	} {
		if x.got != x.want {
			t.Errorf("%s: %q, want %q", name, x.got, x.want)
		}
	}
	names := func(role string) string {
		var out []string
		for _, s := range st.StudioCounts(u.ID, true, "", role) {
			out = append(out, s.Name)
		}
		return strings.Join(out, ",")
	}
	if got := names("dev"); got != "FromSoftware,Toby Fox,Valve" {
		t.Errorf("developers: %s", got)
	}
	if got := names("pub"); got != "8-4 & Co" {
		t.Errorf("publishers: %s", got)
	}

	page := c.do("GET", "/library/game", nil).Body.String()
	for _, want := range []string{`name="store"`, `name="platform"`, `data-game-play="` + itoa(ut.ID) + `"`} {
		if !strings.Contains(page, want) {
			t.Errorf("%s missing from the games library", want)
		}
	}
	if strings.Contains(page, `data-game-play="`+itoa(p.ID)+`"`) {
		t.Error("a game that isn't on this computer has a Play button")
	}
	if b := c.do("GET", "/entry/"+itoa(p.ID)+"/launch", nil).Body.String(); !strings.Contains(b, "steam://rungameid/620") {
		t.Error("steam launch:", b)
	}
	if b := c.do("GET", "/entry/"+itoa(ut.ID)+"/launch", nil).Body.String(); !strings.Contains(strings.ReplaceAll(b, " ", ""), `"run":true`) {
		t.Error("folder launch:", b)
	}
	if w := c.do("GET", "/studios?type=game&role=pub", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "8-4 &amp; Co") || strings.Contains(w.Body.String(), "Toby Fox") {
		t.Error("the publishers page:", w.Code)
	}
}

func TestOtherTitles(t *testing.T) {
	c, st, u := newClient(t)
	add := func(title string, cast ...core.Person) int64 {
		m := &core.Media{Type: core.Anime, Title: title, Cast: cast}
		if err := st.SaveMedia(m); err != nil {
			t.Fatal(err)
		}
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Completed}
		if err := st.SaveEntry(e); err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	id := add("Violet Evergarden", core.Person{Name: "Yui Ishikawa", Character: "Violet"})
	add("Attack on Titan", core.Person{Name: "Yui Ishikawa", Character: "Mikasa"})
	add("Violet Evergarden: The Movie", core.Person{Name: "Someone Else", Character: "Violet"})
	page := c.do("GET", "/entry/"+itoa(id), nil).Body.String()
	if strings.Count(page, "data-other-titles") != 2 || strings.Contains(page, "Also in") {
		t.Fatalf("%d Other titles buttons", strings.Count(page, "data-other-titles"))
	}
	get := func(kind, name string) string {
		return c.do("GET", "/people/titles?kind="+kind+"&name="+url.QueryEscape(name)+"&from="+itoa(id), nil).Body.String()
	}
	if b := get("person", "Yui Ishikawa"); !strings.Contains(b, "Attack on Titan") || !strings.Contains(b, "As Mikasa") || strings.Contains(b, "The Movie") {
		t.Error("voice actor:", b)
	}
	if b := get("character", "Violet"); !strings.Contains(b, "The Movie") || !strings.Contains(b, "Voiced by Someone Else") || strings.Contains(b, "Titan") {
		t.Error("character:", b)
	}
	if b := get("person", "Nobody"); !strings.Contains(strings.ReplaceAll(b, " ", ""), `"titles":[]`) {
		t.Error("unknown:", b)
	}
}
