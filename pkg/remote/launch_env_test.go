package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/launch"
)

// TestRemoteCommandEnvShapes checks the command each family gets when a
// harness carries the account's config folder (#520), and that no variable
// is accepted without a program or with a control character.
func TestRemoteCommandEnvShapes(t *testing.T) {
	env := []launch.EnvVar{{Name: "CLAUDE_CONFIG_DIR", Value: "/home/me/it's here"}}
	for family, want := range map[Family]string{
		FamilyPOSIX: `cd -- '/srv/r' && exec 'env' 'CLAUDE_CONFIG_DIR=/home/me/it'\''s here' 'claude'`,
		FamilyFish:  `cd '/srv/r'; and exec 'env' 'CLAUDE_CONFIG_DIR=/home/me/it\'s here' 'claude'`,
		FamilyOther: `exec sh -c 'cd -- "$1" && shift && exec "$@"' sh '/srv/r' 'env' 'CLAUDE_CONFIG_DIR=/home/me/it'\''s here' 'claude'`,
	} {
		got, err := RemoteCommand(family, "/srv/r", env, []string{"claude"})
		if err != nil || got != want {
			t.Errorf("%s:\n got %s (%v)\nwant %s", family, got, err, want)
		}
	}
	winEnv := []launch.EnvVar{{Name: "CODEX_HOME", Value: `C:\Users\me\codex & co`}}
	got, err := RemoteCommand(FamilyCmd, `C:\r`, winEnv, []string{"codex"})
	if want := `cd /d "C:\r" && set "CODEX_HOME=C:\Users\me\codex & co" && "codex"`; err != nil || got != want {
		t.Errorf("cmd:\n got %s (%v)\nwant %s", got, err, want)
	}
	got, err = RemoteCommand(FamilyPowerShell, `C:\r { & x`, winEnv, []string{"codex"})
	if want := `Set-Location -LiteralPath 'C:\r { & x'; if ($?) { $env:CODEX_HOME = 'C:\Users\me\codex & co'; & 'codex' }`; err != nil || got != want {
		t.Errorf("powershell:\n got %s (%v)\nwant %s", got, err, want)
	}
	if _, err := RemoteCommand(FamilyCmd, `C:\r`, []launch.EnvVar{{Name: "X", Value: `C:\100%`}}, []string{"codex"}); codeOfErr(err) != CodeNotAvailablePath {
		t.Errorf("cmd accepted a %% in a folder: %v", err)
	}
	for _, family := range []Family{FamilyPOSIX, FamilyFish, FamilyCmd, FamilyPowerShell, FamilyOther} {
		if _, err := RemoteCommand(family, "/srv", env, nil); codeOfErr(err) != CodeHarnessNotAllowed {
			t.Errorf("%s accepted variables without a program: %v", family, err)
		}
		for _, bad := range []launch.EnvVar{{Name: "X", Value: "/a\nb"}, {Name: "X", Value: ""}, {Name: "A-B", Value: "/a"}, {Name: "X; id", Value: "/a"}} {
			if _, err := RemoteCommand(family, "/srv", []launch.EnvVar{bad}, []string{"claude"}); codeOfErr(err) != CodeHarnessNotAllowed {
				t.Errorf("%s accepted %q: %v", family, bad, err)
			}
		}
		// Without variables the command is RemoteCommand's.
		a, _ := RemoteCommand(family, "/srv", nil, []string{"claude"})
		b, _ := RemoteCommand(family, "/srv", []launch.EnvVar{}, []string{"claude"})
		if a != b {
			t.Errorf("%s: env-less command changed: %q vs %q", family, a, b)
		}
	}
}

// TestRemoteCommandEnvReachesProgram runs the command in the real POSIX
// interpreters this host has, with every hostile folder as the variable's
// value: the program must see the value exactly, and no injected command
// may run.
func TestRemoteCommandEnvReachesProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX interpreters")
	}
	bin := filepath.Join(t.TempDir(), "b'in $(touch M)")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(bin, "print var")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf %s \"$CLAUDE_CONFIG_DIR\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	shells := map[string]Family{"sh": FamilyPOSIX, "bash": FamilyPOSIX, "zsh": FamilyPOSIX, "dash": FamilyPOSIX, "fish": FamilyFish, "tcsh": FamilyOther}
	ran := 0
	for name, family := range shells {
		shell, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		ran++
		base, dirs := hostileDirs(t)
		for _, dir := range dirs {
			cmdline, err := RemoteCommand(family, base, []launch.EnvVar{{Name: "CLAUDE_CONFIG_DIR", Value: dir}}, []string{script})
			if err != nil {
				t.Fatalf("%s %q: %v", name, dir, err)
			}
			cmd := exec.Command(shell, "-c", cmdline)
			cmd.Dir = base
			cmd.Env = append(os.Environ(), "SHELL="+shell)
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != dir {
				t.Errorf("%s %q:\n command %s\n printed %q, %v", name, filepath.Base(dir), cmdline, out, err)
			}
		}
		noMarker(t, base, name+" env")
		noMarker(t, bin, name+" env bin")
	}
	if ran == 0 {
		t.Fatal("no POSIX interpreter found")
	}
	if !strings.Contains(script, "$(touch M)") {
		t.Fatal("positive control: the program path must need quoting")
	}
}
