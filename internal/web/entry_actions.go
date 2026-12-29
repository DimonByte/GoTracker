package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
)

// ---------- inventory ----------

func (s *Server) inventorySave(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	back := localBack(r.FormValue("back"), fmt.Sprintf("/entry/%d?tab=owned", e.ID))
	it := &core.InventoryItem{ID: int64(formInt(r, "inv_id")), UserID: u.ID, EntryID: e.ID, Format: strings.TrimSpace(r.FormValue("format")),
		Edition: strings.TrimSpace(r.FormValue("edition")), Location: strings.TrimSpace(r.FormValue("location")), Currency: strings.ToUpper(strings.TrimSpace(r.FormValue("currency"))),
		PurchasedAt: core.NormDate(r.FormValue("purchased")), Store: strings.TrimSpace(r.FormValue("store")), Condition: r.FormValue("condition"),
		Quantity: formInt(r, "quantity"), Notes: r.FormValue("notes"), LentTo: strings.TrimSpace(r.FormValue("lent_to")),
		LentAt: core.NormDate(r.FormValue("lent_at")), DueAt: core.NormDate(r.FormValue("due_at"))}
	if it.LentTo != "" && it.LentAt == "" {
		it.LentAt = core.Today()
	}
	if old, err := s.Store.InventoryByID(u.ID, it.ID); err == nil { // a locked vault: what the form couldn't show stays
		for _, f := range [][2]*string{{&it.Location, &old.Location}, {&it.Store, &old.Store}, {&it.Notes, &old.Notes}, {&it.LentTo, &old.LentTo}} {
			if *f[0] == "" && core.IsEncrypted(*f[1]) {
				*f[0] = *f[1]
			}
		}
		if core.IsEncrypted(it.LentTo) && it.LentAt == "" {
			it.LentAt, it.DueAt = old.LentAt, old.DueAt
		}
	}
	// who has a copy is never written down in the open
	if on, open := s.Store.VaultState(u.ID); on && !open && it.LentTo != "" && !core.IsEncrypted(it.LentTo) {
		redirectMsg(w, r, back, "", "Unlock the vault first: who has the copy is encrypted")
		return
	}
	if v := strings.TrimSpace(r.FormValue("price")); v != "" {
		if f, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err == nil {
			it.Price = &f
		}
	}
	if it.Currency == "" {
		it.Currency = u.Settings.Currency
	}
	if err := s.Store.SaveInventory(it); err != nil {
		redirectMsg(w, r, back, "", err.Error())
		return
	}
	extra := 0
	if it.ID != 0 && formInt(r, "inv_id") == 0 { // "add as separate copies": the same details again
		for n := min(formInt(r, "copies"), 50); extra < n-1; extra++ {
			cp := *it
			cp.ID, cp.LentTo = 0, "" // only the first one is lent out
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
	if core.GameType(e.Media.Type) && it.ID != 0 && formInt(r, "inv_id") == 0 {
		if st := core.StoresOwned(e, s.Store.Inventory(u.ID, e.ID)); len(st) > 1 {
			msg += ". You own this game on " + joinAnd(st)
		}
	}
	if r.FormValue("another") == "1" && strings.HasPrefix(back, "/owned") { // the page opens Add again
		if v, err := url.Parse(back); err == nil {
			q := v.Query()
			q.Set("add", "1")
			back = "/owned?" + q.Encode()
		}
	}
	redirectMsg(w, r, back, msg, "")
}

// inventoryForm: GET /entry/{id}/inventory/form?inv= — the form of one copy (or
// of a new one), which Owned & Inventory shows in a dialog.
func (s *Server) inventoryForm(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	var it *core.InventoryItem
	if id, _ := strconv.ParseInt(r.URL.Query().Get("inv"), 10, 64); id > 0 {
		for _, x := range s.Store.Inventory(u.ID, e.ID) {
			if x.ID == id {
				it = x
			}
		}
		if it == nil {
			http.NotFound(w, r)
			return
		}
	}
	d := map[string]any{"P": s.page(r, "", "", nil), "E": e, "I": it, "K": s.invKit(u), "Back": localBack(r.URL.Query().Get("back"), "/owned")}
	var b bytes.Buffer
	if err := s.tmpl(s.langOf(r), "entry").ExecuteTemplate(&b, "invdlg", d); err != nil {
		core.Logf("Inventory form: %v", err)
		http.Error(w, "The form couldn't be shown", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = b.WriteTo(w)
}

// invKit is what the copy form suggests: values used before, the last ones, templates.
func (s *Server) invKit(u *core.User) map[string]any {
	return map[string]any{"Suggest": s.Store.InventorySuggestions(u.ID), "Last": u.Settings.InvLast, "Templates": u.Settings.InvTemplates, "Today": core.Today()}
}

func (s *Server) inventoryDelete(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	it, err := s.Store.InventoryByID(u.ID, pathID(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.Store.DeleteInventory(u.ID, it.ID)
	s.disown(u, it.EntryID)                                  // the last one: not owned any more
	redirect(w, r, localBack(r.FormValue("back"), "/owned")) // pages send no Referer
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
	if feat := map[string]string{"clearmeta": core.FeatEdit, "move": core.FeatEdit, "delete": core.FeatDelete}[r.FormValue("op")]; feat != "" && !u.Can(feat) {
		s.refuse(w, r, feat)
		return
	}
	if r.FormValue("op") == "inventory" { // a real copy in Owned & inventory, from a saved template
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
	case "untag":
		ch.RemoveTag = r.FormValue("value")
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
	undo := ""
	if !ch.Delete {
		undo = s.snapBulk(u, ids, ch.AddToList, r.FormValue("op"))
	}
	n, err := s.Store.BulkApply(u.ID, ids, ch)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": fmt.Sprintf("Updated %d entr%s", n, map[bool]string{true: "y", false: "ies"}[n == 1]), "undo": undo})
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
	ep, note := formInt(r, "episode"), r.FormValue("note")
	if _, sent := r.Form["note"]; !sent { // only the score was sent: the note stays
		note = s.Store.EpisodeRatings(u.ID, e.ID)[ep].Note
	}
	if err := s.Store.SetEpisodeRating(u.ID, e.ID, ep, sc, note); err != nil {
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
	// a merged favourites card also stands for these titles' copies
	if kind == "character" && !on {
		for _, v := range strings.Split(r.FormValue("also"), ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && id > 0 {
				_ = s.Store.RemoveFavKey(u.ID, core.FavKey("character", name, id))
			}
		}
	}
	// the same character in your other titles of the series goes with it
	if kind == "character" {
		if n := s.syncFavCharacter(u, p, on); n > 0 {
			msg += fmt.Sprintf(" (also in %d other %s of the series)", n, map[bool]string{true: "title", false: "titles"}[n == 1])
		}
	}
	writeJSON(w, 200, map[string]any{"on": on, "ok": msg})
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
// i18n: text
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
	if c := countryNames(m.Country); c != "" {
		out["country"] = c
		var flags []template.HTML
		for _, v := range countryViews(m.Country) {
			if v.Flag != "" {
				flags = append(flags, v.Flag)
			}
		}
		out["flags"] = flags
	}
	if len(m.Studios) > 0 {
		out["studio"] = m.Studios[0]
		if l := s.studioLogo(m.Studios[0]); l != "" {
			out["studioLogo"] = cacheImageURL(l)
		} else {
			s.wantLogo(r, m.Studios[0], m.Type)
		}
		out["studios"] = strings.Join(m.Studios, ", ")
	}
	if e.Score != nil {
		out["score"] = rs.Format(*e.Score)
		out["score_pct"] = *e.Score // 0–100, for its colour
	}
	// the main tags: yours first, then the genres and the title's tags
	var tags []map[string]string
	seen := map[string]bool{}
	addTag := func(kind, name string) {
		k := strings.ToLower(name)
		if name == "" || seen[k] || len(tags) >= 5 || core.IsEncrypted(name) {
			return
		}
		seen[k] = true
		tags = append(tags, map[string]string{"kind": kind, "name": name})
	}
	for _, t := range e.Tags {
		addTag("tag", t)
	}
	for _, g := range m.Genres {
		addTag("genre", g)
	}
	for _, t := range m.Tags {
		addTag("tag", t)
	}
	out["tags"], out["id"], out["mtype"] = tags, e.ID, string(m.Type)
	if m.AvgRating > 0 {
		out["avg"] = fmt.Sprintf("%.1f", m.AvgRating/10)
	}
	// quality and HDR badges for videos, from the names of your files
	if (m.Type == core.Movie || m.Type == core.TV || m.Type == core.Anime) && e.LocalPath != "" && s.pathAllowed(u, e.LocalPath) {
		if files, err := s.entryFileList(e); err == nil {
			var names []string
			for _, f := range files {
				if f.Kind == "video" {
					names = append(names, f.Rel)
				}
			}
			if q, hdr := videoQuality(names); q != "" || hdr != "" {
				out["quality"], out["hdr"] = q, hdr
			}
		}
	}
	if tr := trailerOf(m); u.Settings.HoverTrailer && u.Settings.TrailersOn() && (strings.HasPrefix(tr, "https://www.youtube.com/embed/") || strings.HasPrefix(tr, "https://www.youtube-nocookie.com/embed/")) {
		out["trailer"] = tr
	}
	// your own copy: a clip from one of your files plays in the preview instead
	// (which one depends on Settings → Video player: the first, a random one, or
	// the next episode you haven't watched)
	if u.Settings.HoverTrailer && e.LocalPath != "" && s.pathAllowed(u, e.LocalPath) {
		if files, err := s.entryFileList(e); err == nil {
			type lf struct {
				I    int    `json:"i"`
				Name string `json:"name"`
				Ep   int    `json:"ep,omitempty"`
				Sub  *int   `json:"sub,omitempty"` // the subtitle track to show (Settings → Video player: subtitles)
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
	// no trailer and no files: look one up (Settings → Previews & sounds)
	if _, has := out["trailer"]; !has && out["local"] == nil && u.Settings.HoverTrailer && u.Settings.TrailersOn() && u.Settings.TrailerSearch != "" {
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
