//go:build !gitboxserver

package main

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/rpc"
)

// Several sessions in one process (#386), the main window's default view
// as tabs (#389): the local session and remote ones side by side, the cap
// of maxSessions counting closed tabs, and a closed tab's lifetime.

// multiSessionApp is a main window whose client preferences list the
// remotes aliases. Its extra sessions close with the test.
func multiSessionApp(t *testing.T, aliases ...string) (*App, *recordingSink, string) {
	t.Helper()
	path := seedConfig(t, "client.json", func(c *config.Config) {
		for _, alias := range aliases {
			c.Global.Remotes = append(c.Global.Remotes, config.RemoteEntry{Alias: alias})
		}
	})
	sink := &recordingSink{}
	a := newTestApp(withEvents(sink), withCfgPath(path))
	a.prefs = newFilePrefs(path)
	t.Cleanup(func() {
		for _, s := range a.sessions().list()[1:] {
			s.close()
			s.wait()
		}
	})
	return a, sink, path
}

// waitUntil polls cond for up to ten seconds.
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// eventsOf counts the events called name that reached the window tagged
// with session ("" is the default session).
func eventsOf(sink *recordingSink, name, session string) int {
	n := 0
	for _, e := range sink.named(name) {
		if e.meta.Session == session {
			n++
		}
	}
	return n
}

// fleetStandIn stands in for a host's fetch-all: it counts its runs, emits
// the run's events and, with hold set, waits for hold to close before the
// last one.
type fleetStandIn struct {
	runs    atomic.Int32
	started chan struct{}
	hold    chan struct{}
}

func newFleetStandIn(held bool) *fleetStandIn {
	f := &fleetStandIn{started: make(chan struct{}, 16)}
	if held {
		f.hold = make(chan struct{})
	}
	return f
}

