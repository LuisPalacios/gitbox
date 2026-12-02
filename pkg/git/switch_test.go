package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// switchFixture is a clone on master with a local branch topic, two files
// ahead, and a branch feature that exists only on the server.
func switchFixture(t *testing.T) string {
	t.Helper()
	isolateGit(t)
	clone, _ := initTestRepo(t)
	runGit(t, clone, "switch", "-q", "-c", "topic")
	writeFile(t, filepath.Join(clone, "a.txt"), "a\n")
	writeFile(t, filepath.Join(clone, "b.txt"), "b\n")
	runGit(t, clone, "add", "a.txt", "b.txt")
	runGit(t, clone, "commit", "-q", "-m", "topic work")
	runGit(t, clone, "switch", "-q", "-c", "feature", "master")
	writeFile(t, filepath.Join(clone, "f.txt"), "f\n")
	runGit(t, clone, "add", "f.txt")
	runGit(t, clone, "commit", "-q", "-m", "feature work")
	runGit(t, clone, "push", "-q", "origin", "feature")
	runGit(t, clone, "switch", "-q", "master")
	runGit(t, clone, "branch", "-q", "-D", "feature")
	return clone
}

func currentBranch(t *testing.T, dir string) string {
	t.Helper()
	return gitOut(t, dir, "symbolic-ref", "--short", "HEAD")
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSwitchLocalBranch(t *testing.T) {
	clone := switchFixture(t)
	out, err := Switch(t.Context(), clone, "topic", false)
	if err != nil {
		t.Fatal(err)
	}
	want := SwitchOutcome{Branch: "topic", Previous: "master", Files: 2}
	if out != want {
		t.Fatalf("Switch = %+v, want %+v", out, want)
	}
	if got := currentBranch(t, clone); got != "topic" {
		t.Fatalf("HEAD is on %q", got)
	}
	// A retried request finds the branch current and changes nothing.
	again, err := Switch(t.Context(), clone, "topic", false)
	if err != nil || again.Branch != "topic" || again.Files != 0 || again.Created {
		t.Fatalf("second Switch = %+v, %v; want a no-op", again, err)
	}
	if plan, err := SwitchPreflight(t.Context(), clone, "topic", false); err != nil || plan.Reason != SwitchCurrent {
		t.Fatalf("preflight on the current branch = %+v, %v", plan, err)
	}
}

func TestSwitchFromDetachedHead(t *testing.T) {
	clone := switchFixture(t)
	runGit(t, clone, "switch", "-q", "--detach", "master")
	out, err := Switch(t.Context(), clone, "topic", false)
	if err != nil || out.Previous != "" || !out.PreviousDetached || out.Branch != "topic" {
		t.Fatalf("Switch from a detached HEAD = %+v, %v", out, err)
	}
}

func TestSwitchRefusesLocalWork(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(t *testing.T, clone string)
		reason  SwitchReason
		changes int
	}{
		{"changed file", func(t *testing.T, clone string) {
			writeFile(t, filepath.Join(clone, "README.md"), "# changed\n")
		}, SwitchDirty, 1},
		{"untracked files", func(t *testing.T, clone string) {
			writeFile(t, filepath.Join(clone, "new1.txt"), "1\n")
			writeFile(t, filepath.Join(clone, "new2.txt"), "2\n")
		}, SwitchDirty, 2},
		{"operation in progress", func(t *testing.T, clone string) {
			if err := os.Mkdir(filepath.Join(clone, ".git", "rebase-merge"), 0o700); err != nil {
				t.Fatal(err)
			}
		}, SwitchInProgress, 0},
		{"conflict", func(t *testing.T, clone string) {
			runGit(t, clone, "switch", "-q", "-c", "left")
			writeFile(t, filepath.Join(clone, "README.md"), "# left\n")
			runGit(t, clone, "commit", "-q", "-am", "left")
			runGit(t, clone, "switch", "-q", "master")
			writeFile(t, filepath.Join(clone, "README.md"), "# right\n")
			runGit(t, clone, "commit", "-q", "-am", "right")
			cmd := exec.Command("git", "merge", "left")
			cmd.Dir = clone
			cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+clone)
			if err := cmd.Run(); err == nil {
				t.Fatal("the merge did not conflict")
			}
		}, SwitchConflict, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone := switchFixture(t)
			tc.prepare(t, clone)
			plan, err := SwitchPreflight(t.Context(), clone, "topic", false)
			if err != nil || plan.Reason != tc.reason || plan.Changes != tc.changes {
				t.Fatalf("preflight = %+v, %v; want %q with %d changes", plan, err, tc.reason, tc.changes)
			}
			_, err = Switch(t.Context(), clone, "topic", false)
			var blocked *SwitchBlockedError
			if !errors.As(err, &blocked) || blocked.Plan.Reason != tc.reason {
				t.Fatalf("Switch = %v; want refused with %q", err, tc.reason)
			}
			if got := currentBranch(t, clone); got != "master" {
				t.Fatalf("a refused switch moved HEAD to %q", got)
			}
		})
	}
}

