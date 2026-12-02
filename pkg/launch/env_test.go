package launch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

var claudeEnv = []EnvVar{{Name: "CLAUDE_CONFIG_DIR", Value: "/Users/me/.claude work's"}}

// harnessInShell, macHarnessShellLine and macAppleScript are the env-less
// forms the older tests use.
func harnessInShell(shell string, shellArgs, harnessArgv []string, goos string) (string, []string) {
	cmd, args, err := HarnessInShell(shell, shellArgs, nil, harnessArgv, goos)
	if err != nil {
		panic(err)
	}
	return cmd, args
}

func macHarnessShellLine(path string, harnessArgv []string) string {
	return must(MacHarnessShellLine(path, nil, harnessArgv))
}

func macAppleScript(appName, path string, harnessArgv []string) string {
	return must(MacAppleScript(appName, path, nil, harnessArgv))
}

// An empty env list builds exactly what no env builds, so a launch without
// a profile is unchanged (#520).
func TestHarnessInShellEnvWithoutEnvIsUnchanged(t *testing.T) {
	shells := []struct {
		shell string
		args  []string
		goos  string
	}{
		{"/bin/zsh", []string{"-l"}, "darwin"},
		{"/usr/bin/fish", nil, "linux"},
		{`C:\Windows\System32\cmd.exe`, nil, "windows"},
		{"pwsh", nil, "windows"},
		{"wsl.exe", []string{"-d", "Ubuntu"}, "windows"},
	}
	for _, s := range shells {
		cmd, args := harnessInShell(s.shell, s.args, []string{"claude", "-c"}, s.goos)
		cmd2, args2, err := HarnessInShell(s.shell, s.args, []EnvVar{}, []string{"claude", "-c"}, s.goos)
		if err != nil || cmd != cmd2 || !reflect.DeepEqual(args, args2) {
			t.Errorf("%s: env-less launch changed: %v %v %v", s.shell, args, args2, err)
		}
	}
	if a, b := macHarnessShellLine("/a", []string{"claude"}), must(MacHarnessShellLine("/a", []EnvVar{}, []string{"claude"})); a != b {
		t.Errorf("AppleScript line changed: %q vs %q", a, b)
	}
}

func must(s string, err error) string {
	if err != nil {
		panic(err)
	}
	return s
}

