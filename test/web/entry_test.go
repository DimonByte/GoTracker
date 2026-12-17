package web_test

import (
	"encoding/json"
	"fmt"
	"gotracker/internal/core"
	. "gotracker/internal/web"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Moving something that already has a start / finish date to Watching or
// Completed asks first; "today" replaces the date, "keep" keeps it.
func TestStatusChangeAsksAboutDates(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.TV, Title: "Dated", TotalUnits: 10}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Paused, StartDate: "2020-01-02", EndDate: "2020-02-03"}
	_ = st.UpdateEntry(e)
	id := itoa(e.ID)
	var j map[string]any
	_ = json.Unmarshal(c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"current"}}).Body.Bytes(), &j)
	if j["ask_dates"] != "start" || j["date"] != "2020-01-02" {
		t.Fatalf("expected a question about the start date, got %v", j)
	}
	if got, _ := st.GetEntry(u.ID, e.ID); got.Status != core.Paused {
		t.Fatalf("status changed before the answer: %s", got.Status)
	}
	c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"current"}, "dates": {"today"}})
	if got, _ := st.GetEntry(u.ID, e.ID); got.Status != core.Current || got.StartDate != core.Today() {
		t.Fatalf("today: status %s start %s", got.Status, got.StartDate)
	}
	c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"completed"}, "dates": {"keep"}})
	if got, _ := st.GetEntry(u.ID, e.ID); got.Status != core.Completed || got.EndDate != "2020-02-03" {
		t.Fatalf("keep: status %s end %s", got.Status, got.EndDate)
	}
	// the saved choice answers without asking
	c.do("POST", "/settings/date-mode", url.Values{"mode": {"keep"}})
	c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"paused"}})
	j = nil
	_ = json.Unmarshal(c.do("POST", "/entry/"+id+"/quick", url.Values{"action": {"status"}, "value": {"repeating"}}).Body.Bytes(), &j)
	if j["ask_dates"] != nil {
		t.Fatalf("asked although the choice is saved: %v", j)
	}
}

// Purge leaves no history line, and removes the title's metadata when nobody
// else tracks it.
func TestPurgeEntry(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Movie, Title: "Never Was", TotalUnits: 1}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	e.Status = core.Completed
	_ = st.UpdateEntry(e)
	before := 0
	_ = st.DB.QueryRow(`SELECT count(*) FROM history WHERE user_id=?`, u.ID).Scan(&before)
	if w := c.do("POST", "/entry/"+itoa(e.ID)+"/purge", url.Values{}); w.Code != 200 {
		t.Fatalf("purge: %d %s", w.Code, w.Body.String())
	}
	var n int
	for q, want := range map[string]int{
		`SELECT count(*) FROM entries WHERE id=?`:        0,
		`SELECT count(*) FROM media WHERE id=?`:          0,
		`SELECT count(*) FROM activity WHERE entry_id=?`: 0,
	} {
		arg := e.ID
		if strings.Contains(q, "media WHERE") {
			arg = m.ID
		}
		_ = st.DB.QueryRow(q, arg).Scan(&n)
		if n != want {
			t.Errorf("%s = %d, want %d", q, n, want)
		}
	}
	_ = st.DB.QueryRow(`SELECT count(*) FROM history WHERE user_id=? AND (media_id=? OR action='delete')`, u.ID, m.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("purge left %d history lines", n)
	}
	// admins can turn it off
	c.do("POST", "/admin/features", url.Values{})
	m2 := &core.Media{Type: core.Movie, Title: "Stays"}
	_ = st.SaveMedia(m2)
	e2 := &core.Entry{UserID: u.ID, MediaID: m2.ID}
	_ = st.UpdateEntry(e2)
	c.do("POST", "/entry/"+itoa(e2.ID)+"/purge", url.Values{})
	if _, err := st.GetEntry(u.ID, e2.ID); err != nil {
		t.Fatal("purged although purging is turned off")
	}
}

