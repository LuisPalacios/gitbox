package status

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initTestRepo(t *testing.T) (clone, bare string) {
	t.Helper()
	dir := t.TempDir()
	bare = filepath.Join(dir, "remote.git")
	runGit(t, dir, "init", "--bare", bare)
	clone = filepath.Join(dir, "clone")
	runGit(t, dir, "clone", bare, clone)
	runGit(t, clone, "config", "user.name", "Test")
	runGit(t, clone, "config", "user.email", "test@test.com")
	writeFile(t, filepath.Join(clone, "README.md"), "# test\n")
	runGit(t, clone, "add", "README.md")
	runGit(t, clone, "commit", "-m", "initial")
	runGit(t, clone, "push", "origin", "master")
	return clone, bare
}

func TestCheckClean(t *testing.T) {
	clone, _ := initTestRepo(t)
	rs := CheckContext(t.Context(), clone)
	if rs.State != Clean {
		t.Errorf("state = %v, want Clean", rs.State)
	}
}

func TestCheck_BranchPopulated(t *testing.T) {
	clone, _ := initTestRepo(t)
	rs := CheckContext(t.Context(), clone)
	if rs.Branch == "" {
		t.Error("expected Branch to be populated")
	}
	// initTestRepo creates a repo with master as default.
	if rs.Branch != "master" {
		t.Errorf("branch = %q, want %q", rs.Branch, "master")
	}
}

func TestCheck_IsDefault(t *testing.T) {
	clone, _ := initTestRepo(t)
	rs := CheckContext(t.Context(), clone)
	if !rs.IsDefault {
		t.Error("expected IsDefault = true for default branch")
	}
}

func TestCheck_FeatureBranch(t *testing.T) {
	clone, _ := initTestRepo(t)
	runGit(t, clone, "checkout", "-b", "feature-xyz")
	rs := CheckContext(t.Context(), clone)
	if rs.Branch != "feature-xyz" {
		t.Errorf("branch = %q, want %q", rs.Branch, "feature-xyz")
	}
	if rs.IsDefault {
		t.Error("expected IsDefault = false for feature branch")
	}
	// Local branch with no upstream → NoUpstream state.
	if rs.State != NoUpstream {
		t.Errorf("state = %v, want NoUpstream", rs.State)
	}
}

// A branch with no upstream in a clone whose default cannot be named (no
// origin/HEAD, no main or master) is not the default: the check settles
// instead of leaving the row waiting for an answer that never comes.
func TestCheck_NoDefaultBranchSettles(t *testing.T) {
	clone, _ := initTestRepo(t)
	runGit(t, clone, "remote", "set-head", "origin", "-d")
	runGit(t, clone, "checkout", "-q", "-b", "develop")
	runGit(t, clone, "branch", "-q", "-D", "master")
	rs := CheckContext(t.Context(), clone)
	if rs.State != NoUpstream || rs.Branch != "develop" {
		t.Fatalf("state = %v on %q, want NoUpstream on develop", rs.State, rs.Branch)
	}
	if !rs.DefaultKnown || rs.IsDefault {
		t.Errorf("DefaultKnown = %v, IsDefault = %v, want a known non-default branch", rs.DefaultKnown, rs.IsDefault)
	}
}