func TestHarnessInShellEnvPerFamily(t *testing.T) {
	// POSIX: exported before the harness, so the relaunched shell keeps it.
	_, args, err := HarnessInShell("/bin/zsh", []string{"-l"}, claudeEnv, []string{"claude"}, "darwin")
	if err != nil {
		t.Fatal(err)
	}
	if want := `export CLAUDE_CONFIG_DIR='/Users/me/.claude work'\''s'; 'claude'; exec '/bin/zsh' '-l'`; args[len(args)-1] != want {
		t.Errorf("posix script = %q, want %q", args[len(args)-1], want)
	}

	// fish
	_, args, err = HarnessInShell("fish", nil, []EnvVar{{"CODEX_HOME", `/x\y'z`}}, []string{"codex"}, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if want := `set -gx CODEX_HOME '/x\\y\'z'; 'codex'`; args[len(args)-1] != want {
		t.Errorf("fish script = %q, want %q", args[len(args)-1], want)
	}

	// PowerShell, inside the encoded command.
	_, args, err = HarnessInShell("pwsh.exe", nil, []EnvVar{{"CLAUDE_CONFIG_DIR", `C:\Users\me\it's`}}, []string{`C:\npm\claude.cmd`}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	script, err := PSDecode(args[len(args)-1])
	if err != nil {
		t.Fatal(err)
	}
	if want := `$env:CLAUDE_CONFIG_DIR = 'C:\Users\me\it''s'; & 'C:\npm\claude.cmd'`; script != want {
		t.Errorf("powershell script = %q, want %q", script, want)
	}

	// cmd
	_, args, err = HarnessInShell("cmd.exe", nil, []EnvVar{{"CODEX_HOME", `C:\Users\me\codex work`}}, []string{`C:\npm\codex.cmd`}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	// No word holds a space or a quote, so Go's EscapeArg passes each one
	// bare, and the && touches the value: no trailing space.
	if want := []string{"/K", "set", `CODEX_HOME=C:\Users\me\codex`, "work&&", `C:\npm\codex.cmd`}; !reflect.DeepEqual(args, want) {
		t.Errorf("cmd args = %q, want %q", args, want)
	}
	if got := strings.Join(args, " "); got != `/K set CODEX_HOME=C:\Users\me\codex work&& C:\npm\codex.cmd` {
		t.Errorf("cmd line = %q", got)
	}
	_, args, err = HarnessInShell("cmd.exe", nil, []EnvVar{{"CODEX_HOME", `C:\x`}}, []string{"codex"}, "windows")
	if want := []string{"/K", "set", `CODEX_HOME=C:\x&&`, "codex"}; err != nil || !reflect.DeepEqual(args, want) {
		t.Errorf("cmd args = %q (%v), want %q", args, err, want)
	}
	for _, bad := range []string{`C:\a&b`, `C:\100%`, `C:\Program Files (x86)\c`, `C:\a^b`, `C:\a;b`, `C:\a  b`, ` C:\a`, `C:\a `, "C:\\a\tb", `C:\a!b`} {
		if _, _, err := HarnessInShell("cmd.exe", nil, []EnvVar{{"CODEX_HOME", bad}}, []string{"codex"}, "windows"); !errors.Is(err, ErrEnvNotCarried) {
			t.Errorf("cmd accepted %q: %v", bad, err)
		}
	}

	// WSL translates the Windows folder inside the distro.
	_, args, err = HarnessInShell("wsl.exe", nil, []EnvVar{{"CLAUDE_CONFIG_DIR", `C:\Users\me\.claude-work`}}, []string{`C:\bin\claude.exe`}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if want := `export CLAUDE_CONFIG_DIR="$(wslpath -u 'C:\Users\me\.claude-work')"; 'claude'; exec "${SHELL:-sh}" -l`; args[len(args)-1] != want {
		t.Errorf("wsl script = %q, want %q", args[len(args)-1], want)
	}

	// AppleScript terminals: env(1), scoped to the harness.
	line, err := MacHarnessShellLine("/repo", claudeEnv, []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `cd '/repo' && env CLAUDE_CONFIG_DIR='/Users/me/.claude work'\''s' 'claude'`; line != want {
		t.Errorf("applescript line = %q, want %q", line, want)
	}
}

func TestHarnessInShellEnvRefusesBadVariables(t *testing.T) {
	for _, env := range [][]EnvVar{
		{{"BAD-NAME", "/x"}},
		{{"1X", "/x"}},
		{{"X; rm", "/x"}},
		{{"X", ""}},
		{{"X", "/a\nb"}},
		{{"X", "/a\x00b"}},
	} {
		if _, _, err := HarnessInShell("/bin/sh", nil, env, []string{"claude"}, "linux"); !errors.Is(err, ErrEnvNotCarried) {
			t.Errorf("accepted %q: %v", env, err)
		}
		if _, err := MacHarnessShellLine("/a", env, []string{"claude"}); !errors.Is(err, ErrEnvNotCarried) {
			t.Errorf("applescript accepted %q: %v", env, err)
		}
	}
}

// The POSIX script really sets the variable for the harness and keeps it
// for the shell left behind: run it through sh with a harness that writes
// what it sees.
func TestHarnessInShellEnvReachesHarness(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell check")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "seen")
	folder := filepath.Join(dir, `odd 'folder' $HOME "x"`)
	harness := []string{"/bin/sh", "-c", `printf '%s' "$CLAUDE_CONFIG_DIR" > "$0"`, out}
	cmd, args, err := HarnessInShell("/bin/sh", nil, []EnvVar{{"CLAUDE_CONFIG_DIR", folder}}, harness, runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	run := exec.Command(cmd, args...)
	run.Env = append(os.Environ(), "ENV=/dev/null")
	if b, err := run.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != folder {
		t.Errorf("harness saw CLAUDE_CONFIG_DIR=%q, want %q", got, folder)
	}

	// Positive control: without the variable the harness sees none.
	_ = os.Remove(out)
	cmd, args, _ = HarnessInShell("/bin/sh", nil, nil, harness, runtime.GOOS)
	run = exec.Command(cmd, args...)
	run.Env = append(slicesWithout(os.Environ(), "CLAUDE_CONFIG_DIR="), "ENV=/dev/null")
	if b, err := run.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	if got, _ := os.ReadFile(out); len(got) != 0 {
		t.Errorf("harness without a profile saw %q", got)
	}
}

func slicesWithout(env []string, prefix string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return out
}

// ProcessEnv carries the variables of a bare-shell launch, which never
// cross the outer `cmd /C start` command line; WSL also gets WSLENV.
func TestProcessEnv(t *testing.T) {
	env := []EnvVar{{"CLAUDE_CONFIG_DIR", `C:\a&b %PATH%`}}
	got, err := ProcessEnv(`C:\pwsh\pwsh.exe`, env, "WT_SESSION")
	if want := map[string]string{"CLAUDE_CONFIG_DIR": `C:\a&b %PATH%`}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("pwsh env = %v (%v), want %v", got, err, want)
	}
	got, _ = ProcessEnv("wsl.exe", env, "WT_SESSION:WT_PROFILE_ID::")
	if want := "WT_SESSION:WT_PROFILE_ID:::CLAUDE_CONFIG_DIR/p"; got["WSLENV"] != want {
		t.Errorf("WSLENV = %q, want %q", got["WSLENV"], want)
	}
	got, _ = ProcessEnv(`C:\Windows\System32\wsl.exe`, env, "")
	if got["WSLENV"] != "CLAUDE_CONFIG_DIR/p" {
		t.Errorf("WSLENV without a previous value = %q", got["WSLENV"])
	}
	if got, err := ProcessEnv("cmd.exe", nil, "X"); got != nil || err != nil {
		t.Errorf("no env = %v, %v", got, err)
	}
	if _, err := ProcessEnv("cmd.exe", []EnvVar{{"X", "a\nb"}}, ""); !errors.Is(err, ErrEnvNotCarried) {
		t.Errorf("a newline was carried: %v", err)
	}
}
