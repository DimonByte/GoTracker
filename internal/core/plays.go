package core

import (
	"database/sql"
	"strings"
	"time"
)

// Plays: every time you watched, read, played or listened to something (or
// one episode / chapter of it), with when. Rewatch cycles: each time through
// again after finishing, with its own dates and score. Season ratings and
// comments live here too.

// Play is one logged play.
type Play struct {
	ID       int64
	EntryID  int64
	PlayedAt string // RFC 3339, local time
	Unit     int    // episode / chapter (absolute), 0 for the whole title
	Cycle    int    // 1 the first time through, 2 the first rewatch…
	Source   string // "", "manual", "plex", "jellyfin"…
	// joined for history pages
	Title string
	Type  MediaType
	Cover string
}

// Day is the play's date (YYYY-MM-DD).
func (p Play) Day() string {
	if len(p.PlayedAt) >= 10 {
		return p.PlayedAt[:10]
	}
	return p.PlayedAt
}

// Time is the play's time of day (HH:MM), "" when only the date is known.
func (p Play) Time() string {
	if t, err := time.Parse(time.RFC3339, p.PlayedAt); err == nil {
		return t.Local().Format("15:04")
	}
	return ""
}

// maxAutoPlays caps the plays logged by one jump in progress (a whole
// season marked at once logs each episode, up to this many).
const maxAutoPlays = 200

// cycleOf: which time through the entry is on.
func cycleOf(e *Entry) int {
	c := e.Repeats + 1
	if e.Status == Repeating {
		c++
	}
	return c
}

// logPlays records the plays one change implies: each episode / chapter the
// progress moved over, or the whole title when it was finished without a
// counter.
func (s *Store) logPlays(old, e *Entry, source string) {
	if e.ID == 0 || e.Media == nil {
		return
	}
	at := time.Now().Format(time.RFC3339)
	oldProg := 0
	var oldStatus Status
	if old != nil {
		oldProg, oldStatus = old.Progress, old.Status
	}
	cycle := cycleOf(e)
	if e.Status == Completed && oldStatus == Repeating { // that rewatch just finished
		cycle = e.Repeats + 1
	}
	unitless := e.Media.TotalUnits <= 1 && e.Media.Type.Info().Unit == ""
	switch {
	case !unitless && e.Progress > oldProg:
		from := max(oldProg+1, e.Progress-maxAutoPlays+1)
		for u := from; u <= e.Progress; u++ {
			_, _ = s.DB.Exec(`INSERT INTO plays(user_id,entry_id,played_at,unit,cycle,source) VALUES(?,?,?,?,?,?)`, e.UserID, e.ID, at, u, cycle, source)
		}
	case e.Status == Completed && oldStatus != Completed && (unitless || e.Progress == oldProg):
		_, _ = s.DB.Exec(`INSERT INTO plays(user_id,entry_id,played_at,unit,cycle,source) VALUES(?,?,?,0,?,?)`, e.UserID, e.ID, at, cycle, source)
	}
}

// AddPlay logs a play by hand (at: YYYY-MM-DD or a full time).
func (s *Store) AddPlay(userID, entryID int64, at string, unit, cycle int) error {
	if len(at) == 10 {
		if t, err := time.ParseInLocation("2006-01-02T15:04", at+"T12:00", time.Local); err == nil {
			at = t.Format(time.RFC3339)
		}
	} else if t, err := time.ParseInLocation("2006-01-02T15:04", at, time.Local); err == nil {
		at = t.Format(time.RFC3339)
	}
	if at == "" {
		at = time.Now().Format(time.RFC3339)
	}
	if cycle < 1 {
		cycle = 1
	}
	_, err := s.DB.Exec(`INSERT INTO plays(user_id,entry_id,played_at,unit,cycle,source) SELECT ?,id,?,?,?,'manual' FROM entries WHERE id=? AND user_id=?`, userID, at, unit, cycle, entryID, userID)
	if err == nil {
		s.AddActivity(Activity{UserID: userID, EntryID: entryID, Day: at[:10], Kind: "play", Amount: 1, Detail: "logged by hand"})
	}
	return err
}

// DeletePlay removes one play.
func (s *Store) DeletePlay(userID, playID int64) {
	_, _ = s.DB.Exec(`DELETE FROM plays WHERE id=? AND user_id=?`, playID, userID)
}

// PlayFilter picks plays for a history page.
type PlayFilter struct {
	UserID  int64
	EntryID int64   // one title
	Entries []int64 // or several (a list)
	Unit    [2]int  // episodes from–to (a season), {0,0} for all
	Limit   int
}

