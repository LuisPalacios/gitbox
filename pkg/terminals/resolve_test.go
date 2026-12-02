package terminals

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/launch"
)

// isolateUserTerminalConfig points every wezterm.lua / WT settings.json
// candidate at an empty temp dir so LookupForLaunch misses deterministically
// regardless of the host's real config.
func isolateUserTerminalConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("WEZTERM_CONFIG_FILE", filepath.Join(dir, "absent.lua"))
	resetLookupCachesForTest()
	return dir
}

func wtApp() config.TerminalApp {
	return config.TerminalApp{ID: "wt", Name: "Windows Terminal", Command: `C:\wt\wt.exe`,
		ArgsTemplate: []string{"-d", launch.TokenPath, launch.TokenShellCommand, launch.TokenShellArgs}}
}

func pwshShell() config.ShellEntry {
	return config.ShellEntry{ID: "pwsh", Name: "PowerShell 7", Command: `C:\pwsh\pwsh.exe`}
}

func gitBashShell() config.ShellEntry {
	return config.ShellEntry{ID: "git-bash", Name: "Git Bash", Command: `C:\Git\bin\bash.exe`, Args: []string{"--login", "-i"}}
}

const claudeCmd = `C:\Users\me\AppData\Roaming\npm\claude.cmd`

func TestDefaultLaunchProfile(t *testing.T) {
	g := config.GlobalConfig{TerminalProfiles: []config.TerminalProfile{
		{ID: "hidden", Hidden: true, Default: true},
		{ID: "first"},
		{ID: "def", Default: true},
	}}
	p, ok := DefaultLaunchProfile(g)
	if !ok || p.ID != "def" {
		t.Errorf("want visible Default 'def', got %q ok=%v", p.ID, ok)
	}
	g.TerminalProfiles[2].Default = false
	p, ok = DefaultLaunchProfile(g)
	if !ok || p.ID != "first" {
		t.Errorf("want first visible 'first', got %q ok=%v", p.ID, ok)
	}
	if _, ok := DefaultLaunchProfile(config.GlobalConfig{}); ok {
		t.Errorf("empty profile list must report !ok")
	}
}

func TestResolveLaunch_WTGenericTemplate(t *testing.T) {
	isolateUserTerminalConfig(t)
	g := config.GlobalConfig{
		TerminalApps:     []config.TerminalApp{wtApp()},
		Shells:           []config.ShellEntry{pwshShell(), gitBashShell()},
		TerminalProfiles: []config.TerminalProfile{{ID: "wt+pwsh", Name: "WT — PowerShell 7", TerminalID: "wt", ShellID: "pwsh"}, {ID: "wt+git-bash", TerminalID: "wt", ShellID: "git-bash"}},
	}

	t.Run("plain launch unchanged", func(t *testing.T) {
		l, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wt+pwsh", Path: `C:\repo`, GOOS: "windows"})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"-d", `C:\repo`, `C:\pwsh\pwsh.exe`}
		if l.Command != `C:\wt\wt.exe` || !reflect.DeepEqual(l.Args, want) || l.IsConsole || l.AppleScript != "" {
			t.Errorf("got %+v, want args %v", l, want)
		}
	})
	t.Run("harness wraps pwsh with encoded command", func(t *testing.T) {
		l, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wt+pwsh", Path: `C:\repo`, GOOS: "windows", HarnessArgv: []string{claudeCmd}})
		if err != nil {
			t.Fatal(err)
		}
		if len(l.Args) != 6 || l.Args[0] != "-d" || l.Args[2] != `C:\pwsh\pwsh.exe` || l.Args[3] != "-NoExit" || l.Args[4] != "-EncodedCommand" {
			t.Fatalf("args = %q", l.Args)
		}
	})
	t.Run("harness wraps git-bash with bare name", func(t *testing.T) {
		l, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wt+git-bash", Path: `C:\repo`, GOOS: "windows", HarnessArgv: []string{claudeCmd, "--flag"}})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"-d", `C:\repo`, `C:\Git\bin\bash.exe`, "--login", "-i", "-c", `'claude' '--flag'; exec 'C:\Git\bin\bash.exe' '--login' '-i'`}
		if !reflect.DeepEqual(l.Args, want) {
			t.Errorf("args =\n  %q\nwant\n  %q", l.Args, want)
		}
	})
}

