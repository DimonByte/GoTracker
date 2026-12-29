package core_test

import (
	. "gotracker/internal/core"
	"strings"
	"testing"
)

func rawNotes(t *testing.T, st *Store, id int64) string {
	var n string
	if err := st.DB.QueryRow(`SELECT notes FROM entries WHERE id=?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestVaultIsPerUser(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	alice, _ := st.CreateUser("alice", "alice-pass-1", false)
	bob, _ := st.CreateUser("bob", "bob-pass-12", false)
	m := &Media{Type: Anime, Title: "Shared Show"}
	st.SaveMedia(m)
	ea := &Entry{UserID: alice.ID, MediaID: m.ID, Status: Planned, Notes: "alice secret", Tags: []string{"private"}}
	eb := &Entry{UserID: bob.ID, MediaID: m.ID, Status: Planned, Notes: "bob plain"}
	st.UpdateEntry(ea)
	st.UpdateEntry(eb)
	st.SaveSyncAccount(&SyncAccount{UserID: alice.ID, Provider: "anilist", Username: "a", Token: "tok-123"})

	if err := st.EnableVault(alice.ID, "wrong"); err == nil {
		t.Fatal("vault enabled with wrong password")
	}
	if err := st.EnableVault(alice.ID, "alice-pass-1"); err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(rawNotes(t, st, ea.ID)) {
		t.Fatal("alice's notes not encrypted at rest")
	}
	if rawNotes(t, st, eb.ID) != "bob plain" {
		t.Fatal("bob's notes were touched by alice's vault")
	}
	var tok string
	st.DB.QueryRow(`SELECT token FROM sync_accounts WHERE user_id=?`, alice.ID).Scan(&tok)
	if !IsEncrypted(tok) {
		t.Fatal("token not encrypted")
	}
	// unlocked: reads are transparent
	got, _ := st.GetEntry(alice.ID, ea.ID)
	if got.Notes != "alice secret" || len(got.Tags) != 1 {
		t.Fatalf("decrypt failed: %q %v", got.Notes, got.Tags)
	}
	// locked: ciphertext is returned, and saving other fields keeps it intact
	st.LockVault(alice.ID)
	got, _ = st.GetEntry(alice.ID, ea.ID)
	if !IsEncrypted(got.Notes) {
		t.Fatal("locked read should not decrypt")
	}
	got.Progress = 3
	st.UpdateEntry(got)
	if err := st.UnlockVault(alice.ID, "nope"); err == nil {
		t.Fatal("unlocked with wrong password")
	}
	if err := st.UnlockVault(alice.ID, "alice-pass-1"); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetEntry(alice.ID, ea.ID)
	if got.Notes != "alice secret" || got.Progress != 3 {
		t.Fatalf("data damaged by locked save: %q %d", got.Notes, got.Progress)
	}
	// password change re-encrypts
	if err := st.ChangeVaultPassword(alice.ID, "new-pass-123"); err != nil {
		t.Fatal(err)
	}
	st.SetPassword(alice.ID, "new-pass-123")
	st.LockVault(alice.ID)
	if err := st.UnlockVault(alice.ID, "new-pass-123"); err != nil {
		t.Fatal("new password does not unlock:", err)
	}
	// disable decrypts
	if err := st.DisableVault(alice.ID, "new-pass-123"); err != nil {
		t.Fatal(err)
	}
	if rawNotes(t, st, ea.ID) != "alice secret" {
		t.Fatal("disable did not decrypt")
	}
	// wipe (admin reset) clears ciphertext only
	st.EnableVault(alice.ID, "new-pass-123")
	if n := st.WipeVault(alice.ID); n == 0 || strings.HasPrefix(rawNotes(t, st, ea.ID), "enc:") {
		t.Fatal("wipe failed")
	}
	if rawNotes(t, st, eb.ID) != "bob plain" {
		t.Fatal("wipe touched bob")
	}
}

// Data saved while the vault is locked (a background import or sync) can only
// be stored as it came; unlocking must encrypt it.
func TestVaultEncryptsWhatWasSavedWhileLocked(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("carol", "carol-pass-1", false)
	if err := st.EnableVault(u.ID, "carol-pass-1"); err != nil {
		t.Fatal(err)
	}
	st.LockVault(u.ID)
	m := &Media{Type: Book, Title: "Imported Book"}
	st.SaveMedia(m)
	e := &Entry{UserID: u.ID, MediaID: m.ID, Status: Planned, Notes: "imported while locked"}
	if err := st.UpdateEntry(e); err != nil {
		t.Fatal(err)
	}
	if err := st.UnlockVault(u.ID, "carol-pass-1"); err != nil {
		t.Fatal(err)
	}
	if raw := rawNotes(t, st, e.ID); !IsEncrypted(raw) || strings.Contains(raw, "imported") {
		t.Fatalf("notes saved while locked are still readable on disk: %q", raw)
	}
	got, err := st.GetEntry(u.ID, e.ID)
	if err != nil || got.Notes != "imported while locked" {
		t.Fatalf("notes after unlock: %q %v", got.Notes, err)
	}
}

// Who has a lent copy is encrypted with the vault, and goes when it is wiped.
func TestVaultCoversLentCopies(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("alice", "alice-pass-1", false)
	m := &Media{Type: Anime, Title: "Shared Show"}
	st.SaveMedia(m)
	e := &Entry{UserID: u.ID, MediaID: m.ID, Status: Planned}
	if err := st.SaveEntry(e); err != nil {
		t.Fatal(err)
	}
	it := &InventoryItem{UserID: u.ID, EntryID: e.ID, Format: "DVD", LentTo: "Sam", LentAt: "2026-01-02"}
	if err := st.SaveInventory(it); err != nil {
		t.Fatal(err)
	}
	raw := func() (s string) {
		if err := st.DB.QueryRow(`SELECT lent_to FROM inventory WHERE id=?`, it.ID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if err := st.EnableVault(u.ID, "alice-pass-1"); err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(raw()) {
		t.Error("the name isn't encrypted")
	}
	if x, err := st.InventoryByID(u.ID, it.ID); err != nil || x.LentTo != "Sam" {
		t.Errorf("open vault: %+v %v", x, err)
	}
	st.WipeVault(u.ID)
	if raw() != "" {
		t.Error("wiping the vault left the name")
	}
}

// A new account can get the number of a deleted one, never its vault key.
func TestNewAccountHasNoOldVaultKey(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.CreateUser("admin", "admin-pass-1", true)
	old, _ := st.CreateUser("alice", "alice-pass-1", false)
	if err := st.EnableVault(old.ID, "alice-pass-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeleteUser(old.ID, false, false); err != nil {
		t.Fatal(err)
	}
	u, _ := st.CreateUser("bob", "bob-pass-12", false)
	if u.ID != old.ID {
		t.Skip("numbers aren't given out again")
	}
	m := &Media{Type: Anime, Title: "Shared Show"}
	st.SaveMedia(m)
	e := &Entry{UserID: u.ID, MediaID: m.ID, Status: Planned, Notes: "plain"}
	if err := st.SaveEntry(e); err != nil {
		t.Fatal(err)
	}
	if n := rawNotes(t, st, e.ID); n != "plain" {
		t.Errorf("notes of an account without a vault stored as %q", n)
	}
}
