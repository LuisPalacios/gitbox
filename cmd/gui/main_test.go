package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

// TestMain gives the tests a home folder of their own. The SSH setup writes
// keys and Host entries into ~/.ssh unless the config names another folder
// (#244), and other flows fall back to the home folder the same way, so no
// test may reach the real one. The Go caches keep their real places:
// TestGitboxServerBinary builds the server.
func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
	if err == nil {
		values := strings.Split(strings.TrimSpace(string(out)), "\n")
		for i, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
			if i < len(values) && os.Getenv(name) == "" {
				_ = os.Setenv(name, strings.TrimSpace(values[i]))
			}
		}
	}
	home, err := os.MkdirTemp("", "gitbox-gui-home")
	if err != nil {
		fmt.Fprintln(os.Stderr, "test home:", err)
		return 1
	}
	defer os.RemoveAll(home)
	for _, name := range []string{"HOME", "USERPROFILE"} {
		_ = os.Setenv(name, home)
	}
	// config.ConfigRoot prefers XDG_CONFIG_HOME, which GitHub's runners set.
	// Left in place, it would put every test's credential files in one
	// folder outside the home, and a test that moves its home would still
	// share it with the rest (#374).
	_ = os.Unsetenv("XDG_CONFIG_HOME")
	// The app removes its Git inspection folder on exit; the tests must too,
	// or every run leaves one in TMPDIR.
	defer git.CloseInspectionProfile()
	// The tests run from an empty folder of their own, not from cmd/gui
	// (#592). Go's test cache keys a package on every path its tests touch
	// inside the module, folders included: a relative path that resolved
	// against cmd/gui tied the cached result to that folder and to the ones
	// a build regenerates there. Tests reach the repository through pkgDir.
	if pkgDir, err = os.Getwd(); err != nil {
		fmt.Fprintln(os.Stderr, "package folder:", err)
		return 1
	}
	if os.Getenv(testLaunchKindEnv) != "" {
		return m.Run() // a launch child of testlaunch_test.go runs where its parent put it
	}
	work, err := os.MkdirTemp("", "gitbox-gui-cwd")
	if err != nil {
		fmt.Fprintln(os.Stderr, "test working folder:", err)
		return 1
	}
	defer os.RemoveAll(work)
	if err := os.Chdir(work); err != nil {
		fmt.Fprintln(os.Stderr, "test working folder:", err)
		return 1
	}
	// Windows cannot remove the current folder.
	defer func() { _ = os.Chdir(home) }()
	return m.Run()
}

// pkgDir is the absolute path of cmd/gui. The tests run from another folder
// (TestMain), so a test that reads a file of the repository builds its path
// from here, with pkgPath or repoPath.
var pkgDir string

// pkgPath returns the absolute path of a file under cmd/gui.
func pkgPath(elem ...string) string {
	return filepath.Join(append([]string{pkgDir}, elem...)...)
}

// repoPath returns the absolute path of a file of the repository.
func repoPath(elem ...string) string {
	return filepath.Join(append([]string{pkgDir, "..", ".."}, elem...)...)
}

// TestHomeIsTheTestsOwn: the home and config folders the tests see are the
// ones TestMain made, not the user's.
func TestHomeIsTheTestsOwn(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || !strings.Contains(home, "gitbox-gui-home") {
		t.Errorf("os.UserHomeDir() = %q, %v; want the test home", home, err)
	}
	if root := config.ConfigRoot(); root != filepath.Join(home, ".config") {
		t.Errorf("config.ConfigRoot() = %q, want the test home's .config", root)
	}
}
