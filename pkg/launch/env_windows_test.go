//go:build windows

package launch

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// cmdExe is the real cmd.exe the tests run.
func cmdExe(t *testing.T) string {
	t.Helper()
	if c := os.Getenv("ComSpec"); c != "" {
		return c
	}
	p, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Skip("cmd.exe not found")
	}
	return p
}

// withoutVar is the test's environment without name, so only the launch
// can set it.
func withoutVar(name string) []string {
	var out []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), strings.ToUpper(name)+"=") {
			out = append(out, kv)
		}
	}
	return out
}

// TestCmdSetReachesProgramExactly runs the cmd.exe form of HarnessInShell
// in the real cmd.exe, with /C in place of /K so it returns and opens no
// window, and a child cmd.exe that prints the variable as the harness. The
// child must see exactly the value: no trailing space, nothing expanded.
// Go's own EscapeArg builds the command line, as in a real launch.
func TestCmdSetReachesProgramExactly(t *testing.T) {
	const name = "GBX_TEST_HARNESS_DIR"
	shell := cmdExe(t)
	for _, value := range []string{
		`C:\x`,
		`C:\Users\me\.claude-work`,
		`C:\Users\me\claude work`,
		`C:\a b c\d=e,f`,
		`\\server\share\codex home`,
	} {
		_, args, err := HarnessInShell(shell, []string{"/D"}, []EnvVar{{name, value}}, []string{shell, "/D", "/C", "set", name}, "windows")
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		for i, a := range args {
			if syscall.EscapeArg(a) != a && a != shell {
				t.Errorf("%q: word %q would be quoted by EscapeArg", value, a)
			}
			if a == "/K" {
				args[i] = "/C"
			}
		}
		cmd := exec.Command(shell, args...)
		cmd.Env = withoutVar(name)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%q: %v: %s", value, err, out)
		}
		if got, want := string(out), name+"="+value+"\r\n"; got != want {
			t.Errorf("%q: the harness saw %q, want %q", value, got, want)
		}
	}
}
