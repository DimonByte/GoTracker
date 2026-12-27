package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/imports"
	"gotracker/internal/meta"
)

// DVDs, Blu-rays and CDs in this computer's drive. Browsers can't play discs,
// so VLC does; GoTracker finds the entry the disc belongs to and keeps its
// status and score beside it. Nothing on a disc is copied or unlocked.

// readDiscs is replaced in tests.
var readDiscs = imports.Discs

var discCache struct {
	sync.Mutex
	at   time.Time
	list []imports.Disc
}

// discsNow lists the discs, reading the drives at most every few seconds.
func discsNow() []imports.Disc {
	discCache.Lock()
	defer discCache.Unlock()
	if time.Since(discCache.at) > 3*time.Second {
		discCache.list, discCache.at = readDiscs(), time.Now()
	}
	return discCache.list
}

// discAllowed lists the accounts an admin lets use the drive (Admin → Users).
func (s *Server) discAllowed() map[int64]bool {
	out := map[int64]bool{}
	for _, v := range strings.Split(s.Store.GetSetting("disc_users"), ",") {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			out[id] = true
		}
	}
	return out
}

func (s *Server) setDiscAllowed(id int64, on bool) error {
	m := s.discAllowed()
	if on {
		m[id] = true
	} else {
		delete(m, id)
	}
	var ids []string
	for k := range m {
		ids = append(ids, itoa(k))
	}
	sort.Strings(ids)
	return s.Store.SetSetting("disc_users", strings.Join(ids, ","))
}

// discMay: the drive belongs to the computer GoTracker runs on, so only admins
// and the accounts an admin ticked may see what is in it or start it.
func (s *Server) discMay(u *core.User) bool {
	return u != nil && (u.IsAdmin || s.discAllowed()[u.ID])
}

// discUser: allowed, and hasn't turned discs off for themselves.
func (s *Server) discUser(u *core.User) bool { return s.discMay(u) && !u.Settings.DiscsOff }

func pickDisc(drive string) (imports.Disc, bool) {
	list := discsNow()
	for _, d := range list {
		if d.Drive == drive {
			return d, true
		}
	}
	if drive == "" && len(list) > 0 {
		return list[0], true
	}
	return imports.Disc{}, false
}

// discTypes are the libraries a kind of disc can belong to.
func discTypes(kind string) []core.MediaType {
	switch kind {
	case "cd":
		return []core.MediaType{core.Music}
	case "data":
		return []core.MediaType{core.Game}
	}
	return []core.MediaType{core.Movie, core.TV, core.Anime}
}

// ---------- which entry a disc belongs to ----------

// discLinks remembers the answers: the disc itself, and its title (so disc 2
// of a set follows disc 1).
func (s *Server) discLinks(userID int64) map[string]int64 {
	out := map[string]int64{}
	_ = json.Unmarshal([]byte(s.Store.GetSetting("disc_links:"+itoa(userID))), &out)
	return out
}

func discTitleKey(d imports.Disc, title string) string {
	if title == "" {
		return ""
	}
	return "title:" + d.Kind + ":" + core.NormTitle(title) + ":" + strconv.Itoa(d.Season)
}

func (s *Server) linkDisc(userID int64, d imports.Disc, title string, entryID int64) {
	m := s.discLinks(userID)
	m[d.Key()] = entryID
	if k := discTitleKey(d, title); k != "" {
		m[k] = entryID
	}
	if b, err := json.Marshal(m); err == nil {
		_ = s.Store.SetSetting("disc_links:"+itoa(userID), string(b))
	}
}

// matchDisc finds the entry a disc belongs to: the one it was linked to, else
// the one title that fits. When several fit they are returned to choose from.
func (s *Server) matchDisc(u *core.User, d imports.Disc, title string) (*core.Entry, []*core.Entry) {
	links := s.discLinks(u.ID)
	for _, k := range []string{d.Key(), discTitleKey(d, title)} {
		if id := links[k]; k != "" && id > 0 {
			if e, err := s.Store.GetEntry(u.ID, id); err == nil {
				return e, nil
			}
		}
	}
	want := core.NormTitle(title)
	if want == "" {
		return nil, nil
	}
	season := ""
	if d.Season > 1 {
		season = strconv.Itoa(d.Season)
	}
	var best []*core.Entry
	top := 0
	for _, t := range discTypes(d.Kind) {
		es, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Sort: "title", NoAdult: !u.Settings.ShowAdult, NoHidden: true, Limit: 100000})
		for _, e := range es {
			n := 0
			for _, name := range append([]string{e.Media.Title, e.Media.OriginalTitle}, e.Media.AltTitles...) {
				n = max(n, discScore(core.NormTitle(name), want, season, len(d.Label) >= 15))
			}
			if n > top {
				best, top = nil, n
			}
			if n > 0 && n == top {
				best = append(best, e)
			}
		}
	}
	if len(best) == 1 && top >= 3 {
		return best[0], nil
	}
	return nil, best[:min(len(best), 8)]
}

