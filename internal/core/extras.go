package core

import (
	"database/sql"
	"strings"
)

// 2.2.0 additions: where you stopped on each device, smart lists, goals,
// followed studios / people (the release radar) and intro / credits times.

// ---------- where you stopped, for every device ----------

// PlayPos is where playback of one file stopped, and on which device.
type PlayPos struct {
	EntryID   int64   `json:"entry"`
	File      string  `json:"file"`
	FileIndex int     `json:"f"`
	Episode   int     `json:"ep"`
	Pos       float64 `json:"pos"`
	Dur       float64 `json:"dur"`
	Device    string  `json:"device"`
	DeviceID  string  `json:"device_id"`
	Updated   string  `json:"updated"`
	// joined for the home page
	Title string `json:"title,omitempty"`
}

// SavePlayPos remembers where playback stopped (one row per file).
func (s *Store) SavePlayPos(userID int64, p PlayPos) error {
	_, err := s.DB.Exec(`INSERT INTO play_positions(user_id, entry_id, file, file_index, episode, pos, dur, device, device_id, updated)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(user_id, entry_id, file) DO UPDATE SET file_index=excluded.file_index, episode=excluded.episode, pos=excluded.pos,
		dur=excluded.dur, device=excluded.device, device_id=excluded.device_id, updated=excluded.updated`,
		userID, p.EntryID, p.File, p.FileIndex, p.Episode, p.Pos, p.Dur, p.Device, p.DeviceID, Now())
	return err
}

// PlayPosFor is where one file of an entry stopped ("" when never played).
func (s *Store) PlayPosFor(userID, entryID int64, file string) (PlayPos, bool) {
	var p PlayPos
	err := s.DB.QueryRow(`SELECT entry_id, file, file_index, episode, pos, dur, device, device_id, updated FROM play_positions
		WHERE user_id=? AND entry_id=? AND file=?`, userID, entryID, file).
		Scan(&p.EntryID, &p.File, &p.FileIndex, &p.Episode, &p.Pos, &p.Dur, &p.Device, &p.DeviceID, &p.Updated)
	return p, err == nil
}