func TestResolveLaunch_WTGenericTemplate_EncodedArgsCount(t *testing.T) {
	isolateUserTerminalConfig(t)
	g := config.GlobalConfig{
		TerminalApps:     []config.TerminalApp{wtApp()},
		Shells:           []config.ShellEntry{pwshShell()},
		TerminalProfiles: []config.TerminalProfile{{ID: "wt+pwsh", TerminalID: "wt", ShellID: "pwsh"}},
	}
	l, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wt+pwsh", Path: `C:\repo`, GOOS: "windows", HarnessArgv: []string{claudeCmd}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-d", `C:\repo`, `C:\pwsh\pwsh.exe`, "-NoExit", "-EncodedCommand"}
	if len(l.Args) != 6 || !reflect.DeepEqual(l.Args[:5], want) {
		t.Fatalf("args = %q", l.Args)
	}
	script, err := launch.PSDecode(l.Args[5])
	if err != nil || script != `& '`+claudeCmd+`'` {
		t.Errorf("script = %q err=%v", script, err)
	}
}

func TestResolveLaunch_WTOverrideAppendsCommandline(t *testing.T) {
	dir := isolateUserTerminalConfig(t)
	settings := filepath.Join(dir, "Microsoft", "Windows Terminal", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"profiles":{"list":[{"name":"PowerShell 7","commandline":"pwsh.exe"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	g := config.GlobalConfig{
		TerminalApps:     []config.TerminalApp{wtApp()},
		Shells:           []config.ShellEntry{pwshShell()},
		TerminalProfiles: []config.TerminalProfile{{ID: "wt+pwsh", TerminalID: "wt", ShellID: "pwsh"}},
	}
	plain, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wt+pwsh", Path: `C:\repo`, GOOS: "windows"})
	if err != nil {
		t.Fatal(err)
	}
	wantPlain := []string{"-w", "0", "nt", "--profile", "PowerShell 7", "-d", `C:\repo`}
	if !reflect.DeepEqual(plain.Args, wantPlain) {
		t.Errorf("plain args = %q, want %q", plain.Args, wantPlain)
	}
	h, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wt+pwsh", Path: `C:\repo`, GOOS: "windows", HarnessArgv: []string{claudeCmd}})
	if err != nil {
		t.Fatal(err)
	}
	// The wrapped shell rides as WT's trailing commandline: args[10] is the
	// -EncodedCommand payload (asserted by the generic-template test).
	if len(h.Args) != 11 || !reflect.DeepEqual(h.Args[:7], wantPlain) || h.Args[7] != `C:\pwsh\pwsh.exe` || h.Args[8] != "-NoExit" || h.Args[9] != "-EncodedCommand" {
		t.Errorf("harness args = %q", h.Args)
	}
}

func TestResolveLaunch_WeztermOverrideUsesLaunchMenuShell(t *testing.T) {
	dir := isolateUserTerminalConfig(t)
	lua := filepath.Join(dir, "wezterm.lua")
	if err := os.WriteFile(lua, []byte(`
config.launch_menu = {
  { label = "Git Bash", args = { "C:/Git/bin/bash.exe", "--login" }, set_environment_variables = { FOO = "bar" } },
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WEZTERM_CONFIG_FILE", lua)
	resetLookupCachesForTest()
	g := config.GlobalConfig{
		TerminalApps: []config.TerminalApp{{ID: "wezterm", Name: "WezTerm", Command: `C:\wez\wezterm-gui.exe`,
			ArgsTemplate: []string{"start", "--cwd", launch.TokenPath, "--", launch.TokenShellCommand, launch.TokenShellArgs}}},
		Shells:           []config.ShellEntry{gitBashShell()},
		TerminalProfiles: []config.TerminalProfile{{ID: "wezterm+git-bash", TerminalID: "wezterm", ShellID: "git-bash"}},
	}
	plain, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wezterm+git-bash", Path: `C:\repo`, GOOS: "windows"})
	if err != nil {
		t.Fatal(err)
	}
	wantPlain := []string{"start", "--cwd", `C:\repo`, "--", "C:/Git/bin/bash.exe", "--login"}
	if !reflect.DeepEqual(plain.Args, wantPlain) || plain.Env["FOO"] != "bar" {
		t.Errorf("plain = %+v, want args %q env FOO=bar", plain, wantPlain)
	}
	h, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wezterm+git-bash", Path: `C:\repo`, GOOS: "windows", HarnessArgv: []string{claudeCmd}})
	if err != nil {
		t.Fatal(err)
	}
	// launch_menu shell (--login, no -i) wins over the gitbox shell entry.
	want := []string{"start", "--cwd", `C:\repo`, "--", "C:/Git/bin/bash.exe", "--login", "-i", "-c", `'claude'; exec 'C:/Git/bin/bash.exe' '--login'`}
	if !reflect.DeepEqual(h.Args, want) || h.Env["FOO"] != "bar" {
		t.Errorf("harness =\n  %q\nwant\n  %q", h.Args, want)
	}
}

func TestResolveLaunch_UnixProfileFallsBackToDefaultShell(t *testing.T) {
	isolateUserTerminalConfig(t)
	g := config.GlobalConfig{
		TerminalApps: []config.TerminalApp{{ID: "gnome-terminal", Name: "GNOME Terminal", Command: "/usr/bin/gnome-terminal",
			ArgsTemplate: []string{"--working-directory=" + launch.TokenPath, "--", launch.TokenShellCommand, launch.TokenShellArgs}}},
		TerminalProfiles: []config.TerminalProfile{{ID: "gnome-terminal", TerminalID: "gnome-terminal"}},
	}
	plain, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "gnome-terminal", Path: "/r", GOOS: "linux", DefaultShell: "/bin/zsh"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"--working-directory=/r", "--"}; !reflect.DeepEqual(plain.Args, want) {
		t.Errorf("plain args = %q, want %q", plain.Args, want)
	}
	h, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "gnome-terminal", Path: "/r", GOOS: "linux", DefaultShell: "/bin/zsh", HarnessArgv: []string{"/usr/local/bin/claude"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--working-directory=/r", "--", "/bin/zsh", "-l", "-i", "-c", `'/usr/local/bin/claude'; exec '/bin/zsh' '-l'`}
	if !reflect.DeepEqual(h.Args, want) {
		t.Errorf("harness args =\n  %q\nwant\n  %q", h.Args, want)
	}
	h2, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "gnome-terminal", Path: "/r", GOOS: "linux", HarnessArgv: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	if h2.Args[2] != "/bin/sh" {
		t.Errorf("empty DefaultShell must fall back to /bin/sh, got %q", h2.Args)
	}
}

func TestResolveLaunch_SingleSlotTemplateJoinsInvocation(t *testing.T) {
	isolateUserTerminalConfig(t)
	g := config.GlobalConfig{
		TerminalApps: []config.TerminalApp{{ID: "tilda", Name: "Tilda", Command: "/usr/bin/tilda",
			ArgsTemplate: []string{"--working-dir=" + launch.TokenPath, "--command", launch.TokenShellCommand}}},
		TerminalProfiles: []config.TerminalProfile{{ID: "tilda", TerminalID: "tilda"}},
	}
	h, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "tilda", Path: "/r", GOOS: "linux", DefaultShell: "/bin/bash", HarnessArgv: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--working-dir=/r", "--command", `'/bin/bash' '-l' '-i' '-c' ''\''claude'\''; exec '\''/bin/bash'\'' '\''-l'\'''`}
	if !reflect.DeepEqual(h.Args, want) {
		t.Errorf("args =\n  %q\nwant\n  %q", h.Args, want)
	}
}

func TestResolveLaunch_DirectProfileHostsHarness(t *testing.T) {
	isolateUserTerminalConfig(t)
	g := config.GlobalConfig{
		Shells:           []config.ShellEntry{pwshShell()},
		TerminalProfiles: []config.TerminalProfile{{ID: "bare-pwsh", TerminalID: "", ShellID: "pwsh"}},
	}
	plain, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "bare-pwsh", Path: `C:\repo`, GOOS: "windows"})
	if err != nil {
		t.Fatal(err)
	}
	if plain.Command != `C:\pwsh\pwsh.exe` || len(plain.Args) != 0 || !plain.IsConsole {
		t.Errorf("plain = %+v", plain)
	}
	h, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "bare-pwsh", Path: `C:\repo`, GOOS: "windows", HarnessArgv: []string{claudeCmd}})
	if err != nil {
		t.Fatal(err)
	}
	if h.Command != `C:\pwsh\pwsh.exe` || !h.IsConsole || len(h.Args) != 3 || h.Args[0] != "-NoExit" || h.Args[1] != "-EncodedCommand" {
		t.Errorf("harness = %+v", h)
	}
}

func TestResolveLaunch_MacTerminalAppUsesAppleScript(t *testing.T) {
	isolateUserTerminalConfig(t)
	g := config.GlobalConfig{
		TerminalApps: []config.TerminalApp{
			{ID: "terminal", Name: "Terminal", Command: "open", ArgsTemplate: []string{"-a", "Terminal"}},
			{ID: "iterm", Name: "iTerm2", Command: "open", ArgsTemplate: []string{"-a", "iTerm"}},
			{ID: "warp", Name: "Warp", Command: "open", ArgsTemplate: []string{"-a", "Warp"}},
			{ID: "wezterm", Name: "WezTerm", Command: "open", ArgsTemplate: []string{"-n", "-a", "WezTerm", "--args", "start", "--cwd", launch.TokenPath, launch.TokenCommand}},
		},
		TerminalProfiles: []config.TerminalProfile{
			{ID: "terminal", TerminalID: "terminal"}, {ID: "iterm", TerminalID: "iterm"}, {ID: "warp", TerminalID: "warp"}, {ID: "wezterm", TerminalID: "wezterm"},
		},
	}
	plain, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "terminal", Path: "/r", GOOS: "darwin"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"-a", "Terminal", "/r"}; plain.Command != "open" || !reflect.DeepEqual(plain.Args, want) {
		t.Errorf("plain = %+v, want open %q", plain, want)
	}
	for _, id := range []string{"terminal", "iterm"} {
		h, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: id, Path: "/r", GOOS: "darwin", HarnessArgv: []string{"claude"}})
		if err != nil {
			t.Fatal(err)
		}
		if h.AppleScript == "" || !strings.Contains(h.AppleScript, `cd '/r' && 'claude'`) || h.Command != "" {
			t.Errorf("%s: want AppleScript launch, got %+v", id, h)
		}
	}
	if _, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "warp", Path: "/r", GOOS: "darwin", HarnessArgv: []string{"claude"}}); err == nil || !strings.Contains(err.Error(), "cannot run a command") {
		t.Errorf("Warp must refuse a harness launch, got %v", err)
	}
	wez, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wezterm", Path: "/r", GOOS: "darwin", DefaultShell: "/bin/zsh", HarnessArgv: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-n", "-a", "WezTerm", "--args", "start", "--cwd", "/r", "/bin/zsh", "-l", "-i", "-c", `'claude'; exec '/bin/zsh' '-l'`}
	if !reflect.DeepEqual(wez.Args, want) {
		t.Errorf("wezterm args =\n  %q\nwant\n  %q", wez.Args, want)
	}
	wezPlain, _ := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wezterm", Path: "/r", GOOS: "darwin"})
	if want := []string{"-n", "-a", "WezTerm", "--args", "start", "--cwd", "/r"}; !reflect.DeepEqual(wezPlain.Args, want) {
		t.Errorf("wezterm plain args = %q, want %q", wezPlain.Args, want)
	}
}

