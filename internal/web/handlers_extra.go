package web

import (
	"fmt"
	"html/template"
	"net/http"
	"os"
	"sort"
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
	if lr, err := s.Store.DB.Query(`SELECT DISTINCT m.type FROM activity a JOIN media m ON m.id=a.media_id WHERE a.user_id=? AND substr(a.day,1,4)=?`, u.ID, strconv.Itoa(year)); err == nil {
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
	p := s.page(r, fmt.Sprintf("%d Wrapped", year), "wrapped", map[string]any{"W": wr, "Years": years, "MaxMonth": maxMonth, "Libs": libs, "Type": string(typ)})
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
	if r.Form.Has("progress_style") {
		switch v := r.FormValue("progress_style"); v {
		case "", "stepped", "circle":
			st.ProgressStyle = v
		}
	}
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
	st.NoAnimNavSlide = r.FormValue("anim_nav_slide") != "on"
	st.NavArt = r.FormValue("nav_art") == "on"
	switch v := r.FormValue("sidebar_pos"); v {
	case "left", "right", "top":
		st.SidebarPos = v
	}
	st.HighContrast = r.FormValue("high_contrast") == "on"
	st.ReadableHover = r.FormValue("readable_hover") == "on"
	st.HoverPreviewOff = r.FormValue("hover_preview") != "on"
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
	if v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("banner_rotate")), 64); err == nil {
		if r.FormValue("banner_rotate_unit") == "min" {
			v *= 60
		}
		st.BannerRotate = clamp(int(v+0.5), 0, 24*3600)
		if st.BannerRotate > 0 && st.BannerRotate < 3 {
			st.BannerRotate = 3
		}
	} else if r.Form.Has("banner_rotate") {
		st.BannerRotate = 0
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings#appearance", "Appearance saved", "")
}

func (s *Server) settingsApps(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.PlayerApp = strings.Trim(strings.TrimSpace(r.FormValue("player_app")), `"`)
	st.ReaderApp = strings.Trim(strings.TrimSpace(r.FormValue("reader_app")), `"`)
	st.MusicApp = strings.Trim(strings.TrimSpace(r.FormValue("music_app")), `"`)
	st.ComicApp = strings.Trim(strings.TrimSpace(r.FormValue("comic_app")), `"`)
	st.FileManagerApp = strings.Trim(strings.TrimSpace(r.FormValue("file_manager_app")), `"`)
	st.PlayerArgs = strings.TrimSpace(r.FormValue("player_args"))
	st.ReaderArgs = strings.TrimSpace(r.FormValue("reader_args"))
	// say which paths don't exist, but save anyway (a drive may be unplugged)
	var missing []string
	for _, a := range []string{st.PlayerApp, st.MusicApp, st.ReaderApp, st.ComicApp, st.FileManagerApp} {
		if a == "" {
			continue
		}
		if abs, err := core.CleanAbs(a); err != nil {
			missing = append(missing, a)
		} else if fi, err := os.Stat(abs); err != nil || fi.IsDir() {
			missing = append(missing, a)
		}
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	if len(missing) > 0 {
		redirectMsg(w, r, "/settings#apps", "", "Saved, but these programs weren't found: "+strings.Join(missing, ", "))
		return
	}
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
	{"y2k", "2000's", "#3b6fc4"}, {"y2k-dark", "2000's dark", "linear-gradient(135deg,#163a75,#0f1a2c)"},
	{"classic", "Classic", "#2e51a2"}, {"classic-dark", "Classic dark", "linear-gradient(135deg,#1b2f63,#14171f)"},
	{"ocean", "Ocean", "#0f2230"}, {"dusk", "Dusk", "#1f1730"}, {"mocha", "Mocha", "#261e19"}, {"terminal", "Terminal", "#071207"},
	{"paper", "Paper", "#fafafa"}, {"mint", "Mint", "#e3f1ea"},
	{"glass", "Glass", "linear-gradient(135deg,#6d4cff,#0aa3ff 55%,#ff4fa0)"}, {"aero", "Aero Glass", "linear-gradient(160deg,#1d6fb8,#8fd0ef)"},
	{"mica", "Mica", "linear-gradient(135deg,#2a2440,#1c1c1f)"}, {"acrylic", "Acrylic", "linear-gradient(135deg,#d9d2ff,#e9edf3 55%,#9ad0ff)"},
}

// settingsPlayback saves Settings → Playback & sound: videos in hover
// previews and sound effects.
func (s *Server) settingsPlayback(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	st.HoverTrailer = r.FormValue("hover_trailer") == "on"
	switch v := r.FormValue("hover_start"); v {
	case "", "random", "resume":
		st.HoverStart = v
	}
	if v, err := strconv.Atoi(r.FormValue("trailer_volume")); err == nil {
		st.TrailerVolume = clamp(v, 0, 100)
	}
	st.Sounds = r.FormValue("sounds") == "on"
	if v, err := strconv.Atoi(r.FormValue("sound_volume")); err == nil {
		st.SoundVolume = clamp(v, 1, 100)
	}
	switch v := r.FormValue("trailer_search"); v {
	case "", "youtube", "niconico", "sites":
		st.TrailerSearch = v
	}
	suf := map[string]string{}
	for _, t := range core.AllTypes() {
		if v := strings.TrimSpace(r.FormValue("suffix_" + string(t.Key))); v != "" && len(v) <= 60 {
			suf[string(t.Key)] = v
		}
	}
	st.TrailerSuffix = suf
	// the video player
	st.PlayerFullscreen = r.FormValue("player_fullscreen") == "on"
	st.PlayerAmbient = r.FormValue("player_ambient") == "on"
	st.PlayerBest = r.FormValue("player_best") == "on"
	st.PlayerResume = r.FormValue("player_resume") == "on"
	switch v := r.FormValue("entry_video"); v {
	case "", "side", "replace":
		st.EntryVideo = v
	}
	switch v := r.FormValue("entry_video_starts"); v {
	case "local", "click":
		st.EntryVideoStarts = v
	default:
		st.EntryVideoStarts = "auto"
	}
	st.EntryVideoClick = false
	if v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("entry_video_start")), 64); err == nil {
		switch secs := int(v*60 + 0.5); {
		case secs <= 0:
			st.EntryVideoStart = -1 // the beginning
		default:
			st.EntryVideoStart = min(secs, 6*3600)
		}
	}
	switch v := r.FormValue("player_subs"); v {
	case "", "on", "off":
		st.PlayerSubs = v
	}
	if v := strings.TrimSpace(r.FormValue("player_sub_lang")); len(v) <= 40 {
		st.PlayerSubLang = v
	}
	switch v := r.FormValue("player_fit"); v {
	case "", "contain", "cover", "fill":
		st.PlayerFit = v
	}
	if v, err := strconv.Atoi(r.FormValue("player_skip")); err == nil {
		st.PlayerSkip = clamp(v, 0, 600)
	}
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		redirectMsg(w, r, "/settings#playback", "", err.Error())
		return
	}
	redirectMsg(w, r, "/settings#playback", "Playback & sound saved", "")
}

// settingsDateMode remembers the answer to "it already has a start / finish
// date" (POST /settings/date-mode, from the "Always do this" box).
func (s *Server) settingsDateMode(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	switch v := r.FormValue("mode"); v {
	case "", "keep", "today":
		st.DateOnStatus = v
	default:
		writeJSON(w, 400, map[string]string{"error": "unknown choice"})
		return
	}
	if err := s.Store.SaveUserSettings(u.ID, st); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": "saved"})
}
