package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var testOwner = PresenceOwner{PID: 4242, LockID: "com.example.gitbox.test"}

// shortRetry makes a refused hold fail fast in a test.
func shortRetry(t *testing.T, d time.Duration) {
	t.Helper()
	old := presenceRetry
	presenceRetry = d
	t.Cleanup(func() { presenceRetry = old })
}

func TestWindowPresence(t *testing.T) {
	shortRetry(t, 20*time.Millisecond)
	dir := filepath.Join(t.TempDir(), "windows")
	if open, _ := WindowOpen(dir, "my-server"); open {
		t.Fatal("open before any window held it")
	}
	p, err := HoldWindow(dir, "my-server", testOwner)
	if err != nil {
		t.Fatal(err)
	}
	if open, state := WindowOpen(dir, "my-server"); !open || state != (PresenceState{Owner: testOwner}) {
		t.Fatalf("held, no state: open=%v state=%+v", open, state)
	}
	if err := p.SetState(PresenceState{State: "connected", Waiting: "1password", Owner: PresenceOwner{PID: 1}}); err != nil {
		t.Fatal(err)
	}
	if open, state := WindowOpen(dir, "my-server"); !open || state != (PresenceState{State: "connected", Waiting: "1password", Owner: testOwner}) {
		t.Fatalf("after SetState: open=%v state=%+v", open, state)
	}
	if _, err := HoldWindow(dir, "my-server", PresenceOwner{PID: 1}); !errors.Is(err, ErrPresenceHeld) {
		t.Fatalf("a second holder got %v, want ErrPresenceHeld", err)
	}
	if open, _ := WindowOpen(dir, "other"); open {
		t.Fatal("another alias counts as open")
	}
	p.Release()
	p.Release()
	if open, state := WindowOpen(dir, "my-server"); open || state != (PresenceState{}) {
		t.Fatalf("after Release: open=%v state=%+v", open, state)
	}
	again, err := HoldWindow(dir, "my-server", testOwner)
	if err != nil {
		t.Fatalf("hold after release: %v", err)
	}
	again.Release()
}

// A reader that meets the state file mid-rename, or before the holder's
// first write, reads it again for a moment instead of reporting a held
// presence with no owner: a hand-off would then miss the owner (#389).
func TestWindowOpenWaitsForTheState(t *testing.T) {
	shortRetry(t, 2*time.Second)
	dir := t.TempDir()
	p, err := HoldWindow(dir, "my-server", testOwner)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Release()
	_, statePath, err := presencePaths(dir, "my-server")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(statePath); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		time.Sleep(30 * time.Millisecond)
		done <- p.SetState(PresenceState{State: "connected"})
	}()
	open, state := WindowOpen(dir, "my-server")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !open || state != (PresenceState{State: "connected", Owner: testOwner}) {
		t.Fatalf("open=%v state=%+v, want the owner once it wrote its state", open, state)
	}

	// A holder that never writes one still counts as open, with no state.
	shortRetry(t, 20*time.Millisecond)
	if err := os.Remove(statePath); err != nil {
		t.Fatal(err)
	}
	if open, state := WindowOpen(dir, "my-server"); !open || state != (PresenceState{}) {
		t.Fatalf("no state file: open=%v state=%+v", open, state)
	}
}

// The local session has an owner lock of its own, apart from every remote's
// (#377).
func TestLocalPresence(t *testing.T) {
	shortRetry(t, 20*time.Millisecond)
	dir := t.TempDir()
	if open, _ := LocalOpen(dir); open {
		t.Fatal("open before any window held it")
	}
	// The local window says whether it opens other sessions (#388).
	tabs := PresenceOwner{PID: testOwner.PID, LockID: testOwner.LockID, MultiSession: true}
	p, err := HoldLocal(dir, tabs)
	if err != nil {
		t.Fatal(err)
	}
	if open, state := LocalOpen(dir); !open || state.Owner != tabs {
		t.Fatalf("held: open=%v state=%+v", open, state)
	}
	if _, err := HoldLocal(dir, PresenceOwner{PID: 1}); !errors.Is(err, ErrPresenceHeld) {
		t.Fatalf("a second local holder got %v, want ErrPresenceHeld", err)
	}
	if open, _ := WindowOpen(dir, "local"); open {
		t.Fatal("the local session counts as a remote named local")
	}
	r, err := HoldWindow(dir, "local", testOwner)
	if err != nil {
		t.Fatalf("a remote named local: %v", err)
	}
	r.Release()
	p.Release()
	if open, _ := LocalOpen(dir); open {
		t.Fatal("open after Release")
	}
}

