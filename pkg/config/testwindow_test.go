package config

import (
	"errors"
	"testing"
)

// The test window lock cannot be taken by a second holder until the first
// releases it (#462).
func TestHoldTestWindow(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
	main, err := HoldTestWindow(TestWindowMain)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := HoldTestWindow(TestWindowMain); !errors.Is(err, ErrTestWindowHeld) {
		t.Fatalf("second main hold = %v, want ErrTestWindowHeld", err)
	}
	main.Release()
	again, err := HoldTestWindow(TestWindowMain)
	if err != nil {
		t.Fatalf("hold after release: %v", err)
	}
	again.Release()
	if _, err := HoldTestWindow("terminals"); err == nil || errors.Is(err, ErrTestWindowHeld) {
		t.Fatalf("unknown kind = %v, want a refusal", err)
	}
}
