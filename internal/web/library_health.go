package web

import (
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// Tools → Library health: things in your library that look wrong and are
// quick to put right. Linked files that are gone, the same title in two
// libraries of one kind (a film filed under TV), and titles marked as in
// progress that haven't moved for a year. Files are only looked at, never
// changed.

type healthItem struct {
	Stores string // games: the stores you own it from
	E      *core.Entry
	Title  string
	Sub    string
	Path   string        // missing files: the linked path
	Others []*core.Entry // duplicates: the other copies
	Since  string        // stuck: "1 year 3 months"
}

// healthFamily: libraries one title could wrongly be filed in twice.
func healthFamily(t core.MediaType) string {
	switch t {
	case core.Anime, core.TV, core.Movie:
		return "video"
	case core.Manga, core.Book, core.Comic:
		return "read"
	case core.Game, core.VN:
		return "play"
	}
	return ""
}

func (s *Server) libraryHealthPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	all, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Limit: 100000, Sort: "title", NoAdult: !u.Settings.ShowAdult})
	sub := func(e *core.Entry) string {
		x := e.Media.Type.Info().Singular
		if e.Media.Year > 0 {
			x += " · " + strconv.Itoa(e.Media.Year)
		}
		return x
	}
	// 1. linked files that aren't there any more
	var missing []healthItem
	for _, e := range all {
		if e.LocalPath == "" {
			continue
		}
		if _, err := os.Stat(e.LocalPath); err != nil && os.IsNotExist(err) {
			missing = append(missing, healthItem{E: e, Title: u.Settings.DisplayTitle(e.Media), Sub: sub(e), Path: e.LocalPath})
		}
	}
	// 2. the same title in two libraries of one kind
	ignored := map[[2]int64]bool{}
	if rows, err := s.Store.DB.Query(`SELECT a,b FROM dup_ignore WHERE user_id=?`, u.ID); err == nil {
		for rows.Next() {
			var a, b int64
			if rows.Scan(&a, &b) == nil {
				ignored[[2]int64{a, b}] = true
			}
		}
		_ = rows.Close()
	}
	groups := map[string][]*core.Entry{}
	var keys []string
	for _, e := range all {
		f, k := healthFamily(e.Media.Type), core.NormTitle(e.Media.Title)
		if f == "" || len([]rune(k)) < 2 {
			continue
		}
		key := f + "|" + k
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], e)
	}
	var dups []healthItem
	for _, k := range keys {
		g := groups[k]
		if len(g) < 2 {
			continue
		}
		a := g[0]
		var others []*core.Entry
		for _, b := range g[1:] {
			if b.Media.Type == a.Media.Type {
				continue // one library: the Duplicates page's job
			}
			if a.Media.Year != 0 && b.Media.Year != 0 && abs(a.Media.Year-b.Media.Year) > 1 {
				continue
			}
			lo, hi := a.ID, b.ID
			if hi < lo {
				lo, hi = hi, lo
			}
			if ignored[[2]int64{lo, hi}] {
				continue
			}
			others = append(others, b)
		}
		if len(others) > 0 {
			dups = append(dups, healthItem{E: a, Title: u.Settings.DisplayTitle(a.Media), Sub: sub(a), Others: others})
		}
	}
	// 2b. the same game bought in two stores
	var twice []healthItem
	copies := map[int64][]*core.InventoryItem{}
	for _, it := range s.Store.AllInventory(u.ID) {
		copies[it.EntryID] = append(copies[it.EntryID], it)
	}
	for _, e := range all {
		if !core.GameType(e.Media.Type) {
			continue
		}
		if st := core.StoresOwned(e, copies[e.ID]); len(st) > 1 {
			twice = append(twice, healthItem{E: e, Title: u.Settings.DisplayTitle(e.Media), Sub: sub(e), Stores: joinAnd(st)})
		}
	}
	// 3. in progress, nothing done, untouched for a year
	now := time.Now()
	yearAgo := now.AddDate(-1, 0, 0).Format("2006-01-02")
	var stuck []healthItem
	for _, e := range all {
		if (e.Status != core.Current && e.Status != core.Repeating) || e.Progress > 0 || e.Media.Type.Info().Unit == "" {
			continue
		}
		since := e.StartDate
		if since == "" || e.UpdatedAt > since {
			since = e.UpdatedAt
		}
		if len(since) < 10 || since[:10] >= yearAgo {
			continue
		}
		t, err := time.Parse("2006-01-02", since[:10])
		if err != nil {
			continue
		}
		stuck = append(stuck, healthItem{E: e, Title: u.Settings.DisplayTitle(e.Media), Sub: sub(e), Since: sinceWords(now.Sub(t))})
	}
	sort.SliceStable(stuck, func(i, j int) bool { return stuck[i].E.UpdatedAt < stuck[j].E.UpdatedAt })
	s.render(w, "health", s.page(r, "Library health", "health", map[string]any{
		"Missing": missing, "Dups": dups, "Stuck": stuck, "Twice": twice, "Total": len(missing) + len(dups) + len(stuck) + len(twice),
	}))
}

// libraryHealthAct: POST /library/health — act on one finding:
// "notdup" (ids), "unlink" (id: forget the missing path), "planned" / "dropped" (id).
func (s *Server) libraryHealthAct(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	var ids []int64
	for _, v := range r.Form["id"] {
		if n, err := parseID(v); err == nil {
			ids = append(ids, n)
		}
	}
	msg := ""
	switch r.FormValue("act") {
	case "notdup":
		s.Store.IgnoreDuplicate(u.ID, ids)
		msg = "Marked as different titles"
	case "unlink", "planned", "dropped":
		for _, id := range ids {
			e, err := s.Store.GetEntry(u.ID, id)
			if err != nil {
				continue
			}
			switch r.FormValue("act") {
			case "unlink":
				e.LocalPath = ""
				_ = s.Store.ClearEntryLinks(u.ID, e.ID)
				msg = "Unlinked the missing files"
			case "planned":
				e.Status = core.Planned
				msg = "Moved back to planned"
			default:
				e.Status = core.Dropped
				msg = "Marked as dropped"
			}
			e.Source = "web"
			_ = s.Store.UpdateEntry(e)
		}
	default:
		redirect(w, r, "/library/health")
		return
	}
	redirectMsg(w, r, "/library/health", msg, "")
}

func parseID(v string) (int64, error) {
	var n int64
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, os.ErrInvalid
	}
	for _, c := range v {
		if c < '0' || c > '9' || n > 1e15 {
			return 0, os.ErrInvalid
		}
		n = n*10 + int64(c-'0')
	}
	return n, nil
}
