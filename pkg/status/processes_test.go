package status

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

// perDirRunner counts the git processes started in each folder.
type perDirRunner struct {
	inner git.Runner
	mu    sync.Mutex
	n     map[string]int
}

func (r *perDirRunner) Run(ctx context.Context, req git.Request) (git.Result, error) {
	r.mu.Lock()
	r.n[req.Dir]++
	r.mu.Unlock()
	return r.inner.Run(ctx, req)
}

// TestCheckAll_OneGitProcessPerClone is the process count of #433: a clone
// whose default branch the ref files settle costs the sweep one git process,
// and a reftable clone falls back to git's lookup with the same state.
func TestCheckAll_OneGitProcessPerClone(t *testing.T) {
	_, bare := initTestRepo(t)
	dir := t.TempDir()
	clone := func(name string, args ...string) {
		runGit(t, dir, append(append([]string{"clone", "-q"}, args...), bare, name)...)
	}
	clone("loose")
	clone("packed")
	path := func(name string) string { return filepath.Join(dir, name) }
	runGit(t, path("packed"), "update-ref", "--no-deref", "refs/remotes/origin/HEAD", "HEAD")
	runGit(t, path("packed"), "pack-refs", "--all")
	clone("nohead")
	runGit(t, path("nohead"), "remote", "set-head", "origin", "-d")
	repos := map[string]config.Repo{"loose": {}, "packed": {}, "nohead": {}}
	reftable := false
	if res, err := git.Run(t.Context(), git.Request{Dir: dir, Args: []string{"clone", "-q", "--ref-format=reftable", bare, "table"}}); err == nil {
		reftable = true
		repos["table"] = config.Repo{}
	} else {
		t.Logf("no reftable clone (exit %d): its fallback is covered where git supports it", res.ExitCode)
	}
	cfg := &config.Config{
		Version:  config.CurrentVersion,
		Global:   config.GlobalConfig{Roots: []string{dir}},
		Accounts: map[string]config.Account{"A": {Provider: "generic", URL: "https://example.com", Username: "u"}},
		Sources:  map[string]config.Source{"S": {Account: "A", Folder: ".", Repos: repos}},
	}

	counter := &perDirRunner{inner: git.Default, n: map[string]int{}}
	git.SetRunnerForTest(t, counter)
	results, err := CheckAllContext(t.Context(), cfg, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, rs := range results {
		if rs.State != Clean || rs.Branch != "master" || !rs.IsDefault || !rs.DefaultKnown || rs.Pull.Unknown {
			t.Errorf("%s: %+v, want a clean default master", rs.Repo, rs)
		}
		got := counter.n[path(rs.Repo)]
		if rs.Repo == "table" {
			if got < 2 {
				t.Errorf("reftable clone started %d git processes, want the fallback to git", got)
			}
			continue
		}
		if got != 1 {
			t.Errorf("%s started %d git processes, want 1", rs.Repo, got)
		}
	}
	if len(results) != len(repos) || (reftable && counter.n[path("table")] == 0) {
		t.Fatalf("results %d for %d repos", len(results), len(repos))
	}
}
