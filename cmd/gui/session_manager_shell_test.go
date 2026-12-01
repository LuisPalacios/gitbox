//go:build !gitboxserver

package main

import "testing"

// Shutdown closes every session the manager holds, and the fleet checks a
// remote window drove on its host stop with it (#374, #375).
func TestShutdownClosesEverySession(t *testing.T) {
	a := newTestApp(withCtx(t.Context()), withWindowMode("remote"))
	a.remote = newRemoteSession(a, "r0")
	other := openRemoteSession(newRemoteEntry(a, "r2", false))
	if err := a.sessions().add(other.session); err != nil {
		t.Fatal(err)
	}
	a.ensureWindowTasks()
	if got := len(a.remote.tasks.snapshot()); got != len(fleetTaskNames) {
		t.Fatalf("the remote session drives %d checks, want the fleet checks", got)
	}
	if got := len(a.tasks.snapshot()); got != 0 {
		t.Fatalf("the shell of a remote window holds %d checks, want none", got)
	}
	a.shutdown(t.Context())
	for _, s := range []*remoteSession{a.remote, other} {
		if st := s.info().State; st != remoteDisconnected {
			t.Errorf("%s after shutdown: %s, want disconnected", s.alias, st)
		}
	}
	if _, err := a.RunTask(taskFetch); err == nil {
		t.Error("a fleet check ran after shutdown")
	}
}