func TestResolveLaunch_Errors(t *testing.T) {
	isolateUserTerminalConfig(t)
	g := config.GlobalConfig{TerminalProfiles: []config.TerminalProfile{{ID: "orphan", TerminalID: "gone"}}}
	if _, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "nope", Path: "/r"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("unknown profile: %v", err)
	}
	if _, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "orphan", Path: "/r"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing terminal app: %v", err)
	}
}

// A remote terminal (#243) runs ssh as the terminal's own program: no local
// shell, the remote command as one argv element, whatever the profile.
func TestResolveProgramLaunch(t *testing.T) {
	argv := []string{"/usr/bin/ssh", "-t", "--", "my-host", `cd -- '/srv/a;b' && exec "$SHELL" -l`}
	line := `exec '/usr/bin/ssh' '-t' '--' 'my-host' 'cd -- '\''/srv/a;b'\'' && exec "$SHELL" -l'`
	mac := func(app string) config.TerminalApp {
		return config.TerminalApp{ID: strings.ToLower(app), Name: app, Command: "open", ArgsTemplate: []string{"-a", app, launch.TokenPath}}
	}
	cases := []struct {
		name    string
		goos    string
		app     config.TerminalApp
		shell   config.ShellEntry
		direct  bool
		want    Launch
		wantErr bool
	}{
		{name: "direct console profile", goos: "windows", shell: pwshShell(), direct: true,
			want: Launch{Command: argv[0], Args: argv[1:], IsConsole: true}},
		{name: "Windows Terminal ignores the profile shell", goos: "windows", app: wtApp(), shell: pwshShell(),
			want: Launch{Command: `C:\wt\wt.exe`, Args: append([]string{"-d", "/home/me"}, argv...)}},
		{name: "gnome-terminal", goos: "linux",
			app:  config.TerminalApp{ID: "gnome-terminal", Name: "GNOME Terminal", Command: "gnome-terminal", ArgsTemplate: []string{"--working-directory=" + launch.TokenPath, "--", launch.TokenShellCommand, launch.TokenShellArgs}},
			want: Launch{Command: "gnome-terminal", Args: append([]string{"--working-directory=/home/me", "--"}, argv...)}},
		{name: "single-slot template gets one POSIX line", goos: "linux",
			app:  config.TerminalApp{ID: "tilda", Name: "Tilda", Command: "tilda", ArgsTemplate: []string{"--working-dir=" + launch.TokenPath, "--command", launch.TokenShellCommand}},
			want: Launch{Command: "tilda", Args: []string{"--working-dir=/home/me", "--command", launch.JoinPOSIX(argv)}}},
		{name: "command token", goos: "linux",
			app:  config.TerminalApp{ID: "x", Name: "X", Command: "x-term", ArgsTemplate: []string{"-e", launch.TokenCommand}},
			want: Launch{Command: "x-term", Args: append([]string{"-e"}, argv...)}},
		{name: "Terminal.app gets the line", goos: "darwin", app: mac("Terminal"),
			want: Launch{AppleScript: launch.MacAppleScriptLine("Terminal", line)}},
		{name: "iTerm gets the line", goos: "darwin", app: mac("iTerm"),
			want: Launch{AppleScript: launch.MacAppleScriptLine("iTerm", line)}},
		{name: "a template with no command slot is refused", goos: "darwin", app: mac("Warp"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := config.GlobalConfig{}
			p := config.TerminalProfile{ID: "p", Name: "P"}
			if tc.shell.ID != "" {
				g.Shells = []config.ShellEntry{tc.shell}
				p.ShellID = tc.shell.ID
			}
			if !tc.direct {
				g.TerminalApps = []config.TerminalApp{tc.app}
				p.TerminalID = tc.app.ID
			}
			g.TerminalProfiles = []config.TerminalProfile{p}
			got, err := ResolveProgramLaunch(LaunchRequest{Global: g, ProfileID: "p", Path: "/home/me", GOOS: tc.goos, HarnessArgv: []string{"ignored"}}, argv, line)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got %+v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %#v\nwant %#v", got, tc.want)
			}
		})
	}
	if _, err := ResolveProgramLaunch(LaunchRequest{ProfileID: "p"}, nil, ""); err == nil {
		t.Error("an empty argv was accepted")
	}
}

