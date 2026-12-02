package main

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/remote"
)

// restoreApp is a main window whose client config lists the remotes r1, r2
// and r3 and saved open, the host sessions of its last quit (#523).
func restoreApp(t *testing.T, open *config.OpenSessions) (*App, *recordingSink) {
	t.Helper()
	path := seedConfig(t, "client.json", func(c *config.Config) {
		c.Global.Remotes = []config.RemoteEntry{{Alias: "r1"}, {Alias: "r2"}, {Alias: "r3"}}
		c.Global.OpenSessions = open
	})
	sink := &recordingSink{}
	a := newTestApp(withEvents(sink), withCfgPath(path))
	a.prefs = newFilePrefs(path)
	a.windowGeom = func() (int, int, int, int, bool) { return 0, 0, 0, 0, false }
	// Every host's connect ends, then its session, before the test's
	// folders go: a session still connecting writes its presence there.
	t.Cleanup(func() {
		for _, s := range a.sessions().list() {
			if s.remote == nil {
				continue
			}
			if done := s.remote.attemptDone(); done != nil {
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					t.Errorf("%s still connecting", s.id)
				}
			}
			_ = a.endSession(s.id)
		}
	})
	return a, sink
}

// sessionIDs are the ids ListSessions reports, in its order.
func sessionIDs(a *App) []string {
	var ids []string
	for _, s := range a.ListSessions() {
		ids = append(ids, s.ID)
	}
	return ids
}

// The next launch holds the saved hosts in their saved order, skipping one
// gone from the remotes list, connects them and shows the one that was on
// screen once it connects (#523, AC3, AC4, AC7). It runs once per process.
func TestRestoreSessionsReopensInOrderAndShowsTheActive(t *testing.T) {
	dial, dials, _ := pipeServer(t, contractConfig(t))
	a, sink := restoreApp(t, &config.OpenSessions{Hosts: []string{"r3", "gone", "r1", "r2"}, Active: "r1"})

	a.restoreSessions(dial)

	if got, want := sessionIDs(a), []string{localSessionID, "remote:r3", "remote:r1", "remote:r2"}; !slices.Equal(got, want) {
		t.Fatalf("sessions %v, want %v", got, want)
	}
	if a.activeSession().id != "remote:r1" {
		t.Errorf("active %s, want remote:r1 once it connected", a.activeSession().id)
	}
	for _, s := range a.ListSessions() {
		if s.Active != (s.ID == "remote:r1") {
			t.Errorf("ListSessions reports %s active=%v", s.ID, s.Active)
		}
	}
	if eventsOf(sink, "session:held", "") != 1 || eventsOf(sink, "session:focus", "") != 1 {
		t.Errorf("session:held %d, session:focus %d; want one of each",
			eventsOf(sink, "session:held", ""), eventsOf(sink, "session:focus", ""))
	}
	deadline := time.Now().Add(10 * time.Second)
	for dials() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("%d dials, want the three hosts connecting", dials())
		}
		time.Sleep(10 * time.Millisecond)
	}

	a.restoreSessions(dial)
	if len(a.ListSessions()) != 4 || eventsOf(sink, "session:held", "") != 1 {
		t.Error("a second restore reopened sessions")
	}
}

// When the host that was on screen fails, the window stays on this
// computer, and the other hosts still reopen (#523, AC4, AC8).
func TestRestoreSessionsStaysLocalWhenTheActiveFails(t *testing.T) {
	var n atomic.Int32
	a, sink := restoreApp(t, &config.OpenSessions{Hosts: []string{"r1", "r2"}, Active: "r2"})

	a.restoreSessions(countingDial(&n))

	if got, want := sessionIDs(a), []string{localSessionID, "remote:r1", "remote:r2"}; !slices.Equal(got, want) {
		t.Fatalf("sessions %v, want %v", got, want)
	}
	if a.activeSession().id != localSessionID || eventsOf(sink, "session:focus", "") != 0 {
		t.Errorf("active %s after %d focus events, want this computer", a.activeSession().id, eventsOf(sink, "session:focus", ""))
	}
	s, _ := a.sessions().session("remote:r2")
	if st := s.remote.info().State; st != remoteFailed {
		t.Errorf("remote:r2 is %s, want failed", st)
	}
}