func TestCheck_DetachedHead(t *testing.T) {
	clone, _ := initTestRepo(t)
	// Detach HEAD at the current commit.
	runGit(t, clone, "checkout", "--detach", "HEAD")
	rs := CheckContext(t.Context(), clone)
	if rs.Branch != "(detached)" {
		t.Errorf("branch = %q, want %q", rs.Branch, "(detached)")
	}
	if rs.IsDefault {
		t.Error("expected IsDefault = false for detached HEAD")
	}
	// The row names the version it sits on by its short commit id.
	out, err := exec.Command("git", "-C", clone, "rev-parse", "--short=7", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(string(out))
	if len(want) != 7 || rs.Head != want {
		t.Errorf("head = %q, want %q", rs.Head, want)
	}
}

func TestCheck_HeadOnlyWhenDetached(t *testing.T) {
	clone, _ := initTestRepo(t)
	if rs := CheckContext(t.Context(), clone); rs.Branch == "(detached)" || rs.Head != "" {
		t.Errorf("branch %q carries head %q, want none on a branch", rs.Branch, rs.Head)
	}
}

func TestCheckDirty(t *testing.T) {
	clone, _ := initTestRepo(t)
	writeFile(t, filepath.Join(clone, "README.md"), "# changed\n")
	rs := CheckContext(t.Context(), clone)
	if rs.State != Dirty {
		t.Errorf("state = %v, want Dirty", rs.State)
	}
	if rs.Modified == 0 {
		t.Error("expected modified > 0")
	}
}

// A dirty clone reports Dirty whether or not its branch follows one on the
// server; NoUpstream tells the two apart, so the row never claims a local
// branch is in sync with origin (#569).
func TestCheckDirty_ReportsNoUpstream(t *testing.T) {
	clone, _ := initTestRepo(t)
	writeFile(t, filepath.Join(clone, "README.md"), "# changed\n")
	if rs := CheckContext(t.Context(), clone); rs.State != Dirty || rs.NoUpstream {
		t.Fatalf("tracked: state = %v, NoUpstream = %v, want Dirty following its upstream", rs.State, rs.NoUpstream)
	}
	runGit(t, clone, "checkout", "-q", "-b", "spike")
	rs := CheckContext(t.Context(), clone)
	if rs.State != Dirty || !rs.NoUpstream || rs.Branch != "spike" {
		t.Fatalf("local: state = %v on %q, NoUpstream = %v, want Dirty without upstream", rs.State, rs.Branch, rs.NoUpstream)
	}
}

func TestCheckNotCloned(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".git"), "gitdir: nonexistent-worktree-metadata\n")
	for _, path := range []string{filepath.Join(dir, "nonexistent"), dir} {
		rs := CheckContext(t.Context(), path)
		if rs.State != NotCloned {
			t.Errorf("state = %v, want NotCloned", rs.State)
		}
	}
}

// A clone whose files git never wrote reports the checkout failure, not
// every file as deleted, and Pull all leaves it alone (#629).
func TestCheckCheckoutMissing(t *testing.T) {
	_, bare := initTestRepo(t)
	path := filepath.Join(t.TempDir(), "nocheckout")
	runGit(t, filepath.Dir(path), "clone", "--no-checkout", bare, path)
	for _, forPull := range []bool{false, true} {
		rs := checkContext(t.Context(), path, forPull)
		ge, ok := errors.AsType[*git.GitError](rs.Failure)
		if rs.State != Error || !ok || ge.Code != git.CodeCheckoutFailed || rs.Modified != 0 {
			t.Errorf("forPull=%v: %+v", forPull, rs)
		}
		if rs.Pull.Unknown != forPull || rs.Pull.CloneObstructed {
			t.Errorf("forPull=%v: pull evidence %+v", forPull, rs.Pull)
		}
	}
}

func TestCheckBehind(t *testing.T) {
	clone, bare := initTestRepo(t)

	// Create a second clone, push a commit.
	dir := t.TempDir()
	clone2 := filepath.Join(dir, "clone2")
	runGit(t, dir, "clone", bare, clone2)
	runGit(t, clone2, "config", "user.name", "Test")
	runGit(t, clone2, "config", "user.email", "test@test.com")
	writeFile(t, filepath.Join(clone2, "new.txt"), "new\n")
	runGit(t, clone2, "add", "new.txt")
	runGit(t, clone2, "commit", "-m", "new commit")
	runGit(t, clone2, "push", "origin", "master")

	// Fetch in original clone.
	runGit(t, clone, "fetch", "--all")

	rs := CheckContext(t.Context(), clone)
	if rs.State != Behind {
		t.Errorf("state = %v, want Behind", rs.State)
	}
	if rs.Behind != 1 {
		t.Errorf("behind = %d, want 1", rs.Behind)
	}
}

func TestCheckAhead(t *testing.T) {
	clone, _ := initTestRepo(t)
	writeFile(t, filepath.Join(clone, "local.txt"), "local\n")
	runGit(t, clone, "add", "local.txt")
	runGit(t, clone, "commit", "-m", "local")

	rs := CheckContext(t.Context(), clone)
	if rs.State != Ahead {
		t.Errorf("state = %v, want Ahead", rs.State)
	}
	if rs.Ahead != 1 {
		t.Errorf("ahead = %d, want 1", rs.Ahead)
	}
}

