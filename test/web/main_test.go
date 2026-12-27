package web_test

import (
	"os"
	"testing"

	"gotracker/internal/core"
)

// Nearly every test makes an account. Hashing its password at full strength
// took most of the run, and over ten minutes with the race detector on.
func TestMain(m *testing.M) {
	core.CheapPasswordsForTests()
	os.Exit(m.Run())
}
