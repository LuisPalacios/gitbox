package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/remote"
)

// ownedElsewhere reports whether err says another window owns the session,
// and which one.
func ownedElsewhere(err error) (*ownedElsewhereError, bool) {
	var e *ownedElsewhereError
	ok := errors.As(err, &e)
	return e, ok
}

// Two window processes open the same session (#377): the first owns it,
// the second gets "owned elsewhere" with the first one's owner, and does not
// open it. The two Apps stand for two processes: each holds its lock on a
// file of its own, as two processes would.
func TestTwoManagersOwnOneSession(t *testing.T) {
	dir := t.TempDir()
	first, second := newTestApp(), newTestApp()
	first.instanceLock, second.instanceLock = "com.example.gitbox.remote.box", "com.example.gitbox"
	m1, m2 := first.sessions(), second.sessions()

	r1 := openRemoteSession(newRemoteEntry(first, "box", false))
	if err := m1.open(r1.session, dir, first.presenceOwner()); err != nil {
		t.Fatalf("the first manager opening remote:box: %v", err)
	}
	if open, st := config.WindowOpen(dir, "box"); !open || st.Owner != first.presenceOwner() || st.State != remoteDisconnected {
		t.Fatalf("remote:box after the first open: open=%v state=%+v", open, st)
	}

	r2 := openRemoteSession(newRemoteEntry(second, "box", false))
	err := m2.open(r2.session, dir, second.presenceOwner())
	e, ok := ownedElsewhere(err)
	if !ok || e.session != remoteSessionID("box") || e.owner != first.presenceOwner() {
		t.Fatalf("the second manager opening remote:box = %v (%+v), want owned elsewhere by %+v", err, e, first.presenceOwner())
	}
	if !errors.Is(err, config.ErrPresenceHeld) {
		t.Errorf("owned elsewhere does not unwrap to the held presence: %v", err)
	}
	if _, open := m2.session(remoteSessionID("box")); open {
		t.Error("the second manager opened a session another one owns")
	}

	// The same manager opening it again is the duplicate it always was,
	// and leaves the lock with the session.
	if err := m1.open(openRemoteSession(newRemoteEntry(first, "box", false)).session, dir, first.presenceOwner()); err == nil {
		t.Error("a second session of remote:box opened in the same manager")
	} else if _, ok := ownedElsewhere(err); ok {
		t.Errorf("a duplicate in the same manager reads as owned elsewhere: %v", err)
	}
	if open, _ := config.WindowOpen(dir, "box"); !open {
		t.Error("the refused duplicate released the owner's lock")
	}

	// The local session has its owner lock too.
	if err := m1.activeSession().claim(dir, first.presenceOwner()); err != nil {
		t.Fatalf("the first manager claiming its local session: %v", err)
	}
	if err := m1.activeSession().claim(dir, first.presenceOwner()); err != nil {
		t.Errorf("claiming an owned session again: %v", err)
	}
	if e, ok := ownedElsewhere(m2.activeSession().claim(dir, second.presenceOwner())); !ok || e.session != localSessionID || e.owner.PID != os.Getpid() {
		t.Errorf("the second manager claiming the local session = %+v, want owned elsewhere", e)
	}

	// Once the owner closes it, the session is free to open.
	r1.session.releasePresence()
	if err := m2.open(r2.session, dir, second.presenceOwner()); err != nil {
		t.Fatalf("opening remote:box after its owner closed it: %v", err)
	}
	if _, st := config.WindowOpen(dir, "box"); st.Owner != second.presenceOwner() {
		t.Errorf("remote:box owner = %+v, want the second manager's", st.Owner)
	}
	r2.session.releasePresence()
	m1.activeSession().releasePresence()
}

// An uninstall does not count this process's own sessions as other clients
// of the host (#377): two aliases may reach the same machine.
func TestRemoteUninstallSkipsOwnSessions(t *testing.T) {
	a := NewApp()
	a.prefs = newFilePrefs(seedConfig(t, "client.json", func(c *config.Config) {
		c.Global.Remotes = []config.RemoteEntry{{Alias: "my-server"}, {Alias: "nas"}}
	}))
	a.remote = newRemoteSession(a, "my-server")
	nas := openRemoteSession(newRemoteEntry(a, "nas", false))
	if err := a.sessions().add(nas.session); err != nil {
		t.Fatal(err)
	}

	var got remote.Options
	prev := uninstallRemote
	uninstallRemote = func(_ context.Context, alias string, o remote.Options, _ bool) (remote.UninstallResult, error) {
		if alias == "my-server" {
			got = o
		}
		return remote.UninstallResult{OtherClients: 1}, nil
	}
	t.Cleanup(func() { uninstallRemote = prev })

	if res := a.RemoteUninstall("my-server", false); !res.NeedsConfirm {
		t.Fatalf("RemoteUninstall = %+v", res)
	}
	if got.ClientID != a.remote.clientID {
		t.Errorf("uninstall ran as client %q, want the session's own %q", got.ClientID, a.remote.clientID)
	}
	if !slices.Contains(got.OwnClients, nas.clientID) {
		t.Errorf("own clients = %q, want the nas session's %q among them", got.OwnClients, nas.clientID)
	}
}
