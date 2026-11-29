package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// SSH fetch connections compare as a bound: equal values always agree,
// and different ones only when each lies in [1, limit].
func TestSSHFetchAgree(t *testing.T) {
	for _, tc := range []struct {
		runs []int
		want bool
	}{
		{[]int{2, 2, 2}, true},
		{[]int{1, 2}, true},
		{[]int{2, 1, 2}, true},
		{[]int{1, 3}, false},
		{[]int{0, 1}, false},
		{[]int{5, 5}, true},
		{[]int{5, 4}, false},
		{nil, true},
	} {
		if got := sshFetchAgree(tc.runs, 2); got != tc.want {
			t.Errorf("sshFetchAgree(%v, 2) = %v, want %v", tc.runs, got, tc.want)
		}
	}
}

// Repetitions whose fetch connections race within the limit merge without
// a mismatch; one over the limit is reported, and so is a shell more.
func TestMergeSamples_SSHFetchBound(t *testing.T) {
	sample := func(conns, shells int) phaseResult {
		return phaseResult{Name: phaseFetchUnchanged, Git: gitCounts{ByCommand: map[string]int{}},
			SSH: sshCounts{Connections: conns + shells, Shells: shells, UploadPacks: 5}}
	}
	phases, bad := mergeSamples([]phaseResult{sample(2, 1), sample(1, 1), sample(2, 1)})
	if len(bad) != 0 || !slices.Equal(phases[0].SSHFetchRuns, []int{2, 1, 2}) {
		t.Errorf("a race within the limit: %v, runs %v", bad, phases[0].SSHFetchRuns)
	}
	if line := sshFetchLine(phases[0]); !strings.Contains(line, "1–2 for 5 upload-packs, within") {
		t.Errorf("line %q", line)
	}
	if _, bad := mergeSamples([]phaseResult{sample(1, 1), sample(3, 1)}); len(bad) != 1 {
		t.Errorf("1 then 3 connections: %v", bad)
	}
	if _, bad := mergeSamples([]phaseResult{sample(2, 1), sample(2, 2)}); len(bad) != 1 {
		t.Errorf("a shell more: %v", bad)
	}
	a := runResult{Phases: []phaseResult{phases[0]}}
	b := runResult{Phases: []phaseResult{sample(5, 1)}}
	if diff := compareRuns(a, b); len(diff) != 1 {
		t.Errorf("runs with 1–2 and 5 fetch connections compared as %v", diff)
	}
	if diff := compareRuns(b, b); len(diff) != 0 {
		t.Errorf("a build without reuse against itself: %v", diff)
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
