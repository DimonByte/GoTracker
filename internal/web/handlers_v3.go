package web

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	apis "gotracker/internal/APIs"
	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// ---------- inventory ----------

func (s *Server) inventorySave(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	it := &core.InventoryItem{ID: int64(formInt(r, "inv_id")), UserID: u.ID, EntryID: e.ID, Format: strings.TrimSpace(r.FormValue("format")),
		Edition: strings.TrimSpace(r.FormValue("edition")), Location: strings.TrimSpace(r.FormValue("location")), Currency: strings.ToUpper(strings.TrimSpace(r.FormValue("currency"))),
		PurchasedAt: core.NormDate(r.FormValue("purchased")), Store: strings.TrimSpace(r.FormValue("store")), Condition: r.FormValue("condition"),
		Quantity: formInt(r, "quantity"), Notes: r.FormValue("notes")}
	if v := strings.TrimSpace(r.FormValue("price")); v != "" {
		if f, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err == nil {
			it.Price = &f
		}
	}
	if it.Currency == "" {
		it.Currency = u.Settings.Currency
	}
	if err := s.Store.SaveInventory(it); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d?tab=owned", e.ID), "", err.Error())
		return
	}
	extra := 0
	if it.ID != 0 && formInt(r, "inv_id") == 0 { // "add as separate copies": the same details again
		for n := min(formInt(r, "copies"), 50); extra < n-1; extra++ {
			cp := *it
			cp.ID = 0
			if s.Store.SaveInventory(&cp) != nil {
				break
			}
		}
	}
	// remember these values for the next copy, and save a template if asked
	st := u.Settings
	st.InvLast = map[string]string{"format": it.Format, "edition": it.Edition, "location": r.FormValue("location"), "store": r.FormValue("store"),
		"condition": it.Condition, "currency": it.Currency}
	if name := strings.TrimSpace(r.FormValue("template_name")); name != "" && r.FormValue("save_template") == "on" {
		t := core.InvTemplate{Name: name, Format: it.Format, Edition: it.Edition, Location: r.FormValue("location"), Store: r.FormValue("store"),
			Condition: it.Condition, Currency: it.Currency}
		var keep []core.InvTemplate
		for _, x := range st.InvTemplates {
			if !strings.EqualFold(x.Name, name) {
				keep = append(keep, x)
			}
		}
		st.InvTemplates = append(keep, t)
	}
	_ = s.Store.SaveUserSettings(u.ID, st)
	if f, hdr, err := r.FormFile("photo"); err == nil {
		defer f.Close()
		if rel, err := saveUpload(s.Store.ImagesDir(), u.ID, f, hdr.Filename); err == nil {
			_ = s.Store.AddAttachment(&core.Attachment{UserID: u.ID, EntryID: e.ID, InventoryID: it.ID, File: rel, Kind: "photo", Caption: r.FormValue("caption")})
		}
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "update", Field: "inventory", EntryID: e.ID, MediaID: e.MediaID, Title: e.Media.Title, MediaType: e.Media.Type,
		New: strings.TrimSpace(it.Format + " " + it.Edition), Detail: "copy saved"})
	msg := "Copy saved"
	if extra > 0 {
		msg = fmt.Sprintf("%d copies added", extra+1)
	}
	redirectMsg(w, r, fmt.Sprintf("/entry/%d?tab=owned", e.ID), msg, "")
}

func (s *Server) inventoryDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.Store.DeleteInventory(u.ID, pathID(r, "id"))
	redirect(w, r, r.Referer())
}

// ---------- uploads (custom cover/background, photos) ----------

func (s *Server) entryUpload(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	back := fmt.Sprintf("/entry/%d", e.ID)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		redirectMsg(w, r, back, "", "Choose an image")
		return
	}
	defer f.Close()
	rel, err := saveUpload(s.Store.ImagesDir(), u.ID, f, hdr.Filename)
	if err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	switch r.FormValue("kind") {
	case "cover":
		e.CustomCover = rel
	case "backdrop":
		e.CustomBackdrop = rel
	default:
		_ = s.Store.AddAttachment(&core.Attachment{UserID: u.ID, EntryID: e.ID, InventoryID: int64(formInt(r, "inventory_id")), File: rel, Kind: "photo", Caption: r.FormValue("caption")})
		redirectMsg(w, r, back+"?tab=owned", "Photo added", "")
		return
	}
	_ = s.Store.SaveEntry(e)
	redirectMsg(w, r, back, "Image updated (only you see it)", "")
}

