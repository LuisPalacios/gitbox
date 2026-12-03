package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/heal"
)

const saveCanary = "gbx-canary-save-7d41e2"

// saveFixture is a tracked clone whose Git settings match its account, so
// the identity proof establishes the identity, with a local bare upstream
// that pushes reach through remote.origin.pushurl. The fetch hook reads the
// same bare repository: the account's server is not reachable.
type saveFixture struct {
	app    *App
	events *recordingSink
	clone  string
	bare   string
	writer string
}

func newSaveFixture(t *testing.T, opts ...testAppOption) saveFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "global.gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "xdg"))
	bare := filepath.Join(root, "origin.git")
	writer := filepath.Join(root, "writer")
	clone := filepath.Join(root, "clone")
	pullFixtureGit(t, root, "init", "--quiet", "--bare", "--initial-branch=main", bare)
	pullFixtureGit(t, root, "clone", "--quiet", bare, writer)
	pullFixtureGit(t, writer, "config", "user.name", "Writer")
	pullFixtureGit(t, writer, "config", "user.email", "writer@example.invalid")
	if err := os.WriteFile(filepath.Join(writer, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pullFixtureGit(t, writer, "add", "a.txt")
	pullFixtureGit(t, writer, "commit", "--quiet", "-m", "Base")
	pullFixtureGit(t, writer, "push", "--quiet", "origin", "main")
	pullFixtureGit(t, root, "clone", "--quiet", bare, clone)

	acct := config.Account{Provider: "gitea", URL: "https://host.example.invalid", Username: "alice", Name: "Alice Núñez", Email: "alice@example.invalid", DefaultCredentialType: "ssh"}
	pullFixtureGit(t, clone, "config", "remote.origin.url", heal.ExpectedOriginURL(acct, "org/repo", "ssh"))
	pullFixtureGit(t, clone, "config", "remote.origin.pushurl", bare)
	pullFixtureGit(t, clone, "config", "user.name", acct.Name)
	pullFixtureGit(t, clone, "config", "user.email", acct.Email)
	pullFixtureGit(t, clone, "config", "--add", "credential.helper", "")

	cfg := &config.Config{
		Version:  config.CurrentVersion,
		Global:   config.GlobalConfig{Roots: []string{root}},
		Accounts: map[string]config.Account{"acct": acct},
		Sources: map[string]config.Source{
			"source": {Account: "acct", Repos: map[string]config.Repo{"org/repo": {CloneFolder: clone}}, RepoOrder: []string{"org/repo"}},
		},
		SourceOrder: []string{"source"},
	}
	events := &recordingSink{}
	hooks := &refreshHooks{
		heal: func(*config.Config, string, string) heal.Report { return heal.Report{} },
		credential: func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			return refreshCredentialOK()
		},
		fetch: func(ctx context.Context, path string) (string, error) {
			res, err := git.Run(ctx, git.Request{Dir: path, Args: []string{"fetch", "--quiet", bare, "+refs/heads/*:refs/remotes/origin/*"}})
			return string(res.Stderr), err
		},
	}
	a := newTestApp(append([]testAppOption{withCfg(cfg), withEvents(events), withRefreshHooks(hooks)}, opts...)...)
	t.Cleanup(a.stopRefresh)
	return saveFixture{app: a, events: events, clone: clone, bare: bare, writer: writer}
}

func (f saveFixture) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.clone, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f saveFixture) plan(t *testing.T) CommitPlanDTO {
	t.Helper()
	plan := f.app.GetCommitPlan("source", "org/repo")
	if plan.Error != "" {
		t.Fatalf("plan failed: %+v", plan)
	}
	return plan
}

