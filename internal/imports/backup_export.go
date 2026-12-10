package imports

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gotracker/internal/core"
)

var entryHeader = []string{"type", "title", "original_title", "year", "status", "score", "score_display", "progress", "total_units", "repeats", "owned", "owned_format",
	"favorite", "start_date", "end_date", "playtime_minutes", "notes", "tags", "lists", "ids", "cover_url", "runtime", "created_at", "updated_at", "media_json"}

func idsString(ids []core.ExternalID) string {
	var parts []string
	for _, e := range ids {
		parts = append(parts, e.Provider+":"+e.ID)
	}
	return strings.Join(parts, "|")
}

func parseIDs(s string) []core.ExternalID {
	var out []core.ExternalID
	for _, p := range strings.Split(s, "|") {
		if i := strings.Index(p, ":"); i > 0 {
			out = append(out, core.ExternalID{Provider: strings.TrimSpace(p[:i]), ID: strings.TrimSpace(p[i+1:])})
		}
	}
	return out
}

func b2s(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// ExportEntriesCSV writes all of a user's entries (with full metadata) as CSV.
func ExportEntriesCSV(st *core.Store, user *core.User, w io.Writer) error {
	return ExportEntriesCSVType(st, user, "", w)
}

// ExportEntriesCSVType is ExportEntriesCSV for one library ("" = all).
func ExportEntriesCSVType(st *core.Store, user *core.User, t core.MediaType, w io.Writer) error {
	entries, _, err := st.ListEntries(core.EntryFilter{UserID: user.ID, Type: t, Sort: "title", Limit: 1000000})
	if err != nil {
		return err
	}
	rs := core.GetRatingSystem(user.Settings.RatingSystem)
	listNames := map[int64]string{}
	for _, l := range st.Lists(user.ID) {
		listNames[l.ID] = l.Name
	}
	cw := csv.NewWriter(w)
	_ = cw.Write(entryHeader)
	for _, e := range entries {
		m, _ := st.GetMedia(e.MediaID)
		if m == nil {
			continue
		}
		score, disp := "", ""
		if e.Score != nil {
			score = strconv.FormatFloat(*e.Score, 'f', 1, 64)
			disp = rs.FormatShort(*e.Score)
		}
		var ls []string
		for id := range st.EntryListIDs(e.ID) {
			ls = append(ls, listNames[id])
		}
		mj, _ := json.Marshal(m)
		_ = cw.Write([]string{string(m.Type), m.Title, m.OriginalTitle, strconv.Itoa(m.Year), string(e.Status), score, disp, strconv.Itoa(e.Progress),
			strconv.Itoa(m.TotalUnits), strconv.Itoa(e.Repeats), b2s(e.Owned), e.OwnedFormat, b2s(e.Favorite), e.StartDate, e.EndDate,
			strconv.Itoa(e.PlaytimeMin), e.Notes, strings.Join(e.Tags, "|"), strings.Join(ls, "|"), idsString(m.IDs), m.CoverURL, strconv.Itoa(m.Runtime),
			e.CreatedAt, e.UpdatedAt, string(mj)})
	}
	cw.Flush()
	return cw.Error()
}

// ExportActivityCSV writes the user's activity history.
func ExportActivityCSV(st *core.Store, userID int64, w io.Writer) error {
	rows, err := st.DB.Query(`SELECT coalesce(m.type,''),coalesce(m.title,''),a.media_id,a.day,a.kind,a.amount,a.minutes,a.detail,a.created_at FROM activity a LEFT JOIN media m ON m.id=a.media_id WHERE a.user_id=? ORDER BY a.day,a.id`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"type", "title", "ids", "day", "kind", "amount", "minutes", "detail", "created_at"})
	idCache := map[int64]string{}
	type row struct {
		t, title       string
		mid            int64
		day, kind      string
		amount, mins   int
		detail, create string
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.t, &r.title, &r.mid, &r.day, &r.kind, &r.amount, &r.mins, &r.detail, &r.create); err != nil {
			continue
		}
		all = append(all, r)
	}
	_ = rows.Close()
	for _, r := range all {
		ids, ok := idCache[r.mid]
		if !ok {
			if m, err := st.GetMedia(r.mid); err == nil {
				ids = idsString(m.IDs)
			}
			idCache[r.mid] = ids
		}
		_ = cw.Write([]string{r.t, r.title, ids, r.day, r.kind, strconv.Itoa(r.amount), strconv.Itoa(r.mins), r.detail, r.create})
	}
	cw.Flush()
	return cw.Error()
}

