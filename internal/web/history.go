package web

import (
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"time"

	"gotracker/internal/core"
)

// ---------- history (audit log) ----------

func (s *Server) historyPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	f := core.HistoryFilter{UserID: u.ID, Action: q.Get("action"), Source: q.Get("source"), Type: core.MediaType(q.Get("type")), Query: q.Get("q"),
		Day: q.Get("day"), Limit: 100, Offset: (page - 1) * 100}
	events, total := s.Store.ListHistory(f)
	type day struct {
		Label  string
		Events []core.HistoryEvent
	}
	var days []day
	for _, ev := range events {
		t, err := time.Parse(time.RFC3339, ev.TS)
		label := ev.TS
		if err == nil {
			label = t.Local().Format("Monday, Jan 2 2006")
		}
		if len(days) == 0 || days[len(days)-1].Label != label {
			days = append(days, day{Label: label})
		}
		days[len(days)-1].Events = append(days[len(days)-1].Events, ev)
	}
	var dayActs []core.Activity
	if f.Day != "" {
		dayActs = s.Store.ActivityOn(u.ID, f.Day)
	}
	s.render(w, "history", s.page(r, "History", "history", map[string]any{"Days": days, "Total": total, "F": f, "Page": page,
		"Pages": (total + 99) / 100, "DayActs": dayActs}))
}

func (s *Server) historyClear(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var since time.Time
	switch r.FormValue("range") {
	case "hour":
		since = now.Add(-time.Hour)
	case "today":
		since = midnight
	case "week":
		since = midnight.AddDate(0, 0, -6)
	case "month":
		since = midnight.AddDate(0, 0, -29)
	case "year":
		since = midnight.AddDate(-1, 0, 0)
	case "all":
		s.Store.ClearHistory(u.ID)
		redirectMsg(w, r, "/history", "History cleared", "")
		return
	default:
		redirectMsg(w, r, "/history", "", "Choose how much to clear")
		return
	}
	n := s.Store.ClearHistorySince(u.ID, since)
	redirectMsg(w, r, "/history", fmt.Sprintf("Cleared %d history lines", n), "")
}

// histValue renders a stored history value for display.
func histValue(rs core.RatingSystem, t core.MediaType, field, v string) string {
	if v == "" {
		return "—"
	}
	switch field {
	case "score":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return v
		}
		return rs.Format(f)
	case "status":
		return core.Status(v).Label(t)
	case "playtime":
		n, _ := strconv.Atoi(v)
		return core.FormatMinutes(n)
	}
	return v
}

// words of the history that are stored as they are: what was done, and where
var _ = []string{uiText("add"), uiText("score"), uiText("note"), uiText("review"), uiText("repeat"), uiText("play"),
	uiText("web"), uiText("api"), uiText("webhook"), uiText("sync"), uiText("import"), uiText("scanner"), uiText("system"),
	uiText("running"), uiText("done"), uiText("failed"), uiText("cancelled")}

var fieldLabels = map[string]string{"status": "Status", "score": "Rating", "progress": "Progress", "repeats": "Repeats", "start_date": "Started",
	"end_date": "Finished", "owned": "Owned", "owned_format": "Owned format", "favorite": "Favorite", "playtime": "Playtime", "local_path": "Local files",
	"tags": "Tags", "notes": "Notes"}

// ---------- wrapped ----------

