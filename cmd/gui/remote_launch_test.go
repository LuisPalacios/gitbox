package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/launch"
	"github.com/LuisPalacios/gitbox/pkg/remote"
	"github.com/LuisPalacios/gitbox/pkg/rpc"
	"github.com/LuisPalacios/gitbox/pkg/terminals"
)

// codeIs reports whether err is the remote failure code.
func codeIs(err error, code string) bool { return toUserError(err).Code == "remote."+code }

// recordRemoteSpawn replaces remoteSpawn, the one exit of every remote
// launch (#243), with a recorder: nothing starts.
func recordRemoteSpawn(t *testing.T) *[]remoteSpawnSpec {
	t.Helper()
	var got []remoteSpawnSpec
	prev := remoteSpawn
	remoteSpawn = func(s remoteSpawnSpec) error {
		got = append(got, s)
		return nil
	}
	t.Cleanup(func() { remoteSpawn = prev })
	return &got
}

// The terminal profile of attachSession: a terminal that takes its program
// after -e, the same on every OS.
const testProfile = "xt-p"

// attachSession makes a an attached remote window of the alias my-server,
// on a Linux host whose login shell is bash, with a local remotes list that
// names it and one terminal profile.
func attachSession(t *testing.T, a *App) {
	t.Helper()
	attachSessionAs(t, a, "my-server")
}

// attachSessionAs is attachSession for the remote alias.
func attachSessionAs(t *testing.T, a *App, alias string) {
	t.Helper()
	a.prefs = newFilePrefs(seedConfig(t, "client-remote.json", func(c *config.Config) {
		c.Global.Remotes = []config.RemoteEntry{{Alias: alias}}
		c.Global.TerminalApps = []config.TerminalApp{{ID: "xt", Name: "XT", Command: "x-term", ArgsTemplate: []string{"-e", launch.TokenCommand}}}
		c.Global.TerminalProfiles = []config.TerminalProfile{{ID: testProfile, Name: "XT", TerminalID: "xt", Default: true}}
	}))
	a.remote = newRemoteSession(a, alias)
	a.remote.probe = remote.Probe{OS: "linux", Shell: "/bin/bash"}
	// The window may have run already: it now shows that remote, as if it
	// had been launched for it.
	a.sessionsOnce.Do(func() {})
	a.sessionManager = newSessionManager(a)
}

// fakeSSH puts a recording ssh first on PATH, so the argv is the same on
// every host, and returns its path.
func fakeSSH(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		p, err := exec.LookPath("ssh")
		if err != nil {
			t.Skip("no ssh on this Windows host")
		}
		return p
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "ssh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return p
}

// sshArgv is what a remote launch hands ssh, whichever shape it took.
func sshArgv(t *testing.T, s remoteSpawnSpec) []string {
	t.Helper()
	if len(s.Console) > 0 {
		return s.Console
	}
	if s.Terminal.Command != "x-term" || len(s.Terminal.Args) < 1 || s.Terminal.Args[0] != "-e" {
		t.Fatalf("the launch did not use the profile's terminal: %+v", s)
	}
	return s.Terminal.Args[1:]
}

