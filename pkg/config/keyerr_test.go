package config

import (
	"errors"
	"testing"
)

// TestKeyErrors: a duplicate add or rename unwraps to ErrExists, a missing
// entry to ErrNotFound, and the message stays the one users and tests
// already know (#294).
func TestKeyErrors(t *testing.T) {
	c := &Config{Accounts: map[string]Account{}, Sources: map[string]Source{}}
	acct := Account{Provider: "github", URL: "https://github.com", Username: "a", Name: "A", Email: "a@e"}
	if err := c.AddAccount("a", acct); err != nil {
		t.Fatal(err)
	}
	err := c.AddAccount("a", acct)
	if !errors.Is(err, ErrExists) || err.Error() != `account "a" already exists` {
		t.Errorf("duplicate AddAccount = %v", err)
	}
	if err := c.DeleteAccount("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteAccount of a missing key = %v", err)
	}
	if err := c.RenameAccount("nope", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("RenameAccount of a missing key = %v", err)
	}
}