func TestCheckAll(t *testing.T) {
	clone, _ := initTestRepo(t)
	dir := filepath.Dir(clone)

	// Build a config pointing to our test repo.
	cfg := &config.Config{
		Version: config.CurrentVersion,
		Global: config.GlobalConfig{
			Roots: []string{dir},
		},
		Accounts: map[string]config.Account{
			"TestAccount": {
				Provider: "generic",
				URL:      "https://example.com",
				Username: "test",
				Name:     "Test",
				Email:    "test@test.com",
			},
		},
		Sources: map[string]config.Source{
			"TestSource": {
				Account: "TestAccount",
				Folder:  ".", // repos directly under dir
				Repos: map[string]config.Repo{
					"clone":       {CredentialType: "gcm"},
					"nonexistent": {CredentialType: "gcm"},
				},
			},
		},
	}

	results := CheckAll(cfg)
	if len(results) != 2 {
		t.Fatalf("results count = %d, want 2", len(results))
	}

	// Find each result.
	states := map[string]State{}
	for _, r := range results {
		states[r.Repo] = r.State
	}
	if states["clone"] != Clean {
		t.Errorf("clone state = %v, want Clean", states["clone"])
	}
	if states["nonexistent"] != NotCloned {
		t.Errorf("nonexistent state = %v, want NotCloned", states["nonexistent"])
	}
}

// TestCheckAll_Ordered verifies that CheckAll's parallel worker pool
// preserves the iteration order of OrderedSourceKeys × OrderedRepoKeys.
// Regression guard for the parallelization introduced in issue #57.
func TestCheckAll_Ordered(t *testing.T) {
	dir := t.TempDir()

	// Build a config with multiple sources, each with multiple repos.
	// None of the repos exist on disk — Check returns NotCloned quickly,
	// which is enough to test ordering without spawning real git processes.
	sourceOrder := []string{"src-a", "src-b", "src-c"}
	var repoOrder []string
	for i := range 10 {
		repoOrder = append(repoOrder, fmt.Sprintf("org/repo-%02d", i))
	}

	cfg := &config.Config{
		Version:     config.CurrentVersion,
		Global:      config.GlobalConfig{Roots: []string{dir}},
		SourceOrder: sourceOrder,
		Accounts: map[string]config.Account{
			"acctA": {Provider: "github", URL: "https://example.com", Username: "a"},
		},
		Sources: map[string]config.Source{},
	}
	for _, s := range sourceOrder {
		repos := map[string]config.Repo{}
		for _, r := range repoOrder {
			repos[r] = config.Repo{CredentialType: "gcm"}
		}
		// Copy repoOrder so every source has an independent slice.
		ro := append([]string(nil), repoOrder...)
		cfg.Sources[s] = config.Source{
			Account:   "acctA",
			Folder:    s,
			Repos:     repos,
			RepoOrder: ro,
		}
	}

	results := CheckAll(cfg)
	if got, want := len(results), len(sourceOrder)*len(repoOrder); got != want {
		t.Fatalf("results count = %d, want %d", got, want)
	}

	var expected []string
	for _, s := range sourceOrder {
		for _, r := range repoOrder {
			expected = append(expected, s+"|"+r)
		}
	}
	for i, r := range results {
		got := r.Source + "|" + r.Repo
		if got != expected[i] {
			t.Errorf("results[%d] = %q, want %q", i, got, expected[i])
		}
		if r.State != NotCloned {
			t.Errorf("results[%d] state = %v, want NotCloned", i, r.State)
		}
		if r.Account != "acctA" {
			t.Errorf("results[%d] account = %q, want %q", i, r.Account, "acctA")
		}
	}
}

