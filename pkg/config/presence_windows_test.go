package config

import (
	"os"
	"testing"
	"time"
)

// A state write that meets a reader holding the state file open waits for
// it instead of losing the write (#463). Every os.Open lacks
// FILE_SHARE_DELETE, so the open handle blocks the rename.
func TestSetStateWaitsForAReader(t *testing.T) {
	dir := t.TempDir()
	p, err := HoldWindow(dir, "box", testOwner)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Release()
	_, statePath, err := presencePaths(dir, "box")
	if err != nil {
		t.Fatal(err)
	}

	// Control: with no retry window, the held handle makes the write fail.
	// This is the code without the retry, and it shows the handle blocks.
	reader, err := os.Open(statePath)
	if err != nil {
		t.Fatal(err)
	}
	shortRetry(t, 0)
	if err := p.SetState(PresenceState{State: "connecting"}); err == nil {
		_ = reader.Close()
		t.Fatal("SetState replaced a state file a reader holds open; the test cannot show the retry")
	}

	// With the retry, the write waits for the reader to close the file.
	shortRetry(t, 2*time.Second)
	closed := make(chan struct{})
	time.AfterFunc(50*time.Millisecond, func() { _ = reader.Close(); close(closed) })
	err = p.SetState(PresenceState{State: "connected"})
	<-closed
	if err != nil {
		t.Fatalf("SetState while a reader held the state file: %v", err)
	}
	if open, state := WindowOpen(dir, "box"); !open || state != (PresenceState{State: "connected", Owner: testOwner}) {
		t.Fatalf("after the write: open=%v state=%+v", open, state)
	}
	if _, err := os.Stat(statePath + ".new"); !os.IsNotExist(err) {
		t.Fatalf("staged state file left behind: %v", err)
	}
}
