package core_test

import (
	"os"
	"path/filepath"
	"testing"

	. "gotracker/internal/core"
)

// A crash while the encrypted database is being saved (or a damaged file)
// must not lose it: the previous copy is used instead.
func TestEncryptedDatabaseRecoversFromDamagedFile(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser("alice", "password123", true); err != nil {
		t.Fatal(err)
	}
	pass := "correct horse battery"
	if err := st.EncryptDatabase(pass, true); err != nil {
		t.Fatal(err)
	}

	es, err := OpenEncrypted(dir, pass)
	if err != nil {
		t.Fatal(err)
	}
	m := &Media{Type: Anime, Title: "Saved Before The Crash", Year: 2020}
	if err := es.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	if err := es.Persist(); err != nil { // the live file now has the title, .prev the copy before
		t.Fatal(err)
	}
	if err := es.SetSetting("touch", "1"); err != nil {
		t.Fatal(err)
	}
	if err := es.Persist(); err != nil { // .prev has the title too
		t.Fatal(err)
	}
	_ = es.Close()

	main := filepath.Join(dir, EncryptedDBName)
	if _, err := os.Stat(main + ".prev"); err != nil {
		t.Fatalf("no previous copy kept: %v", err)
	}
	// a crash in the middle of writing: the file is cut short
	if err := os.WriteFile(main, []byte("GTDB"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenEncrypted(dir, "wrong passphrase"); err != ErrWrongPassphrase {
		t.Fatalf("a wrong passphrase must still be refused, got %v", err)
	}
	rs, err := OpenEncrypted(dir, pass)
	if err != nil {
		t.Fatalf("not recovered from the previous copy: %v", err)
	}
	got, err := rs.GetMedia(m.ID)
	if err != nil || got.Title != m.Title {
		t.Fatalf("recovered database is missing the title: %v %+v", err, got)
	}
	matches, _ := filepath.Glob(main + ".damaged-*")
	if len(matches) != 1 {
		t.Fatalf("the damaged file should be kept aside, found %v", matches)
	}

	// the main file missing altogether (crash between the two renames)
	_ = rs.Close()
	_ = os.Remove(main)
	rs2, err := OpenEncrypted(dir, pass)
	if err != nil {
		t.Fatalf("not recovered when the main file is missing: %v", err)
	}
	_ = rs2.Close()
}

// Backups are complete, readable databases (flushed to disk before use).
func TestBackupIsReadable(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.CreateUser("bob", "password123", true); err != nil {
		t.Fatal(err)
	}
	p, err := st.Backup("test")
	if err != nil {
		t.Fatal(err)
	}
	bs, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer bs.Close()
	if err := bs.RestoreFrom(p); err != nil {
		t.Fatalf("backup could not be restored: %v", err)
	}
}
