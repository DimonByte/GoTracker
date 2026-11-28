package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no CGO, cross-platform)
)

// Store wraps the SQLite database and data directory.
type Store struct {
	DB      *sql.DB
	DataDir string
	Path    string
}

// ImagesDir is where downloaded covers/backdrops are kept.
func (s *Store) ImagesDir() string { return filepath.Join(s.DataDir, "images") }

// BackupsDir is where database backups are kept.
func (s *Store) BackupsDir() string { return filepath.Join(s.DataDir, "backups") }

func dsn(path string) string {
	return "file:" + filepath.ToSlash(path) + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)&_txlock=immediate"
}

// Open opens (creating if needed) the database in dataDir and migrates it,
// taking an automatic backup before any schema upgrade.
func Open(dataDir string) (*Store, error) {
	for _, d := range []string{dataDir, filepath.Join(dataDir, "images"), filepath.Join(dataDir, "backups")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(dataDir, "gotracker.db")
	s := &Store{DataDir: dataDir, Path: path}
	if err := s.applyPendingRestore(); err != nil {
		log.Printf("restore: %v", err)
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: single writer; keeps WAL and pragmas consistent
	s.DB = db
	if err := db.Ping(); err != nil {
		return nil, err
	}
	if err := s.Migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	s.loadAllVaults()
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

// SchemaVersion returns the current schema version.
func (s *Store) SchemaVersion() int {
	var v int
	_ = s.DB.QueryRow(`PRAGMA user_version`).Scan(&v)
	return v
}

// LatestSchemaVersion is the newest schema this binary knows.
func LatestSchemaVersion() int { return len(migrations) }

// Migrate brings the schema to the latest version. A backup is written
// before upgrading an existing database.
func (s *Store) Migrate() error {
	cur := s.SchemaVersion()
	if cur > len(migrations) {
		return fmt.Errorf("database schema v%d is newer than this GoTracker (v%d); please update GoTracker", cur, len(migrations))
	}
	if cur == len(migrations) {
		return nil
	}
	if cur > 0 {
		p, err := s.Backup(fmt.Sprintf("pre-migrate-v%d-to-v%d", cur, len(migrations)))
		if err != nil {
			return fmt.Errorf("pre-migration backup failed: %w", err)
		}
		log.Printf("database backed up to %s before migrating", p)
	}
	for v := cur; v < len(migrations); v++ {
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", v+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		log.Printf("database migrated to schema v%d", v+1)
	}
	return nil
}

// Backup writes a consistent copy of the database into the backups folder.
func (s *Store) Backup(label string) (string, error) {
	name := fmt.Sprintf("gotracker-%s", time.Now().Format("20060102-150405"))
	if label != "" {
		name += "-" + sanitizeName(label)
	}
	p := filepath.Join(s.BackupsDir(), name+".db")
	if err := s.BackupTo(p); err != nil {
		return "", err
	}
	s.pruneBackups(30)
	return p, nil
}

// BackupTo writes a consistent copy of the database to path (VACUUM INTO).
func (s *Store) BackupTo(path string) error {
	_ = os.Remove(path)
	_, err := s.DB.Exec(`VACUUM INTO ?`, path)
	return err
}

func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	return b.String()
}

// BackupFile describes a file in the backups folder.
type BackupFile struct {
	Name string
	Size int64
	Time time.Time
}

// ListBackups returns backups newest first.
func (s *Store) ListBackups() []BackupFile {
	ents, _ := os.ReadDir(s.BackupsDir())
	var out []BackupFile
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupFile{e.Name(), fi.Size(), fi.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

func (s *Store) pruneBackups(keep int) {
	b := s.ListBackups()
	for i := keep; i < len(b); i++ {
		_ = os.Remove(filepath.Join(s.BackupsDir(), b[i].Name))
	}
}

// BackupPath resolves a backup name safely.
func (s *Store) BackupPath(name string) (string, error) {
	if name != filepath.Base(name) || !strings.HasSuffix(name, ".db") {
		return "", errors.New("invalid backup name")
	}
	p := filepath.Join(s.BackupsDir(), name)
	if _, err := os.Stat(p); err != nil {
		return "", err
	}
	return p, nil
}

func (s *Store) pendingRestorePath() string { return filepath.Join(s.DataDir, "restore-pending.db") }

// ScheduleRestore validates candidate database file and restores it in place.
// The current database is backed up first. Data is copied table by table so the
// running server keeps working without a restart.
func (s *Store) RestoreFrom(candidate string) error {
	// Validate and migrate the candidate in its own connection first.
	cdb, err := sql.Open("sqlite", dsn(candidate))
	if err != nil {
		return err
	}
	cs := &Store{DB: cdb, DataDir: s.DataDir, Path: candidate}
	var res string
	if err := cdb.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil {
		cdb.Close()
		return fmt.Errorf("not a valid SQLite database: %w", err)
	}
	if res != "ok" {
		cdb.Close()
		return fmt.Errorf("backup failed integrity check: %s", res)
	}
	var n int
	if err := cdb.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='users'`).Scan(&n); err != nil || n == 0 {
		cdb.Close()
		return errors.New("file is not a GoTracker database")
	}
	if cs.SchemaVersion() > len(migrations) {
		cdb.Close()
		return errors.New("backup was made by a newer GoTracker version")
	}
	for v := cs.SchemaVersion(); v < len(migrations); v++ {
		if _, err := cdb.Exec(migrations[v]); err != nil {
			cdb.Close()
			return fmt.Errorf("upgrading backup: %w", err)
		}
		cdb.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1))
	}
	cdb.Close()

	if _, err := s.Backup("pre-restore"); err != nil {
		return fmt.Errorf("could not back up current database: %w", err)
	}
	ctx := context.Background()
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.ExecContext(ctx, `PRAGMA foreign_keys=OFF`)
	defer conn.ExecContext(ctx, `PRAGMA foreign_keys=ON`)
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS r`, candidate); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, `DETACH DATABASE r`)
	rows, err := conn.QueryContext(ctx, `SELECT name FROM main.sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE '%_fts%'`)
	if err != nil {
		return err
	}
	var tables []string
	for rows.Next() {
		var t string
		rows.Scan(&t)
		tables = append(tables, t)
	}
	rows.Close()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	for _, t := range tables {
		cols, err := tableColumns(ctx, conn, "r", t)
		if err != nil || len(cols) == 0 {
			continue
		}
		mainCols, _ := tableColumns(ctx, conn, "main", t)
		common := intersect(mainCols, cols)
		if _, err := conn.ExecContext(ctx, `DELETE FROM main."`+t+`"`); err != nil {
			conn.ExecContext(ctx, `ROLLBACK`)
			return err
		}
		cl := `"` + strings.Join(common, `","`) + `"`
		if _, err := conn.ExecContext(ctx, `INSERT INTO main."`+t+`" (`+cl+`) SELECT `+cl+` FROM r."`+t+`"`); err != nil {
			conn.ExecContext(ctx, `ROLLBACK`)
			return fmt.Errorf("restoring %s: %w", t, err)
		}
	}
	_, err = conn.ExecContext(ctx, `COMMIT`)
	return err
}

func tableColumns(ctx context.Context, conn *sql.Conn, schema, table string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, fmt.Sprintf(`PRAGMA %s.table_info("%s")`, schema, table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var def sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &def, &pk); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, nil
}

func intersect(a, b []string) []string {
	m := map[string]bool{}
	for _, x := range b {
		m[x] = true
	}
	var out []string
	for _, x := range a {
		if m[x] {
			out = append(out, x)
		}
	}
	return out
}

// applyPendingRestore swaps in a database placed at restore-pending.db (manual recovery path).
func (s *Store) applyPendingRestore() error {
	p := s.pendingRestorePath()
	if _, err := os.Stat(p); err != nil {
		return nil
	}
	if _, err := os.Stat(s.Path); err == nil {
		bak := filepath.Join(s.BackupsDir(), fmt.Sprintf("gotracker-%s-replaced.db", time.Now().Format("20060102-150405")))
		if err := os.Rename(s.Path, bak); err != nil {
			return err
		}
		os.Remove(s.Path + "-wal")
		os.Remove(s.Path + "-shm")
	}
	return os.Rename(p, s.Path)
}

// ---------- maintenance ----------

// DBInfo summarises the database for the maintenance page.
type DBInfo struct {
	SQLiteVersion string
	Schema        int
	LatestSchema  int
	SizeBytes     int64
	WALBytes      int64
	Path          string
	Counts        map[string]int
	JournalMode   string
}

// Info returns database statistics.
func (s *Store) Info() DBInfo {
	d := DBInfo{Schema: s.SchemaVersion(), LatestSchema: len(migrations), Path: s.Path, Counts: map[string]int{}}
	s.DB.QueryRow(`SELECT sqlite_version()`).Scan(&d.SQLiteVersion)
	s.DB.QueryRow(`PRAGMA journal_mode`).Scan(&d.JournalMode)
	if fi, err := os.Stat(s.Path); err == nil {
		d.SizeBytes = fi.Size()
	}
	if fi, err := os.Stat(s.Path + "-wal"); err == nil {
		d.WALBytes = fi.Size()
	}
	for _, t := range []string{"users", "media", "entries", "activity", "lists", "sync_accounts"} {
		var n int
		s.DB.QueryRow(`SELECT count(*) FROM ` + t).Scan(&n)
		d.Counts[t] = n
	}
	return d
}

// CheckResult is the output of an integrity check / repair run.
type CheckResult struct {
	OK       bool
	Messages []string
}

// Check runs SQLite integrity and foreign key checks plus GoTracker consistency checks.
func (s *Store) Check() CheckResult {
	r := CheckResult{OK: true}
	rows, err := s.DB.Query(`PRAGMA integrity_check`)
	if err != nil {
		return CheckResult{false, []string{"integrity_check failed: " + err.Error()}}
	}
	for rows.Next() {
		var m string
		rows.Scan(&m)
		if m != "ok" {
			r.OK = false
			r.Messages = append(r.Messages, "integrity: "+m)
		}
	}
	rows.Close()
	rows, err = s.DB.Query(`PRAGMA foreign_key_check`)
	if err == nil {
		n := 0
		for rows.Next() {
			n++
		}
		rows.Close()
		if n > 0 {
			r.OK = false
			r.Messages = append(r.Messages, fmt.Sprintf("%d rows reference missing parents (foreign key violations)", n))
		}
	}
	checks := []struct{ q, msg string }{
		{`SELECT count(*) FROM entries WHERE media_id NOT IN (SELECT id FROM media)`, "entries without media"},
		{`SELECT count(*) FROM entries WHERE user_id NOT IN (SELECT id FROM users)`, "entries without user"},
		{`SELECT count(*) FROM activity WHERE entry_id IS NOT NULL AND entry_id NOT IN (SELECT id FROM entries)`, "activity rows for deleted entries"},
		{`SELECT count(*) FROM media WHERE id NOT IN (SELECT media_id FROM entries)`, "media no longer used by any entry (harmless; can be cleaned)"},
		{`SELECT count(*) FROM sessions WHERE expires_at < datetime('now')`, "expired sessions"},
		{`SELECT count(*) FROM entries WHERE status NOT IN ('planned','current','completed','paused','dropped','repeating')`, "entries with an invalid status"},
		{`SELECT count(*) FROM entries WHERE progress < 0`, "entries with negative progress"},
	}
	for _, c := range checks {
		var n int
		if err := s.DB.QueryRow(c.q).Scan(&n); err != nil {
			r.Messages = append(r.Messages, c.msg+": check failed: "+err.Error())
			continue
		}
		if n > 0 {
			if !strings.Contains(c.msg, "harmless") && !strings.Contains(c.msg, "expired") {
				r.OK = false
			}
			r.Messages = append(r.Messages, fmt.Sprintf("%d %s", n, c.msg))
		}
	}
	if s.SchemaVersion() != len(migrations) {
		r.OK = false
		r.Messages = append(r.Messages, "schema is not at the latest version")
	}
	if r.OK && len(r.Messages) == 0 {
		r.Messages = append(r.Messages, "No problems found.")
	}
	return r
}

// Repair backs up the database, then fixes everything Check can find,
// rebuilds indexes and compacts the file.
func (s *Store) Repair() CheckResult {
	r := CheckResult{OK: true}
	if p, err := s.Backup("pre-repair"); err != nil {
		r.Messages = append(r.Messages, "warning: backup failed: "+err.Error())
	} else {
		r.Messages = append(r.Messages, "Backup written: "+filepath.Base(p))
	}
	if err := s.Migrate(); err != nil {
		r.Messages = append(r.Messages, "migrate: "+err.Error())
	}
	fixes := []struct{ q, msg string }{
		{`DELETE FROM entries WHERE media_id NOT IN (SELECT id FROM media) OR user_id NOT IN (SELECT id FROM users)`, "orphan entries removed"},
		{`DELETE FROM activity WHERE (entry_id IS NOT NULL AND entry_id NOT IN (SELECT id FROM entries)) OR user_id NOT IN (SELECT id FROM users)`, "orphan activity rows removed"},
		{`DELETE FROM list_items WHERE entry_id NOT IN (SELECT id FROM entries) OR list_id NOT IN (SELECT id FROM lists)`, "orphan list items removed"},
		{`DELETE FROM media_ids WHERE media_id NOT IN (SELECT id FROM media)`, "orphan external ids removed"},
		{`DELETE FROM sessions WHERE expires_at < datetime('now') OR user_id NOT IN (SELECT id FROM users)`, "expired sessions removed"},
		{`UPDATE entries SET status='planned' WHERE status NOT IN ('planned','current','completed','paused','dropped','repeating')`, "invalid statuses reset to planned"},
		{`UPDATE entries SET progress=0 WHERE progress < 0`, "negative progress reset"},
		{`DELETE FROM media WHERE id NOT IN (SELECT media_id FROM entries)`, "unused media removed"},
	}
	for _, f := range fixes {
		res, err := s.DB.Exec(f.q)
		if err != nil {
			r.OK = false
			r.Messages = append(r.Messages, f.msg+": "+err.Error())
			continue
		}
		if n, _ := res.RowsAffected(); n > 0 {
			r.Messages = append(r.Messages, fmt.Sprintf("%d %s", n, f.msg))
		}
	}
	s.CleanImages()
	for _, q := range []string{`REINDEX`, `ANALYZE`, `PRAGMA wal_checkpoint(TRUNCATE)`, `VACUUM`, `PRAGMA optimize`} {
		if _, err := s.DB.Exec(q); err != nil {
			r.OK = false
			r.Messages = append(r.Messages, q+": "+err.Error())
		}
	}
	r.Messages = append(r.Messages, "Indexes rebuilt, statistics refreshed, database compacted.")
	after := s.Check()
	if !after.OK {
		r.OK = false
		r.Messages = append(r.Messages, "Remaining issues after repair:")
		r.Messages = append(r.Messages, after.Messages...)
		r.Messages = append(r.Messages, "If integrity errors remain, restore a backup from the list below.")
	} else {
		r.Messages = append(r.Messages, "Database is healthy.")
	}
	return r
}

// CleanImages deletes downloaded images not referenced by any media.
func (s *Store) CleanImages() int {
	used := map[string]bool{}
	rows, err := s.DB.Query(`SELECT cover_local, backdrop_local FROM media`)
	if err != nil {
		return 0
	}
	for rows.Next() {
		var a, b string
		rows.Scan(&a, &b)
		used[a], used[b] = true, true
	}
	rows.Close()
	ents, _ := os.ReadDir(s.ImagesDir())
	n := 0
	for _, e := range ents {
		if !used[e.Name()] {
			if os.Remove(filepath.Join(s.ImagesDir(), e.Name())) == nil {
				n++
			}
		}
	}
	return n
}

// ---------- global settings ----------

// GetSetting returns a global (admin) setting.
func (s *Store) GetSetting(key string) string {
	var v string
	s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	return v
}

// SetSetting stores a global setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}
