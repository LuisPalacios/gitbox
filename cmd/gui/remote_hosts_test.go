//go:build !gitboxserver

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/remote"
)

// recordStarts replaces startWindow and returns the argument lists it got.
func recordStarts(t *testing.T, fail error) func() [][]string {
	t.Helper()
	var mu sync.Mutex
	var got [][]string
	prev := startWindow
	startWindow = func(args []string) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, slices.Clone(args))
		return fail
	}
	t.Cleanup(func() { startWindow = prev })
	return func() [][]string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

// remoteHostsApp is a local window's App with the given remotes in its
// config file.
func remoteHostsApp(t *testing.T, remotes ...config.RemoteEntry) (*App, string) {
	t.Helper()
	path := seedConfig(t, "gitbox.json", func(c *config.Config) {
		c.Global.Remotes = remotes
	})
	return newTestApp(withCfg(loadConfig(t, path)), withCfgPath(path), withCfgLoaded()), path
}

// ListRemotes reads the file each time, so a remote another window added
// shows at once, and it says which remotes have a window open (#330).
func TestListRemotesFreshAndOpen(t *testing.T) {
	a, path := remoteHostsApp(t, config.RemoteEntry{Alias: "my-server"})
	// Another process adds a remote with the facts of its last connection.
	if _, err := config.UpdateFile(path, func(c *config.Config) error {
		c.Global.Remotes = append(c.Global.Remotes, config.RemoteEntry{Alias: "nas",
			ServerOS: "linux", ServerArch: "arm64", ServerVersion: "v2.9.0", LastConnected: "2026-11-22T10:00:00Z"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	list := a.ListRemotes()
	if list.Current != "" || len(list.Remotes) != 2 {
		t.Fatalf("ListRemotes after another writer = %+v", list)
	}
	want := RemoteEntryDTO{Alias: "nas", ServerOS: "linux", ServerArch: "arm64", ServerVersion: "v2.9.0", LastConnected: "2026-11-22T10:00:00Z"}
	if list.Remotes[1] != want {
		t.Errorf("nas = %+v, want %+v", list.Remotes[1], want)
	}

	// The embedded manager can act on the externally added entry as soon
	// as it appears, while the main window still has its older config.
	if res := a.SetRemoteEditor("nas", "code"); res.Error != "" {
		t.Fatalf("SetRemoteEditor on an externally added host = %+v", res)
	}
	if got := loadConfig(t, path).Global.Remotes[1].Editor; got != "code" {
		t.Errorf("saved editor for nas = %q, want code", got)
	}

	// A running window of my-server marks it open with its state.
	p, err := config.HoldWindow(config.WindowsDir(path), "my-server", config.PresenceOwner{PID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetState(config.PresenceState{State: remoteConnecting, Waiting: "1password"}); err != nil {
		t.Fatal(err)
	}
	if got := a.ListRemotes().Remotes[0]; !got.Open || got.State != remoteConnecting || got.Waiting != "1password" {
		t.Errorf("my-server with its window open and waiting for 1Password = %+v", got)
	}
	p.Release()
	if got := a.ListRemotes().Remotes[0]; got.Open || got.State != "" {
		t.Errorf("my-server after its window closed = %+v", got)
	}
}

// A remote window records its presence and state for the others, and the
// host's facts in its entry, when it connects (#330).
func TestRemoteWindowPresenceAndFacts(t *testing.T) {
	dial, _, _ := pipeServer(t, contractConfig(t))
	a, sink := remoteApp(t, dial)
	prefsFile := a.prefs.(*filePrefs).path
	a.cfgPath = prefsFile
	dir := config.WindowsDir(prefsFile)
	a.events = sink

	if err := a.claimActive(); err != nil {
		t.Fatal(err)
	}
	if open, state := config.WindowOpen(dir, "my-server"); !open || state.State != remoteDisconnected {
		t.Fatalf("before connecting: open=%v state=%+v", open, state)
	}
	before := time.Now().Add(-time.Second)
	a.remote.start()
	st := waitState(t, a, remoteConnected)
	if open, state := config.WindowOpen(dir, "my-server"); !open || state.State != remoteConnected || state.Waiting != "" {
		t.Errorf("connected: open=%v state=%+v", open, state)
	}
	entry, ok := findRemote(loadConfig(t, prefsFile).Global.Remotes, "my-server")
	if !ok || entry.ServerOS != st.ServerOS || entry.ServerArch != st.ServerArch || entry.ServerVersion != st.ServerVersion || entry.ServerOS == "" {
		t.Fatalf("facts on disk = %+v, state %+v", entry, st)
	}
	when, err := time.Parse(time.RFC3339, entry.LastConnected)
	if err != nil || when.Before(before.Truncate(time.Second)) {
		t.Errorf("last_connected = %q (%v)", entry.LastConnected, err)
	}
	list := a.ListRemotes()
	if list.Current != "my-server" || len(list.Remotes) != 1 || !list.Remotes[0].Open || list.Remotes[0].State != remoteConnected {
		t.Errorf("ListRemotes in the remote window = %+v", list)
	}

	a.RemoteDisconnect()
	waitState(t, a, remoteDisconnected)
	if _, state := config.WindowOpen(dir, "my-server"); state.State != remoteDisconnected {
		t.Errorf("after disconnect: state=%+v", state)
	}
	a.remote.session.releasePresence()
	if open, _ := config.WindowOpen(dir, "my-server"); open {
		t.Error("still open after the window released its presence")
	}
}

func TestListSSHHosts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a, _ := remoteHostsApp(t, config.RemoteEntry{Alias: "my-server"})
	if got := a.ListSSHHosts(); got == nil || len(got) != 0 {
		t.Errorf("without an ssh configuration = %#v, want an empty list", got)
	}
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte("Host my-server my-server.example.org\nHost *\nHost nas nas.example.org 192.0.2.5\nHost build-box\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []SSHHostDTO{{Alias: "nas", Names: []string{"nas", "nas.example.org", "192.0.2.5"}}, {Alias: "build-box", Names: []string{"build-box"}}}
	got := a.ListSSHHosts()
	if !slices.EqualFunc(got, want, func(x, y SSHHostDTO) bool { return x.Alias == y.Alias && slices.Equal(x.Names, y.Names) }) {
		t.Errorf("ListSSHHosts = %+v, want one line per Host entry not added yet: %+v", got, want)
	}
}

// A request in the main window, even while a remote tab is active, stays
// in that process. The renderer can consume it after mounting, or when
// the untagged window event arrives. Repeated reads do not replay it.
func TestManageRemotesRequests(t *testing.T) {
	a, sink, _ := multiSessionApp(t, "box")
	dial, _, _ := pipeServer(t, contractConfig(t))
	starts := recordStarts(t, nil)
	if a.TakeManageRemotesRequest() {
		t.Fatal("a normal launch requested Remote hosts")
	}
	cold := []string{"--remotes-window"}
	flags, err := parseRemoteFlags(cold)
	if err != nil {
		t.Fatal(err)
	}
	a.rememberMainLaunch(cold, flags)
	if !a.TakeManageRemotesRequest() {
		t.Fatal("a cold launch lost the Remote hosts request")
	}
	a.openRequested(a.launchArgs, dial)
	if a.TakeManageRemotesRequest() {
		t.Fatal("a renderer reload replayed the cold launch")
	}
	openConnected(t, a, "remote:box", dial)
	if res := a.OpenRemotesWindow(); res.Error != "" {
		t.Fatalf("OpenRemotesWindow = %+v", res)
	}
	for i := 1; i <= 2; i++ {
		events := sink.named("remote:manage")
		if len(events) != i || events[i-1].meta.Session != "" || !events[i-1].meta.Client {
			t.Fatalf("remote:manage = %+v, want an untagged local event", events)
		}
		if !a.TakeManageRemotesRequest() || a.TakeManageRemotesRequest() {
			t.Fatal("a Remote hosts request must be consumed exactly once")
		}
		if i == 1 {
			a.openRequested([]string{"--remotes-window", "--test-mode"}, dial)
		}
	}
	if got := starts(); len(got) > 0 {
		t.Errorf("the main window started another process: %q", got)
	}
}

// An explicit remote window sends the legacy argument to the matching
// main instance. A cold test instance prepares its own isolated fixture.
func TestRemoteWindowForwardsManageRemotes(t *testing.T) {
	win, _ := windowProcess(t, machine(t, "box"), "remote", "box")
	starts := recordStarts(t, nil)
	for _, testMode := range []bool{false, true} {
		win.testMode = testMode
		if res := win.OpenRemotesWindow(); res.Error != "" || win.TakeManageRemotesRequest() {
			t.Fatalf("remote window in test mode %v: OpenRemotesWindow = %+v", testMode, res)
		}
	}
	want := [][]string{{"--remotes-window"}, {"--remotes-window", "--test-mode"}}
	if got := starts(); !sameLaunches(got, want) {
		t.Errorf("forwarded arguments = %q, want %q", got, want)
	}
}

// The integrated manager probes with its own client identity. Both the
// selected host's tab and other tabs remain live during confirmation, and
// forgetting the selected entry changes only the client preferences.
func TestManageRemotesPreservesOpenSessions(t *testing.T) {
	a, _, path := multiSessionApp(t, "box", "nas")
	dial, _, _ := pipeServer(t, contractConfig(t))
	box := openConnected(t, a, "remote:box", dial)
	nas := openConnected(t, a, "remote:nas", dial)
	if _, err := a.OpenSession(localSessionID); err != nil {
		t.Fatal(err)
	}
	prev := uninstallRemote
	t.Cleanup(func() { uninstallRemote = prev })
	uninstallRemote = func(_ context.Context, alias string, opts remote.Options, force bool) (remote.UninstallResult, error) {
		if alias != "box" || force || opts.ClientID == "" || opts.ClientID == box.remote.clientID || opts.ClientID == nas.remote.clientID || len(opts.OwnClients) != 0 {
			t.Fatalf("uninstall probe for %q excluded a live tab or skipped confirmation", alias)
		}
		return remote.UninstallResult{OtherClients: 2}, nil
	}
	if got := a.RemoteUninstall("box", false); !got.NeedsConfirm || got.OtherClients != 2 || got.Done {
		t.Fatalf("RemoteUninstall = %+v, want confirmation for two clients", got)
	}
	if res := a.RemoveRemote("box"); res.Error != "" {
		t.Fatalf("RemoveRemote = %+v", res)
	}
	if got := loadConfig(t, path).Global.Remotes; len(got) != 1 || got[0].Alias != "nas" {
		t.Errorf("remaining host entries = %+v, want nas", got)
	}
	for _, tab := range []*managedSession{box, nas} {
		if tab.remoteInfo().State != remoteConnected {
			t.Errorf("%s is no longer connected", tab.id)
		}
	}
}

func TestRemoteHostsWindowBindings(t *testing.T) {
	starts := recordStarts(t, nil)
	// A remote that is not configured starts nothing.
	none, _ := remoteHostsApp(t)
	if res := none.ShowRemoteLog("my-server"); res.Hint != "error.remote.unknown_alias" {
		t.Errorf("ShowRemoteLog of an unknown remote = %+v", res)
	}
	if len(starts()) != 0 {
		t.Fatalf("a refused call started a window: %q", starts())
	}

	a, path := remoteHostsApp(t, config.RemoteEntry{Alias: "my-server"})
	a.testMode = true
	if res := a.OpenRemotesWindow(); res.Error != "" {
		t.Fatalf("OpenRemotesWindow = %+v", res)
	}
	if res := a.ShowRemoteLog("nope"); res.Hint != "error.remote.unknown_alias" {
		t.Errorf("ShowRemoteLog of an unknown alias = %+v", res)
	}
	if res := a.ShowRemoteLog("my-server"); res.Hint != "error.remote.window_closed" {
		t.Errorf("ShowRemoteLog without an open window = %+v", res)
	}
	p, err := config.HoldWindow(config.WindowsDir(path), "my-server", config.PresenceOwner{PID: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Release()
	if res := a.ShowRemoteLog("my-server"); res.Error != "" {
		t.Errorf("ShowRemoteLog with the window open = %+v", res)
	}
	if res := a.ShowLocalWindow(); res.Error != "" {
		t.Errorf("ShowLocalWindow = %+v", res)
	}
	want := [][]string{
		// An owner that recorded no lock is reached as before, with the
		// session request of #388.
		append(remoteWindowArgs("my-server", true, path), "--open-session", "remote:my-server", "--show-log"),
		{"--test-mode"},
	}
	if got := starts(); !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("started windows = %q, want %q", got, want)
	}
	if f, err := parseRemoteFlags(want[0]); err != nil || !f.showLog {
		t.Errorf("the remote window would refuse the log request %q: %+v, %v", want[0], f, err)
	}

	// A failed start reaches the caller as a plain error.
	a.windowMode = "remote"
	recordStarts(t, errors.New("exec failed"))
	if res := a.OpenRemotesWindow(); res.Error == "" || strings.Contains(res.Error, "exec failed") {
		t.Errorf("OpenRemotesWindow with a failing start = %+v", res)
	}
}