func TestResolveRepoPath(t *testing.T) {
	sep := string(filepath.Separator)
	tests := []struct {
		name         string
		root         string
		sourceFolder string
		repoName     string
		repo         config.Repo
		wantSuffix   string
	}{
		{
			name:         "default: org/repo → nested dirs",
			root:         "/home/user/git",
			sourceFolder: "github",
			repoName:     "MyGitHubUser/my-repo",
			wantSuffix:   sep + "github" + sep + "MyGitHubUser" + sep + "my-repo",
		},
		{
			name:         "id_folder override: changes 2nd level",
			root:         "/home/user/git",
			sourceFolder: "github",
			repoName:     "MyOrg/myorg.web",
			repo:         config.Repo{IdFolder: "myorg-rest"},
			wantSuffix:   sep + "github" + sep + "myorg-rest" + sep + "myorg.web",
		},
		{
			name:         "clone_folder override: changes 3rd level",
			root:         "/home/user/git",
			sourceFolder: "github",
			repoName:     "MyOrg/myorg.github.io",
			repo:         config.Repo{CloneFolder: "website"},
			wantSuffix:   sep + "github" + sep + "MyOrg" + sep + "website",
		},
		{
			name:         "both overrides",
			root:         "/home/user/git",
			sourceFolder: "github",
			repoName:     "MyOrg/myorg.github.io",
			repo:         config.Repo{IdFolder: "sw-rest", CloneFolder: "website"},
			wantSuffix:   sep + "github" + sep + "sw-rest" + sep + "website",
		},
		{
			name:         "absolute clone_folder replaces everything",
			root:         "/home/user/git",
			sourceFolder: "github",
			repoName:     "org/my-repo",
			repo:         config.Repo{CloneFolder: "/opt/repos/special"},
			wantSuffix:   "/opt/repos/special",
		},
		{
			name:         "tilde clone_folder replaces everything",
			root:         "/home/user/git",
			sourceFolder: "github",
			repoName:     "org/my-config",
			repo:         config.Repo{CloneFolder: "~/.config/my-config"},
			wantSuffix:   ".config" + sep + "my-config", // partial check, tilde expanded
		},
		{
			name:         "../ clone_folder resolves against the root",
			root:         "/home/user/git",
			sourceFolder: "github",
			repoName:     "org/side",
			repo:         config.Repo{CloneFolder: "../side"},
			wantSuffix:   "/home/user/side",
		},
		{
			name:         "no slash in repo name",
			root:         "/home/user/git",
			sourceFolder: "github",
			repoName:     "simple-repo",
			wantSuffix:   sep + "github" + sep + "simple-repo",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ResolveRepoPath(tt.root, tt.sourceFolder, tt.repoName, tt.repo)
			if runtime.GOOS == "windows" && tt.repo.CloneFolder != "" && (filepath.IsAbs(config.ExpandTilde(tt.repo.CloneFolder))) {
				if !filepath.IsAbs(got) {
					t.Errorf("expected absolute path, got %q", got)
				}
				return
			}
			if !containsSuffix(got, tt.wantSuffix) {
				t.Errorf("ResolveRepoPath() = %q, want suffix %q", got, tt.wantSuffix)
			}
		})
	}
}

func TestRepoPath_FollowsSourceAndRepoRoots(t *testing.T) {
	cfg := &config.Config{
		Global: config.GlobalConfig{Roots: []string{"/r1", "/r2"}},
		Sources: map[string]config.Source{
			"one": {Account: "a", Repos: map[string]config.Repo{"org/x": {}, "org/y": {Root: "/r3"}}},
			"two": {Account: "a", Root: "/r2", Folder: "work", Repos: map[string]config.Repo{"org/z": {}}},
		},
	}
	for _, c := range []struct{ src, repo, want string }{
		{"one", "org/x", "/r1/one/org/x"},
		{"one", "org/y", "/r3/one/org/y"},
		{"two", "org/z", "/r2/work/org/z"},
	} {
		got := filepath.ToSlash(RepoPath(cfg, c.src, c.repo, cfg.Sources[c.src].Repos[c.repo]))
		if !strings.HasSuffix(got, c.want) {
			t.Errorf("RepoPath(%s, %s) = %q, want %q", c.src, c.repo, got, c.want)
		}
	}
}

func containsSuffix(s, suffix string) bool {
	// Normalize separators for cross-platform.
	s = filepath.ToSlash(s)
	suffix = filepath.ToSlash(suffix)
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func TestStateString(t *testing.T) {
	tests := []struct {
		state State
		want  string
	}{
		{Clean, "clean"},
		{Dirty, "dirty"},
		{Behind, "behind"},
		{Ahead, "ahead"},
		{Diverged, "diverged"},
		{Conflict, "conflict"},
		{NotCloned, "not cloned"},
		{Error, "error"},
		{RootOffline, "root offline"},
	}
	for _, tt := range tests {
		if got := tt.state.String(); got != tt.want {
			t.Errorf("State(%d).String() = %q, want %q", tt.state, got, tt.want)
		}
	}
}

// TestCheckAll_RootOffline verifies a repo whose clone root is missing reads
// "root offline" instead of "not cloned", while a repo pinned by an
// absolute clone_folder still gets a real check (#149).
func TestCheckAll_RootOffline(t *testing.T) {
	online := t.TempDir()
	missing := filepath.Join(t.TempDir(), "unplugged")
	cfg := &config.Config{
		Global: config.GlobalConfig{Roots: []string{online, missing}},
		Sources: map[string]config.Source{
			"a": {Account: "acct", Repos: map[string]config.Repo{
				"org/here":   {},
				"org/away":   {Root: missing},
				"org/pinned": {Root: missing, CloneFolder: filepath.Join(online, "pinned")},
			}},
		},
	}
	got := map[string]State{}
	for _, rs := range CheckAll(cfg) {
		got[rs.Repo] = rs.State
	}
	want := map[string]State{"org/here": NotCloned, "org/away": RootOffline, "org/pinned": NotCloned}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("states = %v, want %v", got, want)
	}
}

