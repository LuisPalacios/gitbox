//go:build !gitboxserver

package main

import (
	"context"
	"slices"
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
// window (mode ""), with --multi-session when multi is set; the window of
// the remote alias (mode "remote"); or the Remote hosts window (mode
// "remotes"). Its sessions close with the test.
func windowProcess(t *testing.T, path, mode, alias string, multi bool) (*App, *recordingSink) {
	t.Helper()
	sink := &recordingSink{}
	a := newTestApp(withEvents(sink), withCfgPath(path))
	a.prefs = newFilePrefs(path)
	a.windowMode = mode
	a.multiSession = multi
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

// A host the main window of --multi-session owns as a tab: Connect in the
// Remote hosts window and in another host's window, and a --remote launch,
// all go to the main window with --open-session, and none of them dials.
func TestConnectGoesToTheOwningProcess(t *testing.T) {
	path := machine(t, "box", "nas")
	var dials atomic.Int32
	owner, _ := windowProcess(t, path, "", "", true)
	if err := owner.claimActive(); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.openSession("remote:box", countingDial(&dials)); err != nil {
		t.Fatalf("the main window opening remote:box: %v", err)
	}
	starts := recordStarts(t, nil)

	hosts, _ := windowProcess(t, path, "remotes", "", false)
	if res := hosts.ConnectRemote("box"); res.Error != "" {
		t.Fatalf("Connect in the Remote hosts window = %+v", res)
	}
	nas, _ := windowProcess(t, path, "remote", "nas", false)
	if res := nas.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the window of nas = %+v", res)
	}
	if res := hosts.ShowRemoteLog("box"); res.Error != "" {
		t.Fatalf("Show log in the Remote hosts window = %+v", res)
	}
	launch, _ := windowProcess(t, path, "remote", "box", false)
	handed, err := launch.handOffLaunch(true)
	if !handed || err != nil {
		t.Fatalf("--remote box beside its owner: handed=%v err=%v", handed, err)
	}

	toOwner := []string{"--multi-session", "--open-session", "remote:box"}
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

// A host nobody owns: Connect goes to the main window when it runs with
// --multi-session, and to a window of its own otherwise, as before.
func TestConnectGoesToTheTabWindow(t *testing.T) {
	alone := []string{"--remote", "box", "--open-session", "remote:box"}
	for _, c := range []struct {
		name  string
		main  bool
		multi bool
		want  []string
	}{
		{"no main window", false, false, alone},
		{"a main window without tabs", true, false, alone},
		{"a main window with tabs", true, true, []string{"--multi-session", "--open-session", "remote:box"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := machine(t, "box")
			if c.main {
				main, _ := windowProcess(t, path, "", "", c.multi)
				if err := main.claimActive(); err != nil {
					t.Fatal(err)
				}
			}
			starts := recordStarts(t, nil)
			hosts, _ := windowProcess(t, path, "remotes", "", false)
			if res := hosts.ConnectRemote("box"); res.Error != "" {
				t.Fatalf("Connect = %+v", res)
			}
			if got := starts(); !sameLaunches(got, [][]string{c.want}) {
				t.Errorf("launches = %q, want %q", got, c.want)
			}
		})
	}
}

// A host whose own window owns it: the main window of --multi-session hands
// Connect to that window instead of opening a second connection, and so do
// the main window without tabs and the Remote hosts window beside a main
// window with tabs. None dials.
func TestConnectGoesToTheRemoteWindow(t *testing.T) {
	path := machine(t, "box")
	owner, _ := windowProcess(t, path, "remote", "box", false)
	if err := owner.claimActive(); err != nil {
		t.Fatal(err)
	}
	starts := recordStarts(t, nil)
	var dials atomic.Int32
	tabs, sink := windowProcess(t, path, "", "", true)
	if err := tabs.claimActive(); err != nil {
		t.Fatal(err)
	}
	if res := tabs.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the main window with tabs = %+v", res)
	}
	plain, _ := windowProcess(t, path, "", "", false)
	if res := plain.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the main window = %+v", res)
	}
	// The owner wins over a main window with tabs that owns nothing of box.
	hosts, _ := windowProcess(t, path, "remotes", "", false)
	if res := hosts.ConnectRemote("box"); res.Error != "" {
		t.Fatalf("Connect in the Remote hosts window = %+v", res)
	}
	toWindow := []string{"--remote", "box", "--open-session", "remote:box"}
	if got := starts(); !sameLaunches(got, [][]string{toWindow, toWindow, toWindow}) {
		t.Errorf("launches = %q, want the window of box three times", got)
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
// over the same connection. Without --multi-session, or without a request,
// nothing opens.
func TestOwnerShowsTheHandedSession(t *testing.T) {
	path := machine(t, "box")
	var dials atomic.Int32
	starts := recordStarts(t, nil)
	main, sink := windowProcess(t, path, "", "", true)
	main.openRequested([]string{"--multi-session", "--open-session", "remote:box", "--show-log"}, countingDial(&dials))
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

	plain, quiet := windowProcess(t, path, "", "", false)
	plain.openRequested([]string{"--open-session", "remote:box"}, countingDial(&dials))
	plain.openRequested([]string{"--show-log"}, countingDial(&dials))
	plain.openRequested(nil, countingDial(&dials))
	if _, held := plain.sessions().session("remote:box"); held || len(quiet.named("session:focus")) != 0 {
		t.Error("a main window without --multi-session opened a requested session")
	}
	if got := starts(); len(got) != 0 {
		t.Errorf("the owner launched %q", got)
	}
}

// A launch of --remote box: beside a window of the same alias it lets
// wails.Run reach that window's lock; beside an owner no window of this
// build has, it refuses without a launch; alone it takes the owner lock.
func TestRemoteLaunchHandOff(t *testing.T) {
	path := machine(t, "box")
	starts := recordStarts(t, nil)
	first, _ := windowProcess(t, path, "remote", "box", false)
	if handed, err := first.handOffLaunch(false); handed || err != nil {
		t.Fatalf("the first --remote box: handed=%v err=%v", handed, err)
	}
	if _, st := config.WindowOpen(config.WindowsDir(path), "box"); st.Owner != first.presenceOwner() {
		t.Fatalf("remote:box owner = %+v, want the first window", st.Owner)
	}
	second, _ := windowProcess(t, path, "remote", "box", false)
	if handed, err := second.handOffLaunch(false); handed || err != nil {
		t.Errorf("a second --remote box: handed=%v err=%v, want the single-instance lock to reach the first", handed, err)
	}
	first.activeSession().releasePresence()

	p, err := config.HoldWindow(config.WindowsDir(path), "box", config.PresenceOwner{PID: 1, LockID: "org.example.other"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Release()
	third, _ := windowProcess(t, path, "remote", "box", false)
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
		{prod, config.PresenceOwner{LockID: mainLockID(false), MultiSession: true}, []string{"--multi-session"}},
		{prod, config.PresenceOwner{LockID: remoteLockID("my.box", false)}, []string{"--remote", "my.box"}},
		{test, config.PresenceOwner{LockID: mainLockID(true), MultiSession: true}, []string{"--test-mode", "--multi-session"}},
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