// discScore: how well a title fits what the disc says (0 = not at all).
func discScore(have, want, season string, cut bool) int {
	switch {
	case have == "":
		return 0
	case season != "" && (have == want+season || have == want+"season"+season):
		return 5 // the season's own entry
	case have == want:
		return 4
	case cut && len(want) >= 10 && strings.HasPrefix(have, want):
		return 3 // labels stop after 16 or 32 letters
	case len(want) >= 5 && (strings.HasPrefix(have, want) || len(have) >= 5 && strings.HasPrefix(want, have)):
		return 1 // only worth asking about
	}
	return 0
}

// ---------- what an audio CD is ----------

var cdNames sync.Map // disc key → string

// cdTitle asks MusicBrainz which album has these track lengths. Only the
// lengths are sent. "" when offline or unknown.
func (s *Server) cdTitle(ctx context.Context, d imports.Disc) string {
	if d.Kind != "cd" || len(d.TOC) < 2 || meta.Offline() {
		return ""
	}
	if p := s.Reg.Get("musicbrainz"); p == nil || !s.Reg.Enabled(ctx, p) {
		return ""
	}
	if v, ok := cdNames.Load(d.Key()); ok {
		return v.(string)
	}
	n := len(d.TOC) - 1
	toc := []string{"1", strconv.Itoa(n), strconv.Itoa(d.TOC[n])}
	for _, at := range d.TOC[:n] {
		toc = append(toc, strconv.Itoa(at))
	}
	var out struct {
		Releases []struct {
			Title string `json:"title"`
		} `json:"releases"`
	}
	c, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := meta.GetJSON(c, "https://musicbrainz.org/ws/2/discid/-?fmt=json&toc="+strings.Join(toc, "+"), &out, nil); err != nil {
		return "" // asked again next time
	}
	title := ""
	if len(out.Releases) > 0 {
		title = out.Releases[0].Title
	}
	cdNames.Store(d.Key(), title)
	return title
}

func (s *Server) discTitle(ctx context.Context, d imports.Disc) string {
	if t := s.cdTitle(ctx, d); t != "" {
		return t
	}
	return d.Title
}

// ---------- pages ----------

type discView struct {
	D       imports.Disc
	Title   string
	E       *core.Entry
	M       *core.Media
	Maybe   []*core.Entry
	Types   []core.TypeInfo
	Change  bool // choosing another entry
	Others  []imports.Disc
	Local   bool
	VLC     bool
	Tracks  int
	NoDrive bool
}

// discWhyNot says why the Disc page is closed to someone.
func (s *Server) discWhyNot(u *core.User) string {
	if s.discMay(u) {
		return "Discs are turned off for you: Settings → External apps turns them back on"
	}
	return "The disc drive is only for admins and the accounts they allow (Admin → Users)"
}

// discPage: GET /disc — the disc in the drive and the entry it belongs to.
func (s *Server) discPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if !s.discUser(u) {
		redirectMsg(w, r, "/playnow", "", s.discWhyNot(u))
		return
	}
	v := &discView{Local: isLocalRequest(r), VLC: findVLC() != ""}
	d, ok := pickDisc(r.URL.Query().Get("drive"))
	if !ok {
		v.NoDrive = !imports.HasDiscDrive()
		s.render(w, "disc", s.page(r, "Disc", "disc", v))
		return
	}
	v.D, v.Title, v.Others = d, s.discTitle(r.Context(), d), discsNow()
	v.Tracks = max(0, len(d.TOC)-1)
	v.E, v.Maybe = s.matchDisc(u, d, v.Title)
	if v.E != nil {
		v.M = v.E.Media
	}
	v.Change = v.E != nil && r.URL.Query().Get("change") == "1"
	for _, t := range discTypes(d.Kind) {
		v.Types = append(v.Types, t.Info())
	}
	if len(v.Types) > 1 && d.Season+d.Number > 0 { // one of a set: a show before a film
		v.Types = append(v.Types[1:], v.Types[0])
	}
	s.render(w, "disc", s.page(r, "Disc", "disc", v))
}

// discStatus: GET /disc/status — the disc in the drive now, so a page can say
// when one is put in.
func (s *Server) discStatus(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{}
	if s.discUser(s.currentUser(r)) {
		if d, ok := pickDisc(""); ok {
			name := core.FirstNonEmptyString(d.Title, d.Label, "A disc")
			out = map[string]string{"key": d.Key(), "name": name, "kind": d.KindName(), "drive": d.Drive}
		}
	}
	writeJSON(w, 200, out)
}

