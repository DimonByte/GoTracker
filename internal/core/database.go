package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no CGO, cross-platform)
)

// Store wraps the SQLite database and data directory.
type Store struct {
	DB      *sql.DB
	DataDir string
	Path    string
	enc     *dbCrypt // set when the whole database is encrypted (see db_encryption.go)
	// OnUpdate runs after UpdateEntry saved a change (pushing it to linked
	// services). Imports and sync pulls save directly and don't trigger it.
	OnUpdate func(old, e *Entry)
	// OnNew runs after SaveEntry added a new entry (automatic tags).
	OnNew func(e *Entry)
	// folders set by an admin for the pictures and the cache ("" = in the data folder)
	imagesAt, cacheAt atomic.Pointer[string]
}

// ImagesDir is where downloaded covers/backdrops (the metadata pictures) are kept:
// "images" in the data folder unless an admin chose another folder.
func (s *Store) ImagesDir() string {
	if p := s.imagesAt.Load(); p != nil && *p != "" {
		return *p
	}
	return filepath.Join(s.DataDir, "images")
}

// CacheDir is where cached pictures, video frames and other things that can be
// made again are kept: "cache" in the data folder unless an admin chose another.
func (s *Store) CacheDir() string {
	if p := s.cacheAt.Load(); p != nil && *p != "" {
		return *p
	}
	return filepath.Join(s.DataDir, "cache")
}

// SetFolders records the pictures and cache folders ("" = the default) and
// uses them from now on. The files must already be there (see MoveFolder).
func (s *Store) SetFolders(images, cache string) error {
	if err := s.SetSetting("images_dir", images); err != nil {
		return err
	}
	if err := s.SetSetting("cache_dir", cache); err != nil {
		return err
	}
	s.loadFolders()
	return nil
}

// loadFolders reads the pictures and cache folders from the settings.
func (s *Store) loadFolders() {
	img, cache := strings.TrimSpace(s.GetSetting("images_dir")), strings.TrimSpace(s.GetSetting("cache_dir"))
	s.imagesAt.Store(&img)
	s.cacheAt.Store(&cache)
	for _, d := range []string{img, cache} {
		if d != "" {
			_ = os.MkdirAll(d, 0o750)
		}
	}
}

// BackupsDir is where database backups are kept.
func (s *Store) BackupsDir() string { return filepath.Join(s.DataDir, "backups") }

func dsn(path string) string {
	return "file:" + filepath.ToSlash(path) + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)&_pragma=cache_size(-16000)&_pragma=temp_store(MEMORY)&_txlock=immediate"
}

// dbReaders is how many connections may be open at once. SQLite's write-ahead
// log lets pages read while something else writes, so a scan or a sync in the
// background no longer holds up the page you open. Writes still go one at a
// time: _txlock=immediate and busy_timeout make them wait for each other.
const dbReaders = 4

// Open opens (creating if needed) the database in dataDir and migrates it,
// taking an automatic backup before any schema upgrade.
func Open(dataDir string) (*Store, error) {
	for _, d := range []string{dataDir, filepath.Join(dataDir, "images"), filepath.Join(dataDir, "backups")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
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
	db.SetMaxOpenConns(1) // one while it is checked and migrated
	s.DB = db
	if err := db.Ping(); err != nil {
		return nil, err
	}
	s.startupCheck()
	if err := s.Migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	db.SetMaxOpenConns(dbReaders)
	db.SetMaxIdleConns(dbReaders)
	s.loadFolders()
	s.loadAllVaults()
	s.OrganizeImages()
	s.NormalizeAges()
	return s, nil
}

// NormalizeAges re-derives every stored age rating's label and minimum age, so
// sorting and filtering by age work for older data too. Runs whenever the
// parser version changes.
func (s *Store) NormalizeAges() {
	const version = "2"
	if s.GetSetting("age_norm") == version {
		return
	}
	rows, err := s.DB.Query(`SELECT id, age_rating, age_min FROM media`)
	if err != nil {
		return
	}
	type upd struct {
		id    int64
		label string
		min   int
	}
	var todo []upd
	for rows.Next() {
		var id int64
		var label string
		var min int
		if err := rows.Scan(&id, &label, &min); err != nil {
			continue
		}
		nl, nm := NormalizeAge(label)
		if strings.TrimSpace(label) == "" {
			nl, nm = "", -1
		} else if nl == "" {
			nl, nm = label, min
		}
		if nl != label || nm != min {
			todo = append(todo, upd{id, nl, nm})
		}
	}
	_ = rows.Close()
	for _, u := range todo {
		_, _ = s.DB.Exec(`UPDATE media SET age_rating=?, age_min=? WHERE id=?`, u.label, u.min, u.id)
	}
	_ = s.SetSetting("age_norm", version)
}

// Close closes the database.
func (s *Store) Close() error {
	if s.enc != nil {
		if err := s.Persist(); err != nil {
			log.Printf("saving encrypted database: %v", err)
		}
		s.stopAutosave()
	}
	return s.DB.Close()
}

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
		log.Printf("database backed up to %s before migrating", LogSafe(p))
	}
	for v := cur; v < len(migrations); v++ {
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d: %w", v+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1)); err != nil {
			_ = tx.Rollback()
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
	Logf("Backing up the database (%s)…", label)
	name := fmt.Sprintf("gotracker-%s", time.Now().Format("20060102-150405"))
	if label != "" {
		name += "-" + sanitizeName(label)
	}
	p := filepath.Join(s.BackupsDir(), name+".db")
	if s.enc != nil {
		p += ".enc"
	}
	if err := s.BackupTo(p); err != nil {
		return "", err
	}
	s.pruneBackups(30)
	if err := s.SecondaryBackup(p); err != nil {
		log.Printf("secondary backup: %v", err)
		_ = s.SetSetting("backup2_last_error", Now()+" "+err.Error())
	}
	return p, nil
}

