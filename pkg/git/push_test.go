package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// publishRepos is a bare remote with one commit and two clones of it.
func publishRepos(t *testing.T) (remote string, a, b func(...string) string, aDir, bDir string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "global.gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	remote = filepath.Join(root, "remote.git")
	gitIn := func(dir string) func(...string) string {
		return func(args ...string) string {
			t.Helper()
			out, err := output(dir, args...)
			if err != nil {
				t.Fatalf("git %v in %s: %v", args, dir, err)
			}
			return strings.TrimSpace(out)
		}
	}
	gitIn(root)("init", "--quiet", "--bare", "--initial-branch=main", remote)
	seed := filepath.Join(root, "seed")
	gitIn(root)("clone", "--quiet", remote, seed)
	s := gitIn(seed)
	s("config", "user.name", "Seed")
	s("config", "user.email", "seed@example.invalid")
	writeFile(t, filepath.Join(seed, "a.txt"), "a\n")
	s("add", ".")
	s("commit", "--quiet", "-m", "Base")
	s("push", "--quiet", "origin", "main")
	aDir, bDir = filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, dir := range []string{aDir, bDir} {
		gitIn(root)("clone", "--quiet", remote, dir)
		gitIn(dir)("config", "user.name", "Clone")
		gitIn(dir)("config", "user.email", "clone@example.invalid")
	}
	return remote, gitIn(aDir), gitIn(bDir), aDir, bDir
}