// A harness launch with a profile carries the variable inside the shell
// command of every branch: wrapped shell, AppleScript and bare shell (#520).
func TestResolveLaunch_HarnessEnv(t *testing.T) {
	isolateUserTerminalConfig(t)
	env := []launch.EnvVar{{Name: "CLAUDE_CONFIG_DIR", Value: "/Users/me/.claude-work"}}
	g := config.GlobalConfig{
		TerminalApps: []config.TerminalApp{
			{ID: "gnome-terminal", Name: "GNOME Terminal", Command: "/usr/bin/gnome-terminal",
				ArgsTemplate: []string{"--working-directory=" + launch.TokenPath, "--", launch.TokenShellCommand, launch.TokenShellArgs}},
			{ID: "terminal", Name: "Terminal", Command: "open", ArgsTemplate: []string{"-a", "Terminal"}},
		},
		Shells: []config.ShellEntry{pwshShell()},
		TerminalProfiles: []config.TerminalProfile{
			{ID: "gnome-terminal", TerminalID: "gnome-terminal"}, {ID: "terminal", TerminalID: "terminal"},
			{ID: "bare-pwsh", ShellID: "pwsh"},
		},
	}
	h, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "gnome-terminal", Path: "/r", GOOS: "linux", DefaultShell: "/bin/zsh", HarnessArgv: []string{"claude"}, HarnessEnv: env})
	if err != nil {
		t.Fatal(err)
	}
	if got := h.Args[len(h.Args)-1]; got != `export CLAUDE_CONFIG_DIR='/Users/me/.claude-work'; 'claude'; exec '/bin/zsh' '-l'` {
		t.Errorf("wrapped shell script = %q", got)
	}
	if h.Env != nil {
		t.Errorf("the variable must travel in the shell command, not only the terminal env: %v", h.Env)
	}
	mac, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "terminal", Path: "/r", GOOS: "darwin", HarnessArgv: []string{"claude"}, HarnessEnv: env})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mac.AppleScript, `cd '/r' && env CLAUDE_CONFIG_DIR='/Users/me/.claude-work' 'claude'`) {
		t.Errorf("AppleScript = %q", mac.AppleScript)
	}
	// A bare shell gitbox starts itself inherits the variable as process
	// environment: its argv is the env-less one.
	bare, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "bare-pwsh", Path: `C:\r`, GOOS: "windows", HarnessArgv: []string{claudeCmd}, HarnessEnv: env})
	if err != nil {
		t.Fatal(err)
	}
	plainBare, _ := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "bare-pwsh", Path: `C:\r`, GOOS: "windows", HarnessArgv: []string{claudeCmd}})
	if !reflect.DeepEqual(bare.Args, plainBare.Args) || bare.Env["CLAUDE_CONFIG_DIR"] != "/Users/me/.claude-work" {
		t.Errorf("bare pwsh = %+v, want the env-less args and the variable in Env", bare)
	}
	// A plain terminal ignores HarnessEnv.
	plain, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "gnome-terminal", Path: "/r", GOOS: "linux", HarnessEnv: env})
	if err != nil || strings.Contains(strings.Join(plain.Args, " "), "CLAUDE_CONFIG_DIR") {
		t.Errorf("plain launch carried the variable: %q %v", plain.Args, err)
	}
	if _, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "gnome-terminal", Path: "/r", GOOS: "linux", HarnessArgv: []string{"claude"}, HarnessEnv: []launch.EnvVar{{Name: "X", Value: "a\nb"}}}); err == nil {
		t.Error("a variable with a newline was accepted")
	}
}

