package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A socket without a master is removed, and a master that will not stop
// fails the run instead of leaking into the next repetition.
func TestStopMasters(t *testing.T) {
	if _, err := exec.LookPath("pgrep"); err != nil {
		t.Skip("no pgrep")
	}
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("no ssh")
	}
	runtime, err := runtimeFolder()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtime) })
	if info, err := os.Stat(runtime); err != nil || info.Mode().Perm() != 0o700 || len(runtime) > 20 {
		t.Fatalf("runtime folder %q: %v, %v", runtime, info.Mode(), err)
	}
	fx := &fixture{runtime: runtime, realSSH: ssh}
	if err := fx.stopMasters(); err != nil {
		t.Fatalf("no socket folder: %v", err)
	}
	if err := os.MkdirAll(fx.controlSockets(), 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(fx.controlSockets(), strings.Repeat("c", 40)+"-alias")
	if err := os.WriteFile(stale, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fx.stopMasters(); err != nil {
		t.Fatalf("stale socket: %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the stale socket is still there: %v", err)
	}

	// A process titled like a master that ignores ssh -O exit.
	stuck := exec.Command("sleep", "30")
	stuck.Args[0] = "ssh: " + stale + " [mux]"
	if err := stuck.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stuck.Process.Kill(); _ = stuck.Wait() })
	previous := mastersTimeout
	mastersTimeout = 300 * time.Millisecond
	t.Cleanup(func() { mastersTimeout = previous })
	if err := fx.stopMasters(); err == nil {
		t.Error("a master that would not stop passed")
	}
}

func TestSSHFetchLine(t *testing.T) {
	for _, tc := range []struct {
		c    sshCounts
		want string
	}{
		{sshCounts{Connections: 3, Shells: 1, UploadPacks: 5}, "ssh fetch connections 2 for 5 upload-packs, within the per-host limit of 2"},
		{sshCounts{Connections: 6, Shells: 1, UploadPacks: 5}, "ssh fetch connections 5 for 5 upload-packs, over the per-host limit of 2"},
		{sshCounts{Connections: 1, Shells: 1}, ""},
	} {
		if got := sshFetchLine(phaseResult{SSH: tc.c}); got != tc.want {
			t.Errorf("sshFetchLine(%+v) = %q, want %q", tc.c, got, tc.want)
		}
	}
}