// PlayPositions is where every file of an entry stopped.
func (s *Store) PlayPositions(userID, entryID int64) []PlayPos {
	rows, err := s.DB.Query(`SELECT file, episode, pos, dur FROM play_positions WHERE user_id=? AND entry_id=?`, userID, entryID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []PlayPos
	for rows.Next() {
		p := PlayPos{EntryID: entryID}
		if rows.Scan(&p.File, &p.Episode, &p.Pos, &p.Dur) == nil {
			out = append(out, p)
		}
	}
	return out
}

// LatestPlayPos is the file of an entry played last (on any device).
func (s *Store) LatestPlayPos(userID, entryID int64) (PlayPos, bool) {
	var p PlayPos
	err := s.DB.QueryRow(`SELECT entry_id, file, file_index, episode, pos, dur, device, device_id, updated FROM play_positions
		WHERE user_id=? AND entry_id=? ORDER BY updated DESC LIMIT 1`, userID, entryID).
		Scan(&p.EntryID, &p.File, &p.FileIndex, &p.Episode, &p.Pos, &p.Dur, &p.Device, &p.DeviceID, &p.Updated)
	return p, err == nil
}

// LastPlayed is when each of your entries was last played (UTC): in one of
// GoTracker's players, or a play recorded any other way.
func (s *Store) LastPlayed(userID int64) map[int64]string {
	out := map[int64]string{}
	rows, err := s.DB.Query(`SELECT entry_id, max(at) FROM (
		SELECT entry_id, substr(replace(updated,' ','T'),1,19) AS at FROM play_positions WHERE user_id=?1
		UNION ALL SELECT entry_id, substr(replace(played_at,' ','T'),1,19) FROM plays WHERE user_id=?1) GROUP BY entry_id`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var at string
		if rows.Scan(&id, &at) == nil {
			out[id] = at
		}
	}
	return out
}

// ---------- smart lists ----------

// SmartList is a saved library search that updates itself.
type SmartList struct {
	ID      int64
	Name    string
	URL     string // a library address with its filters, e.g. /library/anime?status=planned&len_max=13
	Pinned  bool   // shown on the home page
	Created string
}

// SmartLists lists a user's smart lists, oldest first.
func (s *Store) SmartLists(userID int64) []SmartList {
	rows, err := s.DB.Query(`SELECT id, name, url, pinned, created FROM smart_lists WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []SmartList
	for rows.Next() {
		var l SmartList
		var pin int
		if rows.Scan(&l.ID, &l.Name, &l.URL, &pin, &l.Created) == nil {
			l.Pinned = pin == 1
			out = append(out, l)
		}
	}
	return out
}

// SaveSmartList adds a smart list (ID 0) or renames / re-pins one.
func (s *Store) SaveSmartList(userID int64, l SmartList) (int64, error) {
	pin := 0
	if l.Pinned {
		pin = 1
	}
	if l.ID == 0 {
		res, err := s.DB.Exec(`INSERT INTO smart_lists(user_id, name, url, pinned, created) VALUES(?,?,?,?,?)`, userID, l.Name, l.URL, pin, Now())
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	_, err := s.DB.Exec(`UPDATE smart_lists SET name=?, url=?, pinned=? WHERE id=? AND user_id=?`, l.Name, l.URL, pin, l.ID, userID)
	return l.ID, err
}

// DeleteSmartList removes one of a user's smart lists.
func (s *Store) DeleteSmartList(userID, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM smart_lists WHERE id=? AND user_id=?`, id, userID)
	return err
}

// ---------- goals ----------

// Goal kinds.
const (
	GoalFinish   = "finish"   // finish N titles (of a type) this year
	GoalUnits    = "units"    // watch / read N episodes or chapters this year
	GoalBacklog  = "backlog"  // finish N titles that were already planned when the goal was made
	GoalPlanDown = "plandown" // bring the planned list down to N titles
)

// Goal is a target such as "52 books this year".
type Goal struct {
	ID      int64
	Kind    string
	Type    MediaType // "" = every library
	Target  int
	Year    int // 0 = no year (backlog goals)
	Title   string
	Created string
	// worked out when shown
	Done    int
	Percent int
	Note    string
}

// Goals lists a user's goals, newest first.
func (s *Store) Goals(userID int64) []Goal {
	rows, err := s.DB.Query(`SELECT id, kind, type, target, year, title, created FROM goals WHERE user_id=? ORDER BY id DESC`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Goal
	for rows.Next() {
		var g Goal
		if rows.Scan(&g.ID, &g.Kind, &g.Type, &g.Target, &g.Year, &g.Title, &g.Created) == nil {
			out = append(out, g)
		}
	}
	return out
}

// SaveGoal adds a goal.
func (s *Store) SaveGoal(userID int64, g Goal) error {
	_, err := s.DB.Exec(`INSERT INTO goals(user_id, kind, type, target, year, title, created) VALUES(?,?,?,?,?,?,?)`,
		userID, g.Kind, g.Type, g.Target, g.Year, g.Title, Now())
	return err
}

// DeleteGoal removes one of a user's goals.
func (s *Store) DeleteGoal(userID, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM goals WHERE id=? AND user_id=?`, id, userID)
	return err
}

// GoalProgress works out how far a goal is.
func (s *Store) GoalProgress(userID int64, g *Goal) {
	// one fixed query per goal: a blank type matches every library
	args := []any{userID, g.Type, g.Type}
	year := ""
	if g.Year > 0 {
		year = itoa(g.Year)
	}
	var n int
	switch g.Kind {
	case GoalFinish:
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? AND (?='' OR m.type=?) AND e.status='completed' AND substr(e.end_date,1,4)=?`, append(args, year)...).Scan(&n)
	case GoalUnits:
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM plays p JOIN entries e ON e.id=p.entry_id JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? AND (?='' OR m.type=?) AND p.unit>0 AND substr(p.played_at,1,4)=?`, append(args, year)...).Scan(&n)
	case GoalBacklog:
		// finished since the goal was made, and already in the library before it
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? AND (?='' OR m.type=?) AND e.status='completed' AND e.created_at<? AND e.end_date>=?`, append(args, g.Created, g.Created[:min(10, len(g.Created))])...).Scan(&n)
	case GoalPlanDown:
		var planned int
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+` WHERE e.user_id=? AND (?='' OR m.type=?) AND e.status='planned'`, args...).Scan(&planned)
		g.Done = planned
		g.Note = itoa(planned) + " planned now"
		if planned <= g.Target {
			g.Percent = 100
		} else {
			// progress from where the planned list could be (twice the target) down to the target
			g.Percent = max(0, min(99, 100-(planned-g.Target)*100/max(1, g.Target)))
		}
		return
	}
	g.Done = n
	if g.Target > 0 {
		g.Percent = min(100, n*100/g.Target)
	}
}

