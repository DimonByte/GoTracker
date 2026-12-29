package web

import (
	"context"
	"crypto/sha1" // #nosec G505 -- used for file names only
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gotracker/internal/core"
	"gotracker/internal/meta"
)

// saveUpload stores an uploaded image in images/uploads/<user>/ and returns its relative path.
func saveUpload(dir string, userID int64, f io.Reader, filename string) (string, error) {
	return saveImageIn(dir, core.UploadRel(userID, ""), f, filename)
}

// saveImageIn stores an uploaded image in dir/sub/ (named by its content) and
// returns its path relative to dir.
func saveImageIn(dir, sub string, f io.Reader, filename string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
	default:
		return "", errors.New("unsupported image type (use JPG, PNG, WebP, GIF or AVIF)")
	}
	data, err := io.ReadAll(io.LimitReader(f, 25<<20))
	if err != nil || len(data) < 50 {
		return "", errors.New("bad image")
	}
	ct := http.DetectContentType(data)
	if !strings.HasPrefix(ct, "image/") && ext != ".avif" {
		return "", errors.New("not an image")
	}
	if meta.ImageTooBig(data) {
		return "", errors.New("that image is too large (more than 64 megapixels): use a smaller one")
	}
	h := sha1.Sum(data) // #nosec G401 -- content-addressed file name, not security
	rel := strings.TrimSuffix(sub, "/") + "/u-" + hex.EncodeToString(h[:8]) + ext
	dst, err := core.SafeJoin(dir, rel)
	if err != nil {
		return "", err
	}
	// dst is inside dir (SafeJoin); sub comes from GoTracker, the name is a hash
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil { // #nosec G703 -- see above
		return "", err
	}
	return rel, os.WriteFile(dst, data, 0o600) // #nosec G703 -- see above
}

// ---------- manual metadata edit ----------

func (s *Server) metaEditPage(w http.ResponseWriter, r *http.Request) {
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	type fieldProv struct {
		Key, Name string
		Linked    bool
	}
	var fps []fieldProv
	for _, pr := range s.Reg.ForType(r.Context(), e.Media.Type) {
		fps = append(fps, fieldProv{pr.Key(), pr.Name(), e.Media.ExtID(providerIDKey(pr.Key())) != ""})
	}
	p := s.page(r, "Edit "+e.Media.Title, string(e.Media.Type), map[string]any{"Media": e.Media, "Entry": e, "FieldProviders": fps})
	p.Type = e.Media.Type
	s.render(w, "metaedit", p)
}

func (s *Server) metaEditPost(w http.ResponseWriter, r *http.Request) {
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	m := e.Media
	oldType := m.Type
	mediaFromForm(r, m)
	if !m.Type.Valid() {
		m.Type = oldType
	}
	s.saveUploadedImage(r, "cover_file", m, true)
	s.saveUploadedImage(r, "backdrop_file", m, false)
	meta.CacheImages(r.Context(), m, s.Store.ImagesDir())
	// external ids edited as provider:id lines
	if raw := r.FormValue("ids"); raw != "" || r.FormValue("ids_present") == "1" {
		var ids []core.ExternalID
		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSpace(line)
			if i := strings.Index(line, ":"); i > 0 {
				p, id := strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
				url := ""
				for _, old := range m.IDs {
					if old.Provider == p && old.ID == id {
						url = old.URL
					}
				}
				ids = append(ids, core.ExternalID{Provider: p, ID: id, URL: url})
			}
		}
		_, _ = s.Store.DB.Exec(`DELETE FROM media_ids WHERE media_id=?`, m.ID)
		m.IDs = ids
	}
	if err := s.Store.SaveMedia(m); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d/edit", e.ID), "", err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: e.UserID, Action: "metadata", EntryID: e.ID, MediaID: m.ID, Title: m.Title, MediaType: m.Type, Detail: "metadata edited manually"})
	redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "Metadata saved", "")
}

