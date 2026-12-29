package core

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// HeatDay is one square in the activity grid.
type HeatDay struct {
	Day     string
	Count   int
	Minutes int
	Level   int // 0-4
	Future  bool
}

// Heatmap returns weeks (columns) of 7 days ending today, like GitHub/AniList.
func (s *Store) Heatmap(userID int64, t MediaType, days int, weekStart int) [][]HeatDay {
	end := time.Now()
	return s.heatmapRange(userID, t, end.AddDate(0, 0, -days+1), end, weekStart)
}

// HeatmapYear returns the grid for one calendar year (Jan 1 – Dec 31).
func (s *Store) HeatmapYear(userID int64, t MediaType, year int, weekStart int) [][]HeatDay {
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local)
	end := time.Date(year, 12, 31, 0, 0, 0, 0, time.Local)
	return s.heatmapRange(userID, t, start, end, weekStart)
}

// ActivityYears lists the years that have activity (newest first).
func (s *Store) ActivityYears(userID int64) []int {
	rows, err := s.DB.Query(`SELECT DISTINCT substr(day,1,4) FROM activity WHERE user_id=? ORDER BY 1 DESC`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var y string
		if err := rows.Scan(&y); err != nil {
			continue
		}
		if n := YearOf(y); n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func (s *Store) heatmapRange(userID int64, t MediaType, start, end time.Time, weekStart int) [][]HeatDay {
	// align start to week start
	for int(start.Weekday()) != weekStart {
		start = start.AddDate(0, 0, -1)
	}
	q := `SELECT a.day, count(*), sum(a.minutes) FROM activity a LEFT JOIN media m ON m.id=a.media_id WHERE` + ageOKActivity + `AND a.user_id=? AND a.day>=? AND a.kind IN ('progress','status','add','playtime','import')`
	args := []any{userID, start.Format("2006-01-02")}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	rows, err := s.DB.Query(q+` GROUP BY a.day`, args...)
	counts := map[string][2]int{}
	if err == nil {
		for rows.Next() {
			var d string
			var c, mins int
			if err := rows.Scan(&d, &c, &mins); err != nil {
				continue
			}
			counts[d] = [2]int{c, mins}
		}
		_ = rows.Close()
	}
	// level thresholds from distribution
	var vals []int
	for _, v := range counts {
		vals = append(vals, v[0])
	}
	sort.Ints(vals)
	q4 := func(p float64) int {
		if len(vals) == 0 {
			return 1
		}
		return vals[int(float64(len(vals)-1)*p)]
	}
	t1, t2, t3 := q4(0.25), q4(0.5), q4(0.8)
	var weeks [][]HeatDay
	var week []HeatDay
	today := time.Now().Format("2006-01-02")
	last := end.Format("2006-01-02")
	for d := start; ; d = d.AddDate(0, 0, 1) {
		ds := d.Format("2006-01-02")
		c := counts[ds]
		h := HeatDay{Day: ds, Count: c[0], Minutes: c[1], Future: ds > today}
		switch {
		case c[0] == 0:
		case c[0] <= t1:
			h.Level = 1
		case c[0] <= t2:
			h.Level = 2
		case c[0] <= t3:
			h.Level = 3
		default:
			h.Level = 4
		}
		week = append(week, h)
		if len(week) == 7 {
			weeks = append(weeks, week)
			week = nil
			if ds >= last {
				break
			}
		}
	}
	return weeks
}

// TypeStat aggregates one media type.
type TypeStat struct {
	Type      MediaType
	Count     int
	Completed int
	Minutes   int
	Units     int
	MeanScore float64
	Scored    int
}

// Stats is the full statistics page model.
type Stats struct {
	TotalEntries   int
	TotalMinutes   int
	TotalCompleted int
	MeanScore      float64
	ByType         []TypeStat
	ByStatus       map[Status]int
	ScoreDist      [10]int // buckets of 10 points
	TopGenres      []KV
	TopCreators    []KV
	TopStudios     []KV
	ByYearFinished []KV
	ByReleaseYear  []KV
	MinutesByMonth []KV // last 12 months from activity
	Streak         int
	LongestStreak  int
	ActiveDays     int
	Owned          int
	Favorites      int
	ByWeekday      [7]int // activity count per weekday (Mon..Sun)
	ByDecade       []KV
	ByFormat       []KV
	ByCountry      []KV
	ByAge          []KV
	UnitsTotal     int // episodes/chapters/pages
}

// KV is a label/value pair for charts.
type KV struct {
	Key   string
	Value int
}

func topN(m map[string]int, n int) []KV {
	var out []KV
	for k, v := range m {
		if k != "" {
			out = append(out, KV{k, v})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Value == out[j].Value {
			return out[i].Key < out[j].Key
		}
		return out[i].Value > out[j].Value
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ComputeStats builds statistics for a user (optionally one type).
func (s *Store) ComputeStats(userID int64, t MediaType) Stats {
	st := Stats{ByStatus: map[Status]int{}}
	entries, _, _ := s.ListEntries(EntryFilter{UserID: userID, Type: t})
	byType := map[MediaType]*TypeStat{}
	genres, creators, studios := map[string]int{}, map[string]int{}, map[string]int{}
	finYear, relYear := map[string]int{}, map[string]int{}
	decades, formats, countries, ages := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	var scoreSum float64
	var scored int
	for _, e := range entries {
		m := e.Media
		ts := byType[m.Type]
		if ts == nil {
			ts = &TypeStat{Type: m.Type}
			byType[m.Type] = ts
		}
		ts.Count++
		st.TotalEntries++
		st.ByStatus[e.Status]++
		if e.Owned {
			st.Owned++
		}
		if e.Favorite {
			st.Favorites++
		}
		if e.Status == Completed {
			ts.Completed++
			st.TotalCompleted++
			if y := YearOf(e.EndDate); y > 0 {
				finYear[e.EndDate[:4]]++
			}
		}
		mins := e.WatchedMinutes()
		ts.Minutes += mins
		st.TotalMinutes += mins
		ts.Units += e.Progress
		if e.Score != nil && *e.Score > 0 {
			ts.MeanScore += *e.Score
			ts.Scored++
			scoreSum += *e.Score
			scored++
			b := int(*e.Score / 10)
			if b > 9 {
				b = 9
			}
			st.ScoreDist[b]++
		}
		if e.Status == Completed || e.Status == Current || e.Progress > 0 {
			for _, g := range m.Genres {
				genres[g]++
			}
			for _, c := range m.Creators {
				creators[c.Name]++
			}
			for _, c := range m.Studios {
				studios[c]++
			}
		}
		if m.Year > 0 {
			relYear[itoa(m.Year)]++
			decades[itoa(m.Year/10*10)+"s"]++
		}
		if m.Format != "" {
			formats[FormatLabel(m.Format)]++
		}
		for _, c := range strings.Split(m.Country, ",") {
			if c = CountryName(c); c != "" {
				countries[c]++
			}
		}
		if m.AgeRating != "" {
			ages[m.AgeRating]++
		}
		st.UnitsTotal += e.Progress
	}
	for _, ti := range AllTypes() {
		if ts := byType[ti.Key]; ts != nil {
			if ts.Scored > 0 {
				ts.MeanScore /= float64(ts.Scored)
			}
			st.ByType = append(st.ByType, *ts)
		}
	}
	if scored > 0 {
		st.MeanScore = scoreSum / float64(scored)
	}
	st.TopGenres = topN(genres, 12)
	st.TopCreators = topN(creators, 10)
	st.TopStudios = topN(studios, 10)
	st.ByYearFinished = sortedKV(finYear)
	st.ByReleaseYear = sortedKV(relYear)
	st.ByDecade = sortedKV(decades)
	st.ByFormat = topN(formats, 10)
	st.ByCountry = topN(countries, 10)
	st.ByAge = topN(ages, 10)
	q0 := `SELECT a.day, count(*) FROM activity a LEFT JOIN media m ON m.id=a.media_id WHERE` + ageOKActivity + `AND a.user_id=?`
	a0 := []any{userID}
	if t != "" {
		q0 += ` AND m.type=?`
		a0 = append(a0, t)
	}
	if rows, err := s.DB.Query(q0+` GROUP BY a.day`, a0...); err == nil {
		for rows.Next() {
			var d string
			var n int
			if err := rows.Scan(&d, &n); err != nil {
				continue
			}
			if tm, err := time.Parse("2006-01-02", d); err == nil {
				st.ByWeekday[(int(tm.Weekday())+6)%7] += n
			}
		}
		_ = rows.Close()
	}

	// minutes per month from activity
	now := time.Now()
	months := map[string]int{}
	q := `SELECT substr(a.day,1,7), sum(a.minutes) FROM activity a LEFT JOIN media m ON m.id=a.media_id WHERE` + ageOKActivity + `AND a.user_id=? AND a.day>=?`
	args := []any{userID, now.AddDate(0, -11, -now.Day()+1).Format("2006-01-02")}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	if rows, err := s.DB.Query(q+` GROUP BY 1`, args...); err == nil {
		for rows.Next() {
			var k string
			var v int
			if err := rows.Scan(&k, &v); err != nil {
				continue
			}
			months[k] = v
		}
		_ = rows.Close()
	}
	for i := 11; i >= 0; i-- {
		k := now.AddDate(0, -i, -now.Day()+1).Format("2006-01")
		st.MinutesByMonth = append(st.MinutesByMonth, KV{k, months[k]})
	}

	// streaks
	q = `SELECT DISTINCT a.day FROM activity a LEFT JOIN media m ON m.id=a.media_id WHERE` + ageOKActivity + `AND a.user_id=?`
	args = []any{userID}
	if t != "" {
		q += ` AND m.type=?`
		args = append(args, t)
	}
	if rows, err := s.DB.Query(q+` ORDER BY a.day`, args...); err == nil {
		var prev time.Time
		cur := 0
		var last time.Time
		for rows.Next() {
			var d string
			if err := rows.Scan(&d); err != nil {
				continue
			}
			tm, err := time.Parse("2006-01-02", d)
			if err != nil {
				continue
			}
			st.ActiveDays++
			if !prev.IsZero() && tm.Sub(prev) == 24*time.Hour {
				cur++
			} else {
				cur = 1
			}
			if cur > st.LongestStreak {
				st.LongestStreak = cur
			}
			prev, last = tm, tm
		}
		_ = rows.Close()
		today, _ := time.Parse("2006-01-02", Today())
		if !last.IsZero() && today.Sub(last) <= 24*time.Hour {
			st.Streak = cur
		}
	}
	return st
}

func sortedKV(m map[string]int) []KV {
	var out []KV
	for k, v := range m {
		out = append(out, KV{k, v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [20]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		p--
		b[p] = '-'
	}
	return string(b[p:])
}

// ---------- duplicates ----------

// DupGroup is a set of entries that look like the same title.
type DupGroup struct {
	Reason  string
	Entries []*Entry
}

// FindDuplicates finds entries of the same type with the same normalised title
// (and compatible year) or shared external ids.
func (s *Store) FindDuplicates(userID int64) []DupGroup {
	entries, _, _ := s.ListEntries(EntryFilter{UserID: userID, Sort: "title"})
	ignored := map[[2]int64]bool{}
	if rows, err := s.DB.Query(`SELECT a,b FROM dup_ignore WHERE user_id=?`, userID); err == nil {
		for rows.Next() {
			var a, b int64
			if err := rows.Scan(&a, &b); err != nil {
				continue
			}
			ignored[[2]int64{a, b}] = true
		}
		_ = rows.Close()
	}
	groups := map[string][]*Entry{}
	var keys []string
	for _, e := range entries {
		k := string(e.Media.Type) + "|" + NormTitle(e.Media.Title)
		if NormTitle(e.Media.Title) == "" {
			continue
		}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], e)
	}
	var out []DupGroup
	for _, k := range keys {
		g := groups[k]
		if len(g) < 2 {
			continue
		}
		// split by year when both have different known years
		var keep []*Entry
		for i, a := range g {
			for j, b := range g {
				if i == j {
					continue
				}
				if a.Media.Year != 0 && b.Media.Year != 0 && abs(a.Media.Year-b.Media.Year) > 1 {
					continue
				}
				lo, hi := a.ID, b.ID
				if lo > hi {
					lo, hi = hi, lo
				}
				if ignored[[2]int64{lo, hi}] {
					continue
				}
				keep = append(keep, a)
				break
			}
		}
		if len(keep) >= 2 {
			out = append(out, DupGroup{Reason: "Same title", Entries: keep})
		}
	}
	return out
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// IgnoreDuplicate marks a pair as not duplicates.
func (s *Store) IgnoreDuplicate(userID int64, ids []int64) {
	for i := range ids {
		for j := range ids {
			if ids[i] < ids[j] {
				_, _ = s.DB.Exec(`INSERT OR IGNORE INTO dup_ignore(user_id,a,b) VALUES(?,?,?)`, userID, ids[i], ids[j])
			}
		}
	}
}

// combineEntry gives keep what is further along or missing from o: progress,
// score, status, dates, owned, favourite and notes.
func combineEntry(keep, o *Entry) {
	if o.Progress > keep.Progress {
		keep.Progress = o.Progress
	}
	if keep.Score == nil && o.Score != nil {
		keep.Score = o.Score
	}
	if statusRank(o.Status) > statusRank(keep.Status) {
		keep.Status = o.Status
	}
	if o.StartDate != "" && (keep.StartDate == "" || o.StartDate < keep.StartDate) {
		keep.StartDate = o.StartDate
	}
	if o.EndDate != "" && (keep.EndDate == "" || o.EndDate > keep.EndDate) {
		keep.EndDate = o.EndDate
	}
	if o.Repeats > keep.Repeats {
		keep.Repeats = o.Repeats
	}
	if o.PlaytimeMin > keep.PlaytimeMin {
		keep.PlaytimeMin = o.PlaytimeMin
	}
	keep.Owned = keep.Owned || o.Owned
	keep.Favorite = keep.Favorite || o.Favorite
	if o.OwnedFormat != "" && keep.OwnedFormat == "" {
		keep.OwnedFormat = o.OwnedFormat
	}
	if strings.TrimSpace(o.Notes) != "" && !strings.Contains(keep.Notes, o.Notes) {
		if keep.Notes != "" {
			keep.Notes += "\n\n"
		}
		keep.Notes += o.Notes
	}
}

// MergeEntries merges other entries into keep: combining progress, scores, dates,
// notes, lists, activity and external ids, then deletes the others.
func (s *Store) MergeEntries(userID, keepID int64, otherIDs []int64) error {
	keep, err := s.GetEntry(userID, keepID)
	if err != nil {
		return err
	}
	for _, oid := range otherIDs {
		if oid == keepID {
			continue
		}
		o, err := s.GetEntry(userID, oid)
		if err != nil {
			continue
		}
		combineEntry(keep, o)
		// fill missing metadata from the other media
		km, om := keep.Media, o.Media
		if km.ID != om.ID {
			mergeMedia(km, om)
			for _, id := range om.IDs {
				if km.ExtID(id.Provider) == "" {
					_, _ = s.DB.Exec(`UPDATE media_ids SET media_id=? WHERE provider=? AND external_id=?`, km.ID, id.Provider, id.ID)
				}
			}
			_ = s.SaveMedia(km)
		}
		_, _ = s.DB.Exec(`UPDATE activity SET entry_id=?, media_id=? WHERE entry_id=?`, keep.ID, keep.MediaID, o.ID)
		_, _ = s.DB.Exec(`INSERT OR IGNORE INTO list_items(list_id,entry_id,added_at) SELECT list_id,?,added_at FROM list_items WHERE entry_id=?`, keep.ID, o.ID)
		s.LogHistory(HistoryEvent{UserID: userID, Action: "merge", EntryID: keep.ID, MediaID: keep.MediaID, Title: keep.Media.Title, MediaType: keep.Media.Type,
			Detail: "merged duplicate “" + o.Media.Title + "” into this entry"})
		_, _ = s.DB.Exec(`DELETE FROM entries WHERE id=? AND user_id=?`, o.ID, userID)
		s.DeleteMediaIfUnused(o.MediaID)
	}
	return s.SaveEntry(keep)
}

func mergeMedia(dst, src *Media) {
	if dst.CoverURL == "" && dst.CoverLocal == "" {
		dst.CoverURL, dst.CoverLocal = src.CoverURL, src.CoverLocal
	}
	if dst.BackdropURL == "" && dst.BackdropLocal == "" {
		dst.BackdropURL, dst.BackdropLocal = src.BackdropURL, src.BackdropLocal
	}
	if dst.Description == "" {
		dst.Description = src.Description
	}
	if dst.Year == 0 {
		dst.Year = src.Year
	}
	if dst.Runtime == 0 {
		dst.Runtime = src.Runtime
	}
	if dst.TotalUnits == 0 {
		dst.TotalUnits = src.TotalUnits
	}
	if len(dst.Genres) == 0 {
		dst.Genres = src.Genres
	}
	if len(dst.Cast) == 0 {
		dst.Cast = src.Cast
	} else {
		FillActorImages(dst.Cast, src.Cast)
	}
	if dst.AvgRating == 0 {
		dst.AvgRating, dst.RatingCount = src.AvgRating, src.RatingCount
	}
	for k, v := range src.Ratings {
		if dst.Ratings == nil {
			dst.Ratings = map[string]Rating{}
		}
		if _, ok := dst.Ratings[k]; !ok {
			dst.Ratings[k] = v
		}
	}
}

func statusRank(s Status) int {
	switch s {
	case Completed:
		return 5
	case Repeating:
		return 4
	case Current:
		return 3
	case Paused:
		return 2
	case Dropped:
		return 1
	}
	return 0
}

// StatusRank exposes the ordering used when merging (higher = further along).
func StatusRank(s Status) int { return statusRank(s) }

// FormatBytes renders a size such as "12.3 MB".
func FormatBytes(n int64) string {
	f := float64(n)
	for _, u := range []string{"B", "KB", "MB", "GB"} {
		if f < 1024 {
			return fmt.Sprintf("%.1f %s", f, u)
		}
		f /= 1024
	}
	return fmt.Sprintf("%.1f TB", f)
}
