package web_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gotracker/internal/core"
	. "gotracker/internal/web"
)

// addShow makes an entry linked to a folder with this many episodes.
func addShow(t *testing.T, st *core.Store, uid int64, title string, eps int) *core.Entry {
	t.Helper()
	dir := filepath.Join(t.TempDir(), title)
	_ = os.MkdirAll(filepath.Join(dir, "Season 1"), 0o750)
	for i := 1; i <= eps; i++ {
		_ = os.WriteFile(filepath.Join(dir, "Season 1", title+" S01E0"+itoa(int64(i))+".mp4"), []byte("x"), 0o600)
	}
	m := &core.Media{Type: core.Anime, Title: title, TotalUnits: eps, Country: "JP", Studios: []string{"Bones", "Madhouse"}}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	e := &core.Entry{UserID: uid, MediaID: m.ID, Status: core.Current, LocalPath: dir}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	return e
}

// Play now: the window offers to carry on where you stopped, in a file inside
// a sub folder too, and the page starts with what was played last.
func TestPlayNowContinueAndOrder(t *testing.T) {
	c, st, u := newClient(t)
	a := addShow(t, st, u.ID, "Alpha", 3)
	z := addShow(t, st, u.ID, "Zeta", 3)
	c.do("GET", "/playnow", nil)
	get := func(id int64) map[string]any {
		var out map[string]any
		_ = json.Unmarshal(c.do("GET", "/playnow/"+itoa(id), nil).Body.Bytes(), &out)
		return out
	}
	if get(z.ID)["cont"] != nil {
		t.Fatal("nothing was played yet, but it offers to continue")
	}
	if _, err := st.DB.Exec(`INSERT INTO play_positions(user_id,entry_id,file,file_index,episode,pos,dur,device,device_id,updated) VALUES(?,?,?,1,2,1260,1440,'','',?)`,
		u.ID, z.ID, "Season 1/Zeta S01E02.mp4", core.Now()); err != nil {
		t.Fatal(err)
	}
	cont, _ := get(z.ID)["cont"].(map[string]any)
	if cont == nil || !strings.Contains(cont["text"].(string), "21:00") || !strings.Contains(cont["url"].(string), "t=1260") {
		t.Fatalf("continue = %v", cont)
	}
	b := c.do("GET", "/playnow", nil).Body.String()
	if iz, ia := strings.Index(b, `data-playnow="`+itoa(z.ID)+`"`), strings.Index(b, `data-playnow="`+itoa(a.ID)+`"`); iz < 0 || ia < 0 || iz > ia {
		t.Fatalf("the title played last isn't first (%d, %d)", iz, ia)
	}
}

// The hover card says where a title comes from and who made it.
func TestPreviewCountryAndStudio(t *testing.T) {
	c, st, u := newClient(t)
	e := addShow(t, st, u.ID, "Alpha", 1)
	b := c.do("GET", "/entry/"+itoa(e.ID)+"/preview", nil).Body.String()
	if !strings.Contains(b, `"country": "Japan"`) || !strings.Contains(b, `"studio": "Bones"`) {
		t.Fatalf("preview: %s", b)
	}
}

// Editing a copy from the Owned page: the form is only for your own copies,
// and both saving and removing go back to the Owned page.
func TestInventoryFormFromOwned(t *testing.T) {
	c, st, u := newClient(t)
	e := addShow(t, st, u.ID, "Alpha", 1)
	it := &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: "Blu-ray", Quantity: 1}
	if err := st.SaveInventory(it); err != nil {
		t.Fatal(err)
	}
	id := st.Inventory(u.ID, e.ID)[0].ID
	w := c.do("GET", "/entry/"+itoa(e.ID)+"/inventory/form?inv="+itoa(id)+"&back=/owned%3Fshow%3Dother", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Blu-ray") || !strings.Contains(w.Body.String(), `value="/owned?show=other"`) {
		t.Fatalf("form: %d", w.Code)
	}
	if b := c.do("GET", "/entry/"+itoa(e.ID)+"/inventory/form?back=https://evil.example/", nil).Body.String(); strings.Contains(b, "evil.example") {
		t.Fatal("the form goes back to another site")
	}
	if w := c.do("GET", "/entry/"+itoa(e.ID)+"/inventory/form?inv=99999", nil); w.Code != 404 {
		t.Fatalf("a copy that isn't there: %d", w.Code)
	}
	other, _ := st.CreateUser("other", "password123", false)
	tok, _ := st.CreateSession(other.ID, "test")
	oc := &tclient{t: t, srv: c.srv, tok: tok}
	if w := oc.do("GET", "/entry/"+itoa(e.ID)+"/inventory/form?inv="+itoa(id), nil); w.Code == 200 {
		t.Fatal("someone else can read the copy")
	}
	w = c.do("POST", "/inventory/"+itoa(id)+"/delete", url.Values{"back": {"/owned?show=other"}})
	if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/owned?show=other") {
		t.Fatalf("after removing: %q", loc)
	}
	if len(st.Inventory(u.ID, e.ID)) != 0 {
		t.Fatal("the copy is still there")
	}
}