// ---------- enrich: pick a source and choose which fields to replace ----------

type fieldDiff struct {
	Key, Label, Old, New string
	Image                bool
	Checked              bool
	Same                 bool
}

func diffFields(cur, cand *core.Media) []fieldDiff {
	missing := map[string]bool{}
	for _, f := range cur.MissingFields() {
		missing[f] = true
	}
	if len(cur.Cast) == 0 {
		missing["cast"] = true
	}
	if len(cur.Staff) == 0 {
		missing["staff"] = true
	}
	if len(cur.Creators) == 0 {
		missing["creators"] = true
	}
	var out []fieldDiff
	for _, f := range core.MetaFields {
		nv := core.FieldPreview(cand, f.Key)
		if nv == "" {
			continue
		}
		ov := core.FieldPreview(cur, f.Key)
		d := fieldDiff{Key: f.Key, Label: f.Label, Old: ov, New: nv, Image: f.Key == "cover" || f.Key == "backdrop"}
		// the same image URL counts as "same" only when it was actually downloaded
		if f.Key == "cover" && cur.CoverURL == cand.CoverURL && cur.CoverLocal != "" || f.Key == "backdrop" && cur.BackdropURL == cand.BackdropURL && cur.BackdropLocal != "" {
			d.Same = true
		} else {
			d.Same = ov == nv
		}
		d.Checked = !d.Same && (missing[f.Key] || ov == "" || f.Key == "rating" || f.Key == "status" ||
			f.Key == "age" && cand.AgeMin > cur.AgeMin) // a stricter age rating from a better source
		out = append(out, d)
	}
	return out
}

func (s *Server) enrichPage(w http.ResponseWriter, r *http.Request) {
	u, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	data := map[string]any{"E": e, "M": e.Media, "Query": firstNonEmptyStr(q.Get("q"), e.Media.Title), "Providers": s.Reg.ForType(r.Context(), e.Media.Type)}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if prov, id := q.Get("provider"), q.Get("id"); prov != "" && id != "" {
		cand, err := s.Reg.Fetch(ctx, prov, id, e.Media.Type)
		if err != nil {
			data["Error"] = err.Error()
		} else {
			if hint := coverHint(q.Get("cover")); hint != "" {
				data["CoverHint"] = hint
				if cand.CoverURL == "" {
					// e.g. Open Library: the work has no cover, the edition found in search does
					cand.CoverURL = hint
					cand.SetSource("cover", s.Reg.Get(prov).Name(), "")
				}
			}
			data["Cand"] = cand
			data["Prov"], data["CandID"] = prov, id
			diff := diffFields(e.Media, cand)
			if only := q.Get("field"); only != "" {
				found := false
				for i := range diff {
					diff[i].Checked = diff[i].Key == only
					found = found || (diff[i].Key == only && !diff[i].Same)
				}
				// the field you came for isn't there (or is what you have):
				// say so, and that the other fields may still be newer
				if !found {
					label := only
					for _, f := range core.MetaFields {
						if f.Key == only {
							label = f.Label
						}
					}
					data["FieldMissing"] = label
					data["FieldSame"] = fieldIsSame(diff, only)
				}
			}
			data["Diff"] = diff
		}
	} else {
		// results load in the browser one provider at a time (see enrichResults)
		var provs []meta.Provider
		list := s.Reg.ForType(r.Context(), e.Media.Type)
		if q.Get("all") == "1" {
			list = s.Reg.AllEnabled(r.Context())
			data["All"] = true
			data["Providers"] = list
		}
		for _, pr := range list {
			if q.Get("only") == "" || q.Get("only") == pr.Key() {
				provs = append(provs, pr)
			}
		}
		data["SearchProviders"] = provs
		_ = u
	}
	data["Field"] = q.Get("field")
	p := s.page(r, "Find metadata", string(e.Media.Type), data)
	p.Type = e.Media.Type
	s.render(w, "enrich", p)
}

