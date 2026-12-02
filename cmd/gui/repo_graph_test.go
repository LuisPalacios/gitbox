package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

func TestGetRepoGraph(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "global.gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git.GitBin(), args...)
		cmd.Dir = dir
		cmd.Env = git.Environ()
		git.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "--initial-branch=main")
	run("config", "user.name", "Test Author")
	run("config", "user.email", "test@example.invalid")
	run("commit", "--allow-empty", "-m", "First")
	run("commit", "--allow-empty", "-m", "Second")
	head := run("rev-parse", "HEAD")
	cfg := &config.Config{Sources: map[string]config.Source{
		"account-a": {Repos: map[string]config.Repo{"org/repo": {CloneFolder: dir}}},
	}}

	// A read-only host serves the graph: it only reads.
	for _, ro := range []bool{false, true} {
		opts := []testAppOption{withCfg(cfg), withRefreshClosed()}
		if ro {
			opts = append(opts, withReadOnly())
		}
		a := newTestApp(opts...)
		graph := a.GetRepoGraph("account-a", "org/repo", 0, true)
		if graph.Error != "" || len(graph.Rows) != 3 || !graph.Rows[0].Unsaved || graph.Rows[1].Hash != head || !graph.Rows[1].Head || graph.Branch != "main" {
			t.Fatalf("read-only=%v graph = %#v", ro, graph)
		}
		if graph.Rows[1].Subject != "Second" || graph.Rows[1].Author != "Test Author" || graph.More {
			t.Fatalf("read-only=%v rows = %#v", ro, graph.Rows)
		}
	}

	a := newTestApp(withCfg(cfg), withRefreshClosed())
	if missing := a.GetRepoGraph("account-a", "org/other", 0, false); missing.Error == "" || missing.Rows == nil || len(missing.Rows) != 0 {
		t.Fatalf("missing clone = %#v", missing)
	}
	if bad := a.GetRepoGraph("account-a", "org/repo", -5, false); bad.Error == "" || len(bad.Rows) != 0 {
		t.Fatalf("negative position = %#v", bad)
	}
}