func (s *Server) entryImageClear(w http.ResponseWriter, r *http.Request) {
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	if r.FormValue("kind") == "backdrop" {
		e.CustomBackdrop = ""
	} else {
		e.CustomCover = ""
	}
	_ = s.Store.SaveEntry(e)
	redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "Back to the default image", "")
}

func (s *Server) attachmentDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.Store.DeleteAttachment(u.ID, pathID(r, "id"))
	redirect(w, r, r.Referer())
}

// ---------- move category & bulk editing ----------

func (s *Server) entryMove(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	to := core.MediaType(r.FormValue("type"))
	if err := s.Store.MoveEntryType(u.ID, e, to); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": "Moved to " + to.Info().Name, "type": string(to)})
}

func (s *Server) entriesBulk(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm()
	var ids []int64
	for _, v := range strings.Split(r.FormValue("ids"), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	if r.FormValue("op") == "inventory" { // a real copy in Owned & Inventory, from a saved template
		n, err := s.bulkAddCopies(u, ids, r.FormValue("value"))
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": fmt.Sprintf("Added a copy to %d entr%s", n, map[bool]string{true: "y", false: "ies"}[n == 1])})
		return
	}
	if r.FormValue("op") == "clearmeta" { // empty the fetched metadata so it can be fetched again
		var mids []int64
		for _, id := range ids {
			if e, err := s.Store.GetEntry(u.ID, id); err == nil {
				mids = append(mids, e.MediaID)
			}
		}
		n, err := s.Store.ClearMetadata(u.ID, mids, u.IsAdmin)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": fmt.Sprintf("Cleared the metadata of %d of %d entries", n, len(mids))})
		return
	}
	var ch core.BulkChange
	switch r.FormValue("op") {
	case "status":
		v := r.FormValue("value")
		if i := strings.Index(v, ":"); i > 0 {
			cs := v[i+1:]
			ch.Status, ch.CustomStatus = core.Status(v[:i]), &cs
		} else {
			empty := ""
			ch.Status, ch.CustomStatus = core.Status(v), &empty
		}
		if !validStatus(ch.Status) {
			writeJSON(w, 400, map[string]string{"error": "invalid status"})
			return
		}
	case "priority":
		p := formInt(r, "value")
		ch.Priority = &p
	case "owned", "favorite":
		b := r.FormValue("value") == "1"
		if r.FormValue("op") == "owned" {
			ch.Owned = &b
		} else {
			ch.Favorite = &b
		}
	case "move":
		ch.MoveType = core.MediaType(r.FormValue("value"))
	case "tag":
		ch.AddTag = r.FormValue("value")
	case "list":
		ch.AddToList = int64(formInt(r, "value"))
	case "score":
		f := core.GetRatingSystem(u.Settings.RatingSystem).FromUser(parseFloat(r.FormValue("value")))
		ch.Score = &f
	case "delete":
		ch.Delete = true
	default:
		writeJSON(w, 400, map[string]string{"error": "unknown action"})
		return
	}
	n, err := s.Store.BulkApply(u.ID, ids, ch)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": fmt.Sprintf("Updated %d entr%s", n, map[bool]string{true: "y", false: "ies"}[n == 1])})
}

// ---------- episode ratings ----------

func (s *Server) episodeRate(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	var sc *float64
	if v := strings.TrimSpace(r.FormValue("score")); v != "" && v != "0" {
		f := rs.FromUser(parseFloat(v))
		sc = &f
	}
	if err := s.Store.SetEpisodeRating(u.ID, e.ID, formInt(r, "episode"), sc, r.FormValue("note")); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": "saved"})
}

// ---------- per-field metadata refresh ----------

// fieldValue returns the value a metadata field would get from a provider (used by
// the ↻ buttons on Edit metadata, so a deleted field can be restored).
func (s *Server) fieldValue(w http.ResponseWriter, r *http.Request) {
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	var cand *core.Media
	var err error
	prov := r.URL.Query().Get("provider")
	if prov != "" {
		if id := e.Media.ExtID(providerIDKey(prov)); id != "" {
			cand, err = s.Reg.Fetch(ctx, prov, id, e.Media.Type)
		} else if s.Reg.Get(prov) != nil {
			// not linked to that site yet: take its best match by title and year
			cand, err = s.matchOn(ctx, prov, e.Media)
		}
		if cand == nil && err == nil {
			err = fmt.Errorf("%s has nothing for this title", s.Reg.Get(prov).Name())
		}
		if err != nil {
			writeJSON(w, 404, map[string]string{"error": err.Error()})
			return
		}
	}
	if cand == nil {
		cand, err = s.Reg.FetchByIDs(ctx, e.Media)
	}
	if err != nil || cand == nil {
		msg := "no linked source"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, 404, map[string]string{"error": msg})
		return
	}
	v := map[string]any{}
	switch r.URL.Query().Get("field") {
	case "title":
		v["value"] = cand.Title
	case "original_title":
		v["value"] = cand.OriginalTitle
	case "alt_titles":
		v["value"] = strings.Join(cand.AltTitles, ", ")
	case "description":
		v["value"] = cand.Description
	case "release_date":
		v["value"] = cand.ReleaseDate
	case "end_date":
		v["value"] = cand.EndDate
	case "year":
		v["value"] = cand.Year
	case "format":
		v["value"] = cand.Format
	case "runtime":
		v["value"] = cand.Runtime
	case "total_units":
		v["value"] = cand.TotalUnits
	case "total_seasons":
		v["value"] = cand.TotalSeasons
	case "seasons":
		v["value"] = seasonsString(cand.Seasons)
	case "air_status":
		v["value"] = cand.AirStatus
	case "cover_url":
		v["value"] = cand.CoverURL
	case "backdrop_url":
		v["value"] = cand.BackdropURL
	case "genres":
		v["value"] = strings.Join(cand.Genres, ", ")
	case "studios":
		v["value"] = strings.Join(cand.Studios, ", ")
	case "platforms":
		v["value"] = strings.Join(cand.Platforms, ", ")
	case "creators":
		var parts []string
		for _, c := range cand.Creators {
			x := c.Name
			if c.Role != "" {
				x += " (" + c.Role + ")"
			}
			parts = append(parts, x)
		}
		v["value"] = strings.Join(parts, ", ")
	case "country":
		v["value"] = cand.Country
	case "language":
		v["value"] = cand.Language
	case "rating":
		v["value"] = cand.AvgRating
	case "age":
		v["value"] = cand.AgeRating
	default:
		writeJSON(w, 400, map[string]string{"error": "unknown field"})
		return
	}
	src := cand.Sources["title"].Provider
	v["source"] = src
	writeJSON(w, 200, v)
}