// A session I choose while the restored one connects keeps the window
// (#523, AC5).
func TestRestoreSessionsKeepsTheSessionIChose(t *testing.T) {
	pipe, _, _ := pipeServer(t, contractConfig(t))
	release := make(chan struct{})
	dial := func(ctx context.Context, alias string, o remote.Options) (remoteConn, error) {
		if alias == "r1" {
			<-release
		}
		return pipe(ctx, alias, o)
	}
	a, sink := restoreApp(t, &config.OpenSessions{Hosts: []string{"r1", "r2"}, Active: "r1"})

	done := make(chan struct{})
	go func() {
		defer close(done)
		a.restoreSessions(dial)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for len(a.ListSessions()) < 3 {
		if time.Now().After(deadline) {
			t.Fatal("the hosts were not held")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := a.OpenSession("remote:r2"); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-done

	if a.activeSession().id != "remote:r2" || eventsOf(sink, "session:focus", "") != 0 {
		t.Errorf("active %s after %d focus events, want remote:r2 kept", a.activeSession().id, eventsOf(sink, "session:focus", ""))
	}
}

// Quitting saves the open host tabs in tab order, closed tabs aside, and
// the one on screen; with no host open it drops the key (#523, AC1, AC2).
func TestBeforeCloseSavesTheOpenSessions(t *testing.T) {
	var n atomic.Int32
	a, _ := restoreApp(t, nil)
	for _, id := range []string{"remote:r1", "remote:r2", "remote:r3"} {
		if _, err := a.openSession(id, countingDial(&n)); err != nil {
			t.Fatal(err)
		}
	}
	a.SetTabOrder([]string{"remote:r3", "remote:r2"})
	if err := a.CloseSession("remote:r2"); err != nil {
		t.Fatal(err)
	}
	a.sessions().setActive("remote:r1")

	a.beforeClose(context.Background())
	got := a.clientPrefs().Get().OpenSessions
	if got == nil || !slices.Equal(got.Hosts, []string{"r3", "r1"}) || got.Active != "r1" {
		t.Fatalf("saved %+v, want hosts [r3 r1] with r1 active", got)
	}

	a.sessions().setActive(localSessionID)
	a.beforeClose(context.Background())
	if got := a.clientPrefs().Get().OpenSessions; got == nil || got.Active != "" {
		t.Errorf("saved %+v, want no active host while this computer shows", got)
	}

	for _, id := range []string{"remote:r1", "remote:r2", "remote:r3"} {
		if err := a.EndSession(id); err != nil {
			t.Fatal(err)
		}
	}
	a.beforeClose(context.Background())
	if got := a.clientPrefs().Get().OpenSessions; got != nil {
		t.Errorf("saved %+v with no host open, want the key gone", got)
	}
}

// A remote window neither saves nor restores the main window's hosts.
func TestRemoteWindowLeavesTheOpenSessions(t *testing.T) {
	var n atomic.Int32
	saved := &config.OpenSessions{Hosts: []string{"r1"}, Active: "r1"}
	a, _ := restoreApp(t, saved)
	a.windowMode = "remote"

	a.restoreSessions(countingDial(&n))
	a.beforeClose(context.Background())

	if len(a.ListSessions()) != 1 || n.Load() != 0 {
		t.Errorf("a remote window reopened hosts: %v", sessionIDs(a))
	}
	if got := a.clientPrefs().Get().OpenSessions; got == nil || !slices.Equal(got.Hosts, saved.Hosts) {
		t.Errorf("a remote window changed open_sessions to %+v", got)
	}
}