func TestClassify_StatusPriority(t *testing.T) {
	for _, tc := range []struct {
		name string
		git  git.RepoStatus
		want State
	}{
		{"modified and behind", git.RepoStatus{Upstream: "origin/main", Changed: 1, Behind: 2}, Dirty},
		{"conflict and behind", git.RepoStatus{Upstream: "origin/main", Conflicts: 1, Behind: 2}, Conflict},
		{"ahead and behind", git.RepoStatus{Upstream: "origin/main", Ahead: 1, Behind: 2}, Diverged},
		{"no upstream", git.RepoStatus{}, NoUpstream},
		{"untracked without upstream", git.RepoStatus{Untracked: 1}, Dirty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.git); got != tc.want {
				t.Errorf("status = %v, want %v", got, tc.want)
			}
		})
	}
}

// A clone with linked worktrees reports each one's folder, branch and local
// changes; a worktree whose folder is gone is missing, and no git runs for
// it (#521).
func TestCheckReportsLinkedWorktrees(t *testing.T) {
	clone, _ := initTestRepo(t)
	base := filepath.Dir(clone)
	clean := filepath.Join(base, "wt-clean")
	dirty := filepath.Join(base, "wt-dirty")
	gone := filepath.Join(base, "wt-gone")
	runGit(t, clone, "worktree", "add", "-q", "-b", "clean", clean)
	runGit(t, clone, "worktree", "add", "-q", "--detach", dirty)
	runGit(t, clone, "worktree", "add", "-q", "-b", "gone", gone)
	writeFile(t, filepath.Join(dirty, "README.md"), "changed\n")
	writeFile(t, filepath.Join(dirty, "new.txt"), "new\n")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	recorder := &dirRecorder{inner: git.Default}
	git.SetRunnerForTest(t, recorder)

	rs := CheckContext(t.Context(), clone)
	if rs.State != Clean || len(rs.Worktrees) != 3 || rs.WorktreesOmitted != 0 {
		t.Fatalf("state %v, worktrees %+v", rs.State, rs.Worktrees)
	}
	byName := map[string]WorktreeStatus{}
	for _, w := range rs.Worktrees {
		byName[filepath.Base(w.Path)] = w
	}
	if w := byName["wt-clean"]; w.Branch != "clean" || w.Detached || w.Missing || !w.ChangesKnown || w.Modified+w.Untracked != 0 {
		t.Errorf("clean worktree = %+v", w)
	}
	if w := byName["wt-dirty"]; !w.Detached || w.Branch != "" || !w.ChangesKnown || w.Modified != 1 || w.Untracked != 1 {
		t.Errorf("dirty worktree = %+v", w)
	}
	if w := byName["wt-gone"]; !w.Missing || w.ChangesKnown || w.Branch != "gone" {
		t.Errorf("gone worktree = %+v", w)
	}
	ranInDirty := false
	for _, dir := range recorder.dirs() {
		if filepath.Base(dir) == "wt-gone" {
			t.Errorf("git ran in the missing worktree %s", dir)
		}
		ranInDirty = ranInDirty || filepath.Base(dir) == "wt-dirty"
	}
	if !ranInDirty {
		t.Error("positive control: git never ran in the present worktree")
	}
	// The worktree itself, checked as a clone, lists none of its own.
	if ws := CheckContext(t.Context(), clean).Worktrees; ws != nil {
		t.Errorf("a linked worktree reported worktrees %+v", ws)
	}
}

func TestCheckCapsLinkedWorktrees(t *testing.T) {
	clone, _ := initTestRepo(t)
	for i := range MaxWorktrees + 2 {
		runGit(t, clone, "worktree", "add", "-q", "--detach", filepath.Join(filepath.Dir(clone), fmt.Sprintf("wt-%02d", i)))
	}
	rs := CheckContext(t.Context(), clone)
	if len(rs.Worktrees) != MaxWorktrees || rs.WorktreesOmitted != 2 {
		t.Errorf("%d worktrees, %d omitted; want %d and 2", len(rs.Worktrees), rs.WorktreesOmitted, MaxWorktrees)
	}
}

// dirRecorder records the folder of every git command.
type dirRecorder struct {
	inner git.Runner
	mu    sync.Mutex
	seen  []string
}

func (d *dirRecorder) Run(ctx context.Context, req git.Request) (git.Result, error) {
	d.mu.Lock()
	d.seen = append(d.seen, req.Dir)
	d.mu.Unlock()
	return d.inner.Run(ctx, req)
}

func (d *dirRecorder) dirs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.seen...)
}