func seasonsString(ss []core.Season) string {
	var p []string
	for _, s := range ss {
		p = append(p, strconv.Itoa(s.Episodes))
	}
	return strings.Join(p, ", ")
}

func parseSeasons(s string) []core.Season {
	var out []core.Season
	n := 0
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		if v, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && v > 0 {
			n++
			out = append(out, core.Season{Number: n, Episodes: v})
		}
	}
	return out
}

// ---------- enrich: async provider results ----------

func (s *Server) enrichResults(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	prov := s.Reg.Get(r.URL.Query().Get("provider"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if prov == nil || q == "" {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	groups := s.Reg.SearchAll(ctx, q, e.Media.Type, u.Settings.ShowAdult || e.Media.IsAdult, prov.Key())
	g := searchGroup{Provider: prov}
	if len(groups) > 0 {
		g.Results, g.Err = groups[0].Results, groups[0].Err
	}
	p := s.page(r, "", string(e.Media.Type), map[string]any{"G": g, "E": e, "Field": r.URL.Query().Get("field")})
	p.Type = e.Media.Type
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.pages["enrich"].ExecuteTemplate(w, "enrichgroup", p)
}

// ---------- metadata manager ----------

func (s *Server) metadataManager(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.URL.Query().Get("type"))
	if !t.Valid() {
		t = ""
	}
	issues := s.Store.FindIssues(u.ID, t)
	kind := r.URL.Query().Get("issue")
	counts := map[string]int{}
	var shown []core.Issue
	for _, is := range issues {
		counts[is.Kind]++
		if kind == "" || is.Kind == kind {
			shown = append(shown, is)
		}
	}
	type kc struct {
		Kind, Label string
		N           int
	}
	var kinds []kc
	for k, n := range counts {
		kinds = append(kinds, kc{k, core.IssueLabels[k], n})
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i].N > kinds[j].N })
	// group issues per entry for display
	type row struct {
		E      *core.Entry
		Issues []core.Issue
	}
	var rows []row
	idx := map[int64]int{}
	for _, is := range shown {
		if i, ok := idx[is.Entry.ID]; ok {
			rows[i].Issues = append(rows[i].Issues, is)
		} else {
			idx[is.Entry.ID] = len(rows)
			rows = append(rows, row{is.Entry, []core.Issue{is}})
		}
	}
	if len(rows) > 400 {
		rows = rows[:400]
	}
	var jobs []core.JobSnapshot
	for _, j := range s.Jobs.List(u.ID) {
		if strings.HasPrefix(j.Name, "Metadata scan") {
			jobs = append(jobs, j)
		}
	}
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Sort: "title"})
	byType := map[core.MediaType]int{}
	for _, e := range entries {
		if len(e.Media.MissingFields()) > 0 {
			byType[e.Media.Type]++
		}
	}
	p := s.page(r, "Metadata Scanner", "scanner", map[string]any{"Rows": rows, "Kinds": kinds, "Kind": kind, "Filter": t, "Total": len(issues),
		"Entries": len(entries), "Jobs": jobs, "ByType": byType, "Tab": r.URL.Query().Get("tab"),
		"Providers": s.userProviders(u), "Extra": meta.ExtraSources("")})
	p.Type = t
	s.render(w, "scanner", p)
}