// A probe takes the lock for an instant; an open that meets it waits for it
// instead of failing (#356).
func TestHoldWaitsForAProbe(t *testing.T) {
	dir := t.TempDir()
	lock, _, err := presencePaths(dir, "box")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(lock, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := tryLock(f); err != nil {
		t.Fatal(err)
	}
	probed := make(chan struct{})
	time.AfterFunc(30*time.Millisecond, func() { unlock(f); close(probed) })
	p, err := HoldWindow(dir, "box", testOwner)
	<-probed
	_ = f.Close()
	if err != nil {
		t.Fatalf("hold while a probe held the lock: %v", err)
	}
	p.Release()
}

// A state file a crashed window left behind does not make it open.
func TestWindowPresenceStale(t *testing.T) {
	dir := t.TempDir()
	lock, state, err := presencePaths(dir, "box")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{lock, state} {
		if err := os.WriteFile(path, []byte(`{"state":"connected","updatedAt":"`+time.Now().Format(time.RFC3339)+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if open, st := WindowOpen(dir, "box"); open || st != (PresenceState{}) {
		t.Fatalf("stale files: open=%v state=%+v", open, st)
	}
}

func TestWindowPresenceRejectsBadAlias(t *testing.T) {
	dir := t.TempDir()
	for _, alias := range []string{"", "../x", "-o", "a/b"} {
		if _, err := HoldWindow(dir, alias, testOwner); err == nil {
			t.Errorf("HoldWindow(%q) succeeded", alias)
		}
		if open, _ := WindowOpen(dir, alias); open {
			t.Errorf("WindowOpen(%q) = true", alias)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("bad aliases created files: %v", entries)
	}
}

func TestSetRemoteFacts(t *testing.T) {
	p := ClientPrefs{Remotes: []RemoteEntry{{Alias: "box", Editor: "code"}}}
	when := time.Date(2026, 11, 24, 18, 30, 0, 0, time.FixedZone("CET", 3600))
	if !p.SetRemoteFacts("box", RemoteFacts{ServerOS: "linux", ServerArch: "amd64", ServerVersion: "v2.9.0", LastConnected: when}) {
		t.Fatal("SetRemoteFacts(box) = false")
	}
	got := p.Remotes[0]
	want := RemoteEntry{Alias: "box", Editor: "code", ServerOS: "linux", ServerArch: "amd64", ServerVersion: "v2.9.0", LastConnected: "2026-11-24T17:30:00Z"}
	if got.Alias != want.Alias || got.Editor != want.Editor || got.ServerOS != want.ServerOS || got.ServerArch != want.ServerArch || got.ServerVersion != want.ServerVersion || got.LastConnected != want.LastConnected {
		t.Fatalf("entry = %+v, want %+v", got, want)
	}
	if p.SetRemoteFacts("missing", RemoteFacts{}) {
		t.Fatal("SetRemoteFacts(missing) = true")
	}
	// The facts survive a save and a load as client keys.
	var c Config
	ApplyPrefs(&c, p)
	if back := ExtractPrefs(&c); back.Remotes[0].LastConnected != want.LastConnected || back.Remotes[0].ServerVersion != "v2.9.0" {
		t.Fatalf("round trip lost the facts: %+v", back.Remotes[0])
	}

	// An uninstall forgets the server and keeps what describes the host.
	if !p.ForgetRemoteServer("box") {
		t.Fatal("ForgetRemoteServer(box) = false")
	}
	got = p.Remotes[0]
	if got.ServerVersion != "" || got.ServerOS != "linux" || got.ServerArch != "amd64" || got.LastConnected != want.LastConnected || got.Editor != "code" {
		t.Fatalf("after ForgetRemoteServer entry = %+v", got)
	}
	if p.ForgetRemoteServer("missing") {
		t.Fatal("ForgetRemoteServer(missing) = true")
	}
}