// escapeArg is syscall.EscapeArg (Windows), so the command lines below are
// the ones Go builds on Windows; env_windows_test.go in pkg/launch checks
// the real one.
func escapeArg(s string) string {
	if s == "" {
		return `""`
	}
	hasSpace := strings.ContainsAny(s, " \t")
	needsBackslash := strings.ContainsAny(s, `"\`)
	if !hasSpace && !needsBackslash {
		return s
	}
	if !needsBackslash {
		return `"` + s + `"`
	}
	// Only a quote needs backslashes, plus the backslashes right before it
	// (or before the closing quote); outer quotes only around a space.
	var b strings.Builder
	if hasSpace {
		b.WriteByte('"')
	}
	slashes := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes+1))
			slashes = 0
		default:
			slashes = 0
		}
		b.WriteByte(c)
	}
	if hasSpace {
		b.WriteString(strings.Repeat(`\`, slashes))
		b.WriteByte('"')
	}
	return b.String()
}

func cmdLine(argv ...string) string {
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = escapeArg(a)
	}
	return strings.Join(out, " ")
}

// The two ways a cmd.exe harness reaches cmd.exe on Windows (#520), with
// the exact command lines Go builds:
//
//   - Windows Terminal runs `cmd.exe /K set N=v&& <harness>`: no word Go
//     would quote, no ; for wt to split at, and no space before the &&.
//   - A bare cmd.exe profile goes through gitbox's `cmd /C start "" /D
//     <path> …` (openTerminalRawAt): its line carries no value and no &&,
//     because the variable travels as process environment.
func TestResolveLaunch_CmdHarnessEnvCommandLines(t *testing.T) {
	isolateUserTerminalConfig(t)
	cmdShell := config.ShellEntry{ID: "cmd", Name: "Command Prompt", Command: `C:\Windows\System32\cmd.exe`}
	g := config.GlobalConfig{
		TerminalApps: []config.TerminalApp{wtApp()},
		Shells:       []config.ShellEntry{cmdShell, pwshShell(), gitBashShell(), {ID: "wsl", Name: "WSL", Command: `C:\Windows\System32\wsl.exe`}},
		TerminalProfiles: []config.TerminalProfile{
			{ID: "wt-cmd", TerminalID: "wt", ShellID: "cmd"},
			{ID: "bare-cmd", ShellID: "cmd"}, {ID: "bare-pwsh", ShellID: "pwsh"}, {ID: "bare-bash", ShellID: "git-bash"}, {ID: "bare-wsl", ShellID: "wsl"},
		},
	}
	env := []launch.EnvVar{{Name: "CODEX_HOME", Value: `C:\Users\me\codex work`}}
	wt, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "wt-cmd", Path: `C:\r`, GOOS: "windows", HarnessArgv: []string{`C:\npm\codex.cmd`}, HarnessEnv: env})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cmdLine(append([]string{wt.Command}, wt.Args...)...), `C:\wt\wt.exe -d C:\r C:\Windows\System32\cmd.exe /K set CODEX_HOME=C:\Users\me\codex work&& C:\npm\codex.cmd`; got != want {
		t.Errorf("wt line =\n  %s\nwant\n  %s", got, want)
	}

	t.Setenv("WSLENV", "WT_SESSION")
	hostile := []launch.EnvVar{{Name: "CODEX_HOME", Value: `C:\a&b ^c %PATH% (x86)`}}
	for _, id := range []string{"bare-cmd", "bare-pwsh", "bare-bash", "bare-wsl"} {
		l, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: id, Path: `C:\r`, GOOS: "windows", HarnessArgv: []string{`C:\npm\codex.cmd`}, HarnessEnv: hostile})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		plain, _ := ResolveLaunch(LaunchRequest{Global: g, ProfileID: id, Path: `C:\r`, GOOS: "windows", HarnessArgv: []string{`C:\npm\codex.cmd`}})
		wrapper := cmdLine(append([]string{"cmd.exe", "/C", "start", "", "/D", `C:\r`, l.Command}, l.Args...)...)
		if strings.Contains(wrapper, "CODEX_HOME") || strings.Contains(wrapper, "%PATH%") || strings.Contains(wrapper, "&&") {
			t.Errorf("%s: the outer cmd line carries the variable: %s", id, wrapper)
		}
		if !reflect.DeepEqual(l.Args, plain.Args) || l.Env["CODEX_HOME"] != hostile[0].Value {
			t.Errorf("%s: launch %+v, want the env-less args and the value in Env", id, l)
		}
		if wantWSL := id == "bare-wsl"; (l.Env["WSLENV"] == "WT_SESSION:CODEX_HOME/p") != wantWSL {
			t.Errorf("%s: WSLENV = %q", id, l.Env["WSLENV"])
		}
	}
}