// ---------- local files page ----------

func (s *Server) localPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	moved := s.relocateMoved(u.ID) // files that moved to another media folder
	f := core.EntryFilter{UserID: u.ID, HasLocal: true, Sort: "title", NoAdult: !u.Settings.ShowAdult}
	if t := core.MediaType(r.URL.Query().Get("type")); t.Valid() {
		f.Type = t
	}
	entries, _, _ := s.Store.ListEntries(f)
	type row struct {
		E      *core.Entry
		OK     bool
		Files  int
		Kind   string
		Launch string
	}
	var rows []row
	for _, e := range entries {
		rw := row{E: e}
		if s.pathAllowed(u, e.LocalPath) {
			if files, _, err := s.entryMediaFiles(e); err == nil {
				rw.OK = true
				for _, f := range files {
					if !f.Hidden {
						rw.Files++
					}
				}
				if len(files) > 0 {
					rw.Kind = files[0].Kind
				}
			}
		}
		if id := e.Media.ExtID("playnite"); id != "" {
			rw.Launch = "playnite://playnite/start/" + id
		} else if id := e.Media.ExtID("steam"); id != "" && e.Media.Type == core.Game {
			rw.Launch = "steam://rungameid/" + id
		}
		rows = append(rows, rw)
	}
	// how many entries with local files each library has (for the tabs)
	counts := map[string]int{}
	total := 0
	if rs, err := s.Store.DB.Query(`SELECT m.type, count(*) FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND e.local_path<>'' GROUP BY m.type`, u.ID); err == nil {
		for rs.Next() {
			var t string
			var n int
			if rs.Scan(&t, &n) == nil {
				counts[t] = n
				total += n
			}
		}
		_ = rs.Close()
	}
	s.render(w, "local", s.page(r, "Local files", "local", map[string]any{"Rows": rows, "Roots": s.mediaRoots(), "Admin": u.IsAdmin, "Counts": counts, "Total": total, "Moved": moved}))
}

// ---------- profile ----------

func (s *Server) profilePage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := s.Store.ComputeStats(u.ID, "")
	favs, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Favorite: true, Limit: 12, Sort: "score", Desc: true, NoAdult: !u.Settings.ShowAdult, NoHidden: true})
	s.render(w, "profile", s.page(r, u.DisplayName(), "profile", map[string]any{"P": u.Profile, "S": st, "Favs": favs, "X": s.moreStats(u, "", st.LongestStreak),
		"Weeks": s.Store.HeatmapYear(u.ID, "", time.Now().Year(), u.Settings.WeekStart)}))
}

func (s *Server) profileSave(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	p := u.Profile
	p.DisplayName = strings.TrimSpace(r.FormValue("display_name"))
	p.Bio = strings.TrimSpace(r.FormValue("bio"))
	p.Location = strings.TrimSpace(r.FormValue("location"))
	if v := strings.TrimSpace(r.FormValue("website")); v == "" || strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		p.Website = v
	}
	if f, hdr, err := r.FormFile("avatar"); err == nil {
		defer f.Close()
		if rel, err := saveUpload(s.Store.ImagesDir(), u.ID, f, hdr.Filename); err == nil {
			p.Avatar = rel
		} else {
			redirectMsg(w, r, "/profile", "", err.Error())
			return
		}
	}
	if r.FormValue("remove_avatar") == "on" {
		p.Avatar = ""
	}
	_ = s.Store.SaveProfile(u.ID, p)
	redirectMsg(w, r, "/profile", "Profile saved", "")
}

// ---------- AniList OAuth (authorization code flow) ----------