// SecondaryBackup copies a finished backup to the secondary location (an external
// drive or a folder synced by Dropbox/OneDrive/Google Drive/Syncthing) when enabled,
// keeps the newest N there, and optionally mirrors the images folder.
func (s *Store) SecondaryBackup(backupFile string) error {
	if s.GetSetting("backup2_enabled") != "1" {
		return nil
	}
	dir := strings.TrimSpace(s.GetSetting("backup2_dir"))
	if dir == "" {
		return errors.New("no secondary backup folder set")
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return fmt.Errorf("secondary backup folder %s is not available (drive unplugged?)", dir)
	}
	dst := filepath.Join(dir, "GoTracker-backups", filepath.Base(backupFile))
	_ = os.MkdirAll(filepath.Dir(dst), 0o750)
	if err := copyFileAtomic(backupFile, dst); err != nil {
		return err
	}
	keep, _ := strconv.Atoi(s.GetSetting("backup2_keep"))
	if keep <= 0 {
		keep = 10
	}
	ents, _ := os.ReadDir(filepath.Dir(dst))
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".db") {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for i := keep; i < len(names); i++ {
		_ = os.Remove(filepath.Join(filepath.Dir(dst), names[i]))
	}
	if s.GetSetting("backup2_images") == "1" {
		mirrorDir(s.ImagesDir(), filepath.Join(dir, "GoTracker-backups", "images"))
	}
	_ = s.SetSetting("backup2_last", Now()+" → "+dst)
	_ = s.SetSetting("backup2_last_error", "")
	return nil
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src) // #nosec G304 -- backup file inside the data folder
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".partial"
	out, err := os.Create(tmp) // #nosec G304 -- temp file next to the backup destination
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// mirrorDir copies files from src that are missing (or a different size) in dst.
func mirrorDir(src, dst string) {
	_ = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		si, _ := d.Info()
		if ti, err := os.Stat(target); err == nil && si != nil && ti.Size() == si.Size() {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return nil
		}
		if err := copyFileAtomic(p, target); err != nil {
			log.Printf("secondary backup: copying %s: %v", core0(rel), err)
		}
		return nil
	})
}

// core0 keeps file names in logs on one line.
func core0(s string) string { return LogSafe(s) }

