package core

import (
	"database/sql"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// Shot is a video marker, a screenshot, or both: a moment in one of an
// entry's files (At seconds into File) with a title and description, and/or a
// picture. Screenshots don't need an entry (EntryID 0): they can be added on
// the Screenshots page on their own.
type Shot struct {
	ID          int64
	UserID      int64
	EntryID     int64
	File        string  // the video's path inside the entry's folder ("" = none)
	At          float64 // seconds into the file (-1 = not a moment in a video)
	Marker      bool
	Title       string
	Description string
	Image       string // picture in the images folder ("" = a marker without a screenshot)
	CreatedAt   string
	// filled in by ListShots
	EntryTitle string
	EntryType  MediaType
}

// ShotFilter picks shots for the Screenshots page and the entry tabs.
type ShotFilter struct {
	UserID      int64
	EntryID     int64     // 0 = any; -1 = only those without an entry
	Type        MediaType // the entry's library
	Markers     bool      // only markers
	Screenshots bool      // only ones with a picture
	Query       string    // in the title, description or the entry's title
	Sort        string    // new (default), old, title, time
	Limit       int
}

// UserFolder is the user's own folder inside the data folder, by user name
// ("users/demo"): their screenshots are kept there, apart from everyone
// else's. Characters a folder name can't hold are left out; a name that had
// any, or none left, gets the user's number added so two can't share one.
func UserFolder(u *User) string {
	var b strings.Builder
	for _, r := range u.Username {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			b.WriteRune(r)
		}
	}
	name := strings.Trim(b.String(), ".")
	if name == "" || name != u.Username {
		name = strings.TrimSuffix(name+"-"+strconv.FormatInt(u.ID, 10), "-")
		if name == "" || name[0] == '-' {
			name = "user" + name
		}
	}
	return "users/" + name
}

// ShotFile is where a shot's picture is on disk: pictures saved since
// screenshots moved to the user's folder are relative to the data folder
// ("users/demo/screenshots/…"), older ones to the images folder.
func (s *Store) ShotFile(sh *Shot) (string, error) {
	if sh.Image == "" {
		return "", ErrNotFound
	}
	if strings.HasPrefix(sh.Image, "users/") {
		return SafeJoin(s.DataDir, sh.Image)
	}
	return SafeJoin(s.ImagesDir(), sh.Image)
}

// SaveShot adds or updates a marker / screenshot.
func (s *Store) SaveShot(sh *Shot) error {
	var entry any
	if sh.EntryID > 0 {
		entry = sh.EntryID
	}
	if sh.ID == 0 {
		sh.CreatedAt = time.Now().UTC().Format(time.RFC3339)
		res, err := s.DB.Exec(`INSERT INTO shots(user_id,entry_id,file,at,marker,title,description,image,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			sh.UserID, entry, sh.File, sh.At, sh.Marker, sh.Title, sh.Description, sh.Image, sh.CreatedAt)
		if err != nil {
			return err
		}
		sh.ID, _ = res.LastInsertId()
		return nil
	}
	res, err := s.DB.Exec(`UPDATE shots SET entry_id=?,file=?,at=?,marker=?,title=?,description=?,image=? WHERE id=? AND user_id=?`,
		entry, sh.File, sh.At, sh.Marker, sh.Title, sh.Description, sh.Image, sh.ID, sh.UserID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetShot returns one of the user's shots.
func (s *Store) GetShot(userID, id int64) (*Shot, error) {
	xs, err := s.listShots(`s.user_id=? AND s.id=?`, []any{userID, id}, "", 1)
	if err != nil {
		return nil, err
	}
	if len(xs) == 0 {
		return nil, ErrNotFound
	}
	return xs[0], nil
}

// DeleteShot removes one and its picture.
func (s *Store) DeleteShot(userID, id int64) error {
	if sh, err := s.GetShot(userID, id); err == nil && sh.Image != "" {
		var others int
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM shots WHERE image=? AND id<>?`, sh.Image, id).Scan(&others)
		if p, err := s.ShotFile(sh); err == nil && others == 0 {
			_ = os.Remove(p)
		}
	}
	res, err := s.DB.Exec(`DELETE FROM shots WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListShots lists shots matching f.
func (s *Store) ListShots(f ShotFilter) ([]*Shot, error) {
	where := []string{"s.user_id=?"}
	args := []any{f.UserID}
	switch {
	case f.EntryID > 0:
		where = append(where, "s.entry_id=?")
		args = append(args, f.EntryID)
	case f.EntryID < 0:
		where = append(where, "s.entry_id IS NULL")
	}
	if f.Type != "" {
		where = append(where, "m.type=?")
		args = append(args, f.Type)
	}
	if f.Markers {
		where = append(where, "s.marker=1")
	}
	if f.Screenshots {
		where = append(where, "s.image<>''")
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		l := "%" + strings.NewReplacer("%", "", "_", "").Replace(q) + "%"
		where = append(where, "(s.title LIKE ? OR s.description LIKE ? OR m.title LIKE ?)")
		args = append(args, l, l, l)
	}
	order := "s.id DESC"
	switch f.Sort {
	case "old":
		order = "s.id ASC"
	case "title":
		order = "lower(COALESCE(m.title,'')), s.file, s.at"
	case "time":
		order = "s.file, s.at, s.id"
	}
	return s.listShots(strings.Join(where, " AND "), args, order, f.Limit)
}

// ShotCounts says how many markers and screenshots an entry has.
func (s *Store) ShotCounts(userID, entryID int64) (markers, shots int) {
	_ = s.DB.QueryRow(`SELECT COALESCE(SUM(marker),0), COALESCE(SUM(image<>''),0) FROM shots WHERE user_id=? AND entry_id=?`, userID, entryID).Scan(&markers, &shots)
	return
}

func (s *Store) listShots(where string, args []any, order string, limit int) ([]*Shot, error) {
	if order == "" {
		order = "s.id DESC"
	}
	q := `SELECT s.id,s.user_id,COALESCE(s.entry_id,0),s.file,s.at,s.marker,s.title,s.description,s.image,s.created_at,COALESCE(m.title,''),COALESCE(m.type,'')
		FROM shots s LEFT JOIN entries e ON e.id=s.entry_id LEFT JOIN media m ON m.id=e.media_id WHERE` + ageOKShot + `AND ` + where + ` ORDER BY ` + order // #nosec G202 -- where and order are built from constants above
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Shot
	for rows.Next() {
		sh := &Shot{}
		var marker sql.NullBool
		if err := rows.Scan(&sh.ID, &sh.UserID, &sh.EntryID, &sh.File, &sh.At, &marker, &sh.Title, &sh.Description, &sh.Image, &sh.CreatedAt, &sh.EntryTitle, &sh.EntryType); err != nil {
			return nil, err
		}
		sh.Marker = marker.Bool
		out = append(out, sh)
	}
	return out, rows.Err()
}

// ErrNoShot is returned for a marker without a time.
var ErrNoShot = errors.New("a marker needs a time in the video")