func TestSwitchRemoteOnlyBranchTracksIt(t *testing.T) {
	clone := switchFixture(t)
	plan, err := SwitchPreflight(t.Context(), clone, "origin/feature", true)
	if err != nil || plan.Reason != "" || !plan.Create || plan.Local != "feature" || plan.Track != "refs/remotes/origin/feature" {
		t.Fatalf("preflight = %+v, %v", plan, err)
	}
	out, err := Switch(t.Context(), clone, "origin/feature", true)
	if err != nil || !out.Created || out.Branch != "feature" || out.Previous != "master" || out.Files != 1 {
		t.Fatalf("Switch = %+v, %v", out, err)
	}
	if got := gitOut(t, clone, "rev-parse", "--abbrev-ref", "feature@{upstream}"); got != "origin/feature" {
		t.Fatalf("feature tracks %q", got)
	}
	// The remote branch now has its local branch: switching from it again
	// lands on that branch without making another.
	runGit(t, clone, "switch", "-q", "master")
	plan, err = SwitchPreflight(t.Context(), clone, "origin/feature", true)
	if err != nil || plan.Reason != "" || plan.Create || plan.Local != "feature" {
		t.Fatalf("preflight with a tracking local branch = %+v, %v", plan, err)
	}
	out, err = Switch(t.Context(), clone, "origin/feature", true)
	if err != nil || out.Created || out.Branch != "feature" {
		t.Fatalf("Switch to the tracking branch = %+v, %v", out, err)
	}
}

func TestSwitchRemoteBranchWithUnrelatedLocalBranch(t *testing.T) {
	clone := switchFixture(t)
	runGit(t, clone, "branch", "-q", "lonely")
	runGit(t, clone, "update-ref", "refs/remotes/origin/lonely", "HEAD")
	plan, err := SwitchPreflight(t.Context(), clone, "origin/lonely", true)
	if err != nil || plan.Reason != SwitchLocalExists || plan.Local != "lonely" {
		t.Fatalf("preflight = %+v, %v; want localExists naming lonely", plan, err)
	}
}

func TestSwitchRefusesBranchOfAnotherWorktree(t *testing.T) {
	clone := switchFixture(t)
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, clone, "worktree", "add", "-q", "-b", "busy", other)
	plan, err := SwitchPreflight(t.Context(), clone, "busy", false)
	if err != nil || plan.Reason != SwitchWorktree || realPath(t, plan.Worktree) != realPath(t, other) {
		t.Fatalf("preflight = %+v, %v; want worktree %s", plan, err, other)
	}
	_, err = Switch(t.Context(), clone, "busy", false)
	var blocked *SwitchBlockedError
	if !errors.As(err, &blocked) || blocked.Plan.Reason != SwitchWorktree {
		t.Fatalf("Switch = %v; want refused", err)
	}
	if got := currentBranch(t, clone); got != "master" {
		t.Fatalf("HEAD moved to %q", got)
	}

	// A rebase in another worktree holds its branch while HEAD is detached
	// there.
	held := filepath.Join(t.TempDir(), "held")
	runGit(t, clone, "branch", "-q", "held")
	runGit(t, clone, "worktree", "add", "-q", "--detach", held)
	admin := gitOut(t, held, "rev-parse", "--absolute-git-dir")
	if err := os.MkdirAll(filepath.Join(admin, "rebase-merge"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(admin, "rebase-merge", "head-name"), "refs/heads/held\n")
	plan, err = SwitchPreflight(t.Context(), clone, "held", false)
	if err != nil || plan.Reason != SwitchWorktree || realPath(t, plan.Worktree) != realPath(t, held) {
		t.Fatalf("preflight of a rebased branch = %+v, %v; want worktree %s", plan, err, held)
	}
}

