//go:build !gitboxserver

package main

import (
	"context"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/remote"
)

// Hand-off between the window processes of one machine (#388). Each App
// stands for one window process: they share this machine's client config
// and its presence folder, and each holds its locks on files of its own, as
// two processes would. startWindow records the launches instead of
// starting them, and a counting dialer stands for ssh.

// countingDial is a dialer that counts its calls and never connects.
func countingDial(n *atomic.Int32) remoteDialer {
	return func(context.Context, string, remote.Options) (remoteConn, error) {
		n.Add(1)
		return nil, &remote.Error{Code: remote.CodeSSHTimeout, Detail: "the test dialer connects nowhere"}
	}
}

// machine is the client config of one machine, listing the remotes.
func machine(t *testing.T, aliases ...string) string {
	t.Helper()
	return seedConfig(t, "gitbox.json", func(c *config.Config) {
		for _, alias := range aliases {
			c.Global.Remotes = append(c.Global.Remotes, config.RemoteEntry{Alias: alias})
		}
	})
}

// windowProcess is a window process on the machine of path: the main
// window (mode ""), which shows its sessions as tabs; the window of the
// remote alias (mode "remote"); or the Remote hosts window (mode
// "remotes"). Its sessions close with the test.
func windowProcess(t *testing.T, path, mode, alias string) (*App, *recordingSink) {
	t.Helper()
	sink := &recordingSink{}
	a := newTestApp(withEvents(sink), withCfgPath(path))
	a.prefs = newFilePrefs(path)
	a.windowMode = mode
	switch mode {
	case "":
		a.instanceLock = mainLockID(false)
	case "remote":
		a.instanceLock = remoteLockID(alias, false)
		a.remote = newRemoteSession(a, alias)
	case "remotes":
		a.instanceLock = remotesLockID(false)
	}
	t.Cleanup(func() {
		for _, s := range a.sessions().list() {
			if s == a.sessions().defaultSession() {
				s.releasePresence()
				continue
			}
			s.close()
			s.wait()
		}
	})
	return a, sink
}

func sameLaunches(got, want [][]string) bool {
	return slices.EqualFunc(got, want, slices.Equal[[]string])
}

// A host the main window owns as a tab: Connect in the
// Remote hosts window and in another host's window, and a --remote launch,
// all go to the main window with --open-session, and none of them dials.
func TestConnectGoesToTheOwningProcess(t *testing.T) {
	path := machine(t, "box", "nas")
	var dials atomic.Int32
	owner, _ := windowProcess(t, path, "", "")
	if err := owner.claimActive(); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.openSession("remote:box", countingDial(&dials)); err != nil {
		t.Fatalf("the main window opening remote:box: %v", err)
	}
	starts := recordStarts(t, nil)

	hosts, _ := windowProcess(t, path, "remotes", "")
	if res := hosts.ConnectRemote("box"); res.Error != "" {
		t.Fatalf("Connect in the Remote hosts window = %+v", res)
	}
	nas, _ := windowProcess(t, path, "remote", "nas")
	if res := nas.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the window of nas = %+v", res)
	}
	if res := hosts.ShowRemoteLog("box"); res.Error != "" {
		t.Fatalf("Show log in the Remote hosts window = %+v", res)
	}
	launch, _ := windowProcess(t, path, "remote", "box")
	handed, err := launch.handOffLaunch(true)
	if !handed || err != nil {
		t.Fatalf("--remote box beside its owner: handed=%v err=%v", handed, err)
	}

	toOwner := []string{"--open-session", "remote:box"}
	want := [][]string{toOwner, toOwner, append(slices.Clone(toOwner), "--show-log"), append(slices.Clone(toOwner), "--show-log")}
	if got := starts(); !sameLaunches(got, want) {
		t.Errorf("launches = %q, want %q", got, want)
	}
	for _, args := range want {
		if f, err := parseRemoteFlags(args); err != nil || f.openSession != "remote:box" || f.alias != "" {
			t.Errorf("the owner would refuse its own request %q: %+v, %v", args, f, err)
		}
	}
	if n := dials.Load(); n != 1 {
		t.Errorf("the machine dialed box %d times, want once, by its owner", n)
	}
	for _, other := range []*App{hosts, nas, launch} {
		if s, held := other.sessions().session("remote:box"); held && s.presence != nil {
			t.Errorf("another process holds remote:box beside its owner")
		}
	}
	if _, st := config.WindowOpen(config.WindowsDir(path), "box"); st.Owner != owner.presenceOwner() {
		t.Errorf("remote:box owner = %+v, want the main window", st.Owner)
	}
}