// Plays lists plays, newest first.
func (s *Store) Plays(f PlayFilter) []Play {
	q := `SELECT p.id,p.entry_id,p.played_at,p.unit,p.cycle,p.source,m.title,m.type,
		CASE WHEN e.custom_cover<>'' THEN '/img/'||e.custom_cover WHEN m.cover_local<>'' THEN '/img/'||m.cover_local ELSE m.cover_url END
		FROM plays p JOIN entries e ON e.id=p.entry_id JOIN media m ON m.id=e.media_id AND` + AgeOK + ` WHERE p.user_id=?`
	args := []any{f.UserID}
	if f.EntryID > 0 {
		q += ` AND p.entry_id=?`
		args = append(args, f.EntryID)
	}
	if len(f.Entries) > 0 {
		q += ` AND p.entry_id IN (` + strings.TrimSuffix(strings.Repeat("?,", len(f.Entries)), ",") + `)` // #nosec G202 -- only "?" placeholders are added
		for _, id := range f.Entries {
			args = append(args, id)
		}
	}
	if f.Unit[1] > 0 {
		q += ` AND p.unit BETWEEN ? AND ?`
		args = append(args, f.Unit[0], f.Unit[1])
	}
	q += ` ORDER BY p.played_at DESC, p.id DESC`
	if f.Limit <= 0 {
		f.Limit = 500
	}
	q += ` LIMIT ?`
	args = append(args, f.Limit)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Play
	for rows.Next() {
		var p Play
		if rows.Scan(&p.ID, &p.EntryID, &p.PlayedAt, &p.Unit, &p.Cycle, &p.Source, &p.Title, &p.Type, &p.Cover) == nil {
			out = append(out, p)
		}
	}
	return out
}

// PlayCount: how many plays a title has.
func (s *Store) PlayCount(userID, entryID int64) int {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM plays WHERE user_id=? AND entry_id=?`, userID, entryID).Scan(&n)
	return n
}

// ---------- rewatch cycles ----------

// Rewatch is one time through a title again.
type Rewatch struct {
	ID       int64
	Cycle    int // 2 = the first rewatch
	Started  string
	Finished string
	Score    *float64
	Note     string
}

// trackRewatch starts a cycle when an entry goes to Repeating and closes it
// when it's finished again.
func (s *Store) trackRewatch(old, e *Entry) {
	if old == nil || e.ID == 0 {
		return
	}
	today := Today()
	switch {
	case e.Status == Repeating && old.Status != Repeating:
		var open int
		_ = s.DB.QueryRow(`SELECT count(*) FROM rewatches WHERE entry_id=? AND finished=''`, e.ID).Scan(&open)
		if open == 0 {
			_, _ = s.DB.Exec(`INSERT INTO rewatches(user_id,entry_id,cycle,started) VALUES(?,?,?,?)`, e.UserID, e.ID, e.Repeats+2, today)
		}
	case old.Status == Repeating && e.Status != Repeating:
		var sc any
		if e.Score != nil {
			sc = *e.Score
		}
		fin := today
		if e.Status != Completed {
			fin = "" // stopped: closed without a finish date
		}
		_, _ = s.DB.Exec(`UPDATE rewatches SET finished=CASE WHEN ?='' THEN 'stopped' ELSE ? END, score=? WHERE entry_id=? AND finished=''`, fin, fin, sc, e.ID)
	}
}

// Rewatches lists an entry's rewatch cycles, oldest first.
func (s *Store) Rewatches(userID, entryID int64) []Rewatch {
	rows, err := s.DB.Query(`SELECT id,cycle,started,finished,score,note FROM rewatches WHERE user_id=? AND entry_id=? ORDER BY cycle, id`, userID, entryID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Rewatch
	for rows.Next() {
		var r Rewatch
		var sc sql.NullFloat64
		if rows.Scan(&r.ID, &r.Cycle, &r.Started, &r.Finished, &sc, &r.Note) == nil {
			if sc.Valid {
				v := sc.Float64
				r.Score = &v
			}
			out = append(out, r)
		}
	}
	return out
}

// SaveRewatch adds or changes a rewatch cycle by hand (id 0 adds one).
func (s *Store) SaveRewatch(userID, entryID int64, r Rewatch) error {
	var sc any
	if r.Score != nil {
		sc = *r.Score
	}
	if r.ID == 0 {
		if r.Cycle < 2 {
			_ = s.DB.QueryRow(`SELECT coalesce(max(cycle),1)+1 FROM rewatches WHERE entry_id=?`, entryID).Scan(&r.Cycle)
		}
		_, err := s.DB.Exec(`INSERT INTO rewatches(user_id,entry_id,cycle,started,finished,score,note) SELECT ?,id,?,?,?,?,? FROM entries WHERE id=? AND user_id=?`,
			userID, r.Cycle, r.Started, r.Finished, sc, r.Note, entryID, userID)
		return err
	}
	_, err := s.DB.Exec(`UPDATE rewatches SET started=?,finished=?,score=?,note=? WHERE id=? AND user_id=? AND entry_id=?`, r.Started, r.Finished, sc, r.Note, r.ID, userID, entryID)
	return err
}

// DeleteRewatch removes a rewatch cycle.
func (s *Store) DeleteRewatch(userID, id int64) {
	_, _ = s.DB.Exec(`DELETE FROM rewatches WHERE id=? AND user_id=?`, id, userID)
}

// ---------- season ratings ----------

// SeasonScores: an entry's season scores (season → 0–100).
func (s *Store) SeasonScores(entryID int64) map[int]float64 {
	out := map[int]float64{}
	rows, err := s.DB.Query(`SELECT season, score FROM season_ratings WHERE entry_id=? AND score IS NOT NULL`, entryID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var n int
		var v float64
		if rows.Scan(&n, &v) == nil {
			out[n] = v
		}
	}
	return out
}

// SetSeasonScore sets (score ≥ 0) or clears (score < 0) a season's score.
func (s *Store) SetSeasonScore(userID, entryID int64, season int, score float64) error {
	if score < 0 {
		_, err := s.DB.Exec(`DELETE FROM season_ratings WHERE entry_id=? AND season=? AND user_id=?`, entryID, season, userID)
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO season_ratings(user_id,entry_id,season,score,rated_at) SELECT ?,id,?,?,? FROM entries WHERE id=? AND user_id=?
		ON CONFLICT(entry_id,season) DO UPDATE SET score=excluded.score, rated_at=excluded.rated_at`, userID, season, min(100, score), Now(), entryID, userID)
	return err
}