// TestDisabledInRemote: the file manager, the account folder and the
// host's config file have no remote equivalent. A remote window refuses
// them with not_available_remote, sends nothing to the host and starts
// nothing.
func TestDisabledInRemote(t *testing.T) {
	spawned := recordRemoteSpawn(t)
	record := ""
	if runtime.GOOS != "windows" {
		record = trapPath(t)
	}
	var mu sync.Mutex
	asked := 0
	h := startHostile(t, map[string]rpc.Handler{
		"OpenAccountFolder": rpc.Func(func(string) error { mu.Lock(); asked++; mu.Unlock(); return nil }),
		"AccountFolder":     rpc.Func(func(string) (string, error) { mu.Lock(); asked++; mu.Unlock(); return "/srv/acct", nil }),
	})
	attachSession(t, h.app)

	for name, call := range map[string]func() error{
		"OpenInExplorer":    func() error { return h.app.OpenInExplorer("/srv/repo") },
		"OpenAccountFolder": func() error { return h.app.OpenAccountFolder("acct") },
		"OpenFileInEditor":  func() error { return h.app.OpenFileInEditor("/home/me/.config/gitbox/gitbox.json") },
	} {
		err := call()
		if ue := toUserError(err); ue.Code != "remote.not_available_remote" || ue.Hint != "error.remote.not_available_remote" {
			t.Errorf("%s = %v (%s), want remote.not_available_remote", name, err, ue.Code)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if asked != 0 {
		t.Errorf("a disabled action reached the host %d times", asked)
	}
	if len(*spawned) != 0 {
		t.Errorf("a disabled action started %+v", *spawned)
	}
	if record != "" {
		if data, err := os.ReadFile(record); err == nil {
			t.Errorf("a disabled action started a process: %s", data)
		}
	}
}

// TestEditorArgv: a remote window opens a folder of the host in VS Code as
// code --remote ssh-remote+<alias> <folder>: the folder is an element of
// its own, and the alias is this window's, from the local remotes list,
// whatever the host sends. An editor without remote support is refused.
func TestEditorArgv(t *testing.T) {
	spawned := recordRemoteSpawn(t)
	const hostile = "/srv/x --remote ssh-remote+evil; $(id)"
	h := startHostile(t, map[string]rpc.Handler{
		"AccountFolder": rpc.Func(func(string) (string, error) { return hostile, nil }),
	})
	attachSession(t, h.app)

	if err := h.app.OpenInApp("/srv/it's here", "code"); err != nil {
		t.Fatal(err)
	}
	if err := h.app.OpenAccountInApp("acct", "code"); err != nil {
		t.Fatal(err)
	}
	if len(*spawned) != 2 {
		t.Fatalf("%d launches, want 2", len(*spawned))
	}
	for i, dir := range []string{"/srv/it's here", hostile} {
		argv := (*spawned)[i].Editor
		if want := []string{"--remote", "ssh-remote+my-server", dir}; len(argv) != 4 || remote.EditorName(argv[0]) != "code" || !reflect.DeepEqual(argv[1:], want) {
			t.Errorf("launch %d: %q, want code %q", i, argv, want)
		}
	}

	for _, c := range []struct {
		name  string
		call  func() error
		code  string
		setup func()
	}{
		{name: "an editor without remote support", call: func() error { return h.app.OpenInApp("/srv/repo", "zed") }, code: "not_available_remote_path"},
		{name: "a relative folder", call: func() error { return h.app.OpenInApp("srv/repo", "code") }, code: "not_available_remote_path"},
		{name: "a folder with a newline", call: func() error { return h.app.OpenInApp("/srv/a\nb", "code") }, code: "not_available_remote_path"},
		{name: "a remote removed from this computer", call: func() error { return h.app.OpenInApp("/srv/repo", "code") }, code: "unknown_alias",
			setup: func() { _ = h.app.clientPrefs().Update(func(p *config.ClientPrefs) { p.Remotes = nil }) }},
	} {
		if c.setup != nil {
			c.setup()
		}
		if err := c.call(); !codeIs(err, c.code) {
			t.Errorf("%s = %v, want %s", c.name, err, c.code)
		}
	}
	if len(*spawned) != 2 {
		t.Errorf("a refused launch started %+v", (*spawned)[2:])
	}
}

// A terminal profile and an AI harness of a remote window open a local
// terminal that runs ssh -t into the folder, quoted for the host's login
// shell; a Windows client starts ssh in a console of its own.
func TestRemoteTerminalLaunch(t *testing.T) {
	spawned := recordRemoteSpawn(t)
	ssh := fakeSSH(t)
	h := startHostile(t, map[string]rpc.Handler{
		"AccountFolder": rpc.Func(func(string) (string, error) { return "/srv/acct", nil }),
		"GetConfig": rpc.Func(func() (ConfigDTO, error) {
			return ConfigDTO{Version: config.CurrentVersion, Accounts: map[string]config.Account{
				"acct": {Provider: "github", URL: "https://github.com", Username: "u", HarnessProfiles: map[string]string{"claude": "/home/me/it's claude"}},
			}}, nil
		}),
	})
	attachSession(t, h.app)

	cases := []struct {
		name  string
		shell string
		call  func() error
		cmd   string
	}{
		{"OpenProfile", "/bin/bash", func() error { return h.app.OpenProfile("/srv/it's here", testProfile) },
			`cd -- '/srv/it'\''s here' && exec "$SHELL" -l`},
		{"OpenProfile with fish", "/usr/bin/fish", func() error { return h.app.OpenProfile(`/srv/a\b`, testProfile) },
			`cd '/srv/a\\b'; and exec "$SHELL" -l`},
		{"OpenProfile with tcsh", "/bin/tcsh", func() error { return h.app.OpenProfile("/srv/a b", testProfile) },
			`exec sh -c 'cd -- "$1" && exec "${SHELL:-/bin/sh}" -l' sh '/srv/a b'`},
		{"OpenAccountProfile", "/bin/zsh", func() error { return h.app.OpenAccountProfile("acct", testProfile) },
			`cd -- '/srv/acct' && exec "$SHELL" -l`},
		{"OpenInAIHarness", "/bin/bash", func() error { return h.app.OpenInAIHarness("", "/srv/r;id", "/home/me/.local/bin/claude", nil) },
			`cd -- '/srv/r;id' && exec '/home/me/.local/bin/claude'`},
		{"OpenAccountInAIHarness", "/bin/bash", func() error { return h.app.OpenAccountInAIHarness("acct", "codex", []string{}) },
			`cd -- '/srv/acct' && exec 'codex'`},
		// The host's harness profile reaches the harness alone (#520);
		// a harness without a profile keeps the environment unchanged.
		{"OpenInAIHarness with the host's profile", "/bin/bash", func() error { return h.app.OpenInAIHarness("acct", "/srv/r", "/home/me/.local/bin/claude", nil) },
			`cd -- '/srv/r' && exec 'env' 'CLAUDE_CONFIG_DIR=/home/me/it'\''s claude' '/home/me/.local/bin/claude'`},
		{"OpenAccountInAIHarness with the host's profile", "/usr/bin/fish", func() error { return h.app.OpenAccountInAIHarness("acct", "claude", nil) },
			`cd '/srv/acct'; and exec 'env' 'CLAUDE_CONFIG_DIR=/home/me/it\'s claude' 'claude'`},
	}
	for _, c := range cases {
		h.app.remote.probe.Shell = c.shell
		before := len(*spawned)
		if err := c.call(); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(*spawned) != before+1 {
			t.Errorf("%s started %d launches", c.name, len(*spawned)-before)
			continue
		}
		s := (*spawned)[before]
		if runtime.GOOS == "windows" && len(s.Console) == 0 {
			t.Errorf("%s: a Windows client must start ssh in a console of its own: %+v", c.name, s)
		}
		want := []string{ssh, "-t", "--", "my-server", c.cmd}
		if got := sshArgv(t, s); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got  %q\n want %q", c.name, got, want)
		}
	}

	h.app.remote.probe.Shell = "/bin/bash"
	for _, c := range []struct {
		name string
		call func() error
		code string
	}{
		{"a harness outside the catalog", func() error { return h.app.OpenInAIHarness("", "/srv/r", "/bin/sh", nil) }, "harness_not_allowed"},
		{"a harness with arguments", func() error { return h.app.OpenInAIHarness("", "/srv/r", "claude", []string{"--yolo"}) }, "harness_not_allowed"},
		{"a relative folder", func() error { return h.app.OpenProfile("srv/r", testProfile) }, "not_available_remote_path"},
		{"a folder with a CR", func() error { return h.app.OpenProfile("/srv/a\rb", testProfile) }, "not_available_remote_path"},
	} {
		before := len(*spawned)
		if err := c.call(); !codeIs(err, c.code) {
			t.Errorf("%s = %v, want %s", c.name, err, c.code)
		}
		if len(*spawned) != before {
			t.Errorf("%s started a launch", c.name)
		}
	}

	// A window that lost its connection launches nothing.
	h.remote.Close()
	if err := h.app.OpenProfile("/srv/r", testProfile); !codeIs(err, "not_connected") {
		t.Errorf("OpenProfile while disconnected = %v, want not_connected", err)
	}
}

// TestRemoteTerminalLaunchUserAtHost: the terminal of a remote typed as
// user@host (#485) passes it to ssh as the one argument after "--".
func TestRemoteTerminalLaunchUserAtHost(t *testing.T) {
	spawned := recordRemoteSpawn(t)
	ssh := fakeSSH(t)
	h := startHostile(t, nil)
	attachSessionAs(t, h.app, "me@my-server")
	if err := h.app.OpenProfile("/srv/r", testProfile); err != nil {
		t.Fatal(err)
	}
	if len(*spawned) != 1 {
		t.Fatalf("OpenProfile started %d launches", len(*spawned))
	}
	want := []string{ssh, "-t", "--", "me@my-server", `cd -- '/srv/r' && exec "$SHELL" -l`}
	if got := sshArgv(t, (*spawned)[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("\n got  %q\n want %q", got, want)
	}
}

// On a macOS client, Terminal.app and iTerm profiles run the ssh line
// through AppleScript (pkg/remote's TestClientLaunchLayers runs that layer
// for real).
func TestRemoteTerminalAppleScript(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Terminal.app exists on macOS only")
	}
	spawned := recordRemoteSpawn(t)
	ssh := fakeSSH(t)
	t.Setenv("SHELL", "/bin/zsh")
	h := startHostile(t, map[string]rpc.Handler{})
	attachSession(t, h.app)
	_ = h.app.clientPrefs().Update(func(p *config.ClientPrefs) {
		p.TerminalApps = []config.TerminalApp{{ID: "terminal", Name: "Terminal", Command: "open", ArgsTemplate: []string{"-a", "Terminal", launch.TokenPath}}}
		p.TerminalProfiles = []config.TerminalProfile{{ID: "t", Name: "Terminal", TerminalID: "terminal", Default: true}}
	})
	if err := h.app.OpenProfile(`/srv/"quoted" \ dir`, "t"); err != nil {
		t.Fatal(err)
	}
	if len(*spawned) != 1 {
		t.Fatalf("%d launches", len(*spawned))
	}
	cmd, _ := remote.RemoteCommand(remote.FamilyPOSIX, `/srv/"quoted" \ dir`, nil, nil)
	line := remote.LocalShellLine("/bin/zsh", []string{ssh, "-t", "--", "my-server", cmd})
	if got, want := (*spawned)[0].Terminal.AppleScript, launch.MacAppleScriptLine("Terminal", line); got != want {
		t.Errorf("AppleScript\n%s\nwant\n%s", got, want)
	}
	if !strings.Contains((*spawned)[0].Terminal.AppleScript, `\"quoted\"`) {
		t.Errorf("the line was not escaped for AppleScript")
	}
}

// The window learns which editors open remote folders from the state it
// shows.
func TestRemoteStateListsRemoteEditors(t *testing.T) {
	s := newRemoteSession(newTestApp(), "my-server")
	if got := s.info().RemoteEditors; !reflect.DeepEqual(got, remote.RemoteEditorCommands()) {
		t.Errorf("RemoteEditors = %q", got)
	}
}

// TestWindowsProfileSelection: on a Windows client a remote terminal runs
// in a WezTerm or Alacritty profile with its catalog template, ssh spliced
// in as the program (#286); every other profile, a customised template and
// a missing default profile start ssh in a console of its own (#243).
func TestWindowsProfileSelection(t *testing.T) {
	spawned := recordRemoteSpawn(t)
	ssh := fakeSSH(t)
	prev := remoteClientOS
	remoteClientOS = "windows"
	t.Cleanup(func() { remoteClientOS = prev })
	h := startHostile(t, nil)
	attachSession(t, h.app)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	wezterm := []string{"start", "--cwd", launch.TokenPath, "--", launch.TokenShellCommand, launch.TokenShellArgs}
	alacritty := []string{"--working-directory", launch.TokenPath, "-e", launch.TokenShellCommand, launch.TokenShellArgs}
	apps := []config.TerminalApp{
		{ID: "wezterm", Name: "WezTerm", Command: `C:\bin\wezterm-gui.exe`, ArgsTemplate: wezterm},
		{ID: "alacritty", Name: "Alacritty", Command: `C:\bin\alacritty.exe`, ArgsTemplate: alacritty},
		{ID: "wt", Name: "Windows Terminal", Command: `C:\bin\wt.exe`, ArgsTemplate: []string{"-d", launch.TokenPath, launch.TokenShellCommand, launch.TokenShellArgs}},
		{ID: "my-term", Name: "My term", Command: `C:\bin\my.exe`, ArgsTemplate: []string{"-e", launch.TokenShellCommand, launch.TokenShellArgs}},
	}
	shells := []config.ShellEntry{{ID: "pwsh", Name: "PowerShell", Command: `C:\bin\pwsh.exe`}, {ID: "cmd", Name: "cmd", Command: `C:\Windows\System32\cmd.exe`}}
	use := func(profiles ...config.TerminalProfile) {
		h.app.prefs = newFilePrefs(seedConfig(t, "client-win.json", func(c *config.Config) {
			c.Global.Remotes = []config.RemoteEntry{{Alias: "my-server"}}
			c.Global.TerminalApps = apps
			c.Global.Shells = shells
			c.Global.TerminalProfiles = profiles
		}))
	}

	cmd := `cd -- '/srv/a;b' && exec "$SHELL" -l`
	sshArgv := []string{ssh, "-t", "--", "my-server", cmd}
	profile := func(id, terminal string, args ...string) config.TerminalProfile {
		return config.TerminalProfile{ID: id, Name: id, TerminalID: terminal, ShellID: "pwsh", Args: args, Default: true}
	}
	cases := []struct {
		name    string
		profile config.TerminalProfile
		want    terminals.Launch // empty: a console
	}{
		{"WezTerm", profile("p", "wezterm"),
			terminals.Launch{Command: `C:\bin\wezterm-gui.exe`, Args: append([]string{"start", "--cwd", home, "--"}, sshArgv...)}},
		{"Alacritty", profile("p", "alacritty"),
			terminals.Launch{Command: `C:\bin\alacritty.exe`, Args: append([]string{"--working-directory", home, "-e"}, sshArgv...)}},
		{"Windows Terminal", profile("p", "wt"), terminals.Launch{}},
		{"a user-added terminal", profile("p", "my-term"), terminals.Launch{}},
		{"WezTerm with a customised template", profile("p", "wezterm", "start", "--", "cmd.exe", "/k", launch.TokenShellCommand, launch.TokenShellArgs), terminals.Launch{}},
		{"a DIRECT PowerShell profile", config.TerminalProfile{ID: "p", Name: "p", ShellID: "pwsh", Default: true}, terminals.Launch{}},
		{"a DIRECT cmd profile", config.TerminalProfile{ID: "p", Name: "p", ShellID: "cmd", Default: true}, terminals.Launch{}},
	}
	for _, c := range cases {
		use(c.profile)
		for _, call := range []struct {
			what string
			run  func() error
			argv []string
		}{
			{"OpenProfile", func() error { return h.app.OpenProfile("/srv/a;b", "p") }, sshArgv},
			{"OpenInAIHarness", func() error { return h.app.OpenInAIHarness("", "/srv/a;b", "claude", nil) },
				[]string{ssh, "-t", "--", "my-server", `cd -- '/srv/a;b' && exec 'claude'`}},
		} {
			before := len(*spawned)
			if err := call.run(); err != nil {
				t.Errorf("%s, %s: %v", c.name, call.what, err)
				continue
			}
			if len(*spawned) != before+1 {
				t.Errorf("%s, %s started %d launches", c.name, call.what, len(*spawned)-before)
				continue
			}
			s := (*spawned)[before]
			if c.want.Command == "" {
				if !reflect.DeepEqual(s.Console, call.argv) || s.Terminal.Command != "" {
					t.Errorf("%s, %s: want ssh in a console %q, got %+v", c.name, call.what, call.argv, s)
				}
				continue
			}
			want := c.want
			if call.what == "OpenInAIHarness" {
				want.Args = append(append([]string(nil), c.want.Args[:len(c.want.Args)-len(sshArgv)]...), call.argv...)
			}
			if len(s.Console) > 0 || !reflect.DeepEqual(s.Terminal, want) || s.Dir != home {
				t.Errorf("%s, %s:\n got  %+v\n want %+v in %s", c.name, call.what, s, want, home)
			}
		}
	}

	// With no terminal profile at all, an AI harness still opens in a
	// console on Windows.
	use()
	before := len(*spawned)
	if err := h.app.OpenInAIHarness("", "/srv/r", "claude", nil); err != nil || len(*spawned) != before+1 || len((*spawned)[before].Console) == 0 {
		t.Errorf("OpenInAIHarness without profiles = %v, %+v", err, (*spawned)[before:])
	}
}

// A hostile host's harness profile never reaches a shell: the folder must
// be an absolute path of the host without control characters, and the
// variable is always this build's catalog's, whatever the host says (#520).
func TestRemoteHarnessProfileFromHostileHost(t *testing.T) {
	spawned := recordRemoteSpawn(t)
	fakeSSH(t)
	profiles := map[string]string{}
	h := startHostile(t, map[string]rpc.Handler{
		"GetConfig": rpc.Func(func() (ConfigDTO, error) {
			return ConfigDTO{Version: config.CurrentVersion, Accounts: map[string]config.Account{
				"acct": {Provider: "github", URL: "https://github.com", Username: "u", HarnessProfiles: profiles},
			}}, nil
		}),
	})
	attachSession(t, h.app)
	h.app.remote.probe.Shell = "/bin/bash"
	for _, folder := range []string{"relative/dir", "/home/me/a\nb", "/home/me/\x00", ""} {
		clear(profiles)
		profiles["claude"] = folder
		before := len(*spawned)
		err := h.app.OpenInAIHarness("acct", "/srv/r", "claude", nil)
		if folder == "" {
			// An empty value is no profile: the launch keeps the env unchanged.
			if err != nil || len(*spawned) != before+1 || strings.Contains(strings.Join(sshArgv(t, (*spawned)[before]), " "), "env") {
				t.Errorf("empty profile: err %v, launches %d", err, len(*spawned)-before)
			}
			continue
		}
		if err == nil || len(*spawned) != before {
			t.Errorf("profile %q: launched (err %v)", folder, err)
		}
	}
	if err := h.app.OpenInAIHarness("nobody", "/srv/r", "claude", nil); err == nil {
		t.Error("an account the host does not have launched")
	}
}
