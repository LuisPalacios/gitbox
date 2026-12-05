package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

func TestCompareAuthor(t *testing.T) {
	cases := []struct {
		author      git.CommitPerson
		name, email string
		want        string
	}{
		{git.CommitPerson{Name: "Ana", Email: "ana@work.example"}, "Ana", "ana@work.example", authorMatch},
		{git.CommitPerson{Name: "Ana B", Email: " ANA@work.example"}, "Ana", "ana@work.example", authorMatch},
		{git.CommitPerson{Name: "ana", Email: "ana@home.example"}, "Ana", "ana@work.example", authorMismatch},
		{git.CommitPerson{Name: "Bea", Email: "bea@work.example"}, "Ana", "ana@work.example", authorOther},
		{git.CommitPerson{Name: "Ana", Email: "ana@home.example"}, "", "ana@work.example", authorOther},
		{git.CommitPerson{Name: "Ana", Email: "ana@work.example"}, "Ana", "", ""},
	}
	for _, c := range cases {
		if got := compareAuthor(c.author, c.name, c.email); got != c.want {
			t.Errorf("%+v against %s <%s>: %q, want %q", c.author, c.name, c.email, got, c.want)
		}
	}
}

func TestGetCommitDetail(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "global.gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	clone := filepath.Join(dir, "clone")
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git.GitBin(), args...)
		cmd.Dir = clone
		if args[0] == "init" {
			cmd.Dir = dir
		}
		cmd.Env = git.Environ()
		git.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "--initial-branch=main", clone)
	run("config", "user.name", "Ana")
	run("config", "user.email", "ana@home.example")
	run("commit", "--allow-empty", "-m", "First")
	first := run("rev-parse", "HEAD")
	run("update-ref", "refs/remotes/origin/main", first)
	run("commit", "--allow-empty", "-m", "Second")
	second := run("rev-parse", "HEAD")
	cfg := &config.Config{
		Accounts: map[string]config.Account{
			"account-a": {Provider: "gitlab", URL: "https://forge.example/", Name: "Ana", Email: "ana@work.example"},
		},
		Sources: map[string]config.Source{
			"account-a": {Account: "account-a", Repos: map[string]config.Repo{"org/repo": {CloneFolder: clone}}},
		},
	}

	for _, ro := range []bool{false, true} {
		opts := []testAppOption{withCfg(cfg), withRefreshClosed()}
		if ro {
			opts = append(opts, withReadOnly())
		}
		a := newTestApp(opts...)
		published := a.GetCommitDetail("account-a", "org/repo", first)
		if published.Error != "" || published.Detail == nil || published.Detail.Subject != "First" {
			t.Fatalf("read-only=%v detail = %#v", ro, published)
		}
		if published.Identity != authorMismatch || published.ExpectedEmail != "ana@work.example" {
			t.Errorf("identity %q against %q", published.Identity, published.ExpectedEmail)
		}
		if published.WebURL != "https://forge.example/org/repo/-/commit/"+first || published.Provider != "gitlab" {
			t.Errorf("web URL %q", published.WebURL)
		}
		if local := a.GetCommitDetail("account-a", "org/repo", second); local.Detail == nil || local.WebURL != "" || !local.Detail.OnHead {
			t.Errorf("unpublished detail = %#v", local)
		}
	}

	a := newTestApp(withCfg(cfg), withRefreshClosed())
	if missing := a.GetCommitDetail("account-a", "org/other", first); missing.Error == "" || missing.Detail != nil {
		t.Errorf("missing clone = %#v", missing)
	}
	if bad := a.GetCommitDetail("account-a", "org/repo", "HEAD"); bad.Error == "" || bad.Detail != nil {
		t.Errorf("a name was read = %#v", bad)
	}
	if gone := a.GetCommitDetail("account-a", "org/repo", strings.Repeat("0", 40)); gone.Error == "" || strings.Contains(gone.Error, clone) {
		t.Errorf("missing version = %#v", gone)
	}
}