// ---------- release radar: followed studios and people ----------

// Follow is a studio, author, director or other person you follow.
type Follow struct {
	ID      int64
	Kind    string // studio, person
	Name    string
	Created string
	Checked string
	New     int // hits not seen yet
}

// FollowHit is a title found for a follow.
type FollowHit struct {
	ID       int64
	FollowID int64
	Who      string
	Provider string
	ExtID    string
	Title    string
	Type     MediaType
	Cover    string
	Release  string
	URL      string
	Found    string
	Seen     bool
	InLib    int64 // entry id when it's already in your library
}

// Follows lists what a user follows, with how many new titles each has.
func (s *Store) Follows(userID int64) []Follow {
	rows, err := s.DB.Query(`SELECT f.id, f.kind, f.name, f.created, f.checked,
		(SELECT COUNT(*) FROM follow_hits h WHERE h.follow_id=f.id AND h.seen=0) FROM follows f WHERE f.user_id=? ORDER BY f.name COLLATE NOCASE`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Follow
	for rows.Next() {
		var f Follow
		if rows.Scan(&f.ID, &f.Kind, &f.Name, &f.Created, &f.Checked, &f.New) == nil {
			out = append(out, f)
		}
	}
	return out
}

// AllFollows lists every user's follows (for the background check).
func (s *Store) AllFollows() map[int64][]Follow {
	rows, err := s.DB.Query(`SELECT user_id, id, kind, name, created, checked FROM follows`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[int64][]Follow{}
	for rows.Next() {
		var uid int64
		var f Follow
		if rows.Scan(&uid, &f.ID, &f.Kind, &f.Name, &f.Created, &f.Checked) == nil {
			out[uid] = append(out[uid], f)
		}
	}
	return out
}

// IsFollowing reports whether a user follows this studio / person.
func (s *Store) IsFollowing(userID int64, kind, name string) bool {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM follows WHERE user_id=? AND kind=? AND name=? COLLATE NOCASE`, userID, kind, strings.TrimSpace(name)).Scan(&n)
	return n > 0
}

// SetFollow follows or unfollows a studio / person.
func (s *Store) SetFollow(userID int64, kind, name string, on bool) error {
	name = strings.TrimSpace(name)
	if on {
		_, err := s.DB.Exec(`INSERT OR IGNORE INTO follows(user_id, kind, name, created) VALUES(?,?,?,?)`, userID, kind, name, Now())
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM follows WHERE user_id=? AND kind=? AND name=? COLLATE NOCASE`, userID, kind, name)
	return err
}

// FollowChecked notes when a follow was last looked up.
func (s *Store) FollowChecked(id int64) {
	_, _ = s.DB.Exec(`UPDATE follows SET checked=? WHERE id=?`, Now(), id)
}

// AddFollowHit keeps a title found for a follow; false when it was known already.
func (s *Store) AddFollowHit(h FollowHit) bool {
	res, err := s.DB.Exec(`INSERT OR IGNORE INTO follow_hits(follow_id, provider, ext_id, title, type, cover, release, url, found, seen)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, h.FollowID, h.Provider, h.ExtID, h.Title, h.Type, h.Cover, h.Release, h.URL, Now(), boolInt(h.Seen))
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// FollowHits lists what was found for a user's follows, newest release first.
func (s *Store) FollowHits(userID int64, limit int) []FollowHit {
	rows, err := s.DB.Query(`SELECT h.id, h.follow_id, f.name, h.provider, h.ext_id, h.title, h.type, h.cover, h.release, h.url, h.found, h.seen
		FROM follow_hits h JOIN follows f ON f.id=h.follow_id WHERE f.user_id=? ORDER BY h.release DESC, h.id DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []FollowHit
	for rows.Next() {
		var h FollowHit
		var seen int
		if rows.Scan(&h.ID, &h.FollowID, &h.Who, &h.Provider, &h.ExtID, &h.Title, &h.Type, &h.Cover, &h.Release, &h.URL, &h.Found, &seen) == nil {
			h.Seen = seen == 1
			out = append(out, h)
		}
	}
	return out
}

// MarkFollowHitsSeen marks every hit of a user's follows as seen.
func (s *Store) MarkFollowHitsSeen(userID int64) {
	_, _ = s.DB.Exec(`UPDATE follow_hits SET seen=1 WHERE seen=0 AND follow_id IN (SELECT id FROM follows WHERE user_id=?)`, userID)
}

// ---------- intro and credits times ----------

// IntroMark is where a file's opening and closing credits are (-1 = not found).
type IntroMark struct {
	Path       string  `json:"-"`
	Size       int64   `json:"-"`
	IntroStart float64 `json:"intro_start"`
	IntroEnd   float64 `json:"intro_end"`
	Credits    float64 `json:"credits"`
	Analysed   string  `json:"analysed"`
}

// IntroMarkFor is the saved result for a file (false when not analysed, or the file changed).
func (s *Store) IntroMarkFor(path string, size int64) (IntroMark, bool) {
	var m IntroMark
	err := s.DB.QueryRow(`SELECT path, size, intro_start, intro_end, credits, analysed FROM intro_marks WHERE path=?`, path).
		Scan(&m.Path, &m.Size, &m.IntroStart, &m.IntroEnd, &m.Credits, &m.Analysed)
	if err == sql.ErrNoRows || err != nil || (size > 0 && m.Size != size) {
		return IntroMark{}, false
	}
	return m, true
}

// ManualIntro starts the Analysed value of times someone typed in: they are
// kept, and not looked for again.
const ManualIntro = "manual "

// Manual says whether these times were typed in rather than found.
func (m IntroMark) Manual() bool { return strings.HasPrefix(m.Analysed, ManualIntro) }

// SaveIntroMark keeps a file's intro / credits times.
func (s *Store) SaveIntroMark(m IntroMark) error {
	at := Now()
	if m.Manual() {
		at = ManualIntro + at
	}
	_, err := s.DB.Exec(`INSERT INTO intro_marks(path, size, intro_start, intro_end, credits, analysed) VALUES(?,?,?,?,?,?)
		ON CONFLICT(path) DO UPDATE SET size=excluded.size, intro_start=excluded.intro_start, intro_end=excluded.intro_end,
		credits=excluded.credits, analysed=excluded.analysed`, m.Path, m.Size, m.IntroStart, m.IntroEnd, m.Credits, at)
	return err
}

// NewFollowHits counts what was found for a user's follows and not seen yet.
func (s *Store) NewFollowHits(userID int64) int {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM follow_hits h JOIN follows f ON f.id=h.follow_id WHERE f.user_id=? AND h.seen=0`, userID).Scan(&n)
	return n
}