func firstNonEmptyStr(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func (s *Server) enrichPost(w http.ResponseWriter, r *http.Request) {
	_, e, ok := s.loadEntry(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	cand, err := s.Reg.Fetch(ctx, r.FormValue("provider"), r.FormValue("id"), e.Media.Type)
	if err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d/enrich", e.ID), "", err.Error())
		return
	}
	if hint := coverHint(r.FormValue("cover")); hint != "" && cand.CoverURL == "" {
		cand.CoverURL = hint
		cand.SetSource("cover", s.Reg.Get(r.FormValue("provider")).Name(), "")
	}
	_ = r.ParseForm() // errors surface as missing form values below
	fields := r.Form["field"]
	// If the candidate's ids already belong to another media row, merge-link carefully: only ids not taken are added.
	if core.ApplyFields(e.Media, cand, fields) {
		meta.CacheImages(ctx, e.Media, s.Store.ImagesDir())
	}
	if err := s.Store.SaveMedia(e.Media); err != nil {
		redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), "", err.Error())
		return
	}
	s.Store.LogHistory(core.HistoryEvent{UserID: e.UserID, Action: "metadata", EntryID: e.ID, MediaID: e.MediaID, Title: e.Media.Title, MediaType: e.Media.Type,
		Detail: fmt.Sprintf("replaced %s from %s", strings.Join(fields, ", "), s.Reg.Get(r.FormValue("provider")).Name())})
	redirectMsg(w, r, fmt.Sprintf("/entry/%d", e.ID), fmt.Sprintf("Updated %d field(s) from %s", len(fields), s.Reg.Get(r.FormValue("provider")).Name()), "")
}

// ---------- metadata scanner ----------

type scanProposal struct {
	EntryID int64
	Media   *core.Media
	Cand    *core.Media
	Prov    string
	Match   string // exact | title
	Diff    []fieldDiff
}

func (s *Server) scannerPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Sort: "title"})
	counts := map[string]int{}
	byType := map[core.MediaType]int{}
	n := 0
	for _, e := range entries {
		miss := e.Media.MissingFields()
		if len(miss) > 0 {
			n++
			byType[e.Media.Type]++
		}
		for _, f := range miss {
			counts[f]++
		}
	}
	var jobs []core.JobSnapshot
	for _, j := range s.Jobs.List(u.ID) {
		if strings.HasPrefix(j.Name, "Metadata scan") {
			jobs = append(jobs, j)
		}
	}
	s.render(w, "scanner", s.page(r, "Metadata Quality", "scanner", map[string]any{"Total": len(entries), "Incomplete": n, "Counts": counts, "ByType": byType, "Jobs": jobs}))
}