// BackupTo writes a consistent copy of the database to path (VACUUM INTO).
func (s *Store) BackupTo(path string) error {
	defer Begin("backup", "")()
	_ = os.Remove(path)
	if s.enc != nil {
		// encrypted database: the copy is encrypted with the same key
		s.enc.mu.Lock()
		defer s.enc.mu.Unlock()
		return s.writeEncrypted(path)
	}
	if _, err := s.DB.Exec(`VACUUM INTO ?`, path); err != nil {
		return err
	}
	return syncFile(path) // VACUUM INTO doesn't flush the new file to disk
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
		if e.IsDir() || !(strings.HasSuffix(e.Name(), ".db") || strings.HasSuffix(e.Name(), ".db.enc")) {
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
	if name != filepath.Base(name) || !(strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".db.enc")) {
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
	defer Begin("restore", "")()
	// An encrypted backup is decrypted to a temporary file for the restore.
	if head, err := readHead(candidate, len(dbMagic)); err == nil && string(head) == string(dbMagic) {
		if s.enc == nil {
			return errors.New("this backup is encrypted: turn on database encryption with the same passphrase first, or decrypt it with tools/decrypt_db.py")
		}
		plain, err := DecryptDBFile(candidate, s.Passphrase())
		if err != nil {
			return fmt.Errorf("could not decrypt the backup with the current passphrase: %w", err)
		}
		tmp := filepath.Join(s.DataDir, "restore-tmp.db")
		if err := os.WriteFile(tmp, plain, 0o600); err != nil {
			return err
		}
		defer wipeFile(tmp)
		candidate = tmp
	}
	// Validate and migrate the candidate in its own connection first.
	cdb, err := sql.Open("sqlite", dsn(candidate))
	if err != nil {
		return err
	}
	cs := &Store{DB: cdb, DataDir: s.DataDir, Path: candidate}
	var res string
	if err := cdb.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil {
		_ = cdb.Close()
		return fmt.Errorf("not a valid SQLite database: %w", err)
	}
	if res != "ok" {
		_ = cdb.Close()
		return fmt.Errorf("backup failed integrity check: %s", res)
	}
	var n int
	if err := cdb.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='users'`).Scan(&n); err != nil || n == 0 {
		_ = cdb.Close()
		return errors.New("file is not a GoTracker database")
	}
	if cs.SchemaVersion() > len(migrations) {
		_ = cdb.Close()
		return errors.New("backup was made by a newer GoTracker version")
	}
	for v := cs.SchemaVersion(); v < len(migrations); v++ {
		if _, err := cdb.Exec(migrations[v]); err != nil {
			_ = cdb.Close()
			return fmt.Errorf("upgrading backup: %w", err)
		}
		_, _ = cdb.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1))
	}
	_ = cdb.Close()

	if _, err := s.Backup("pre-restore"); err != nil {
		return fmt.Errorf("could not back up current database: %w", err)
	}
	ctx := context.Background()
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, _ = conn.ExecContext(ctx, `PRAGMA foreign_keys=OFF`)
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
		if err := rows.Scan(&t); err != nil {
			continue
		}
		tables = append(tables, t)
	}
	_ = rows.Close()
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
		if _, err := conn.ExecContext(ctx, `DELETE FROM main."`+t+`"`); err != nil { // #nosec G202 -- table names come from sqlite_master of our own schema
			_, _ = conn.ExecContext(ctx, `ROLLBACK`)
			return err
		}
		cl := `"` + strings.Join(common, `","`) + `"`
		if _, err := conn.ExecContext(ctx, `INSERT INTO main."`+t+`" (`+cl+`) SELECT `+cl+` FROM r."`+t+`"`); err != nil { // #nosec G202 -- table/column names come from our own schema
			_, _ = conn.ExecContext(ctx, `ROLLBACK`)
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
		_ = os.Remove(s.Path + "-wal")
		_ = os.Remove(s.Path + "-shm")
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
	_ = s.DB.QueryRow(`SELECT sqlite_version()`).Scan(&d.SQLiteVersion)
	_ = s.DB.QueryRow(`PRAGMA journal_mode`).Scan(&d.JournalMode)
	if fi, err := os.Stat(s.Path); err == nil {
		d.SizeBytes = fi.Size()
	}
	if fi, err := os.Stat(s.Path + "-wal"); err == nil {
		d.WALBytes = fi.Size()
	}
	for t, q := range map[string]string{
		"users": `SELECT count(*) FROM users`, "media": `SELECT count(*) FROM media`, "entries": `SELECT count(*) FROM entries`,
		"activity": `SELECT count(*) FROM activity`, "lists": `SELECT count(*) FROM lists`, "sync_accounts": `SELECT count(*) FROM sync_accounts`,
	} {
		var n int
		_ = s.DB.QueryRow(q).Scan(&n)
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
	defer Begin("check", "")()
	r := CheckResult{OK: true}
	rows, err := s.DB.Query(`PRAGMA integrity_check`)
	if err != nil {
		return CheckResult{false, []string{"integrity_check failed: " + err.Error()}}
	}
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			continue
		}
		if m != "ok" {
			r.OK = false
			r.Messages = append(r.Messages, "integrity: "+m)
		}
	}
	_ = rows.Close()
	rows, err = s.DB.Query(`PRAGMA foreign_key_check`)
	if err == nil {
		n := 0
		for rows.Next() {
			n++
		}
		_ = rows.Close()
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
	defer Begin("repair", "")()
	Logf("Checking and repairing the database…")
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

// ---------- global settings ----------

// GetSetting returns a global (admin) setting.
func (s *Store) GetSetting(key string) string {
	var v string
	_ = s.DB.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	return v
}

// SetSetting stores a global setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func readHead(p string, n int) ([]byte, error) {
	f, err := os.Open(p) // #nosec G304 -- a backup file being restored by an admin
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, n)
	_, err = io.ReadFull(f, b)
	return b, err
}

// startupCheck runs SQLite's quick check when GoTracker starts. The database
// can't be damaged by GoTracker crashing (WAL journal), but a failing disk, a
// sync tool or antivirus touching the file, or copying it while it's open can.
// A problem is recorded for admins, pointing to Check & Repair and the backups.
func (s *Store) startupCheck() {
	var res string
	err := s.DB.QueryRow(`PRAGMA quick_check(1)`).Scan(&res)
	if err == nil && res == "ok" {
		return
	}
	if err != nil {
		res = err.Error()
	}
	log.Printf("database: the startup check found a problem: %s", res)
	RecordError("The database check at startup found a problem (" + res + "). Open Admin → Database and press “Update & repair”, or restore one of the backups listed there.")
}