// A host nobody owns: Connect goes to the main window, which opens it as a
// tab (#389), and to a window of its own when no main window runs, or when
// the one that runs is of a build without tabs: its presence does not say
// it opens other sessions.
func TestConnectGoesToTheTabWindow(t *testing.T) {
	alone := []string{"--remote", "box", "--open-session", "remote:box"}
	for _, c := range []struct {
		name string
		main string
		want []string
	}{
		{"no main window", "", alone},
		{"a main window without tabs", "earlier", alone},
		{"a main window", "tabs", []string{"--open-session", "remote:box"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := machine(t, "box")
			switch c.main {
			case "tabs":
				main, _ := windowProcess(t, path, "", "")
				if err := main.claimActive(); err != nil {
					t.Fatal(err)
				}
			case "earlier":
				p, err := config.HoldLocal(config.WindowsDir(path), config.PresenceOwner{PID: 1, LockID: mainLockID(false)})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(p.Release)
			}
			starts := recordStarts(t, nil)
			hosts, _ := windowProcess(t, path, "remotes", "")
			if res := hosts.ConnectRemote("box"); res.Error != "" {
				t.Fatalf("Connect = %+v", res)
			}
			if got := starts(); !sameLaunches(got, [][]string{c.want}) {
				t.Errorf("launches = %q, want %q", got, c.want)
			}
		})
	}
}

// A host whose own window owns it: the main window hands Connect to that
// window instead of opening a second connection, and so does the Remote
// hosts window beside the main window. Neither dials.
func TestConnectGoesToTheRemoteWindow(t *testing.T) {
	path := machine(t, "box")
	owner, _ := windowProcess(t, path, "remote", "box")
	if err := owner.claimActive(); err != nil {
		t.Fatal(err)
	}
	starts := recordStarts(t, nil)
	var dials atomic.Int32
	tabs, sink := windowProcess(t, path, "", "")
	if err := tabs.claimActive(); err != nil {
		t.Fatal(err)
	}
	if res := tabs.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the main window = %+v", res)
	}
	// The owner wins over a main window that owns nothing of box.
	hosts, _ := windowProcess(t, path, "remotes", "")
	if res := hosts.ConnectRemote("box"); res.Error != "" {
		t.Fatalf("Connect in the Remote hosts window = %+v", res)
	}
	toWindow := []string{"--remote", "box", "--open-session", "remote:box"}
	if got := starts(); !sameLaunches(got, [][]string{toWindow, toWindow}) {
		t.Errorf("launches = %q, want the window of box twice", got)
	}
	if _, held := tabs.sessions().session("remote:box"); held {
		t.Error("the main window opened a session its own window owns")
	}
	if n := dials.Load(); n != 0 {
		t.Errorf("dialed box %d times beside its owner", n)
	}
	if n := len(sink.named("session:focus")); n != 0 {
		t.Errorf("the main window showed a session it handed over (%d session:focus)", n)
	}
}