// ---------- comments ----------

// Comment is a comment on a title, a season or an episode, seen by everyone
// on this GoTracker who has the title.
type Comment struct {
	ID        int64
	UserID    int64 // 0: the account was deleted and its comments kept
	MediaID   int64
	ParentID  int64 // the comment it answers (0 = none)
	User      string
	Season    int // -1: the whole title
	Episode   int // -1: the whole season / title
	Body      string
	Spoiler   bool
	CreatedAt string
}

const commentCols = `SELECT c.id,coalesce(c.user_id,0),c.media_id,coalesce(c.parent_id,0),coalesce(u.username,'Deleted user'),c.season,c.episode,c.body,c.spoiler,c.created_at
	FROM comments c LEFT JOIN users u ON u.id=c.user_id `

func (s *Store) listComments(where string, args ...any) []Comment {
	rows, err := s.DB.Query(commentCols+where, args...) // #nosec G202 -- where is fixed text
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Comment
	for rows.Next() {
		var c Comment
		if rows.Scan(&c.ID, &c.UserID, &c.MediaID, &c.ParentID, &c.User, &c.Season, &c.Episode, &c.Body, &c.Spoiler, &c.CreatedAt) == nil {
			out = append(out, c)
		}
	}
	return out
}

// Comments lists the comments on a title (all of them, oldest first).
func (s *Store) Comments(mediaID int64) []Comment {
	return s.listComments(`WHERE c.media_id=? ORDER BY c.id LIMIT 5000`, mediaID)
}

// LibraryComments lists everyone's comments on the titles a user has.
func (s *Store) LibraryComments(userID int64) []Comment {
	return s.listComments(`WHERE c.media_id IN (SELECT e.media_id FROM entries e JOIN media m ON m.id=e.media_id AND`+AgeOK+`WHERE e.user_id=?) ORDER BY c.id`, userID)
}

// GetComment returns one comment.
func (s *Store) GetComment(id int64) (*Comment, error) {
	if xs := s.listComments(`WHERE c.id=?`, id); len(xs) == 1 {
		return &xs[0], nil
	}
	return nil, ErrNotFound
}

// AddComment adds a comment.
func (s *Store) AddComment(userID, mediaID int64, season, episode int, body string, spoiler bool) error {
	return s.AddReply(userID, mediaID, 0, season, episode, body, spoiler)
}

// AddReply adds an answer to a comment (parent 0 = a comment of its own).
func (s *Store) AddReply(userID, mediaID, parent int64, season, episode int, body string, spoiler bool) error {
	var p any
	if parent > 0 {
		p = parent
	}
	_, err := s.DB.Exec(`INSERT INTO comments(user_id,media_id,parent_id,season,episode,body,spoiler,created_at) VALUES(?,?,?,?,?,?,?,?)`, userID, mediaID, p, season, episode, body, spoiler, Now())
	return err
}

// DeleteComment removes a comment and the answers to it: your own, or any when admin.
func (s *Store) DeleteComment(userID, id int64, admin bool) {
	if admin {
		_, _ = s.DB.Exec(`DELETE FROM comments WHERE id=?`, id)
		return
	}
	_, _ = s.DB.Exec(`DELETE FROM comments WHERE id=? AND user_id=?`, id, userID)
}
