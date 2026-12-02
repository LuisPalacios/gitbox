//go:build windows

package terminals

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/launch"
)

// escapeArg must stay Go's own, or the command lines the portable tests
// check are not the ones Windows gets.
func TestEscapeArgMatchesSyscall(t *testing.T) {
	for _, s := range []string{"", "plain", `C:\a b`, `a"b`, `C:\a b\`, `a\\"b`, "tab\there", `set N=v&&`} {
		if got, want := escapeArg(s), syscall.EscapeArg(s); got != want {
			t.Errorf("escapeArg(%q) = %q, syscall.EscapeArg = %q", s, got, want)
		}
	}
}

// A bare cmd.exe profile runs, under gitbox's outer cmd.exe, with the
// variable only in its process environment (#520). Run the outer layer in
// the real cmd.exe with /C and no start, so no window opens, and a child
// cmd.exe as the harness: it must see the hostile value exactly, with
// nothing expanded or run by the outer cmd.
func TestBareCmdHarnessGetsProcessEnv(t *testing.T) {
	isolateUserTerminalConfig(t)
	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = `C:\Windows\System32\cmd.exe`
	}
	const name = "GBX_TEST_HARNESS_DIR"
	value := `C:\a&b ^c %PATH% (x86) !x!`
	g := config.GlobalConfig{
		Shells:           []config.ShellEntry{{ID: "cmd", Name: "Command Prompt", Command: shell, Args: []string{"/D"}}},
		TerminalProfiles: []config.TerminalProfile{{ID: "bare-cmd", ShellID: "cmd"}},
	}
	l, err := ResolveLaunch(LaunchRequest{Global: g, ProfileID: "bare-cmd", Path: t.TempDir(), GOOS: "windows",
		HarnessArgv: []string{shell, "/D", "/C", "set", name}, HarnessEnv: []launch.EnvVar{{Name: name, Value: value}}})
	if err != nil {
		t.Fatal(err)
	}
	args := append([]string{"/D", "/C", l.Command}, l.Args...)
	for i, a := range args {
		if a == "/K" {
			args[i] = "/C"
		}
	}
	cmd := exec.Command(shell, args...)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), name+"=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	for k, v := range l.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got, want := string(out), name+"="+value+"\r\n"; got != want {
		t.Errorf("the harness saw %q, want %q", got, want)
	}
}