// The owner's side: a request that reached the main window's lock opens
// the session as a tab, makes it the active one, tells the window, and
// shows its log on that session's stream. A closed tab reopens as it is,
// over the same connection. A remote window, which has no tabs, opens
// nothing it is asked for, and neither does a launch without a request.
func TestOwnerShowsTheHandedSession(t *testing.T) {
	path := machine(t, "box", "nas")
	var dials atomic.Int32
	starts := recordStarts(t, nil)
	main, sink := windowProcess(t, path, "", "")
	main.openRequested([]string{"--open-session", "remote:box", "--show-log"}, countingDial(&dials))
	s, held := main.sessions().session("remote:box")
	if !held || main.activeSession() != s {
		t.Fatalf("remote:box after the request: held=%v active=%s", held, main.activeSession().id)
	}
	focus := sink.named("session:focus")
	if len(focus) != 1 || focus[0].meta.Session != "" || focus[0].args[0].(SessionDTO).ID != "remote:box" {
		t.Fatalf("session:focus = %+v, want one untagged for remote:box", focus)
	}
	if n := eventsOf(sink, "remote:show-log", "remote:box"); n != 1 {
		t.Errorf("remote:show-log on remote:box = %d, want 1", n)
	}

	// The tab closes; a second request reopens it, with no new connection.
	if err := main.CloseSession("remote:box"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the first dial", func() bool { return dials.Load() == 1 })
	main.openRequested([]string{"--open-session", "remote:box"}, countingDial(&dials))
	if s.closed.Load() || main.activeSession() != s {
		t.Errorf("the closed tab did not reopen as the active session")
	}
	if n := dials.Load(); n != 1 {
		t.Errorf("reopening the closed tab dialed again (%d dials)", n)
	}
	if n := len(sink.named("session:focus")); n != 2 {
		t.Errorf("session:focus = %d, want 2", n)
	}

	nas, quiet := windowProcess(t, path, "remote", "nas")
	nas.openRequested([]string{"--open-session", "remote:box"}, countingDial(&dials))
	main.openRequested([]string{"--show-log"}, countingDial(&dials))
	main.openRequested(nil, countingDial(&dials))
	if _, held := nas.sessions().session("remote:box"); held || len(quiet.named("session:focus")) != 0 {
		t.Error("a remote window opened a requested session")
	}
	if n := len(sink.named("session:focus")); n != 2 {
		t.Errorf("a launch without a request showed a session (%d session:focus)", n)
	}
	if got := starts(); len(got) != 0 {
		t.Errorf("the owner launched %q", got)
	}
}

// A launch's own log request survives a window that listens late (#461):
// domReady opens the requested session and asks for its log before the
// page listens, so that event is lost. The window asks again once it
// listens (ReplayLogRequests), and only then does the request reach it.
// A second replay asks nothing more, a request once the window is heard
// goes out live and only once, a new page (domReady's reset) waits again,
// a session gone meanwhile asks for nothing, and a remote window, which
// has no tabs, holds nothing.
func TestLaunchLogRequestWaitsForTheWindow(t *testing.T) {
	path := machine(t, "box", "nas")
	var dials atomic.Int32
	recordStarts(t, nil)
	main, sink := windowProcess(t, path, "", "")
	logs := func() int { return eventsOf(sink, "remote:show-log", "remote:box") }
	ask := []string{"--open-session", "remote:box", "--show-log"}

	main.openRequested(ask, countingDial(&dials))
	lost := logs()
	if lost != 1 {
		t.Fatalf("remote:show-log on remote:box at launch = %d, want 1", lost)
	}
	main.ReplayLogRequests()
	if n := logs(); n != lost+1 {
		t.Fatalf("remote:show-log on remote:box after the window listens = %d, want %d: the launch's request was lost", n, lost+1)
	}
	main.ReplayLogRequests()
	if n := logs(); n != lost+1 {
		t.Errorf("a second replay asked again (%d remote:show-log, want %d)", n, lost+1)
	}

	main.openRequested(ask, countingDial(&dials))
	main.ReplayLogRequests()
	if n := logs(); n != lost+2 {
		t.Errorf("a request to a window already heard = %d remote:show-log, want %d", n, lost+2)
	}

	main.logs.reset()
	main.openRequested(ask, countingDial(&dials))
	main.ReplayLogRequests()
	if n := logs(); n != lost+4 {
		t.Errorf("a request to a new page = %d remote:show-log, want %d", n, lost+4)
	}

	main.logs.reset()
	main.openRequested(ask, countingDial(&dials))
	if err := main.EndSession("remote:box"); err != nil {
		t.Fatal(err)
	}
	main.ReplayLogRequests()
	if n := logs(); n != lost+5 {
		t.Errorf("a session gone before the window listened asked for its log (%d remote:show-log, want %d)", n, lost+5)
	}

	nas, quiet := windowProcess(t, path, "remote", "nas")
	nas.openRequested([]string{"--open-session", "remote:nas", "--show-log"}, countingDial(&dials))
	before := eventsOf(quiet, "remote:show-log", "")
	if before != 1 {
		t.Fatalf("remote:show-log in the remote window = %d, want 1", before)
	}
	nas.ReplayLogRequests()
	if n := eventsOf(quiet, "remote:show-log", ""); n != before {
		t.Errorf("a remote window held a log request (%d remote:show-log, want %d)", n, before)
	}
}

// A launch of --remote box: beside a window of the same alias it lets
// wails.Run reach that window's lock; beside an owner no window of this
// build has, it refuses without a launch; alone it takes the owner lock.
func TestRemoteLaunchHandOff(t *testing.T) {
	path := machine(t, "box")
	starts := recordStarts(t, nil)
	first, _ := windowProcess(t, path, "remote", "box")
	if handed, err := first.handOffLaunch(false); handed || err != nil {
		t.Fatalf("the first --remote box: handed=%v err=%v", handed, err)
	}
	if _, st := config.WindowOpen(config.WindowsDir(path), "box"); st.Owner != first.presenceOwner() {
		t.Fatalf("remote:box owner = %+v, want the first window", st.Owner)
	}
	second, _ := windowProcess(t, path, "remote", "box")
	if handed, err := second.handOffLaunch(false); handed || err != nil {
		t.Errorf("a second --remote box: handed=%v err=%v, want the single-instance lock to reach the first", handed, err)
	}
	first.activeSession().releasePresence()

	p, err := config.HoldWindow(config.WindowsDir(path), "box", config.PresenceOwner{PID: 1, LockID: "org.example.other"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Release()
	third, _ := windowProcess(t, path, "remote", "box")
	handed, err := third.handOffLaunch(false)
	if !handed || err == nil {
		t.Errorf("--remote box beside an unknown owner: handed=%v err=%v, want a refusal", handed, err)
	}
	if got := starts(); len(got) != 0 {
		t.Errorf("launches = %q, want none", got)
	}
}

// ownerArgs reaches the lock each window takes, in its own mode.
func TestOwnerArgs(t *testing.T) {
	prod := newTestApp()
	test := newTestApp(withCfgPath("/tmp/test/gitbox.json"))
	test.testMode = true
	for _, c := range []struct {
		a     *App
		owner config.PresenceOwner
		want  []string
	}{
		{prod, config.PresenceOwner{LockID: mainLockID(false)}, []string{}},
		{prod, config.PresenceOwner{LockID: mainLockID(false), MultiSession: true}, []string{}},
		{prod, config.PresenceOwner{LockID: remoteLockID("my.box", false)}, []string{"--remote", "my.box"}},
		{test, config.PresenceOwner{LockID: mainLockID(true), MultiSession: true}, []string{"--test-mode"}},
		{test, config.PresenceOwner{LockID: remoteLockID("my.box", true)}, remoteWindowArgs("my.box", true, "/tmp/test/gitbox.json")},
		{test, config.PresenceOwner{LockID: remoteLockID("my", false)}, nil},
		{test, config.PresenceOwner{LockID: mainLockID(false)}, nil},
		{prod, config.PresenceOwner{LockID: remotesLockID(false)}, nil},
		{prod, config.PresenceOwner{LockID: remoteLockID("-oProxyCommand=x", false)}, nil},
		{prod, config.PresenceOwner{}, nil},
	} {
		got, ok := c.a.ownerArgs(c.owner)
		if ok != (c.want != nil) || !slices.Equal(got, c.want) {
			t.Errorf("ownerArgs(%+v) in test mode %v = %q, %v; want %q", c.owner, c.a.testMode, got, ok, c.want)
		}
	}
}

// A remote window's own launch with --show-log (#461), which the main
// window starts in separate windows view: the window opens before its
// connection card listens, so it keeps the request until the card asks
// (ReplayLogRequests). The request then goes out once, on the window's
// own untagged stream, where a request that reaches a running remote
// window goes too (OnSecondInstanceLaunch) and where its card listens. A
// launch without --show-log holds nothing.
func TestRemoteWindowLaunchLogWaitsForItsCard(t *testing.T) {
	path := machine(t, "box")
	recordStarts(t, nil)
	launch := func(args ...string) remoteFlags {
		t.Helper()
		f, err := parseRemoteFlags(args)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}

	plain, quiet := windowProcess(t, path, "remote", "box")
	plain.holdLaunchLog(launch("--remote", "box"))
	plain.ReplayLogRequests()
	if n := len(quiet.named("remote:show-log")); n != 0 {
		t.Errorf("a launch without --show-log asked for the log %d times", n)
	}

	win, sink := windowProcess(t, path, "remote", "box")
	win.holdLaunchLog(launch("--remote", "box", "--open-session", "remote:box", "--show-log"))
	if n := len(sink.named("remote:show-log")); n != 0 {
		t.Fatalf("the launch asked for the log before the card listened (%d)", n)
	}
	win.ReplayLogRequests()
	got := sink.named("remote:show-log")
	if len(got) != 1 {
		t.Fatalf("remote:show-log after the card listens = %d, want 1", len(got))
	}
	emit(win.newOperation(), "remote:show-log", any(nil))
	running := sink.named("remote:show-log")[1]
	if got[0].meta.Session != "" || got[0].meta.Session != running.meta.Session || !got[0].meta.Client {
		t.Errorf("replayed request on session %q (client %v), want the window's untagged stream as a running window's %q (client %v)",
			got[0].meta.Session, got[0].meta.Client, running.meta.Session, running.meta.Client)
	}
	win.ReplayLogRequests()
	if n := len(sink.named("remote:show-log")); n != 2 {
		t.Errorf("a second replay asked again (%d remote:show-log, want 2)", n)
	}
}

// The lock of a user@host remote (#485) reaches its window again through
// ownerArgs, and on Linux it stays a valid D-Bus name: Wails turns '-' and
// '.' into '_' and takes nothing else but letters and digits.
func TestUserAtHostLockID(t *testing.T) {
	prod := newTestApp()
	test := newTestApp(withCfgPath("/tmp/test/gitbox.json"))
	test.testMode = true
	dbusSafe := regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	long := "me@" + strings.Repeat("h", config.MaxRemoteAlias-3)
	for _, alias := range []string{"me@my.box", "first.last@build-box.lan", "_svc@10.0.0.7", long} {
		for _, a := range []*App{prod, test} {
			id := remoteLockID(alias, a.testMode)
			wailsID := "wails_app_" + strings.NewReplacer("-", "_", ".", "_").Replace(id)
			if !dbusSafe.MatchString(wailsID) || len("org."+wailsID+".SingleInstance") > 255 {
				t.Errorf("remoteLockID(%q) = %q is no D-Bus name on Linux", alias, id)
			}
			if strings.HasPrefix(id, remoteLockPrefix) || id == remoteLockID("my.box", a.testMode) {
				t.Errorf("remoteLockID(%q) = %q can meet a plain alias's lock", alias, id)
			}
			got, ok := a.ownerArgs(config.PresenceOwner{LockID: id})
			if want := remoteWindowArgs(alias, a.testMode, a.cfgPath); !ok || !slices.Equal(got, want) {
				t.Errorf("ownerArgs(%q) in test mode %v = %q, %v; want %q", id, a.testMode, got, ok, want)
			}
		}
	}
	if remoteLockID("me@my.box", false) == remoteLockID("me@my.bo", false) {
		t.Error("two aliases share a lock")
	}
	if got := remoteLockID("my.box", false); got != remoteLockPrefix+"my.box" {
		t.Errorf("a plain alias's lock changed: %q", got)
	}
	hexOf := func(s string) string { return remoteUserLockPrefix + hex.EncodeToString([]byte(s)) }
	for _, owner := range []config.PresenceOwner{
		{LockID: remoteUserLockPrefix + "zz"},     // no hex
		{LockID: hexOf("my.box")},                 // no user
		{LockID: hexOf("a@b@my.box")},             // two users
		{LockID: hexOf("me@-oProxyCommand=x")},    // a host read as an option
		{LockID: remoteLockID("me@my.box", true)}, // the other mode
	} {
		if got, ok := prod.ownerArgs(owner); ok {
			t.Errorf("ownerArgs(%q) = %q, want none", owner.LockID, got)
		}
	}
}