func (s *Server) anilistRedirect(r *http.Request) string {
	if v := strings.TrimSpace(s.Store.GetSetting("anilist_redirect_url")); v != "" {
		return v
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/oauth/anilist/callback"
}

func (s *Server) anilistStart(w http.ResponseWriter, r *http.Request) {
	id := s.Store.GetSetting("anilist_client_id")
	if id == "" || s.Store.GetSetting("anilist_client_secret") == "" {
		redirectMsg(w, r, "/data#sync", "", "An admin needs to add the AniList API client (ID + secret) in Data Providers → Global metadata first.")
		return
	}
	state := core.RandomToken(18)
	// the state ties the AniList reply to this signed-in user (CSRF protection)
	putOnce("oauth|"+state, itoa(s.currentUser(r).ID), 10*time.Minute)
	q := url.Values{"client_id": {id}, "redirect_uri": {s.anilistRedirect(r)}, "response_type": {"code"}, "state": {state}}
	http.Redirect(w, r, "https://anilist.co/api/v2/oauth/authorize?"+q.Encode(), http.StatusSeeOther)
}

func (s *Server) anilistCallback(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if st := r.URL.Query().Get("state"); st == "" || takeOnce("oauth|"+st) != itoa(u.ID) {
		redirectMsg(w, r, "/data#sync", "", "AniList login expired or was tampered with — try again.")
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		redirectMsg(w, r, "/data#sync", "", "AniList: "+e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	tok, name, err := apis.AniListExchangeCode(ctx, s.Store.GetSetting("anilist_client_id"), s.Store.GetSetting("anilist_client_secret"), s.anilistRedirect(r), r.URL.Query().Get("code"))
	if err != nil {
		redirectMsg(w, r, "/data#sync", "", err.Error())
		return
	}
	acc := &core.SyncAccount{UserID: u.ID, Provider: "anilist", Username: name, Token: tok, Push: true}
	if old, err := s.Store.GetSyncAccount(u.ID, "anilist"); err == nil && name == "" {
		acc.Username = old.Username
	}
	_ = s.Store.SaveSyncAccount(acc)
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Detail: "connected AniList account " + name})
	redirectMsg(w, r, "/data#sync", "Connected to AniList as "+name+" — two-way sync is on.", "")
}

// ---------- secondary backup & DB update ----------

func (s *Server) adminBackup2(w http.ResponseWriter, r *http.Request) {
	dir := strings.Trim(strings.TrimSpace(r.FormValue("backup2_dir")), `"`)
	if dir != "" {
		abs, err := core.CleanAbs(dir)
		if err != nil || strings.Contains(abs, "..") {
			redirectMsg(w, r, "/admin#database", "", "Enter a full folder path for the secondary backup")
			return
		}
		dir = abs
	}
	on := "0"
	if r.FormValue("backup2_enabled") == "on" {
		on = "1"
		if dir == "" {
			redirectMsg(w, r, "/admin#database", "", "Choose a folder for the secondary backup")
			return
		}
		if strings.Contains(dir, "..") {
			redirectMsg(w, r, "/admin#database", "", "Enter a full folder path for the secondary backup")
			return
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			redirectMsg(w, r, "/admin#database", "", "Cannot use that folder: "+err.Error())
			return
		}
		if abs, _ := filepath.Abs(dir); strings.HasPrefix(strings.ToLower(abs), strings.ToLower(s.Store.DataDir)) {
			redirectMsg(w, r, "/admin#database", "", "The secondary backup must be outside the data folder (another drive or a cloud-synced folder)")
			return
		}
	}
	_ = s.Store.SetSetting("backup2_enabled", on)
	_ = s.Store.SetSetting("backup2_dir", dir)
	_ = s.Store.SetSetting("backup2_keep", strconv.Itoa(max(1, formInt(r, "backup2_keep"))))
	img := "0"
	if r.FormValue("backup2_images") == "on" {
		img = "1"
	}
	_ = s.Store.SetSetting("backup2_images", img)
	if r.FormValue("now") == "1" && on == "1" {
		if _, err := s.Store.Backup("manual"); err != nil {
			redirectMsg(w, r, "/admin#database", "", err.Error())
			return
		}
		if e := s.Store.GetSetting("backup2_last_error"); e != "" {
			redirectMsg(w, r, "/admin#database", "", "Primary backup written, secondary failed: "+e)
			return
		}
		redirectMsg(w, r, "/admin#database", "Backed up to both locations", "")
		return
	}
	redirectMsg(w, r, "/admin#database", "Secondary backup settings saved", "")
}

func (s *Server) dbMigrate(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Migrate(); err != nil {
		redirectMsg(w, r, "/admin#database", "", "Update failed (your backup is in the list below): "+err.Error())
		return
	}
	redirectMsg(w, r, "/admin#database", fmt.Sprintf("Database is on schema v%d (latest)", s.Store.SchemaVersion()), "")
}

// ---------- library banner ----------

// bannerFor picks a random background from the user's library for a type.
func (s *Server) bannerFor(u *core.User, t core.MediaType) string {
	if l := s.bannersFor(u, t, 1); len(l) > 0 {
		return l[0]
	}
	return ""
}

// bannersFor: up to n different backgrounds from the user's library, in a
// random order (the first is shown; the rest are faded to in turn when
// "Switch background every…" is set).
func (s *Server) bannersFor(u *core.User, t core.MediaType, n int) []string {
	if !u.Settings.Banner {
		return nil
	}
	allowAdult := u.Settings.ShowAdult && !u.Settings.BlurAdult
	q := `SELECT CASE WHEN e.custom_backdrop<>'' THEN '/img/'||e.custom_backdrop WHEN m.backdrop_local<>'' THEN '/img/'||m.backdrop_local ELSE m.backdrop_url END
		FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND (m.backdrop_local<>'' OR m.backdrop_url<>'' OR e.custom_backdrop<>'')`
	args := []any{u.ID}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	if !allowAdult {
		q += ` AND m.is_adult=0 AND m.age_min<18`
	}
	rows, err := s.Store.DB.Query(q+` LIMIT 400`, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			continue
		}
		list = append(list, v)
	}
	rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] }) // #nosec G404 -- picking random banner images, not security
	seen := map[string]bool{}
	var out []string
	for _, v := range list {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
			if len(out) >= n {
				break
			}
		}
	}
	return out
}