func (s *Server) scannerStart(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm() // errors surface as missing form values below
	wantFields := map[string]bool{}
	for _, f := range r.Form["missing"] {
		wantFields[f] = true
	}
	t := core.MediaType(r.FormValue("type"))
	fuzzy := r.FormValue("fuzzy") == "on"
	all := r.FormValue("scope") == "all"
	limit := formInt(r, "limit")
	if limit <= 0 {
		limit = 200
	}
	// only ask the sites ticked in the form (e.g. just MyAnimeList for age ratings)
	only := r.Form["only"]
	if r.FormValue("only_all") == "1" && len(only) == formInt(r, "only_count") {
		only = nil // every site ticked: no restriction
	}
	ageRecheck := r.FormValue("age_recheck") == "on"
	verbose := r.FormValue("verbose") == "on"
	entries, _, _ := s.Store.ListEntries(core.EntryFilter{UserID: u.ID, Type: t, Sort: "title"})
	ign := s.ignoredIssues(u.ID)
	var todo []*core.Entry
	for _, e := range entries {
		miss := e.Media.MissingFields()
		hit := all
		if ageRecheck { // age ratings that came only from a loose source (or none)
			if src := e.Media.Sources["age"].Provider; src == "" || src == "Kitsu" {
				hit = true
			}
		}
		for _, f := range miss {
			// an issue ignored for this entry (Metadata Quality) isn't looked for
			if (len(wantFields) == 0 || wantFields[f]) && !ign["missing-"+f][e.ID] {
				hit = true
			}
		}
		if hit && (len(miss) > 0 || all || ageRecheck) {
			todo = append(todo, e)
		}
		if len(todo) >= limit {
			break
		}
	}
	adult := u.Settings.ShowAdult
	job := s.Jobs.Start(u.ID, "Metadata scan", func(ctx context.Context, j *core.Job) error {
		ctx = meta.WithOnly(ctx, only)
		j.SetVerbose(verbose)
		if len(only) > 0 {
			j.Logf("Using only: %s", strings.Join(s.providerNames(only), ", "))
		}
		j.SetProgress(0, len(todo))
		var props []*scanProposal
		for _, e := range todo {
			if ctx.Err() != nil {
				break
			}
			j.Step()
			j.SetCurrent("Looking up metadata: " + e.Media.Title)
			m, _ := s.Store.GetMedia(e.MediaID)
			if m == nil {
				continue
			}
			c, cancel := context.WithTimeout(ctx, 45*time.Second)
			cand, err := s.Reg.FetchByIDs(c, m)
			match, prov := "exact", ""
			if err == nil {
				for _, id := range cand.IDs {
					if m.ExtID(id.Provider) == id.ID {
						prov = id.Provider
						break
					}
				}
			}
			if err != nil && fuzzy {
				res := s.Reg.BestMatch(c, m.Title, m.Year, m.Type, adult || m.IsAdult)
				if len(res) > 0 && meta.MatchScore(m.Title, m.Year, res[0]) >= 70 {
					cand, err = s.Reg.Fetch(c, res[0].Provider, res[0].ID, m.Type)
					match, prov = "title", res[0].Provider
				}
			}
			cancel()
			if err != nil || cand == nil {
				j.Logf("– %s: no match", m.Title)
				continue
			}
			diff := diffFields(m, cand)
			useful := false
			for _, d := range diff {
				if d.Checked {
					useful = true
				}
			}
			detail := ""
			if verbose {
				detail = scanDetail(diff)
			}
			if !useful && !all {
				j.Logf("= %s: nothing new (From: %s)%s", m.Title, s.sourceName(prov, cand), detail)
				continue
			}
			props = append(props, &scanProposal{EntryID: e.ID, Media: m, Cand: cand, Prov: prov, Match: match, Diff: diff})
			kind := "Exact match"
			if match == "title" {
				kind = "Title match"
			}
			j.Logf("✓ %s: %s (From: %s)%s", m.Title, kind, s.sourceName(prov, cand), detail)
		}
		j.Result = props
		j.Logf("Scan finished: %d proposals — review them to apply.", len(props))
		return nil
	})
	redirect(w, r, "/scanner/"+job.ID)
}

func (s *Server) scannerReview(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	j := s.Jobs.Get(u.ID, r.PathValue("job"))
	if j == nil {
		redirectMsg(w, r, "/scanner", "", "Scan not found (it may have expired)")
		return
	}
	snap := j.Snapshot()
	var props []*scanProposal
	if snap.Status != "running" {
		props, _ = j.Result.([]*scanProposal)
	}
	s.render(w, "scanreview", s.page(r, "Review metadata", "scanner", map[string]any{"Job": snap, "Props": props}))
}