func pushState(t *testing.T, dir string) PushState {
	t.Helper()
	st, err := ReadPushState(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestPushPublishesOnlyWhenAhead(t *testing.T) {
	remote, a, _, aDir, _ := publishRepos(t)
	st := pushState(t, aDir)
	if block, err := st.Decide(false); err != nil || block != PushNothing {
		t.Fatalf("nothing to publish: %q, %v", block, err)
	}
	a("commit", "--quiet", "--allow-empty", "-m", "Local")
	st = pushState(t, aDir)
	if st.Ahead != 1 || st.Remote != "origin" || st.Merge != "refs/heads/main" {
		t.Fatalf("state = %+v", st)
	}
	if err := PushContext(context.Background(), aDir, st, false); err != nil {
		t.Fatal(err)
	}
	if got, err := output(remote, "rev-parse", "main"); err != nil || strings.TrimSpace(got) != a("rev-parse", "HEAD") {
		t.Errorf("remote main = %q, %v", got, err)
	}
}

func TestPushSetsTheUpstreamOnlyAfterConfirmation(t *testing.T) {
	remote, a, _, aDir, _ := publishRepos(t)
	a("switch", "--quiet", "-c", "feature")
	a("commit", "--quiet", "--allow-empty", "-m", "Feature")
	st := pushState(t, aDir)
	if block, err := st.Decide(false); err != nil || block != PushNeedsUpstream {
		t.Fatalf("without confirmation: %q, %v", block, err)
	}
	if err := PushContext(context.Background(), aDir, st, false); err == nil {
		t.Fatal("an unconfirmed push without upstream ran")
	}
	if err := PushContext(context.Background(), aDir, st, true); err != nil {
		t.Fatal(err)
	}
	if up := a("rev-parse", "--abbrev-ref", "feature@{upstream}"); up != "origin/feature" {
		t.Errorf("upstream = %q", up)
	}
	if _, err := output(remote, "rev-parse", "--verify", "feature"); err != nil {
		t.Errorf("the remote has no feature branch: %v", err)
	}
}

func TestPushRefusesDivergedAndReportsRejections(t *testing.T) {
	t.Run("diverged after the fetch", func(t *testing.T) {
		_, a, b, aDir, _ := publishRepos(t)
		b("commit", "--quiet", "--allow-empty", "-m", "Theirs")
		b("push", "--quiet")
		a("commit", "--quiet", "--allow-empty", "-m", "Mine")
		if _, err := FetchCapturedContext(context.Background(), aDir, "origin"); err != nil {
			t.Fatal(err)
		}
		_, err := pushState(t, aDir).Decide(false)
		if ge, ok := errors.AsType[*GitError](err); !ok || ge.Code != CodeDiverged || ge.Hint != "error.git.diverged" {
			t.Fatalf("err = %#v, want diverged", err)
		}
	})
	t.Run("a push that lost a race is a non-fast-forward rejection", func(t *testing.T) {
		_, a, b, aDir, _ := publishRepos(t)
		a("commit", "--quiet", "--allow-empty", "-m", "Mine")
		st := pushState(t, aDir) // read before the other push: ahead only
		b("commit", "--quiet", "--allow-empty", "-m", "Theirs")
		b("push", "--quiet")
		err := PushContext(context.Background(), aDir, st, false)
		if ge, ok := errors.AsType[*GitError](err); !ok || ge.Code != CodePushRejected {
			t.Fatalf("err = %#v, want push_rejected", err)
		}
	})
	for _, tc := range []struct {
		name, script string
		want         GitCode
	}{
		{"protected branch", "echo 'error: GH006: Protected branch update failed for refs/heads/main.' >&2", CodeProtectedBranch},
		{"no write permission", "echo 'Permission to org/repo.git denied to reader-gbx-canary.' >&2", CodeWriteDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			remote, a, _, aDir, _ := publishRepos(t)
			hook := filepath.Join(remote, "hooks", "pre-receive")
			writeFile(t, hook, "#!/bin/sh\n"+tc.script+"\nexit 1\n")
			if err := os.Chmod(hook, 0o755); err != nil {
				t.Fatal(err)
			}
			a("commit", "--quiet", "--allow-empty", "-m", "Mine")
			err := PushContext(context.Background(), aDir, pushState(t, aDir), false)
			ge, ok := errors.AsType[*GitError](err)
			if !ok || ge.Code != tc.want || ge.Hint != "error.git."+string(tc.want) {
				t.Fatalf("err = %#v, want %s", err, tc.want)
			}
			if text := err.Error(); strings.Contains(text, "canary") || strings.Contains(text, "GH006") || strings.Contains(text, remote) {
				t.Errorf("the error carries git's output: %q", text)
			}
		})
	}
}

func TestPushRejectionClassifier(t *testing.T) {
	for text, want := range map[string]GitCode{
		"remote: error: gh006: protected branch update failed for refs/heads/main.":                       CodeProtectedBranch,
		"remote: gitlab: you are not allowed to push code to protected branches on this project.":         CodeProtectedBranch,
		"remote: branch refs/heads/main can only be modified through pull requests.":                      CodeProtectedBranch,
		"remote: permission to org/repo.git denied to someone.\nfatal: unable to access: error: 403":      CodeWriteDenied,
		"remote: write access to repository not granted.":                                                 CodeWriteDenied,
		"remote: you are not allowed to push code to this project.":                                       CodeWriteDenied,
		"remote: user permission denied for writing":                                                      CodeWriteDenied,
		"error: the key you are authenticating with has been marked as read only.":                        CodeWriteDenied,
		"refusing to allow a personal access token to create or update workflow without `workflow` scope": CodeWriteDenied,
		"fatal: unable to access 'https://host/x.git/': the requested url returned error: 403":            CodeWriteDenied,
		"!\trefs/heads/main:refs/heads/main\t[rejected] (non-fast-forward)":                               CodePushRejected,
		"!\trefs/heads/main:refs/heads/main\t[rejected] (fetch first)":                                    CodePushRejected,
		"fatal: could not read from remote repository.":                                                   "",
	} {
		if got := pushRejection(text); got != want {
			t.Errorf("pushRejection(%q) = %q, want %q", text, got, want)
		}
	}
}

// recordingRunner runs every command through the real runner and keeps
// its request.
type recordingRunner struct {
	mu     sync.Mutex
	reqs   []Request
	paused bool // the test's own setup commands
}

func (r *recordingRunner) Run(ctx context.Context, req Request) (Result, error) {
	r.mu.Lock()
	if !r.paused {
		r.reqs = append(r.reqs, req)
	}
	r.mu.Unlock()
	return execRunner{}.Run(ctx, req)
}

// TestSaveAndPublishNeverForceAndNeverPrompt runs a commit, a rejected
// commit, a push and a push that sets its upstream, and checks every git
// command they started: no forcing or hook-skipping flag, no forcing
// refspec, and the environment that keeps git and its helpers from asking.
func TestSaveAndPublishNeverForceAndNeverPrompt(t *testing.T) {
	_, a, _, aDir, _ := publishRepos(t)
	rec := &recordingRunner{}
	SetRunnerForTest(t, rec)

	writeFile(t, filepath.Join(aDir, "a.txt"), "changed\n")
	writeFile(t, filepath.Join(aDir, "new.txt"), "new\n")
	head := a("rev-parse", "HEAD")
	if res, err := CommitContext(context.Background(), aDir, CommitRequest{Message: "Save", Paths: []string{"a.txt", "new.txt"}, ExpectedHead: head, Identity: saveIdentity}); err != nil || res.Hash == "" {
		t.Fatalf("commit = %+v, %v", res, err)
	}
	if err := PushContext(context.Background(), aDir, pushState(t, aDir), false); err != nil {
		t.Fatal(err)
	}
	a("switch", "--quiet", "-c", "feature")
	writeFile(t, filepath.Join(aDir, "f.txt"), "f\n")
	hook := filepath.Join(aDir, ".git", "hooks", "pre-commit")
	writeFile(t, hook, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := CommitContext(context.Background(), aDir, CommitRequest{Message: "No", Paths: []string{"f.txt"}, ExpectedHead: a("rev-parse", "HEAD"), Identity: saveIdentity}); err == nil {
		t.Fatal("the hook did not stop the commit")
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	rec.mu.Lock()
	rec.paused = true
	rec.mu.Unlock()
	a("commit", "--quiet", "--allow-empty", "-m", "Feature")
	rec.mu.Lock()
	rec.paused = false
	rec.mu.Unlock()
	if err := PushContext(context.Background(), aDir, pushState(t, aDir), true); err != nil {
		t.Fatal(err)
	}

	sawCommit, sawPush := 0, 0
	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, req := range rec.reqs {
		op := opName(req.Args)
		if op != "commit" && op != "push" {
			continue
		}
		if op == "commit" {
			sawCommit++
			if !req.NoTTY {
				t.Errorf("commit runs with a terminal: %v", req.Args)
			}
		} else {
			sawPush++
		}
		for _, arg := range req.Args {
			if arg == "--force" || arg == "-f" || strings.HasPrefix(arg, "--force-with-lease") || arg == "--no-verify" ||
				arg == "-n" || arg == "--mirror" || strings.HasPrefix(arg, "+") || strings.Contains(arg, ":+") {
				t.Errorf("%s runs with %q: %v", op, arg, req.Args)
			}
		}
		if req.EnvExact != nil || req.Env != NonInteractive {
			t.Errorf("%s does not use the non-interactive environment: %+v", op, req)
		}
		env := req.environ()
		for _, want := range []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GIT_ASKPASS="} {
			if !containsEnv(env, want) {
				t.Errorf("%s environment lacks %s", op, want)
			}
		}
	}
	if sawCommit != 2 || sawPush != 2 {
		t.Errorf("recorded %d commits and %d pushes, want 2 and 2", sawCommit, sawPush)
	}

	// The sources hold no such flag either.
	for _, file := range []string{"commit.go", "push.go"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, flag := range []string{`"--force"`, `"--force-with-lease"`, `"--no-verify"`, `"--mirror"`, `"-f"`, `"-n"`} {
			if strings.Contains(string(data), flag) {
				t.Errorf("%s contains %s", file, flag)
			}
		}
	}
}

// containsEnv reports whether the last value of key in env is the one in kv.
func containsEnv(env []string, kv string) bool {
	key, _, _ := strings.Cut(kv, "=")
	last := ""
	for _, e := range env {
		if k, _, _ := strings.Cut(e, "="); (runtime.GOOS == "windows" && strings.EqualFold(k, key)) || k == key {
			last = e
		}
	}
	return last == kv
}