var _ = meta.Notice

// favPerson stars / un-stars a character or person (POST /people/favorite).
func (s *Server) favPerson(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 300 {
		writeJSON(w, 400, map[string]string{"error": "missing name"})
		return
	}
	mid, _ := strconv.ParseInt(r.FormValue("media"), 10, 64)
	kind := r.FormValue("kind")
	if kind != "character" {
		kind = "person"
	}
	p := core.FavPerson{UserID: u.ID, Name: name, Native: r.FormValue("native"), Role: r.FormValue("role"), Kind: kind,
		Image: r.FormValue("image"), URL: r.FormValue("url"), MediaID: mid}
	if kind == "character" && mid == 0 {
		writeJSON(w, 400, map[string]string{"error": "characters need a title"})
		return
	}
	if p.URL != "" && !strings.HasPrefix(p.URL, "https://") && !strings.HasPrefix(p.URL, "http://") {
		p.URL = ""
	}
	on, err := s.Store.ToggleFavPerson(p)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	msg := "Removed from favourites"
	if on {
		msg = name + " added to favourites"
	}
	writeJSON(w, 200, map[string]any{"on": on, "ok": msg})
}

// ---------- whole-database encryption (Admin → Database) ----------

var (
	pendingPassMu sync.Mutex
	pendingPass   string
)

// PendingPassphrase is the passphrase of a database that was just encrypted, so the
// automatic restart can unlock it without asking (it never touches the disk).
func PendingPassphrase() string {
	pendingPassMu.Lock()
	defer pendingPassMu.Unlock()
	p := pendingPass
	pendingPass = ""
	return p
}

func (s *Server) dbEncrypt(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	p1, p2 := r.FormValue("passphrase"), r.FormValue("passphrase2")
	switch {
	case s.Store.Encrypted():
		redirectMsg(w, r, "/admin#encryption", "", "The database is already encrypted.")
		return
	case p1 != p2:
		redirectMsg(w, r, "/admin#encryption", "", "The two passphrases don't match.")
		return
	case r.FormValue("understand") != "on":
		redirectMsg(w, r, "/admin#encryption", "", "Tick the box to confirm you understand that a lost passphrase cannot be recovered.")
		return
	case s.Restart == nil:
		redirectMsg(w, r, "/admin#encryption", "", "This build can't restart itself; encryption needs a restart.")
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "system", Detail: "turned on whole-database encryption"})
	if err := s.Store.EncryptDatabase(p1, r.FormValue("delete_old") == "on"); err != nil {
		redirectMsg(w, r, "/admin#encryption", "", "Encryption failed: "+err.Error())
		return
	}
	pendingPassMu.Lock()
	pendingPass = p1
	pendingPassMu.Unlock()
	s.restartPage(w, r, "The database is now encrypted. GoTracker restarts and unlocks it this once; from now on it asks for the passphrase every time it starts.")
}

func (s *Server) dbDecrypt(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if s.Restart == nil {
		redirectMsg(w, r, "/admin#encryption", "", "This build can't restart itself.")
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "settings", Source: "system", Detail: "turned off whole-database encryption"})
	if err := s.Store.DecryptDatabase(r.FormValue("passphrase")); err != nil {
		redirectMsg(w, r, "/admin#encryption", "", err.Error())
		return
	}
	s.restartPage(w, r, "The database is no longer encrypted. GoTracker restarts now.")
}

