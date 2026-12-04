package core

import (
	"sort"
	"time"
)

// Wrapped is a "year in review" summary (like Spotify Wrapped).
type Wrapped struct {
	Year          int
	Type          MediaType // "" = every library
	Titles        int       // different titles with activity
	TopCreator    string
	Minutes       int
	Days          float64
	Completed     int
	Started       int
	Updates       int
	ActiveDays    int
	LongestStreak int
	BusiestMonth  string
	BusiestCount  int
	BusiestDay    string
	BusiestDayN   int
	TopType       MediaType
	TopTypeMin    int
	ByType        []TypeStat
	TopTitles     []WrappedTitle // by time spent
	TopRated      []WrappedTitle // best scores among titles finished this year
	TopGenres     []KV
	TopCreators   []KV
	FirstOfYear   *WrappedTitle
	LastOfYear    *WrappedTitle
	Persona       string
	PersonaBlurb  string
	MonthMinutes  []KV
	HasData       bool
}

// WrappedTitle is one title in a Wrapped list.
type WrappedTitle struct {
	EntryID int64
	Title   string
	Type    MediaType
	Cover   string
	Minutes int
	Units   int
	Score   *float64
	Day     string
}

// ComputeWrapped builds the year-in-review for a user, for every library or
// (with typ) just one.
func (s *Store) ComputeWrapped(userID int64, year int, typ ...MediaType) Wrapped {
	w := Wrapped{Year: year}
	t := MediaType("")
	if len(typ) > 0 {
		t = typ[0]
	}
	w.Type = t
	from, to := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local).Format("2006-01-02"), time.Date(year, 12, 31, 0, 0, 0, 0, time.Local).Format("2006-01-02")
	rows, err := s.DB.Query(`SELECT a.entry_id, a.day, a.kind, a.amount, a.minutes, coalesce(m.title,''), coalesce(m.type,''),
		coalesce(CASE WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END,''), coalesce(m.genres,'[]'), coalesce(m.creators,'[]')
		FROM activity a LEFT JOIN media m ON m.id=a.media_id WHERE a.user_id=? AND a.day BETWEEN ? AND ? AND (?='' OR m.type=?) ORDER BY a.day, a.id`, userID, from, to, t, t)
	if err != nil {
		return w
	}
	type acc struct {
		WrappedTitle
		genres, creators string
	}
	titles := map[int64]*acc{}
	months := map[string]int{}
	monthCount := map[string]int{}
	days := map[string]int{}
	typeMin := map[MediaType]*TypeStat{}
	var order []int64
	for rows.Next() {
		var eid *int64
		var day, kind, title, cover, genres, creators string
		var typ MediaType
		var amount, mins int
		if err := rows.Scan(&eid, &day, &kind, &amount, &mins, &title, &typ, &cover, &genres, &creators); err != nil {
			continue
		}
		w.Updates++
		w.Minutes += mins
		months[day[:7]] += mins
		monthCount[day[:7]]++
		days[day]++
		if typ != "" {
			ts := typeMin[typ]
			if ts == nil {
				ts = &TypeStat{Type: typ}
				typeMin[typ] = ts
			}
			ts.Minutes += mins
			ts.Units += amount
		}
		if eid == nil {
			continue
		}
		a := titles[*eid]
		if a == nil {
			a = &acc{WrappedTitle: WrappedTitle{EntryID: *eid, Title: title, Type: typ, Cover: cover, Day: day}, genres: genres, creators: creators}
			titles[*eid] = a
			order = append(order, *eid)
		}
		a.Minutes += mins
		a.Units += amount
		if kind == "status" || kind == "import" {
			if typeMin[typ] != nil {
				typeMin[typ].Completed++
			}
		}
	}
	_ = rows.Close()
	w.HasData = w.Updates > 0
	if !w.HasData {
		return w
	}
	w.Days = float64(w.Minutes) / 1440
	w.ActiveDays = len(days)
	for m, n := range monthCount {
		if n > w.BusiestCount {
			w.BusiestMonth, w.BusiestCount = m, n
		}
	}
	if t, err := time.Parse("2006-01", w.BusiestMonth); err == nil {
		w.BusiestMonth = t.Format("January")
	}
	for d, n := range days {
		if n > w.BusiestDayN {
			w.BusiestDay, w.BusiestDayN = d, n
		}
	}
	// streak within the year
	var keys []string
	for d := range days {
		keys = append(keys, d)
	}
	sort.Strings(keys)
	cur := 0
	var prev time.Time
	for _, d := range keys {
		t, _ := time.Parse("2006-01-02", d)
		if !prev.IsZero() && t.Sub(prev) == 24*time.Hour {
			cur++
		} else {
			cur = 1
		}
		if cur > w.LongestStreak {
			w.LongestStreak = cur
		}
		prev = t
	}
	for i := 1; i <= 12; i++ {
		k := time.Date(year, time.Month(i), 1, 0, 0, 0, 0, time.Local).Format("2006-01")
		w.MonthMinutes = append(w.MonthMinutes, KV{k, months[k]})
	}
	for _, ts := range typeMin {
		w.ByType = append(w.ByType, *ts)
		if ts.Minutes > w.TopTypeMin || w.TopType == "" {
			w.TopType, w.TopTypeMin = ts.Type, ts.Minutes
		}
	}
	sort.Slice(w.ByType, func(i, j int) bool { return w.ByType[i].Minutes > w.ByType[j].Minutes })
	var list []*acc
	genres, creators := map[string]int{}, map[string]int{}
	for _, id := range order {
		a := titles[id]
		list = append(list, a)
		var g []string
		unjs(a.genres, &g)
		for _, x := range g {
			genres[x]++
		}
		var c []Person
		unjs(a.creators, &c)
		for _, x := range c {
			creators[x.Name]++
		}
	}
	w.TopGenres = topN(genres, 5)
	w.TopCreators = topN(creators, 5)
	w.Titles = len(list)
	if len(w.TopCreators) > 0 {
		w.TopCreator = w.TopCreators[0].Key
	}
	if len(list) > 0 {
		f := list[0].WrappedTitle
		l := list[len(list)-1].WrappedTitle
		w.FirstOfYear, w.LastOfYear = &f, &l
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Minutes != list[j].Minutes {
			return list[i].Minutes > list[j].Minutes
		}
		return list[i].Units > list[j].Units
	})
	for i, a := range list {
		if i >= 5 {
			break
		}
		w.TopTitles = append(w.TopTitles, a.WrappedTitle)
	}
	// finished this year, best rated
	erows, err := s.DB.Query(`SELECT e.id, m.title, m.type, CASE WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END, e.score, e.end_date
		FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND e.status='completed' AND e.end_date BETWEEN ? AND ? AND (?='' OR m.type=?)
		ORDER BY e.score IS NULL, e.score DESC LIMIT 5`, userID, from, to, t, t)
	if err == nil {
		for erows.Next() {
			var t WrappedTitle
			var sc *float64
			if err := erows.Scan(&t.EntryID, &t.Title, &t.Type, &t.Cover, &sc, &t.Day); err != nil {
				continue
			}
			t.Score = sc
			w.TopRated = append(w.TopRated, t)
		}
		_ = erows.Close()
	}
	_ = s.DB.QueryRow(`SELECT count(*) FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND e.status='completed' AND e.end_date BETWEEN ? AND ? AND (?='' OR m.type=?)`, userID, from, to, t, t).Scan(&w.Completed)
	_ = s.DB.QueryRow(`SELECT count(*) FROM entries e JOIN media m ON m.id=e.media_id WHERE e.user_id=? AND e.start_date BETWEEN ? AND ? AND (?='' OR m.type=?)`, userID, from, to, t, t).Scan(&w.Started)
	w.Persona, w.PersonaBlurb = persona(w)
	return w
}

func persona(w Wrapped) (string, string) {
	switch {
	case w.LongestStreak >= 30:
		return "The Unstoppable", "A " + itoa(w.LongestStreak) + "-day streak. You simply do not skip a day."
	case w.TopType == Anime && w.Minutes > 300*60:
		return "Seasonal Sensei", "More anime than most people watch in a lifetime."
	case w.TopType == Book || w.TopType == Manga || w.TopType == Comic:
		return "The Bookworm", "Pages over pixels — you read your way through the year."
	case w.TopType == Game || w.TopType == VN:
		return "Main Character", "Controller in hand, story in progress."
	case w.TopType == Movie:
		return "Cinephile", "Lights down, phone away, credits included."
	case w.TopType == TV:
		return "Binge Architect", "One more episode. And then one more."
	case w.TopType == Music || w.TopType == Podcast:
		return "Always Listening", "Your year had a soundtrack."
	case w.Completed >= 50:
		return "The Completionist", "If you start it, you finish it."
	}
	return "The Explorer", "A little bit of everything — your library has range."
}
