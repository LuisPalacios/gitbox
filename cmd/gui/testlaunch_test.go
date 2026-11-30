//go:build !gitboxserver

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

// The helper process of TestForwardedTestLaunchLeavesNoFixture: a test-mode
// launch of the window kind in this variable.
const testLaunchKindEnv = "GITBOX_TEST_LAUNCH_KIND"

// testLaunchExit is the helper's exit code. Like a launch that Wails hands
// to a running window, the helper ends without removing anything (a test
// cannot call os.Exit(0)).
const testLaunchExit = 3

// A test-mode launch that a running test window of its kind receives
// leaves no fixture behind and touches no config (#462): Wails ends that
// process inside wails.Run, before any cleanup. Each launch runs in a
// process of its own, with a scratch temp folder (TestMain gives it a fresh
// home inside it), and the test counts the fixture folders around it.
func TestForwardedTestLaunchLeavesNoFixture(t *testing.T) {
	if kind := os.Getenv(testLaunchKindEnv); kind != "" {
		// TestMain gave this process a fresh home; a launch that reads or
		// writes a config there leaves it non-empty.
		forward, err := NewApp().prepareTestLaunch(kind)
		home, _ := os.UserHomeDir()
		entries, _ := os.ReadDir(home)
		switch {
		case err != nil:
			fmt.Println("error:", err)
		case forward:
			fmt.Printf("forward home=%d\n", len(entries))
		default:
			fmt.Printf("window home=%d\n", len(entries))
		}
		os.Exit(testLaunchExit)
	}

	scratch := t.TempDir()
	tmp, fixture := filepath.Join(scratch, "tmp"), filepath.Join(scratch, "fixture")
	for _, dir := range []string{tmp, fixture} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	data := `{"version":5,"global":{"roots":["~/fixture"]},"accounts":{},"sources":{},"mirrors":{}}`
	if err := os.WriteFile(filepath.Join(fixture, "test-gitbox.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	// The test window locks of this process live in the scratch temp folder.
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, tmp)
	}

	launch := func(t *testing.T, kind string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestForwardedTestLaunchLeavesNoFixture$")
		git.HideWindow(cmd)
		cmd.Dir = fixture
		cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool {
			return strings.HasPrefix(kv, "XDG_CONFIG_HOME=")
		}), testLaunchKindEnv+"="+kind, "TMPDIR="+tmp, "TMP="+tmp, "TEMP="+tmp)
		out, err := cmd.Output()
		if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != testLaunchExit {
			t.Fatalf("launch of %s: %v\n%s", kind, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	fixtures := func(t *testing.T) []string {
		t.Helper()
		entries, err := os.ReadDir(tmp)
		if err != nil {
			t.Fatal(err)
		}
		var dirs []string
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), "gitbox-test-") {
				dirs = append(dirs, e.Name())
			}
		}
		return dirs
	}

	for _, kind := range []string{config.TestWindowMain, config.TestWindowTerminals} {
		t.Run(kind, func(t *testing.T) {
			// Positive control: with no test window running, the launch is
			// the window, and the count sees the fixture it prepared.
			before := fixtures(t)
			if got := launch(t, kind); got != "window home=0" {
				t.Fatalf("launch with no test window = %q, want window", got)
			}
			after := fixtures(t)
			if len(after) != len(before)+1 {
				t.Fatalf("the count missed the window's fixture: %v, then %v", before, after)
			}
			for _, name := range after {
				if !slices.Contains(before, name) {
					if err := os.RemoveAll(filepath.Join(tmp, name)); err != nil {
						t.Fatal(err)
					}
				}
			}

			// A running test window of this kind holds its lock.
			lock, err := config.HoldTestWindow(kind)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(lock.Release)
			before = fixtures(t)
			got := []string{launch(t, kind), launch(t, kind)}
			if after := fixtures(t); !slices.Equal(after, before) {
				t.Fatalf("forwarded launches left fixtures: %v, then %v", before, after)
			}
			// Each launch went to the running window and left its home
			// empty: it read and wrote no config.
			for _, g := range got {
				if g != "forward home=0" {
					t.Fatalf("launch with a running test window = %q, want forward with an empty home", g)
				}
			}
		})
	}
}