func (s *Server) dbPassphrase(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("new") != r.FormValue("new2") {
		redirectMsg(w, r, "/admin#encryption", "", "The two new passphrases don't match.")
		return
	}
	if err := s.Store.ChangeDatabasePassphrase(r.FormValue("old"), r.FormValue("new")); err != nil {
		redirectMsg(w, r, "/admin#encryption", "", err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: s.currentUser(r).ID, Action: "settings", Source: "system", Detail: "changed the database passphrase"})
	redirectMsg(w, r, "/admin#encryption", "Database passphrase changed. Encrypted backups were re-encrypted with it.", "")
}

func encSaved(st *core.Store) string {
	t, _ := st.EncryptionStatus()
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func encErr(st *core.Store) string {
	if _, err := st.EncryptionStatus(); err != nil {
		return err.Error()
	}
	return ""
}

// invTemplateDelete removes a saved "add a copy" template.
func (s *Server) invTemplateDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	st := u.Settings
	name := r.FormValue("name")
	var keep []core.InvTemplate
	for _, x := range st.InvTemplates {
		if x.Name != name {
			keep = append(keep, x)
		}
	}
	st.InvTemplates = keep
	_ = s.Store.SaveUserSettings(u.ID, st)
	redirectMsg(w, r, "/settings#invtemplates", "Template removed", "")
}

// priceLinks are searches on price sites for a title (opened by the user; no scraping).
func priceLinks(m *core.Media, format string) []struct{ Name, URL string } {
	q := strings.TrimSpace(m.Title + " " + format)
	out := []struct{ Name, URL string }{
		{"Amazon", "https://www.amazon.com/s?k=" + url.QueryEscape(q)},
		{"eBay", "https://www.ebay.com/sch/i.html?_nkw=" + url.QueryEscape(q)},
		{"eBay sold", "https://www.ebay.com/sch/i.html?LH_Sold=1&LH_Complete=1&_nkw=" + url.QueryEscape(q)},
	}
	switch m.Type {
	case core.Game:
		out = append(out, struct{ Name, URL string }{"PriceCharting", "https://www.pricecharting.com/search-products?type=prices&q=" + url.QueryEscape(m.Title)})
	case core.Book, core.Comic, core.Manga:
		out = append(out, struct{ Name, URL string }{"BookFinder", "https://www.bookfinder.com/search/?keywords=" + url.QueryEscape(m.Title) + "&mode=basic&st=sr&ac=qr"})
	case core.Music:
		out = append(out, struct{ Name, URL string }{"Discogs", "https://www.discogs.com/search/?q=" + url.QueryEscape(m.Title)})
	case core.Movie, core.TV, core.Anime:
		out = append(out, struct{ Name, URL string }{"Blu-ray.com", "https://www.blu-ray.com/search/?quicksearch=1&section=bluraymovies&keyword=" + url.QueryEscape(m.Title)})
	}
	return out
}

