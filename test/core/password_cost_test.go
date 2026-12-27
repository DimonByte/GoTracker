package core_test

import (
	"testing"

	"golang.org/x/crypto/bcrypt"

	"gotracker/internal/core"
)

// Real accounts get the full work factor; only test/web lowers it.
func TestPasswordCost(t *testing.T) {
	st, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	u, err := st.CreateUser("someone", "password123", true)
	if err != nil {
		t.Fatal(err)
	}
	if u, err = st.GetUser(u.ID); err != nil {
		t.Fatal(err)
	}
	if c, err := bcrypt.Cost([]byte(u.PasswordHash)); err != nil || c < 12 {
		t.Fatalf("password hashed with cost %d (%v), want 12 or more", c, err)
	}
}