// discPlay: POST /disc/play — opens the disc in VLC on this computer.
func (s *Server) discPlay(w http.ResponseWriter, r *http.Request) {
	fail := func(code int, msg string) { writeJSON(w, code, map[string]string{"error": msg}) }
	if u := s.currentUser(r); !s.discUser(u) {
		fail(403, s.discWhyNot(u))
		return
	}
	if !isLocalRequest(r) {
		fail(403, "A disc can only be started from the computer it's in")
		return
	}
	d, ok := pickDisc(r.FormValue("drive"))
	scheme := map[string]string{"dvd": "dvd", "bluray": "bluray", "cd": "cdda"}[d.Kind]
	if !ok || scheme == "" {
		fail(404, "There's no DVD, Blu-ray or CD in the drive")
		return
	}
	vlc := findVLC()
	if vlc == "" {
		fail(404, "VLC isn't installed. Play the disc in another player and keep this page open to rate it")
		return
	}
	link := scheme + ":///" + strings.TrimPrefix(filepath.ToSlash(d.Drive), "/")
	cmd := exec.Command(vlc, link) // #nosec G204 -- VLC, with the address of a drive this computer listed; no shell; local requests only
	if err := cmd.Start(); err != nil {
		fail(500, "VLC couldn't be started: "+err.Error())
		return
	}
	go func() { _ = cmd.Wait() }()
	writeJSON(w, 200, map[string]string{"ok": "Playing in VLC"})
}

// formDisc is the disc a form is about; it may have been taken out since.
func (s *Server) formDisc(w http.ResponseWriter, r *http.Request) (*core.User, imports.Disc, bool) {
	u := s.currentUser(r)
	d, ok := pickDisc(r.FormValue("drive"))
	if !s.discUser(u) || !ok || d.Key() != r.FormValue("key") {
		redirectMsg(w, r, "/disc", "", "That disc isn't in the drive any more")
		return nil, d, false
	}
	return u, d, true
}

func discURL(d imports.Disc) string { return "/disc?drive=" + url.QueryEscape(d.Drive) }

// discLink: POST /disc/link — remembers which entry this disc is.
func (s *Server) discLink(w http.ResponseWriter, r *http.Request) {
	u, d, ok := s.formDisc(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.FormValue("entry"), 10, 64)
	e, err := s.Store.GetEntry(u.ID, id)
	if err != nil {
		redirectMsg(w, r, discURL(d), "", "Pick one of your entries")
		return
	}
	s.linkDisc(u.ID, d, s.discTitle(r.Context(), d), e.ID)
	redirectMsg(w, r, discURL(d), "Linked to "+u.Settings.DisplayTitle(e.Media), "")
}

// discNew: POST /disc/new — adds an entry for this disc, as owned, with its
// details looked up when a title fits well.
func (s *Server) discNew(w http.ResponseWriter, r *http.Request) {
	u, d, ok := s.formDisc(w, r)
	if !ok {
		return
	}
	title, t := strings.TrimSpace(r.FormValue("title")), core.MediaType(r.FormValue("type"))
	if title == "" || len(title) > 300 || !t.Valid() {
		redirectMsg(w, r, discURL(d), "", "Give the entry a title and a library")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	var e *core.Entry
	if m, err := s.Store.FindMediaByTitle(t, title, 0); err == nil { // already yours
		e, _ = s.Store.GetEntryByMedia(u.ID, m.ID)
	}
	if e == nil && !meta.Offline() {
		if res := s.Reg.BestMatch(ctx, title, 0, t, u.Settings.ShowAdult); len(res) > 0 && meta.MatchScore(title, 0, res[0]) >= 70 {
			e, _ = s.AddFromProvider(ctx, u, res[0].Provider, res[0].ID, t, core.Current)
		}
	}
	if e == nil {
		m := &core.Media{Type: t, Title: title, Manual: true}
		if err := s.Store.SaveMedia(m); err != nil {
			redirectMsg(w, r, discURL(d), "", "The entry couldn't be saved: "+err.Error())
			return
		}
		e = &core.Entry{UserID: u.ID, MediaID: m.ID, Status: core.Current, Media: m}
	}
	if e.Owned = true; e.OwnedFormat == "" {
		e.OwnedFormat = d.KindName()
	}
	if err := s.Store.UpdateEntry(e); err != nil {
		redirectMsg(w, r, discURL(d), "", "The entry couldn't be saved: "+err.Error())
		return
	}
	s.linkDisc(u.ID, d, s.discTitle(r.Context(), d), e.ID)
	redirectMsg(w, r, discURL(d), "Added "+u.Settings.DisplayTitle(e.Media), "")
}