// entryPreview is the small JSON behind the hover preview of a card or row.
func (s *Server) entryPreview(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	m := e.Media
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	desc := []rune(strings.TrimSpace(m.Description))
	if len(desc) > 360 {
		desc = append(desc[:360], []rune("…")...)
	}
	genres := m.Genres
	if len(genres) > 5 {
		genres = genres[:5]
	}
	out := map[string]any{"title": u.Settings.DisplayTitle(m), "type": m.Type.Info().Singular, "year": m.Year, "format": m.Format,
		"backdrop": cacheImageURL(m.Backdrop()), "cover": cacheImageURL(e.Cover()), "description": string(desc), "genres": genres,
		"age": m.AgeRating, "ageClass": core.AgeClass(m.AgeMin, m.AgeRating), "status": u.Settings.StatusLabelFor(e.Status, m.Type, e.CustomStatus),
		"progress": e.Progress, "total": m.TotalUnits, "unit": m.Type.Info().UnitShort, "pct": e.ProgressPct()}
	if e.Score != nil {
		out["score"] = rs.Format(*e.Score)
	}
	if m.AvgRating > 0 {
		out["avg"] = fmt.Sprintf("%.1f", m.AvgRating/10)
	}
	if tr := trailerOf(m); u.Settings.HoverTrailer && (strings.HasPrefix(tr, "https://www.youtube.com/embed/") || strings.HasPrefix(tr, "https://www.youtube-nocookie.com/embed/")) {
		out["trailer"] = tr
	}
	// your own copy: a clip from one of your files plays in the preview instead
	// (which one depends on Settings → Playback: the first, a random one, or
	// the next episode you haven't watched)
	if u.Settings.HoverTrailer && e.LocalPath != "" && s.pathAllowed(u, e.LocalPath) {
		if files, err := listMediaFiles(e.LocalPath); err == nil {
			type lf struct {
				I    int    `json:"i"`
				Name string `json:"name"`
				Ep   int    `json:"ep,omitempty"`
				Sub  *int   `json:"sub,omitempty"` // the subtitle track to show (Settings → Playback: subtitles)
			}
			var list []lf
			next := -1
			for _, f := range files {
				ext := strings.ToLower(filepath.Ext(f.Name))
				if f.Kind != "video" || !(ext == ".mp4" || ext == ".m4v" || ext == ".webm" || ext == ".mkv" || ext == ".mov") {
					continue
				}
				if len(list) < 500 {
					list = append(list, lf{f.Index, strings.TrimSuffix(f.Name, filepath.Ext(f.Name)), f.Episode, pickSub(u.Settings, f)})
				}
				if next < 0 && f.Episode == e.Progress+1 {
					next = f.Index
				}
			}
			if len(list) > 0 {
				out["local"] = fmt.Sprintf("/media/%d/%d", e.ID, list[0].I)
				out["can_open"] = isLocalRequest(r) // "Open in my player" only works on the computer running GoTracker
				out["locals"] = list
				out["entry"] = e.ID
				if next < 0 {
					next = list[0].I
				}
				out["next"] = next
			}
		}
	}
	// no trailer and no files: look one up (Settings → Playback & sound)
	if _, has := out["trailer"]; !has && out["local"] == nil && u.Settings.HoverTrailer && u.Settings.TrailerSearch != "" {
		if f := s.autoTrailer(r.Context(), u.Settings, m); f.URL != "" {
			out["trailer"], out["trailer_title"], out["trailer_auto"] = f.URL, f.Title, true
		}
	}
	// always asked again: a trailer chosen for one setting (Niconico, say)
	// mustn't be shown from the browser's copy after switching to YouTube
	w.Header().Set("Cache-Control", "private, no-cache")
	writeJSON(w, 200, out)
}

// matchOn finds m on one provider by title and year and fetches it.
func (s *Server) matchOn(ctx context.Context, prov string, m *core.Media) (*core.Media, error) {
	groups := s.Reg.SearchAll(ctx, m.Title, m.Type, m.IsAdult, prov)
	for _, g := range groups {
		if g.Provider.Key() != prov {
			continue
		}
		if g.Err != "" {
			return nil, errors.New(g.Err)
		}
		nt := core.NormTitle(m.Title)
		best := -1
		for i, res := range g.Results {
			sameTitle := core.NormTitle(res.Title) == nt || core.NormTitle(res.AltTitle) == nt
			sameYear := m.Year == 0 || res.Year == 0 || abs(res.Year-m.Year) <= 1
			if sameTitle && sameYear {
				best = i
				break
			}
			if best < 0 && sameYear {
				best = i
			}
		}
		if best >= 0 {
			return s.Reg.Fetch(ctx, prov, g.Results[best].ID, m.Type)
		}
	}
	return nil, nil
}

// bulkAddCopies adds one owned copy to each entry, with the details of a saved
// template ("0", "1"… = Settings' templates) or as a plain digital copy.
func (s *Server) bulkAddCopies(u *core.User, ids []int64, which string) (int, error) {
	tpl := core.InvTemplate{Name: "Digital", Format: "Digital"}
	if which != "digital" {
		i, err := strconv.Atoi(which)
		if err != nil || i < 0 || i >= len(u.Settings.InvTemplates) {
			return 0, errors.New("that template no longer exists")
		}
		tpl = u.Settings.InvTemplates[i]
	}
	cur := core.FirstNonEmptyString(tpl.Currency, u.Settings.Currency)
	n := 0
	for _, id := range ids {
		e, err := s.Store.GetEntry(u.ID, id)
		if err != nil {
			continue
		}
		it := &core.InventoryItem{UserID: u.ID, EntryID: e.ID, Format: tpl.Format, Edition: tpl.Edition, Location: tpl.Location, Store: tpl.Store,
			Condition: tpl.Condition, Currency: cur, Quantity: 1, PurchasedAt: core.Today()}
		if err := s.Store.SaveInventory(it); err != nil {
			return n, err
		}
		if !e.Owned || e.OwnedFormat == "" {
			e.Owned = true
			if e.OwnedFormat == "" {
				e.OwnedFormat = tpl.Format
			}
			_ = s.Store.UpdateEntry(e)
		}
		n++
	}
	return n, nil
}