func TestSaveVersionAndPublishOnTheHappyPath(t *testing.T) {
	f := newSaveFixture(t)
	f.write(t, "a.txt", "changed\n")
	f.write(t, "new.txt", "new\n")
	plan := f.plan(t)
	if plan.Blocked != "" || !plan.Verified || plan.Branch != "main" || plan.Name != "Alice Núñez" || plan.Email != "alice@example.invalid" {
		t.Fatalf("plan = %+v", plan)
	}
	var untracked, modified bool
	for _, file := range plan.Files {
		untracked = untracked || file.Path == "new.txt" && file.Untracked
		modified = modified || file.Path == "a.txt" && file.Kind == "modified"
	}
	if !untracked || !modified || len(plan.Checks) == 0 {
		t.Fatalf("files = %+v, checks = %+v", plan.Files, plan.Checks)
	}
	for _, check := range plan.Checks {
		if !check.OK {
			t.Errorf("check %s fails on a clean, verified clone", check.Key)
		}
	}

	message := "Guardar versión\n\nCuerpo con ñ y 日本語\n"
	res, err := f.app.CommitChanges("source", "org/repo", message, []string{"a.txt", "new.txt"}, plan.Head)
	if err != nil || res.Hash == "" || res.Blocked != "" || res.Error != "" {
		t.Fatalf("commit = %+v, %v", res, err)
	}
	if who := pullFixtureGit(t, f.clone, "log", "-1", "--format=%an|%ae|%cn|%ce"); who != "Alice Núñez|alice@example.invalid|Alice Núñez|alice@example.invalid" {
		t.Errorf("author and committer = %q", who)
	}
	if body := pullFixtureGit(t, f.clone, "log", "-1", "--format=%B"); strings.TrimRight(body, "\n") != strings.TrimRight(message, "\n") {
		t.Errorf("message = %q", body)
	}
	if len(f.events.named("status:action")) == 0 {
		t.Error("the commit published no status")
	}
	// A retry with the same expected HEAD makes no second commit.
	if again, err := f.app.CommitChanges("source", "org/repo", message, []string{"a.txt"}, plan.Head); err != nil || again.Blocked == "" || again.Hash != "" {
		t.Errorf("retry = %+v, %v", again, err)
	}

	if plan := f.plan(t); plan.PublishBlocked != "" || plan.Ahead != 1 {
		t.Fatalf("publish plan = %+v", plan)
	}
	pushed, err := f.app.PushBranch("source", "org/repo", false)
	if err != nil || !pushed.Pushed || pushed.Error != "" || pushed.Ahead != 1 || pushed.Behind != 0 {
		t.Fatalf("push = %+v, %v", pushed, err)
	}
	if remote := pullFixtureGit(t, f.bare, "rev-parse", "main"); remote != res.Hash {
		t.Errorf("remote main = %s, want %s", remote, res.Hash)
	}
	// A second publish finds nothing ahead and pushes nothing.
	if again, err := f.app.PushBranch("source", "org/repo", false); err != nil || again.Pushed || again.Blocked != string(git.PushNothing) {
		t.Errorf("second push = %+v, %v", again, err)
	}
}

func TestPublishBranchWithoutUpstreamNeedsConfirmation(t *testing.T) {
	f := newSaveFixture(t)
	pullFixtureGit(t, f.clone, "switch", "--quiet", "-c", "feature")
	pullFixtureGit(t, f.clone, "commit", "--quiet", "--allow-empty", "-m", "Feature")
	if res, err := f.app.PushBranch("source", "org/repo", false); err != nil || res.Pushed || res.Blocked != string(git.PushNeedsUpstream) {
		t.Fatalf("unconfirmed = %+v, %v", res, err)
	}
	if res, err := f.app.PushBranch("source", "org/repo", true); err != nil || !res.Pushed {
		t.Fatalf("confirmed = %+v, %v", res, err)
	}
	if up := pullFixtureGit(t, f.clone, "rev-parse", "--abbrev-ref", "feature@{upstream}"); up != "origin/feature" {
		t.Errorf("upstream = %q", up)
	}
}

func TestCommitIsRefusedWhenTheIdentityCannotBeVerified(t *testing.T) {
	f := newSaveFixture(t)
	pullFixtureGit(t, f.clone, "config", "user.email", "someone-else@example.invalid")
	f.write(t, "a.txt", "changed\n")
	head := pullFixtureGit(t, f.clone, "rev-parse", "HEAD")
	plan := f.plan(t)
	if plan.Verified || plan.Blocked != blockIdentity || plan.PublishBlocked != blockIdentity {
		t.Fatalf("plan = %+v", plan)
	}
	if res, err := f.app.CommitChanges("source", "org/repo", "x", []string{"a.txt"}, head); err != nil || res.Blocked != blockIdentity || res.Hash != "" {
		t.Fatalf("commit = %+v, %v", res, err)
	}
	if res, err := f.app.PushBranch("source", "org/repo", false); err != nil || res.Blocked != blockIdentity || res.Pushed {
		t.Fatalf("push = %+v, %v", res, err)
	}
	if now := pullFixtureGit(t, f.clone, "rev-parse", "HEAD"); now != head {
		t.Error("HEAD moved")
	}
}