// Dragging a cover onto the Watching or Completed tab opens the quick editor
// with that status; saving it must fill in the start / finish dates.
func TestDragToStatusFillsDates(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv, err := New(st)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("dragger", "password123", true)
	tok, _ := st.CreateSession(u.ID, "test")
	do := func(method, path string, form url.Values) *httptest.ResponseRecorder {
		var req *http.Request
		if form != nil {
			req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Accept", "application/json")
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		req.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}
	csrf := regexp.MustCompile(`data-csrf="([^"]+)"`).FindStringSubmatch(do("GET", "/", nil).Body.String())
	if csrf == nil {
		t.Fatal("no CSRF token on the page")
	}
	field := regexp.MustCompile(`<(?:input|textarea)[^>]*name="([^"]+)"[^>]*?(?:value="([^"]*)")?[^>]*>`)
	selected := regexp.MustCompile(`(?s)<select[^>]*name="([^"]+)"[^>]*>.*?<option[^>]*value="([^"]*)"[^>]*selected`)

	for _, to := range []core.Status{core.Current, core.Completed} {
		m := &core.Media{Type: core.TV, Title: "Drag " + string(to), TotalUnits: 10}
		_ = st.SaveMedia(m)
		e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
		if err := st.UpdateEntry(e); err != nil {
			t.Fatal(err)
		}
		// what the drop opens
		body := do("GET", "/entry/"+itoa(e.ID)+"/quickedit?status="+string(to), nil).Body.String()
		form := url.Values{}
		for _, m := range field.FindAllStringSubmatch(body, -1) {
			if strings.Contains(m[0], `type="checkbox"`) && !strings.Contains(m[0], "checked") {
				continue
			}
			form.Set(m[1], html.UnescapeString(m[2]))
		}
		for _, m := range selected.FindAllStringSubmatch(body, -1) {
			form.Set(m[1], m[2])
		}
		if form.Get("status") != string(to) {
			t.Fatalf("quick editor shows status %q, want %q", form.Get("status"), to)
		}
		form.Set("csrf", csrf[1])
		// what pressing Save sends
		if w := do("POST", "/entry/"+itoa(e.ID), form); w.Code >= 400 {
			t.Fatalf("save: %d %s", w.Code, w.Body.String())
		}
		got, _ := st.GetEntry(u.ID, e.ID)
		if got.Status != to || got.StartDate == "" || (to == core.Completed && got.EndDate == "") {
			t.Errorf("dragged to %s: status %s, started %q, finished %q", to, got.Status, got.StartDate, got.EndDate)
		}
	}
}

// "Took 3 weeks to watch" from the start and finish dates.
func TestTookText(t *testing.T) {
	cases := []struct{ a, b, w, want string }{
		{"2025-12-01", "2025-12-01", "watch", "Finished in a single day"},
		{"2025-12-01", "2025-12-05", "read", "Took 5 days to read"},
		{"2025-12-01", "2025-12-21", "watch", "Took 3 weeks to watch"},
		{"2025-01-01", "2025-05-01", "play", "Took 4 months to play"},
		{"2025-01-01", "2025-02-01", "listen", "Took 5 weeks to listen to"},
		{"2025-02-01", "2025-01-01", "watch", ""},
		{"", "2025-01-01", "watch", ""},
	}
	for _, c := range cases {
		if got := TookText(c.a, c.b, c.w); got != c.want {
			t.Errorf("TookText(%s, %s) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

// Two files of one episode become types (Subbed / Dubbed); hiding one leaves
// the other alone; different seasons are not mixed up.
func TestEpisodeVariants(t *testing.T) {
	mk := func(rel string, ep int) MediaFile {
		return MediaFile{Name: filepath.Base(rel), Rel: rel, Kind: "video", Episode: ep}
	}
	files := []MediaFile{
		mk("Bloom Into You (2018) S01E01 Subbed.mp4", 1),
		mk("Bloom Into You (2018) S01E01 Dubbed.mp4", 1),
		mk("Bloom Into You (2018) S01E02 Subbed.mp4", 2),
		mk(filepath.Join("Season 2", "Show 01.mp4"), 1),
	}
	for i := range files {
		files[i].Index = i
	}
	if n := AnnotateVariants(files, nil); n != 1 {
		t.Fatalf("episodes with more than one file = %d, want 1", n)
	}
	if files[0].Variant != "Subbed" || files[1].Variant != "Dubbed" {
		t.Fatalf("type names: %q, %q", files[0].Variant, files[1].Variant)
	}
	if len(files[0].Variants) != 1 || files[0].Variants[0].Index != 1 {
		t.Fatalf("the other type of episode 1: %+v", files[0].Variants)
	}
	if files[3].Variant != "" {
		t.Fatalf("season 2 episode 1 was mixed up with season 1: %q", files[3].Variant)
	}
	// keep only the dubbed file
	for i := range files {
		files[i].Variant, files[i].Variants = "", nil
	}
	AnnotateVariants(files, map[string]core.FilePref{files[0].Rel: {Rel: files[0].Rel, Hidden: true}, files[1].Rel: {Rel: files[1].Rel}})
	if !files[0].Hidden || files[1].Hidden || len(files[1].Variants) != 0 {
		t.Fatalf("hiding one file: %+v / %+v", files[0], files[1])
	}
}

// Reminders: set one, it rings once in the bell when due, then mark it done.
func TestReminders(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.TV, Title: "Remind Show"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
	_ = st.UpdateEntry(e)
	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if w := c.do("POST", "/reminders", url.Values{"action": {"add"}, "entry": {itoa(e.ID)}, "text": {"Rate this"}, "in": {""}, "due_iso": {past}}); w.Code >= 400 {
		t.Fatalf("add: %d %s", w.Code, w.Body.String())
	}
	if rs := st.Reminders(u.ID, e.ID, false); len(rs) != 1 || rs[0].Text != "Rate this" {
		t.Fatalf("saved: %+v", rs)
	}
	var j struct {
		Items []core.Notification `json:"items"`
	}
	for i := 0; i < 2; i++ { // asking twice must not ring twice
		_ = json.Unmarshal(c.do("GET", "/notifications.json", nil).Body.Bytes(), &j)
	}
	n := 0
	for _, it := range j.Items {
		if it.Kind == "reminder" {
			n++
			if !strings.Contains(it.Title, "Rate this") || it.Body != "Remind Show" {
				t.Fatalf("notification: %+v", it)
			}
		}
	}
	if n != 1 {
		t.Fatalf("reminder rang %d times, want once", n)
	}
	id := st.Reminders(u.ID, 0, false)[0].ID
	c.do("POST", "/reminders", url.Values{"action": {"done"}, "id": {itoa(id)}})
	if len(st.Reminders(u.ID, 0, false)) != 0 {
		t.Fatal("done reminder still open")
	}
	// someone else's entry can't get a reminder
	if w := c.do("POST", "/reminders", url.Values{"action": {"add"}, "entry": {"99999"}, "in": {"1h"}}); w.Code != http.StatusNotFound {
		t.Fatalf("reminder on a missing entry: %d", w.Code)
	}
}

// Each user's screenshots are in their own folder, and nobody else can open
// them or see them listed.
func TestScreenshotsArePrivate(t *testing.T) {
	c, st, u := newClient(t)
	if got := core.UserFolder(u); got != "users/rounder" {
		t.Fatalf("folder %q", got)
	}
	if got := core.UserFolder(&core.User{ID: 7, Username: "Zero Two"}); got != "users/ZeroTwo-7" {
		t.Fatalf("folder for a name with a space: %q", got)
	}
	rel := core.UserFolder(u) + "/screenshots/2026-12/u-test.jpg"
	p := filepath.Join(st.DataDir, filepath.FromSlash(rel))
	_ = os.MkdirAll(filepath.Dir(p), 0o750)
	if err := os.WriteFile(p, []byte("\xff\xd8\xff\xe0 not really a jpeg but fine for serving"), 0o600); err != nil {
		t.Fatal(err)
	}
	sh := &core.Shot{UserID: u.ID, At: -1, Image: rel, Title: "Secret shot"}
	if err := st.SaveShot(sh); err != nil {
		t.Fatal(err)
	}
	img := fmt.Sprintf("/shots/%d/image", sh.ID)
	if code := c.do("GET", img, nil).Code; code != 200 {
		t.Fatalf("owner can't open their screenshot: %d", code)
	}
	if body := c.do("GET", "/screenshots", nil).Body.String(); !strings.Contains(body, "Secret shot") || !strings.Contains(body, img) {
		t.Fatal("screenshot not listed for its owner")
	}
	// someone else
	u2, _ := st.CreateUser("other", "password123", false)
	tok, _ := st.CreateSession(u2.ID, "test")
	c2 := &tclient{t: t, srv: c.srv, tok: tok}
	if code := c2.do("GET", img, nil).Code; code != 404 {
		t.Fatalf("another user opened the screenshot: %d", code)
	}
	if body := c2.do("GET", "/screenshots", nil).Body.String(); strings.Contains(body, "Secret shot") {
		t.Fatal("another user sees the screenshot listed")
	}
	// deleting removes the file too
	if err := st.DeleteShot(u.ID, sh.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("picture left behind after deleting")
	}
}

// A marker saved from the player shows in the entry's Markers tab.
func TestMarkerOnEntry(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Marked Show"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	c.do("POST", "/shots", url.Values{"entry": {itoa(e.ID)}, "at": {"75.5"}, "marker": {"1"}, "title": {"Best fight"}, "file": {"ep1.mkv"}})
	body := c.do("GET", "/entry/"+itoa(e.ID), nil).Body.String()
	if !strings.Contains(body, "Best fight") || !strings.Contains(body, "Markers <em>1</em>") || !strings.Contains(body, "1:16") {
		t.Fatal("marker missing from the entry page")
	}
}

// A trailer link pasted on the entry page is kept apart from the metadata
// sites' one, used by the entry page player, and can be set back.
func TestCustomTrailerLink(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Trailer Test"}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Planned}
	_ = st.UpdateEntry(e)
	id := itoa(e.ID)
	if code := c.do("POST", "/entry/"+id+"/trailer", url.Values{"url": {"not a link"}}).Code; code >= 500 {
		t.Fatalf("bad link: %d", code)
	}
	c.do("POST", "/entry/"+id+"/trailer", url.Values{"url": {"https://youtu.be/dQw4w9WgXcQ?t=5"}})
	got, _ := st.GetMedia(m.ID)
	if got.Extra["trailer_custom"] != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" {
		t.Fatalf("saved %q", got.Extra["trailer_custom"])
	}
	var j map[string]any
	// nothing is loaded from YouTube until its terms are agreed to
	_ = json.Unmarshal(c.do("GET", "/entry/"+id+"/video.json?load=1", nil).Body.Bytes(), &j)
	if j["consent"] != true || j["src"] != nil {
		t.Fatalf("before agreeing, video.json: %v", j)
	}
	c.do("POST", "/settings/trailers", url.Values{"agree": {"1"}})
	j = nil
	_ = json.Unmarshal(c.do("GET", "/entry/"+id+"/video.json?load=1", nil).Body.Bytes(), &j)
	if j["kind"] != "youtube" || j["src"] != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" {
		t.Fatalf("video.json: %v", j)
	}
	// with the trailer playing at the top (the default) there is no second player
	usr, _ := st.GetUser(u.ID)
	if usr.Settings.EntryVideo != "" {
		if b := c.do("GET", "/entry/"+id, nil).Body.String(); strings.Contains(b, "data-trailer-load") || !strings.Contains(b, "tr-hero") {
			t.Fatal("the trailer is shown twice")
		}
	}
	usr.Settings.EntryVideo = ""
	_ = st.SaveUserSettings(u.ID, usr.Settings)
	body := c.do("GET", "/entry/"+id, nil).Body.String()
	if !strings.Contains(body, `data-trailer-src="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ"`) || !strings.Contains(body, "data-trailer-load") {
		t.Fatal("entry page doesn't offer to load the chosen trailer")
	}
	c.do("POST", "/entry/"+id+"/trailer", url.Values{"action": {"none"}})
	j = nil
	_ = json.Unmarshal(c.do("GET", "/entry/"+id+"/video.json?load=1", nil).Body.Bytes(), &j)
	if j["kind"] != nil {
		t.Fatalf("“no video” still gives one: %v", j)
	}
	c.do("POST", "/entry/"+id+"/trailer", url.Values{"action": {"auto"}})
	if got, _ := st.GetMedia(m.ID); got.Extra["trailer_custom"] != "" {
		t.Fatalf("not reset: %q", got.Extra["trailer_custom"])
	}
	c.do("POST", "/entry/"+id+"/trailer", url.Values{"url": {"https://www.nicovideo.jp/watch/sm9"}})
	if got, _ := st.GetMedia(m.ID); got.Extra["trailer_custom"] != "https://embed.nicovideo.jp/watch/sm9" {
		t.Fatalf("niconico: %q", got.Extra["trailer_custom"])
	}
}

// How the entry page video starts.
func TestEntryVideoStartMode(t *testing.T) {
	for _, tc := range []struct {
		in   core.UserSettings
		want string
	}{
		{core.UserSettings{}, ""},
		{core.UserSettings{EntryVideoStarts: "local"}, "local"},
		{core.UserSettings{EntryVideoStarts: "click"}, "click"},
		{core.UserSettings{EntryVideoClick: true}, "click"},
		{core.UserSettings{EntryVideoStarts: "auto"}, ""},
	} {
		if got := tc.in.EntryVideoStartMode(); got != tc.want {
			t.Fatalf("%q/%v: %q want %q", tc.in.EntryVideoStarts, tc.in.EntryVideoClick, got, tc.want)
		}
	}
}

// Cast cells: both names are links with their own search button.
func TestCastCellLinks(t *testing.T) {
	c, st, u := newClient(t)
	m := &core.Media{Type: core.Anime, Title: "Cast Cells",
		Cast: []core.Person{{Name: "Voice Person", Character: "Hero Kun", Image: "https://example.com/c.jpg"}}}
	_ = st.SaveMedia(m)
	e := &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current}
	_ = st.UpdateEntry(e)
	body := c.do("GET", "/entry/"+itoa(e.ID), nil).Body.String()
	for _, want := range []string{"kind=character&amp;name=Hero", "kind=person&amp;name=Voice", `data-find-name="Hero Kun"`, `data-find-name="Voice Person"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("%q missing from the cast cell", want)
		}
	}
	if !strings.Contains(c.do("GET", "/", nil).Body.String(), "anim-nav-slide") {
		t.Fatal("sidebar slide not on by default")
	}
}

// Dubbed and subbed copies in two folders: the file list splits into two
// groups, and Next / Previous step by episode inside the group you're in,
// even across the folder boundary, and fall back to the other group when an
// episode only exists there.
func TestEpisodeGroupsNext(t *testing.T) {
	mk := func(rel string, ep int) MediaFile {
		return MediaFile{Name: filepath.Base(rel), Rel: rel, Kind: "video", Episode: ep}
	}
	files := []MediaFile{
		mk(filepath.Join("Dub", "Show S01E01.mkv"), 1),
		mk(filepath.Join("Dub", "Show S01E02.mkv"), 2),
		mk(filepath.Join("Sub", "Show S01E01.mkv"), 1),
		mk(filepath.Join("Sub", "Show S01E02.mkv"), 2),
		mk(filepath.Join("Sub", "Show S01E03.mkv"), 3),
	}
	for i := range files {
		files[i].Index = i
	}
	AnnotateVariants(files, nil)
	if got := PlaylistGroupLabels(files); len(got) != 2 || got[0] != "Dubbed" || got[1] != "Subbed" {
		t.Fatalf("groups = %q, want [Dubbed Subbed]", got)
	}
	cases := []struct{ from, dir, want int }{
		{0, 1, 1},  // dub 1 → dub 2
		{2, 1, 3},  // sub 1 → sub 2
		{1, 1, 4},  // dub 2 → sub 3 (no dubbed episode 3), not back to sub 1
		{3, -1, 2}, // sub 2 → sub 1
		{1, -1, 0}, // dub 2 → dub 1
		{4, 1, -1}, // last episode: nothing next
	}
	for _, c := range cases {
		if got := StepInGroup(files, c.from, c.dir, ""); got != c.want {
			t.Errorf("from %s dir %d = %d, want %d", files[c.from].Rel, c.dir, got, c.want)
		}
	}
}
