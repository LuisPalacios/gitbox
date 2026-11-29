package git

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

// countingRunner counts the git processes the runner under it starts.
type countingRunner struct {
	inner Runner
	n     atomic.Int64
}

func (c *countingRunner) Run(ctx context.Context, req Request) (Result, error) {
	c.n.Add(1)
	return c.inner.Run(ctx, req)
}

// checkDefaultBranch compares DefaultBranchContext with git's own lookup
// and checks whether it started git.
func checkDefaultBranch(t *testing.T, repo, want string, viaGit bool) {
	t.Helper()
	gitName, gitErr := defaultBranchGit(context.Background(), repo)
	if gitName != want || (want == "") != (gitErr != nil) {
		t.Fatalf("git lookup = %q, %v; want %q", gitName, gitErr, want)
	}
	counter := &countingRunner{inner: Default}
	SetRunnerForTest(t, counter)
	name, err := DefaultBranchContext(context.Background(), repo)
	if name != gitName || (err == nil) != (gitErr == nil) {
		t.Fatalf("DefaultBranchContext = %q, %v; git says %q, %v", name, err, gitName, gitErr)
	}
	if err != nil && err.Error() != gitErr.Error() {
		t.Errorf("error %q, git lookup %q", err, gitErr)
	}
	if started := counter.n.Load() > 0; started != viaGit {
		t.Errorf("started %d git processes, want git used = %v", counter.n.Load(), viaGit)
	}
}

func TestDefaultBranchFromFiles(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(t *testing.T, clone string) string
		want   string
		viaGit bool
	}{
		{"loose origin/HEAD", func(t *testing.T, clone string) string { return clone }, "master", false},
		{"packed main without origin/HEAD", func(t *testing.T, clone string) string {
			runGit(t, clone, "branch", "main")
			runGit(t, clone, "remote", "set-head", "origin", "-d")
			runGit(t, clone, "pack-refs", "--all")
			if _, err := os.Stat(filepath.Join(clone, ".git", "refs", "heads", "main")); !os.IsNotExist(err) {
				t.Fatalf("main is still loose: %v", err)
			}
			return clone
		}, "main", false},
		{"packed master and a packed plain origin/HEAD", func(t *testing.T, clone string) string {
			runGit(t, clone, "update-ref", "--no-deref", "refs/remotes/origin/HEAD", "HEAD")
			runGit(t, clone, "pack-refs", "--all")
			return clone
		}, "master", false},
		{"loose main before master", func(t *testing.T, clone string) string {
			runGit(t, clone, "remote", "set-head", "origin", "-d")
			runGit(t, clone, "branch", "main")
			return clone
		}, "main", false},
		{"origin/HEAD into another remote", func(t *testing.T, clone string) string {
			runGit(t, clone, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/upstream/trunk")
			return clone
		}, "master", false},
		{"missing", func(t *testing.T, clone string) string {
			runGit(t, clone, "remote", "set-head", "origin", "-d")
			runGit(t, clone, "branch", "-m", "master", "trunk")
			return clone
		}, "", false},
		{"linked worktree", func(t *testing.T, clone string) string {
			runGit(t, clone, "pack-refs", "--all")
			tree := filepath.Join(t.TempDir(), "tree")
			runGit(t, clone, "worktree", "add", "-q", "-b", "feature", tree)
			return tree
		}, "master", false},
		{"linked worktree without its common dir", func(t *testing.T, clone string) string {
			tree := filepath.Join(t.TempDir(), "tree")
			runGit(t, clone, "worktree", "add", "-q", "-b", "feature", tree)
			if err := os.Remove(filepath.Join(clone, ".git", "worktrees", "tree", "commondir")); err != nil {
				t.Fatal(err)
			}
			return tree
		}, "", true},
		{"linked worktree with an unreadable common dir link", func(t *testing.T, clone string) string {
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("needs POSIX permissions and a non-root user")
			}
			tree := filepath.Join(t.TempDir(), "tree")
			runGit(t, clone, "worktree", "add", "-q", "-b", "feature", tree)
			link := filepath.Join(clone, ".git", "worktrees", "tree", "commondir")
			if err := os.Chmod(link, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(link, 0o644) })
			return tree
		}, "", true},
		{"separate git dir", func(t *testing.T, clone string) string {
			moved := filepath.Join(t.TempDir(), "gitdir")
			if err := os.Rename(filepath.Join(clone, ".git"), moved); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(clone, ".git"), "gitdir: "+moved+"\n")
			return clone
		}, "master", false},
		{"garbage origin/HEAD", func(t *testing.T, clone string) string {
			writeFile(t, filepath.Join(clone, ".git", "refs", "remotes", "origin", "HEAD"), "not a ref\n")
			return clone
		}, "master", true},
		{"symbolic main", func(t *testing.T, clone string) string {
			runGit(t, clone, "remote", "set-head", "origin", "-d")
			runGit(t, clone, "symbolic-ref", "refs/heads/main", "refs/heads/master")
			return clone
		}, "main", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clone, _ := initTestRepo(t)
			checkDefaultBranch(t, tc.setup(t, clone), tc.want, tc.viaGit)
		})
	}
}