func TestSaveAndPublishRefusedOnReadOnlyHost(t *testing.T) {
	f := newSaveFixture(t, withReadOnly())
	f.write(t, "a.txt", "changed\n")
	pullFixtureGit(t, f.clone, "commit", "--quiet", "--allow-empty", "-m", "Unpublished")
	head := pullFixtureGit(t, f.clone, "rev-parse", "HEAD")
	plan := f.plan(t)
	if !plan.ReadOnly || plan.Blocked != blockReadOnly || plan.PublishBlocked != blockReadOnly {
		t.Fatalf("plan = %+v", plan)
	}
	if res, err := f.app.CommitChanges("source", "org/repo", "x", []string{"a.txt"}, head); err != nil || res.Blocked != blockReadOnly {
		t.Fatalf("commit = %+v, %v", res, err)
	}
	if res, err := f.app.PushBranch("source", "org/repo", false); err != nil || res.Blocked != blockReadOnly {
		t.Fatalf("push = %+v, %v", res, err)
	}
	if now := pullFixtureGit(t, f.clone, "rev-parse", "HEAD"); now != head {
		t.Error("HEAD moved")
	}
	if remote := pullFixtureGit(t, f.bare, "rev-parse", "main"); remote == head {
		t.Error("a read-only host pushed")
	}
}

func TestSaveAndPublishFailuresCarryCodesWithoutOutput(t *testing.T) {
	t.Run("a hook rejects the commit", func(t *testing.T) {
		f := newSaveFixture(t)
		hook := filepath.Join(f.clone, ".git", "hooks", "pre-commit")
		if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'token "+saveCanary+"' >&2\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		f.write(t, "a.txt", "changed\n")
		head := pullFixtureGit(t, f.clone, "rev-parse", "HEAD")
		res, err := f.app.CommitChanges("source", "org/repo", "x", []string{"a.txt"}, head)
		if err != nil || res.Problem == nil || res.Problem.Code != "git.hook_rejected" || res.Hash != "" {
			t.Fatalf("commit = %+v, %v", res, err)
		}
		assertNoSaveOutput(t, res.Error, res.Problem)
	})
	t.Run("a protected branch rejects the push", func(t *testing.T) {
		f := newSaveFixture(t)
		hook := filepath.Join(f.bare, "hooks", "pre-receive")
		if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'GH006: Protected branch update failed "+saveCanary+"' >&2\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		pullFixtureGit(t, f.clone, "commit", "--quiet", "--allow-empty", "-m", "Mine")
		res, err := f.app.PushBranch("source", "org/repo", false)
		if err != nil || res.Pushed || res.Problem == nil || res.Problem.Code != "git.protected_branch" {
			t.Fatalf("push = %+v, %v", res, err)
		}
		assertNoSaveOutput(t, res.Error, res.Problem)
	})
	t.Run("a diverged branch is not pushed", func(t *testing.T) {
		f := newSaveFixture(t)
		pullFixtureGit(t, f.writer, "commit", "--quiet", "--allow-empty", "-m", "Theirs")
		pullFixtureGit(t, f.writer, "push", "--quiet", "origin", "main")
		pullFixtureGit(t, f.clone, "commit", "--quiet", "--allow-empty", "-m", "Mine")
		theirs := pullFixtureGit(t, f.bare, "rev-parse", "main")
		res, err := f.app.PushBranch("source", "org/repo", false)
		if err != nil || res.Pushed || res.Problem == nil || res.Problem.Code != "git.diverged" || res.Ahead != 1 || res.Behind != 1 {
			t.Fatalf("push = %+v, %v", res, err)
		}
		if now := pullFixtureGit(t, f.bare, "rev-parse", "main"); now != theirs {
			t.Error("a diverged branch was pushed")
		}
	})
}

func assertNoSaveOutput(t *testing.T, text string, p *ProblemDTO) {
	t.Helper()
	for _, s := range []string{text, p.Detail, p.Hint} {
		if strings.Contains(s, saveCanary) || strings.Contains(s, "GH006") || strings.Contains(s, "token") || strings.Contains(s, string(os.PathSeparator)+"origin.git") {
			t.Errorf("a message carries git's output: %q", s)
		}
	}
}