func (f *fleetStandIn) prepare(host *headlessShell, srv *rpc.Server) {
	srv.Handlers["RunFleetCheck"] = rpc.Func(func(ctx context.Context, name string) error {
		if name != taskFetch {
			return nil
		}
		f.runs.Add(1)
		op := host.newOperation()
		emit(op, "fetch:allstart", any(nil))
		select {
		case f.started <- struct{}{}:
		default:
		}
		if f.hold != nil {
			select {
			case <-f.hold:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		emit(op, "fetch:alldone", fetchAllDoneDTO{})
		return nil
	})
}

// openConnected opens the remote session id through dial and waits until
// it is connected.
func openConnected(t *testing.T, a *App, id string, dial remoteDialer) *managedSession {
	t.Helper()
	if _, err := a.openSession(id, dial); err != nil {
		t.Fatalf("opening %s: %v", id, err)
	}
	s, _ := a.sessions().session(id)
	waitUntil(t, id+" connected", func() bool { return s.remoteInfo().State == remoteConnected })
	return s
}

// Tabs are the main window's default (#389): a fresh main window reports
// them, says so to other processes, and OpenSession goes on to the session
// itself. A window without tabs, such as a remote one, opens no session
// beside its default one, and says so in the user's language.
func TestTabsAreTheMainWindowDefault(t *testing.T) {
	if fresh := NewApp(); !fresh.MultiSessionEnabled() || !fresh.presenceOwner().MultiSession {
		t.Fatal("a fresh main window does not show its sessions as tabs")
	}
	a, _, _ := dispatchApp(t)
	if _, err := a.OpenSession("remote:nope"); codeOf(err) != "remote.unknown_alias" {
		t.Errorf("opening an unconfigured remote in the main window = %v, want remote.unknown_alias", err)
	}
	for _, mode := range []string{"remote", "remotes", "terminals"} {
		a.windowMode = mode
		if a.MultiSessionEnabled() || a.presenceOwner().MultiSession {
			t.Errorf("the %s window reports tabs", mode)
		}
	}
	a.windowMode = "remote"
	_, err := a.OpenSession("remote:r1")
	if codeOf(err) != "session.unknown" || !isWindowJSON(a.formatError(err)) {
		t.Errorf("opening remote:r1 in a window without tabs = %v (%v), want session.unknown with its code", err, a.formatError(err))
	}
	if list := a.ListSessions(); len(list) != 1 || list[0].ID != localSessionID {
		t.Errorf("sessions after the refusal: %+v", list)
	}
	if _, err := a.OpenSession(localSessionID); err != nil {
		t.Errorf("showing the open default session = %v", err)
	}
}

// The cap counts every session, closed tabs still alive included: at the
// cap the oldest closed tab closes for good to make room, and with none
// the open fails with session.limit, a code the window translates.
func TestTheSessionCapCountsClosedTabs(t *testing.T) {
	a, _, _ := multiSessionApp(t)
	m := a.sessions()
	m.closedFor = time.Hour
	add := func(alias string) error {
		return m.add(openRemoteSession(newRemoteEntry(a, alias, false)).session)
	}
	for i := range maxSessions - 1 {
		if err := add(fmt.Sprintf("h%d", i)); err != nil {
			t.Fatalf("adding session %d: %v", i+2, err)
		}
	}
	err := add("extra")
	var refusal *sessionRefusal
	if !errors.As(err, &refusal) || codeOf(err) != "session.limit" || !isWindowJSON(a.formatError(err)) {
		t.Fatalf("a ninth session = %v (%v), want session.limit with its code", err, a.formatError(err))
	}
	if n := len(a.ListSessions()); n != maxSessions {
		t.Fatalf("%d sessions after the refusal, want %d", n, maxSessions)
	}

	// Closed tabs still count; the one closed first goes first.
	first, _ := m.session("remote:h3")
	for _, id := range []string{"remote:h3", "remote:h1"} {
		if err := a.CloseSession(id); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	closed := map[string]bool{}
	for _, d := range a.ListSessions() {
		closed[d.ID] = d.Closed
	}
	if len(closed) != maxSessions || !closed["remote:h3"] || !closed["remote:h1"] || closed["remote:h2"] {
		t.Fatalf("after closing two tabs: %+v", a.ListSessions())
	}
	if err := add("extra"); err != nil {
		t.Fatalf("a session beside a closed tab: %v", err)
	}
	if _, ok := m.session("remote:h3"); ok || first.lifetime().Err() == nil {
		t.Error("the oldest closed tab was not closed for good")
	}
	if s, ok := m.session("remote:h1"); !ok || !s.closed.Load() {
		t.Error("the newer closed tab did not stay alive")
	}
	if err := add("extra2"); err != nil {
		t.Fatalf("a session beside the last closed tab: %v", err)
	}
	if _, ok := m.session("remote:h1"); ok {
		t.Error("the last closed tab did not make room")
	}
	if err := add("extra3"); codeOf(err) != "session.limit" {
		t.Errorf("a ninth session with every tab open = %v, want session.limit", err)
	}
	if n := len(a.ListSessions()); n != maxSessions {
		t.Errorf("%d sessions, want %d", n, maxSessions)
	}
}

// A closed tab keeps its session, connection and owner lock for its
// lifetime: reopening it then reuses them; past it, the session closes for
// good and lets other processes have it.
func TestAClosedTabLivesForItsLifetime(t *testing.T) {
	a, _, path := multiSessionApp(t, "r1")
	m := a.sessions()
	m.closedFor = 150 * time.Millisecond
	dial, dials, _ := pipeServer(t, contractConfig(t))
	s := openConnected(t, a, "remote:r1", dial)

	if err := a.CloseSession("remote:r1"); err != nil {
		t.Fatal(err)
	}
	if a.activeSession().id != localSessionID {
		t.Errorf("closing the active tab left %s active", a.activeSession().id)
	}
	if list := a.ListSessions(); len(list) != 2 || !list[1].Closed || list[1].State != remoteConnected {
		t.Errorf("a closed tab is listed as %+v, want closed and still connected", list)
	}
	if out, err := a.SessionCall("remote:r1", "GetConfigPath", nil); err != nil || out == "" {
		t.Errorf("a call on the closed tab's session = %v, %v", out, err)
	}
	if open, _ := config.WindowOpen(config.WindowsDir(path), "r1"); !open {
		t.Error("a closed tab gave up its owner lock")
	}

	got, err := a.openSession("remote:r1", dial)
	if again, _ := m.session("remote:r1"); err != nil || again != s || got.Closed || dials() != 1 {
		t.Fatalf("reopening the closed tab: %+v, %v after %d dials; want the same session", got, err, dials())
	}
	time.Sleep(3 * m.closedFor)
	if _, ok := m.session("remote:r1"); !ok || s.lifetime().Err() != nil {
		t.Fatal("a reopened tab closed at the end of its earlier lifetime")
	}

	if err := a.CloseSession("remote:r1"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the closed tab to end", func() bool { _, ok := m.session("remote:r1"); return !ok })
	if s.lifetime().Err() == nil {
		t.Error("the expired tab's lifetime is still running")
	}
	waitUntil(t, "the owner lock to go", func() bool { open, _ := config.WindowOpen(config.WindowsDir(path), "r1"); return !open })
	if _, err := a.SessionCall("remote:r1", "GetConfigPath", nil); codeOf(err) != "session.closed" {
		t.Errorf("a call after the tab's lifetime = %v, want session.closed", err)
	}
}

// The ✕ of a host's tab ends its session at once (#474): EndSession
// refuses the default session, ends a remote one with its connection and
// owner lock, and does nothing for a session that is not open. The pill
// keeps CloseSession, which still keeps the session for its lifetime.
func TestEndSessionDisconnectsAtOnce(t *testing.T) {
	a, _, path := multiSessionApp(t, "r1")
	dial, _, _ := pipeServer(t, contractConfig(t))

	if err := a.EndSession(localSessionID); codeOf(err) != "session.pinned" {
		t.Errorf("ending the default session = %v, want session.pinned", err)
	}

	s := openConnected(t, a, "remote:r1", dial)
	if err := a.EndSession("remote:r1"); err != nil {
		t.Fatal(err)
	}
	if s.lifetime().Err() == nil {
		t.Error("ending remote:r1 left its lifetime running")
	}
	if _, open := a.sessions().session("remote:r1"); open || a.activeSession().id != localSessionID || len(a.ListSessions()) != 1 {
		t.Errorf("after ending remote:r1: sessions %+v, active %s", a.ListSessions(), a.activeSession().id)
	}
	if open, _ := config.WindowOpen(config.WindowsDir(path), "r1"); open {
		t.Error("ending remote:r1 kept its owner lock")
	}
	if _, err := a.SessionCall("remote:r1", "GetConfigPath", nil); codeOf(err) != "session.closed" {
		t.Errorf("a call on the ended session = %v, want session.closed", err)
	}
	if err := a.EndSession("remote:r1"); err != nil {
		t.Errorf("ending a session that is not open = %v, want nothing", err)
	}

	// In pill view the pill's close keeps the session, as before.
	a.loadViewMode(viewPill)
	s = openConnected(t, a, "remote:r1", dial)
	if err := a.CloseSession("remote:r1"); err != nil {
		t.Fatal(err)
	}
	if list := a.ListSessions(); len(list) != 2 || !list[1].Closed || list[1].State != remoteConnected || s.lifetime().Err() != nil {
		t.Errorf("the pill's close left %+v, want the session closed and still connected", list)
	}
}

// RunTask and RemoteInfo answer for a session: SessionCall runs them on
// the session it names, with the binding's own signature, and the App
// bindings on the default session, whichever session is active.
func TestSessionWindowCallsRunOnTheirSession(t *testing.T) {
	a, _, _ := multiSessionApp(t, "r1")
	r := openRemoteSession(newRemoteEntry(a, "r1", false))
	if err := a.sessions().add(r.session); err != nil {
		t.Fatal(err)
	}
	app := reflect.TypeFor[*App]()
	for name := range sessionWindowMethods {
		if methodClass[name].Class != classLocal {
			t.Errorf("%s is %s, want a LOCAL binding", name, methodClass[name].Class)
		}
		am, ok := app.MethodByName(name)
		if !ok {
			t.Errorf("%s is not a binding", name)
			continue
		}
		fn := reflect.TypeOf(a.windowCall(r.session, name))
		same := fn != nil && am.Type.NumIn() == fn.NumIn()+1 && am.Type.NumOut() == fn.NumOut()
		for i := 0; same && i < fn.NumIn(); i++ {
			same = am.Type.In(i+1) == fn.In(i)
		}
		for i := 0; same && i < fn.NumOut(); i++ {
			same = am.Type.Out(i) == fn.Out(i)
		}
		if !same {
			t.Errorf("App.%s is %v but its session call is %v", name, am.Type, fn)
		}
	}

	a.sessions().setActive("remote:r1")
	if st := a.RemoteInfo(); st.Alias != "" || st.State != remoteDisconnected {
		t.Errorf("App.RemoteInfo with remote:r1 active = %+v, want the local default's", st)
	}
	out, err := a.SessionCall("remote:r1", "RemoteInfo", nil)
	if st, ok := out.(RemoteStateDTO); err != nil || !ok || st.Alias != "r1" {
		t.Errorf("SessionCall(remote:r1, RemoteInfo) = %+v, %v", out, err)
	}
	if _, err := a.SessionCall("remote:r1", "RunTask", []any{retryConnectionTask + "acct"}); !errors.Is(err, errTaskOffline) {
		t.Errorf("a retry on the disconnected remote:r1 = %v, want offline", err)
	}
}

// With the flag, the local session and two remote sessions run in one
// process (#386, AC). A fetch in one reaches only that session's host and
// comes back tagged with it; a long fetch in one completes there while
// another is active; a session in the background keeps running its
// periodic checks and receiving their events.
func TestThreeSessionsInOneProcess(t *testing.T) {
	a, sink, _ := multiSessionApp(t, "r1", "r2")
	hostA, hostB := newFleetStandIn(false), newFleetStandIn(true)
	dialA, _, _ := pipeServer(t, contractConfig(t), hostA.prepare)
	dialB, _, _ := pipeServer(t, contractConfig(t), hostB.prepare)
	openConnected(t, a, "remote:r1", dialA)
	r2 := openConnected(t, a, "remote:r2", dialB)
	if _, err := a.OpenSession(localSessionID); err != nil || a.activeSession().id != localSessionID {
		t.Fatalf("showing the local session: %v", err)
	}
	if list := a.ListSessions(); len(list) != 3 {
		t.Fatalf("sessions %+v, want local, remote:r1 and remote:r2", list)
	}
	alldone := func(session string) int { return eventsOf(sink, "fetch:alldone", session) }

	// A fetch in remote:r1 affects only remote:r1.
	if _, err := a.SessionCall("remote:r1", "RunTask", []any{taskFetch}); err != nil {
		t.Fatalf("fetch on remote:r1: %v", err)
	}
	waitUntil(t, "remote:r1's fetch events", func() bool { return alldone("remote:r1") == 1 })
	if hostA.runs.Load() != 1 || hostB.runs.Load() != 0 || alldone("remote:r2") != 0 || alldone("") != 0 {
		t.Fatalf("a fetch on remote:r1 ran %d/%d times on the hosts and reached r2 %d, local %d times",
			hostA.runs.Load(), hostB.runs.Load(), alldone("remote:r2"), alldone(""))
	}

	// A long fetch in remote:r2 completes there while remote:r1 is active.
	done := make(chan error, 1)
	go func() {
		_, err := a.SessionCall("remote:r2", "RunTask", []any{taskFetch})
		done <- err
	}()
	select {
	case <-hostB.started:
	case <-time.After(10 * time.Second):
		t.Fatal("remote:r2's fetch did not start")
	}
	if _, err := a.OpenSession("remote:r1"); err != nil || a.activeSession().id != "remote:r1" {
		t.Fatalf("showing remote:r1: %v", err)
	}
	close(hostB.hold)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("remote:r2's fetch: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("remote:r2's fetch did not complete")
	}
	waitUntil(t, "remote:r2's fetch events", func() bool { return alldone("remote:r2") == 1 })
	if hostA.runs.Load() != 1 || alldone("remote:r1") != 1 {
		t.Errorf("remote:r2's fetch reached remote:r1: %d runs, %d events", hostA.runs.Load(), alldone("remote:r1"))
	}

	// remote:r2, in the background, keeps fetching on its own interval and
	// receiving the events.
	r2.scheduler().setFleetInterval(20 * time.Millisecond)
	waitUntil(t, "remote:r2's periodic fetches", func() bool { return hostB.runs.Load() >= 4 && alldone("remote:r2") >= 4 })
	r2.scheduler().setFleetInterval(0)
	if a.activeSession().id != "remote:r1" || hostA.runs.Load() != 1 || alldone("remote:r1") != 1 || alldone("") != 0 {
		t.Errorf("remote:r2's periodic fetches reached another session: active %s, r1 %d runs, %d events, local %d events",
			a.activeSession().id, hostA.runs.Load(), alldone("remote:r1"), alldone(""))
	}
}