func TestSwitchRefusesCloneThatNeedsTheNetwork(t *testing.T) {
	clone := switchFixture(t)
	runGit(t, clone, "config", "extensions.partialClone", "origin")
	if plan, err := SwitchPreflight(t.Context(), clone, "topic", false); err != nil || plan.Reason != SwitchPartialClone {
		t.Fatalf("partial clone preflight = %+v, %v", plan, err)
	}
	runGit(t, clone, "config", "--unset", "extensions.partialClone")
	if err := os.Mkdir(filepath.Join(clone, ".git", "lfs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if plan, err := SwitchPreflight(t.Context(), clone, "topic", false); err != nil || plan.Reason != SwitchLFS {
		t.Fatalf("LFS preflight = %+v, %v", plan, err)
	}
}

func TestSwitchMissingBranches(t *testing.T) {
	clone := switchFixture(t)
	for _, tc := range []struct {
		name   string
		remote bool
	}{{"nope", false}, {"origin/nope", true}, {"feature", false}, {"topic", true}, {"elsewhere/topic", true}} {
		if plan, err := SwitchPreflight(t.Context(), clone, tc.name, tc.remote); err != nil || plan.Reason != SwitchMissing {
			t.Errorf("preflight %q remote=%v = %+v, %v; want missing", tc.name, tc.remote, plan, err)
		}
	}
}

func TestSwitchNeverPassesUnsafeNames(t *testing.T) {
	SetRunnerForTest(t, &fakeRunner{Script: func(req Request, _ func() []byte) fakeReply {
		t.Fatalf("git ran for an unsafe name: %v", req.Args)
		return fakeReply{}
	}})
	for _, name := range []string{"", "-f", "--orphan=x", "a..b", "refs/*", "a b", "x\x00y", "x\ny", "a~1", "a^", "a:b", "a?", "a[1]", `a\b`} {
		if plan, err := SwitchPreflight(context.Background(), t.TempDir(), name, false); err != nil || plan.Reason != SwitchMissing {
			t.Errorf("preflight %q = %+v, %v; want missing", name, plan, err)
		}
		if _, err := Switch(context.Background(), t.TempDir(), name, true); err == nil {
			t.Errorf("Switch %q succeeded", name)
		}
	}
}

// recordingRunner runs the real git and keeps every request.
type recordingRunner struct {
	mu   sync.Mutex
	reqs []Request
}

func (r *recordingRunner) Run(ctx context.Context, req Request) (Result, error) {
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	r.mu.Unlock()
	return execRunner{}.Run(ctx, req)
}

// Every command of a switch runs on local objects only, never prompts and
// never reaches a server.
func TestSwitchStaysLocal(t *testing.T) {
	clone := switchFixture(t)
	rec := &recordingRunner{}
	SetRunnerForTest(t, rec)
	if _, err := Switch(t.Context(), clone, "origin/feature", true); err != nil {
		t.Fatal(err)
	}
	var switches int
	for _, req := range rec.reqs {
		op := opName(req.Args)
		if slices.Contains([]string{"fetch", "pull", "push", "ls-remote", "clone"}, op) {
			t.Errorf("a switch ran git %s", op)
		}
		if op == "switch" {
			switches++
			if req.Env != localObjectsOnly || req.EnvExact != nil {
				t.Errorf("git switch ran with env policy %v", req.Env)
			}
			for _, flag := range []string{"--no-guess", "--no-recurse-submodules"} {
				if !slices.Contains(req.Args, flag) {
					t.Errorf("git switch without %s: %v", flag, req.Args)
				}
			}
		}
	}
	if switches != 1 {
		t.Fatalf("%d git switch commands, want 1", switches)
	}
	env := Request{Env: localObjectsOnly}.environ()
	for _, want := range []string{"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="} {
		if !slices.Contains(env, want) {
			t.Errorf("the switch environment lacks %s", want)
		}
	}
}

func TestSwitchReadsGitRefusal(t *testing.T) {
	for _, tc := range []struct {
		stderr string
		reason SwitchReason
	}{
		{"fatal: 'topic' is already used by worktree at '/secret/path'\n", SwitchWorktree},
		{"fatal: 'topic' is already checked out at '/secret/path'\n", SwitchWorktree},
		{"error: Your local changes to the following files would be overwritten by checkout:\n\tsecret.txt\n", SwitchDirty},
		{"error: you need to resolve your current index first\n", SwitchConflict},
	} {
		if got := switchRefusal(tc.stderr); got != tc.reason {
			t.Errorf("switchRefusal(%q) = %q, want %q", tc.stderr, got, tc.reason)
		}
	}

	reply := fakeReply{Stderr: "fatal: 'topic' is already used by worktree at '/secret/path'\n", Exit: 128}
	SetRunnerForTest(t, &fakeRunner{Script: func(Request, func() []byte) fakeReply { return reply }})
	err := runSwitch(t.Context(), t.TempDir(), []string{"topic"})
	var blocked *SwitchBlockedError
	if !errors.As(err, &blocked) || blocked.Plan.Reason != SwitchWorktree || strings.Contains(err.Error(), "secret") {
		t.Fatalf("runSwitch = %v; want a worktree refusal without Git's text", err)
	}
	reply = fakeReply{Stderr: "fatal: something else at https://user:token@host/x\n", Exit: 128}
	err = runSwitch(t.Context(), t.TempDir(), []string{"topic"})
	var ge *GitError
	if !errors.As(err, &ge) || ge.Op != "switch" || strings.Contains(err.Error(), "token") || strings.Contains(err.Error(), "something") {
		t.Fatalf("runSwitch = %v; want a switch GitError without Git's text", err)
	}
}