func (s *Server) wrappedPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	if year < 1970 || year > 2200 {
		year = time.Now().Year()
	}
	typ := core.MediaType(r.URL.Query().Get("type"))
	if !typ.Valid() {
		typ = ""
	}
	wr := s.Store.ComputeWrapped(u.ID, year, typ)
	// the libraries with activity this year, for the filter
	var libs []core.TypeInfo
	if lr, err := s.Store.DB.Query(`SELECT DISTINCT m.type FROM activity a JOIN media m ON m.id=a.media_id WHERE`+core.AgeOKActivity+`AND a.user_id=? AND substr(a.day,1,4)=?`, u.ID, strconv.Itoa(year)); err == nil {
		for lr.Next() {
			var t core.MediaType
			if lr.Scan(&t) == nil && t.Valid() {
				libs = append(libs, t.Info())
			}
		}
		_ = lr.Close()
	}
	sort.Slice(libs, func(i, j int) bool { return libs[i].Name < libs[j].Name })
	var years []int
	rows, err := s.Store.DB.Query(`SELECT DISTINCT substr(day,1,4) FROM activity WHERE user_id=? ORDER BY 1 DESC`, u.ID)
	if err == nil {
		for rows.Next() {
			var y string
			if err := rows.Scan(&y); err != nil {
				continue
			}
			if n, err := strconv.Atoi(y); err == nil {
				years = append(years, n)
			}
		}
		_ = rows.Close()
	}
	maxMonth := 0
	for _, kv := range wr.MonthMinutes {
		if kv.Value > maxMonth {
			maxMonth = kv.Value
		}
	}
	p := s.page(r, fmt.Sprintf("%d Wrapped", year), "wrapped", map[string]any{"W": wr, "Years": years, "MaxMonth": maxMonth, "Libs": libs, "Type": string(typ), "Goals": s.yearGoals(u, year)})
	s.render(w, "wrapped", p)
}

// ---------- quick edit modal ----------

func (s *Server) quickEditPage(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	preset := core.Status(r.URL.Query().Get("status"))
	if preset != "" && validStatus(preset) && preset != e.Status {
		// show what the automatic rules would do (dates, progress) before saving
		old := *e
		e.Status = preset
		core.ApplyRules(&old, e)
	}
	p := s.page(r, "", string(e.Media.Type), map[string]any{"E": e, "M": e.Media, "Preset": preset})
	p.Type = e.Media.Type
	_ = u
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl(s.langOf(r), "entry").ExecuteTemplate(w, "quickedit", p); err != nil {
		fmt.Fprintf(w, "template error: %v", err)
	}
}

// Themes offered in Settings.
// Themes lists the colour themes; Swatch is fixed CSS written here (never user input).
// i18n: text
var Themes = []struct {
	Key, Name string
	Swatch    template.CSS
}{
	{"midnight", "Midnight (default)", "#141925"}, {"liquid", "Liquid Glass", "linear-gradient(140deg,#3a4fd8,#0c1224 48%,#c0397e)"}, {"oled", "OLED black", "#000000"}, {"slate", "Slate", "#1b2230"},
	{"frost", "Frost", "#232a37"}, {"forest", "Forest", "#0f1713"}, {"rose", "Rosé", "#1a1216"},
	{"light", "Light", "#f4f5f8"}, {"sepia", "Sepia", "#f3ecdf"}, {"auto", "Follow system (light/dark)", "#888888"},
	{"y2k", "2000's", "#3b6fc4"}, {"y2k-dark", "2000's dark", "linear-gradient(135deg,#163a75,#0f1a2c)"},
	{"classic", "Classic", "#2e51a2"}, {"classic-dark", "Classic dark", "linear-gradient(135deg,#1b2f63,#14171f)"},
	{"ocean", "Ocean", "#0f2230"}, {"dusk", "Dusk", "#1f1730"}, {"mocha", "Mocha", "#261e19"}, {"terminal", "Terminal", "#071207"},
	{"paper", "Paper", "#fafafa"}, {"mint", "Mint", "#e3f1ea"},
	{"glass", "Glass", "linear-gradient(135deg,#6d4cff,#0aa3ff 55%,#ff4fa0)"}, {"aero", "Aero Glass", "linear-gradient(160deg,#1d6fb8,#8fd0ef)"},
	{"mica", "Mica", "linear-gradient(135deg,#2a2440,#1c1c1f)"}, {"acrylic", "Acrylic", "linear-gradient(135deg,#d9d2ff,#e9edf3 55%,#9ad0ff)"},
}
