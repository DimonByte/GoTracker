package core_test

import (
	. "gotracker/internal/core"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncryptedDatabase(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("alice", "password123", true)
	if err != nil {
		t.Fatal(err)
	}
	m := &Media{Type: Anime, Title: "Secret Show Title", Year: 2020}
	if err := st.SaveMedia(m); err != nil {
		t.Fatal(err)
	}
	score := 90.0
	e := &Entry{UserID: u.ID, MediaID: m.ID, Status: Completed, Score: &score}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Backup("plain"); err != nil {
		t.Fatal(err)
	}
	pass := "correct horse battery"
	if err := st.EncryptDatabase(pass, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "gotracker.db")); !os.IsNotExist(err) {
		t.Fatal("unencrypted database should be gone")
	}
	for _, b := range st.ListBackups() {
		if strings.HasSuffix(b.Name, ".db") {
			t.Fatalf("unencrypted backup left behind: %s", b.Name)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(dir, EncryptedDBName))
	if bytes.Contains(raw, []byte("Secret Show Title")) || bytes.Contains(raw, []byte("SQLite format")) {
		t.Fatal("encrypted file contains plaintext")
	}
	if !IsEncryptedDB(dir) {
		t.Fatal("IsEncryptedDB")
	}
	if _, err := OpenEncrypted(dir, "wrong passphrase"); err != ErrWrongPassphrase {
		t.Fatalf("wrong passphrase: %v", err)
	}

	// open, change something, close, reopen: the change is persisted
	es, err := OpenEncrypted(dir, pass)
	if err != nil {
		t.Fatal(err)
	}
	got, err := es.GetEntry(u.ID, e.ID)
	if err != nil || got.Media.Title != "Secret Show Title" || got.Score == nil || *got.Score != 90 {
		t.Fatalf("entry after unlock: %+v %v", got, err)
	}
	got.Progress = 7
	if err := es.UpdateEntry(got); err != nil {
		t.Fatal(err)
	}
	bk, err := es.Backup("enc")
	if err != nil || !strings.HasSuffix(bk, ".db.enc") {
		t.Fatalf("encrypted backup: %s %v", bk, err)
	}
	if err := es.ChangeDatabasePassphrase(pass, "an even better passphrase"); err != nil {
		t.Fatal(err)
	}
	es.Close()
	if _, err := OpenEncrypted(dir, pass); err == nil {
		t.Fatal("old passphrase still works")
	}
	es2, err := OpenEncrypted(dir, "an even better passphrase")
	if err != nil {
		t.Fatal(err)
	}
	got, _ = es2.GetEntry(u.ID, e.ID)
	if got == nil || got.Progress != 7 {
		t.Fatalf("change not persisted: %+v", got)
	}
	// a backup made with the old passphrase can still be restored
	if err := es2.RestoreFrom(bk); err != nil {
		t.Fatalf("restore encrypted backup: %v", err)
	}
	if err := es2.DecryptDatabase("an even better passphrase"); err != nil {
		t.Fatal(err)
	}
	if IsEncryptedDB(dir) {
		t.Fatal("still encrypted after decrypting")
	}
	ps, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ps.Close()
	if got, err := ps.GetEntry(u.ID, e.ID); err != nil || got.Media.Title != "Secret Show Title" {
		t.Fatalf("after decrypt: %v", err)
	}
}
