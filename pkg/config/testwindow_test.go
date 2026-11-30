package config

import (
	"errors"
	"testing"
)

// Each kind of test window has a lock of its own, which a second holder
// cannot take until the first releases it (#462).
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
	terminals, err := HoldTestWindow(TestWindowTerminals)
	if err != nil {
		t.Fatalf("the terminals lock is not the main one: %v", err)
	}
	if _, err := HoldTestWindow(TestWindowTerminals); !errors.Is(err, ErrTestWindowHeld) {
		t.Fatalf("second terminals hold = %v, want ErrTestWindowHeld", err)
	}
	terminals.Release()
	main.Release()
	again, err := HoldTestWindow(TestWindowMain)
	if err != nil {
		t.Fatalf("hold after release: %v", err)
	}
	again.Release()
	if _, err := HoldTestWindow("remote"); err == nil || errors.Is(err, ErrTestWindowHeld) {
		t.Fatalf("unknown kind = %v, want a refusal", err)
	}
}
