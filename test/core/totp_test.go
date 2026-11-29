package core_test

import (
	. "gotracker/internal/core"
	"testing"
	"time"
)

func TestTOTP(t *testing.T) {
	// RFC 6238 test vector (SHA1, T=59 → 94287082; 6 digits → 287082)
	if c := TOTPCode("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", time.Unix(59, 0)); c != "287082" {
		t.Fatalf("RFC vector: got %s", c)
	}
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, _ := st.CreateUser("bob", "password123", false)
	secret, err := st.StartTOTP(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if st.TOTPEnabled(u.ID) {
		t.Fatal("enabled before confirming")
	}
	if _, err := st.ConfirmTOTP(u.ID, "000000"); err == nil {
		t.Fatal("wrong code accepted")
	}
	codes, err := st.ConfirmTOTP(u.ID, TOTPCode(secret, time.Now()))
	if err != nil || len(codes) != 8 {
		t.Fatalf("confirm: %v %d", err, len(codes))
	}
	// the code used to confirm can't be replayed
	if st.VerifyTOTP(u.ID, TOTPCode(secret, time.Now())) {
		t.Fatal("replayed code accepted")
	}
	if !st.VerifyTOTP(u.ID, TOTPCode(secret, time.Now().Add(30*time.Second))) {
		t.Fatal("next code rejected")
	}
	if !st.VerifyTOTP(u.ID, codes[0]) || st.VerifyTOTP(u.ID, codes[0]) {
		t.Fatal("recovery code should work exactly once")
	}
	if st.RecoveryCodesLeft(u.ID) != 7 {
		t.Fatal("recovery count")
	}
	st.DisableTOTP(u.ID)
	if st.TOTPEnabled(u.ID) {
		t.Fatal("still enabled")
	}
}