// ExportZip writes entries.csv, activity.csv, lists.csv, plays.csv,
// rewatches.csv, season_scores.csv and comments.csv into a zip.
func ExportZip(st *core.Store, user *core.User, w io.Writer) error {
	zw := zip.NewWriter(w)
	f, _ := zw.Create("entries.csv")
	if err := ExportEntriesCSV(st, user, f); err != nil {
		return err
	}
	f, _ = zw.Create("activity.csv")
	if err := ExportActivityCSV(st, user.ID, f); err != nil {
		return err
	}
	f, _ = zw.Create("lists.csv")
	cw := csv.NewWriter(f)
	_ = cw.Write([]string{"name", "description", "public"})
	for _, l := range st.Lists(user.ID) {
		_ = cw.Write([]string{l.Name, l.Description, b2s(l.Public)})
	}
	cw.Flush()
	if err := ExportExtrasCSV(st, user.ID, zw.Create); err != nil {
		return err
	}
	f, _ = zw.Create("README.txt")
	fmt.Fprintf(f, "GoTracker export for %s (%s)\nScores are 0-100. Re-import this zip (or entries.csv) from Import → GoTracker.\n", user.Username, core.Now())
	return zw.Close()
}

// IsGoTrackerCSV detects GoTracker's own entries.csv.
func IsGoTrackerCSV(t *CSVTable) bool { return t.Has("media_json") && t.Has("ids") && t.Has("status") }

// ParseGoTracker reads entries.csv (+ activity.csv when present in files).
func ParseGoTracker(files []File) ([]Item, error) {
	var entries, activity *CSVTable
	for _, f := range files {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			continue
		}
		t, err := ParseCSV(f.Data)
		if err != nil {
			continue
		}
		if IsGoTrackerCSV(t) {
			entries = t
		} else if t.Has("day") && t.Has("kind") && t.Has("minutes") {
			activity = t
		}
	}
	if entries == nil {
		return nil, fmt.Errorf("no GoTracker entries.csv found")
	}
	acts := map[string][]core.Activity{}
	if activity != nil {
		for _, r := range activity.Rows {
			k := activity.Get(r, "type") + "|" + activity.Get(r, "ids") + "|" + activity.Get(r, "title")
			acts[k] = append(acts[k], core.Activity{Day: activity.Get(r, "day"), Kind: activity.Get(r, "kind"), Amount: activity.Int(r, "amount"),
				Minutes: activity.Int(r, "minutes"), Detail: activity.Get(r, "detail"), CreatedAt: activity.Get(r, "created_at")})
		}
	}
	extras := parseExtras(files)
	var items []Item
	t := entries
	for _, r := range t.Rows {
		it := Item{Type: core.MediaType(t.Get(r, "type")), Title: t.Get(r, "title"), OriginalTitle: t.Get(r, "original_title"), Year: t.Int(r, "year"),
			Status: core.Status(t.Get(r, "status")), Progress: t.Int(r, "progress"), Total: t.Int(r, "total_units"), Repeats: t.Int(r, "repeats"),
			Owned: t.Get(r, "owned") == "1", OwnedFormat: t.Get(r, "owned_format"), Favorite: t.Get(r, "favorite") == "1",
			StartDate: t.Get(r, "start_date"), EndDate: t.Get(r, "end_date"), PlaytimeMin: t.Int(r, "playtime_minutes"), Notes: t.Get(r, "notes"),
			Cover: t.Get(r, "cover_url"), Runtime: t.Int(r, "runtime"), AddedAt: t.Get(r, "created_at"), IDs: parseIDs(t.Get(r, "ids"))}
		if s := t.Get(r, "score"); s != "" {
			it.Score = ScorePtr(t.Float(r, "score"))
		}
		if v := t.Get(r, "tags"); v != "" {
			it.Tags = strings.Split(v, "|")
		}
		if v := t.Get(r, "lists"); v != "" {
			it.Lists = strings.Split(v, "|")
		}
		if mj := t.Get(r, "media_json"); mj != "" {
			var m core.Media
			if json.Unmarshal([]byte(mj), &m) == nil && m.Title != "" {
				it.Media = &m
			}
		}
		k := t.Get(r, "type") + "|" + t.Get(r, "ids") + "|" + t.Get(r, "title")
		it.Activity = acts[k]
		it.Extras = extras[k]
		items = append(items, it)
	}
	return items, nil
}

// ParseGoTrackerPublicLists: the names of the lists that were shared.
func ParseGoTrackerPublicLists(files []File) map[string]bool {
	out := map[string]bool{}
	for _, f := range files {
		if strings.EqualFold(lastPath(f.Name), "lists.csv") {
			if t, err := ParseCSV(f.Data); err == nil && t.Has("public") {
				for _, r := range t.Rows {
					if t.Get(r, "public") == "1" {
						out[t.Get(r, "name")] = true
					}
				}
			}
		}
	}
	return out
}

// ParseGoTrackerLists returns list names/descriptions from lists.csv.
func ParseGoTrackerLists(files []File) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		if strings.EqualFold(lastPath(f.Name), "lists.csv") {
			if t, err := ParseCSV(f.Data); err == nil {
				for _, r := range t.Rows {
					out[t.Get(r, "name")] = t.Get(r, "description")
				}
			}
		}
	}
	return out
}

func lastPath(s string) string {
	s = strings.ReplaceAll(s, "\\", "/")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

var _ = bytes.NewReader