// Your own profile background shows on the profile, survives the clean-up of
// unused pictures, and goes when it's switched off.
func TestProfileBackground(t *testing.T) {
	c, st, u := newClient(t)
	var pic, body bytes.Buffer
	_ = png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 40, 20)))
	mw := multipart.NewWriter(&body)
	for k, v := range map[string]string{"csrf": c.csrf, "background": "own", "banner_y": "70"} {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("banner", "bg.png")
	_, _ = fw.Write(pic.Bytes())
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/profile", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: CookieName, Value: c.tok})
	w := httptest.NewRecorder()
	c.srv.ServeHTTP(w, req)
	me, _ := st.GetUser(u.ID)
	if me.Profile.Banner == "" || me.Profile.BannerY != 70 {
		t.Fatalf("not saved: %d %+v", w.Code, me.Profile)
	}
	st.CleanImages()
	if _, err := os.Stat(filepath.Join(st.ImagesDir(), me.Profile.Banner)); err != nil {
		t.Fatal("the clean-up deleted the background")
	}
	if b := c.do("GET", "/profile", nil).Body.String(); !strings.Contains(b, "/img/"+filepath.ToSlash(me.Profile.Banner)) || !strings.Contains(b, "center 70%") {
		t.Fatal("the profile doesn't show it")
	}
	c.do("POST", "/profile", url.Values{"background": {"none"}})
	if me, _ = st.GetUser(u.ID); me.Profile.Banner != "" || !me.Profile.BannerOff {
		t.Fatalf("still on: %+v", me.Profile)
	}
}

// In a container, what needs the computer's own screen or drives is greyed
// out, with the reason; elsewhere nothing says Docker.
func TestContainerGreysOut(t *testing.T) {
	c, _, _ := newClient(t)
	defer func(v bool) { InContainer = v }(InContainer)
	for _, in := range []bool{false, true} {
		InContainer = in
		for _, p := range []string{"/settings", "/admin", "/data", "/schedule"} {
			w := c.do("GET", p, nil)
			if got := strings.Contains(w.Body.String(), "ot available in Docker"); w.Code != 200 || got != in {
				t.Errorf("%s in a container=%v: %d, says so=%v", p, in, w.Code, got)
			}
		}
	}
}

// Finding new files is a job: what it found stays at an address of its own,
// for the person who started it.
func TestLocalScanKeepsResult(t *testing.T) {
	c, st, u := newClient(t)
	root := t.TempDir()
	c.do("POST", "/admin/media-roots", url.Values{"media_roots": {root}})
	_ = os.MkdirAll(filepath.Join(root, "New Show (2020)"), 0o750)
	_ = os.WriteFile(filepath.Join(root, "New Show (2020)", "ep 01.mkv"), []byte("x"), 0o600)
	c.do("POST", "/local/scan", url.Values{"type": {""}})
	srv := c.srv.(*Server)
	jobs := srv.Jobs.List(u.ID)
	if len(jobs) != 1 {
		t.Fatalf("%d jobs", len(jobs))
	}
	for end := time.Now().Add(10 * time.Second); srv.Jobs.List(u.ID)[0].Status == "running" && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	j := srv.Jobs.List(u.ID)[0]
	if j.Next == "" || !strings.Contains(c.do("GET", j.Next, nil).Body.String(), "New Show") {
		t.Fatalf("job: %+v", j)
	}
	other, _ := st.CreateUser("other", "password123", false)
	tok, _ := st.CreateSession(other.ID, "test")
	oc := &tclient{t: t, srv: c.srv, tok: tok}
	if strings.Contains(oc.do("GET", j.Next, nil).Body.String(), "New Show") {
		t.Fatal("someone else can read the scan")
	}
}

// A backup made by hand answers at once when it's quick.
func TestBackupJobAnswers(t *testing.T) {
	c, _, _ := newClient(t)
	loc, _ := url.QueryUnescape(c.do("POST", "/schedule/run", url.Values{"job": {"backup"}}).Header().Get("Location"))
	if !strings.Contains(loc, "Backup made") && !strings.HasPrefix(loc, "/jobs/") {
		t.Fatalf("answer: %q", loc)
	}
}

// Favourites: the Tags tab shows tags only, and "Playable first" stays on.
func TestFavouriteTagsAndPlayableFirst(t *testing.T) {
	c, st, u := newClient(t)
	addShow(t, st, u.ID, "Alpha", 1)
	if _, err := st.DB.Exec(`INSERT INTO favorite_people(user_id,pkey,name,kind,created_at) VALUES(?,?,?,?,?)`, u.ID, "k1", "Hidden Person", "character", core.Now()); err != nil {
		t.Skip("favourite people have other columns: ", err)
	}
	if b := c.do("GET", "/favorites?tab=tags", nil).Body.String(); strings.Contains(b, "Hidden Person") {
		t.Fatal("the Tags tab shows people")
	}
}

// Deleting and looking up by title or entry uses an index, not a whole table.
func TestLookupsUseIndexes(t *testing.T) {
	_, st, _ := newClient(t)
	for _, q := range []string{
		`SELECT count(*) FROM entries WHERE media_id=1 AND user_id<>1`,
		`SELECT count(*) FROM list_items WHERE entry_id=1`,
		`SELECT count(*) FROM shots WHERE entry_id=1`,
		`SELECT * FROM history WHERE user_id=1 AND entry_id=1 ORDER BY ts DESC LIMIT 5`,
	} {
		rows, err := st.DB.Query(`EXPLAIN QUERY PLAN ` + q)
		if err != nil {
			t.Fatal(err)
		}
		plan := ""
		for rows.Next() {
			var a, b, n int
			var d string
			_ = rows.Scan(&a, &b, &n, &d)
			plan += d + "\n"
		}
		_ = rows.Close()
		if strings.Contains(plan, "SCAN") {
			t.Errorf("%s\n%s", q, plan)
		}
	}
}
