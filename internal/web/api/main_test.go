package api

import (
	"os"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"mwga/internal/auth"
)

// Passwords are hashed at bcrypt's lowest cost in tests: at the default cost,
// hashing took most of the tests' run time.
func TestMain(m *testing.M) {
	auth.PasswordCost = bcrypt.MinCost
	os.Exit(m.Run())
}