func (s *Server) scannerApply(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	j := s.Jobs.Get(u.ID, r.PathValue("job"))
	if j == nil {
		redirectMsg(w, r, "/scanner", "", "Scan expired")
		return
	}
	props, _ := j.Result.([]*scanProposal)
	_ = r.ParseForm() // errors surface as missing form values below
	applied := 0
	ctx := r.Context()
	for i, p := range props {
		if r.FormValue(fmt.Sprintf("use_%d", i)) != "on" {
			continue
		}
		fields := r.Form[fmt.Sprintf("f_%d", i)]
		if len(fields) == 0 {
			continue
		}
		m, err := s.Store.GetMedia(p.Media.ID)
		if err != nil {
			continue
		}
		if core.ApplyFields(m, p.Cand, fields) {
			meta.CacheImages(ctx, m, s.Store.ImagesDir())
		}
		if s.Store.SaveMedia(m) == nil {
			applied++
			s.Store.LogHistory(core.HistoryEvent{UserID: u.ID, Action: "metadata", Source: "scanner", EntryID: p.EntryID, MediaID: m.ID, Title: m.Title, MediaType: m.Type,
				Detail: "scanner updated " + strings.Join(fields, ", ")})
		}
	}
	j.Result = nil
	redirectMsg(w, r, "/scanner", fmt.Sprintf("Updated metadata for %d title(s)", applied), "")
}

// ---------- duplicates ----------

func (s *Server) duplicatesPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	s.render(w, "duplicates", s.page(r, "Duplicates", "duplicates", map[string]any{"Groups": s.Store.FindDuplicates(u.ID)}))
}

func (s *Server) duplicatesPost(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	_ = r.ParseForm() // errors surface as missing form values below
	defer forgetDupCount(u.ID)
	var ids []int64
	for _, v := range r.Form["ids"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	switch r.FormValue("action") {
	case "ignore":
		s.Store.IgnoreDuplicate(u.ID, ids)
		redirectMsg(w, r, "/duplicates", "Marked as not duplicates", "")
	case "merge":
		keep, _ := strconv.ParseInt(r.FormValue("keep"), 10, 64)
		if err := s.Store.MergeEntries(u.ID, keep, ids); err != nil {
			redirectMsg(w, r, "/duplicates", "", err.Error())
			return
		}
		redirectMsg(w, r, "/duplicates", "Merged", "")
	default:
		redirect(w, r, "/duplicates")
	}
}

// ---------- stats ----------

func (s *Server) statsPage(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.URL.Query().Get("type"))
	if !t.Valid() {
		t = ""
	}
	st := s.Store.ComputeStats(u.ID, t)
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	var weeks [][]core.HeatDay
	if year > 1970 {
		weeks = s.Store.HeatmapYear(u.ID, t, year, u.Settings.WeekStart)
	} else {
		weeks = s.Store.Heatmap(u.ID, t, 365, u.Settings.WeekStart)
	}
	var maxMonth int
	for _, kv := range st.MinutesByMonth {
		if kv.Value > maxMonth {
			maxMonth = kv.Value
		}
	}
	rs := core.GetRatingSystem(u.Settings.RatingSystem)
	var buckets []map[string]any
	for i, n := range st.ScoreDist {
		lo, hi := rs.FormatShort(float64(i*10)), rs.FormatShort(float64(i*10+10))
		label := lo
		if rs.Key == "point100" || rs.Max <= 5 {
			label = lo + "–" + hi
		}
		lib := "all"
		if t != "" {
			lib = string(t)
		}
		href := fmt.Sprintf("/library/%s?score_min=%s&score_max=%s", lib, userScore(rs, math.Max(float64(i*10), 0.5)), userScore(rs, float64(i*10)+9.99))
		buckets = append(buckets, map[string]any{"Label": label, "Range": lo + "–" + hi, "N": n, "Href": href})
	}
	p := s.page(r, "Statistics", "stats", map[string]any{"S": st, "Weeks": weeks, "Filter": t, "MaxMonth": maxMonth, "Buckets": buckets,
		"MeanFmt": rs.FormatShort(st.MeanScore), "Year": year, "Years": s.Store.ActivityYears(u.ID), "X": s.moreStats(u, t, st.LongestStreak), "Pie": statsPie(&st, t),
		"Drift": s.tasteDrift(u, t, rs), "Gaps": tasteGaps})
	p.Type = t
	s.render(w, "stats", p)
}

