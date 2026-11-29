package web

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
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
	s.Store.ClearHistory(u.ID)
	redirectMsg(w, r, "/history", "History cleared", "")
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
	wr := s.Store.ComputeWrapped(u.ID, year)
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
	p := s.page(r, fmt.Sprintf("%d Wrapped", year), "wrapped", map[string]any{"W": wr, "Years": years, "MaxMonth": maxMonth})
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
	if err := s.pages["entry"].ExecuteTemplate(w, "quickedit", p); err != nil {
		fmt.Fprintf(w, "template error: %v", err)
	}
}

// ---------- appearance / apps settings ----------

func (s *Server) settingsAppearance(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.Theme = r.FormValue("theme")
	st.FontSize = r.FormValue("font_size")
	st.Corners = r.FormValue("corners")
	st.CardSize = r.FormValue("card_size")
	if a := strings.TrimSpace(r.FormValue("accent")); strings.HasPrefix(a, "#") && len(a) == 7 {
		st.Accent = a
	}
	st.Compact = r.FormValue("compact") == "on"
	st.HideAgeBadge = r.FormValue("show_age") != "on"
	st.HideScoreBadge = r.FormValue("show_score") != "on"
	st.HideStatusChip = r.FormValue("show_status") != "on"
	st.ShowBackdrops = r.FormValue("backdrops") == "on"
	st.BlurAdult = r.FormValue("blur_adult") == "on"
	st.ReduceMotion = r.FormValue("reduce_motion") == "on"
	st.ForceMotion = r.FormValue("force_motion") == "on"
	st.NoAnimHover = r.FormValue("no_anim_hover") == "on"
	st.NoAnimProgress = r.FormValue("no_anim_progress") == "on"
	st.NoAnimPage = r.FormValue("no_anim_page") == "on"
	st.AnimTilt = r.FormValue("anim_tilt") == "on"
	st.NoAnimHoverProg = r.FormValue("anim_hover_prog") != "on"
	st.NoAnimShine = r.FormValue("anim_shine") != "on"
	switch v := r.FormValue("sidebar_pos"); v {
	case "left", "right", "top":
		st.SidebarPos = v
	}
	st.HighContrast = r.FormValue("high_contrast") == "on"
	st.HoverPreviewOff = r.FormValue("hover_preview") != "on"
	st.HoverTrailer = r.FormValue("hover_trailer") == "on"
	if v, err := strconv.Atoi(r.FormValue("trailer_volume")); err == nil {
		st.TrailerVolume = clamp(v, 0, 100)
	}
	st.Sounds = r.FormValue("sounds") == "on"
	if v, err := strconv.Atoi(r.FormValue("sound_volume")); err == nil {
		st.SoundVolume = clamp(v, 1, 100)
	}
	switch v := r.FormValue("icon_set"); v {
	case "mono", "colour", "retro", "corporate":
		st.IconSet = v
	}
	st.Banner = r.FormValue("banner") == "on"
	if v, err := strconv.Atoi(r.FormValue("banner_opacity")); err == nil {
		st.BannerOpacity = clamp(v, 1, 100)
	}
	if v, err := strconv.Atoi(r.FormValue("banner_blur")); err == nil {
		st.BannerBlur = clamp(v, 0, 40)
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings#appearance", "Appearance saved", "")
}

func (s *Server) settingsApps(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.PlayerApp = strings.Trim(strings.TrimSpace(r.FormValue("player_app")), `"`)
	st.ReaderApp = strings.Trim(strings.TrimSpace(r.FormValue("reader_app")), `"`)
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings#apps", "Saved", "")
}

// Themes offered in Settings.
// Themes lists the colour themes; Swatch is fixed CSS written here (never user input).
var Themes = []struct {
	Key, Name string
	Swatch    template.CSS
}{
	{"midnight", "Midnight (default)", "#0d1017"}, {"oled", "OLED black", "#000000"}, {"slate", "Slate", "#1b2230"},
	{"frost", "Frost", "#232a37"}, {"forest", "Forest", "#0f1713"}, {"rose", "Rosé", "#1a1216"},
	{"light", "Light", "#f4f5f8"}, {"sepia", "Sepia", "#f3ecdf"}, {"auto", "Follow system (light/dark)", "#888888"},
	{"y2k", "2000's", "#3b6fc4"}, {"classic", "Classic", "#2e51a2"},
	{"glass", "Glass", "linear-gradient(135deg,#6d4cff,#0aa3ff 55%,#ff4fa0)"}, {"aero", "Aero Glass", "linear-gradient(160deg,#1d6fb8,#8fd0ef)"},
	{"mica", "Mica", "linear-gradient(135deg,#2a2440,#1c1c1f)"}, {"acrylic", "Acrylic", "linear-gradient(135deg,#d9d2ff,#e9edf3 55%,#9ad0ff)"},
}