func TestDefaultBranchFromFiles_Reftable(t *testing.T) {
	clone, bare := initTestRepo(t)
	table := filepath.Join(filepath.Dir(clone), "table")
	res, err := Run(context.Background(), Request{Dir: filepath.Dir(table), Args: []string{"clone", "-q", "--ref-format=reftable", bare, table}})
	if err != nil {
		err = failure(context.Background(), "clone", err, res, res.Stderr)
		t.Skipf("git cannot clone with reftable: %v", err)
	}
	checkDefaultBranch(t, table, "master", true)
}

func TestDefaultBranchFromFiles_UnreadableRefs(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	clone, _ := initTestRepo(t)
	origin := filepath.Join(clone, ".git", "refs", "remotes", "origin")
	if err := os.Chmod(origin, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(origin, 0o755) })
	checkDefaultBranch(t, clone, "master", true)
}

func TestDefaultBranchContext_Cancelled(t *testing.T) {
	clone, _ := initTestRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if name, err := DefaultBranchContext(ctx, clone); err == nil || name != "" {
		t.Fatalf("cancelled lookup = %q, %v", name, err)
	}
}

func TestScanPackedRefs(t *testing.T) {
	id := strings.Repeat("ab", 20)
	for name, tc := range map[string]struct {
		content string
		listed  bool
		ok      bool
	}{
		"header and peeled": {"# pack-refs with: peeled fully-peeled sorted \n" + id + " refs/tags/v1\n^" + id + "\n" + id + " refs/heads/main\n", true, true},
		"absent":            {id + " refs/heads/mainline\n", false, true},
		"empty":             {"", false, true},
		"bad id":            {"xyz refs/heads/main\n", false, false},
		"no ref":            {id + "\n", false, false},
		"bad peel":          {id + " refs/tags/v1\n^zz\n", false, false},
		"late header":       {id + " refs/heads/x\n# comment\n", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "packed-refs"), tc.content)
			listed, ok := readPackedRefs(dir, "refs/heads/main")
			if ok != tc.ok || (ok && listed["refs/heads/main"] != tc.listed) {
				t.Fatalf("readPackedRefs = %v, %v; want listed %v, ok %v", listed, ok, tc.listed, tc.ok)
			}
		})
	}
}

func TestValidRefName(t *testing.T) {
	for name, want := range map[string]bool{
		"refs/remotes/origin/main":           true,
		"refs/remotes/origin/release/stable": true,
		"refs/remotes/origin/../x":           false,
		"refs/remotes/origin/.hidden":        false,
		"refs/remotes/origin/a.lock":         false,
		"refs/remotes/origin/a b":            false,
		"refs/remotes/origin/a@{1}":          false,
		"refs/remotes/origin/":               false,
		"refs/remotes//x":                    false,
		"refs/remotes/origin/x.":             false,
		"":                                   false,
	} {
		if got := validRefName(name); got != want {
			t.Errorf("validRefName(%q) = %v, want %v", name, got, want)
		}
	}
}