// coverHint accepts a cover URL carried over from a search result (http(s) only).
func coverHint(u string) string {
	u = strings.TrimSpace(u)
	if u == "" || meta.CheckURL(u) != nil || len(u) > 1000 {
		return ""
	}
	return u
}

// sourceName names the site a scan result came from ("AniList").
func (s *Server) sourceName(prov string, cand *core.Media) string {
	if p := s.Reg.Get(prov); prov != "" && p != nil {
		return p.Name()
	}
	if cand != nil {
		if src := cand.Sources["title"].Provider; src != "" {
			return src
		}
		if len(cand.IDs) > 0 {
			if p := s.Reg.Get(cand.IDs[0].Provider); p != nil {
				return p.Name()
			}
		}
	}
	return "linked source"
}

// scanSources are the sites, besides the providers, a metadata scan can ask.
func scanSources(ctx context.Context) []meta.Source {
	var out []meta.Source
	for _, x := range meta.ExtraSources() {
		if x.Scan && meta.LookupOn(ctx, "ratings") && meta.On(ctx, x.Key) {
			out = append(out, x)
		}
	}
	return out
}

// providerNames turns provider keys into site names for messages.
func (s *Server) providerNames(keys []string) []string {
	var out []string
	for _, k := range keys {
		name := k
		if p := s.Reg.Get(k); p != nil {
			name = p.Name()
		}
		for _, x := range meta.ExtraSources() {
			if x.Key == k {
				name = x.Name
			}
		}
		out = append(out, name)
	}
	return out
}

// scanDetail lists what a source returned and what would change, for the
// scanner's verbose log: " (Data collected: Cover, Rating; Would update: Rating)".
func scanDetail(diff []fieldDiff) string {
	var got, upd []string
	for _, d := range diff {
		got = append(got, d.Label)
		if d.Checked {
			upd = append(upd, d.Label)
		}
	}
	if len(got) == 0 {
		return " (no data)"
	}
	out := " (Data collected: " + strings.Join(got, ", ")
	if len(upd) > 0 {
		out += "; Would update: " + strings.Join(upd, ", ")
	}
	return out + ")"
}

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
	_ = s.tmpl(s.langOf(r), "enrich").ExecuteTemplate(w, "enrichgroup", p)
}

// ---------- metadata manager ----------

func (s *Server) metadataManager(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	t := core.MediaType(r.URL.Query().Get("type"))
	if !t.Valid() {
		t = ""
	}
	all := s.Store.FindIssues(u.ID, t)
	kind := r.URL.Query().Get("issue")
	// ignored issues are left out (or, with "Show ignored", only they are shown)
	ign, showIgn := s.ignoredIssues(u.ID), r.URL.Query().Get("ignored") == "1"
	var issues []core.Issue
	nIgnored := 0
	for _, is := range all {
		if ign[is.Kind][is.Entry.ID] {
			nIgnored++
			if !showIgn {
				continue
			}
		} else if showIgn {
			continue
		}
		issues = append(issues, is)
	}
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
	nShown := len(idx) // entries the filter shows (the table stops at 400)
	p := s.page(r, "Metadata Quality", "scanner", map[string]any{"Rows": rows, "Kinds": kinds, "Kind": kind, "Filter": t, "Total": len(issues), "Ignored": nIgnored, "ShowIgnored": showIgn, "NRows": nShown, "KindLabel": core.IssueLabels[kind],
		"Entries": len(entries), "Jobs": jobs, "ByType": byType, "Tab": r.URL.Query().Get("tab"),
		"Providers": s.userProviders(u), "Extra": scanSources(r.Context())})
	p.Type = t
	s.render(w, "scanner", p)
}

// fieldIsSame says whether a source has a field and it's what the entry already has.
func fieldIsSame(diff []fieldDiff, key string) bool {
	for _, d := range diff {
		if d.Key == key {
			return d.Same
		}
	}
	return false
}
