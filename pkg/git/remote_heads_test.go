package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+dir)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v failed: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func TestQueryOriginHeads(t *testing.T) {
	isolateGit(t)
	clone, bare := initTestRepo(t)
	runGit(t, clone, "checkout", "-b", "feature")
	writeFile(t, filepath.Join(clone, "f.txt"), "f\n")
	runGit(t, clone, "add", "f.txt")
	runGit(t, clone, "commit", "-m", "feature")
	runGit(t, clone, "push", "origin", "feature")
	// A ref whose tail matches the requested pattern must not be taken
	// for the branch.
	runGit(t, bare, "update-ref", "refs/other/refs/heads/feature", gitOut(t, bare, "rev-parse", "master"))

	heads, err := QueryOriginHeads(context.Background(), clone, []string{"feature", "gone", "feature"})
	if err != nil {
		t.Fatal(err)
	}
	master, feature := gitOut(t, bare, "rev-parse", "master"), gitOut(t, bare, "rev-parse", "feature")
	if heads.DefaultBranch != "master" || heads.Head != master {
		t.Errorf("default = %q %q, want master %s", heads.DefaultBranch, heads.Head, master)
	}
	if heads.Heads["feature"] != feature || heads.Heads["master"] != master {
		t.Errorf("heads = %v", heads.Heads)
	}
	if _, ok := heads.Heads["gone"]; ok || len(heads.Heads) != 2 {
		t.Errorf("heads = %v, want only feature and master", heads.Heads)
	}
}

func TestQueryOriginHeadsEmptyRemote(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	bare := filepath.Join(dir, "empty.git")
	runGit(t, dir, "init", "--bare", bare)
	clone := filepath.Join(dir, "clone")
	runGit(t, dir, "clone", bare, clone)
	heads, err := QueryOriginHeads(context.Background(), clone, nil)
	if err != nil {
		t.Fatal(err)
	}
	if heads.Head != "" || len(heads.Heads) != 0 {
		t.Errorf("heads of an empty remote = %+v", heads)
	}
}

func TestQueryOriginHeadsErrorCarriesNoSecrets(t *testing.T) {
	isolateGit(t)
	clone, _ := initTestRepo(t)
	runGit(t, clone, "remote", "set-url", "origin", canaryURL)
	_, err := QueryOriginHeads(context.Background(), clone, []string{"master"})
	assertSecretFree(t, err)
}

func TestReadTracking(t *testing.T) {
	isolateGit(t)
	clone, bare := initTestRepo(t)
	runGit(t, clone, "fetch", "origin")
	runGit(t, clone, "branch", "--set-upstream-to=origin/master", "master")
	runGit(t, clone, "remote", "set-head", "origin", "master")
	master := gitOut(t, bare, "rev-parse", "master")

	tr, err := ReadTracking(context.Background(), clone)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Branch != "master" || tr.Detached || tr.Unborn || tr.UpstreamRemote != "origin" || tr.UpstreamRef != "refs/heads/master" {
		t.Errorf("tracking = %+v", tr)
	}
	if len(tr.Origin) != 1 || tr.Origin["master"] != master {
		t.Errorf("origin = %v, want only master (origin/HEAD left out)", tr.Origin)
	}

	runGit(t, clone, "checkout", "--detach")
	tr, err = ReadTracking(context.Background(), clone)
	if err != nil || !tr.Detached || tr.Branch != "" {
		t.Errorf("detached tracking = %+v, %v", tr, err)
	}
}

func TestReadTrackingUnborn(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "trunk", "repo")
	tr, err := ReadTracking(context.Background(), filepath.Join(dir, "repo"))
	if err != nil || !tr.Unborn || tr.Branch != "trunk" || tr.Detached {
		t.Errorf("unborn tracking = %+v, %v", tr, err)
	}
}

func TestLastFetchTime(t *testing.T) {
	isolateGit(t)
	clone, _ := initTestRepo(t)
	at, err := LastFetchTime(clone)
	if err != nil || !at.IsZero() {
		t.Fatalf("before any fetch = %v, %v; want the zero time", at, err)
	}
	runGit(t, clone, "fetch", "origin")
	at, err = LastFetchTime(clone)
	if err != nil || at.IsZero() || time.Since(at) > time.Minute {
		t.Fatalf("after a fetch = %v, %v", at, err)
	}

	// A linked worktree keeps its own FETCH_HEAD in its git directory.
	wt := filepath.Join(t.TempDir(), "wt")
	runGit(t, clone, "worktree", "add", "--detach", wt)
	if at, err := LastFetchTime(wt); err != nil || !at.IsZero() {
		t.Errorf("worktree before its fetch = %v, %v", at, err)
	}
	if _, err := LastFetchTime(t.TempDir()); err == nil {
		t.Error("a folder without .git must be an error")
	}
}

func TestParseOriginHeads(t *testing.T) {
	sha := strings.Repeat("a", 40)
	want := map[string]bool{"HEAD": true, "refs/heads/x": true}
	for _, tc := range []struct {
		name, out string
		ok        bool
	}{
		{"symref and heads", "ref: refs/heads/main\tHEAD\n" + sha + "\tHEAD\n" + sha + "\trefs/heads/x\n", true},
		{"unwanted refs ignored", sha + "\trefs/remotes/y/HEAD\n", true},
		{"no tab", sha + " HEAD\n", false},
		{"bad sha", "zz\tHEAD\n", false},
		{"uppercase sha", strings.ToUpper(sha) + "\tHEAD\n", false},
	} {
		_, err := parseOriginHeads(tc.out, want)
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok=%v", tc.name, err, tc.ok)
		}
	}
}

// configRunner answers a clone's effective settings with config and
// records every request; every other command prints nothing.
type configRunner struct {
	config string
	reqs   []Request
}

func (c *configRunner) Run(_ context.Context, req Request) (Result, error) {
	c.reqs = append(c.reqs, req)
	if slices.Equal(req.Args, effectiveConfigArgs(nil)) {
		return Result{Stdout: []byte(c.config)}, nil
	}
	return Result{}, nil
}

// configRecord is one entry of git config --null --show-scope
// --show-origin --list.
func configRecord(key, value string) string {
	return "local\x00file:.git/config\x00" + key + "\n" + value + "\x00"
}

// QueryOriginHeads reuses the SSH connection as a fetch does. On a miss it
// reads the clone's settings once, with one git process, and reuses from
// then on; a hit reads nothing; settings that block reuse keep today's
// environment.
func TestQueryOriginHeadsSSHReuse(t *testing.T) {
	isolateGit(t)
	sshSettings.reset()
	t.Cleanup(sshSettings.reset)
	unsetForTest(t, "GIT_SSH_COMMAND")
	unsetForTest(t, "GIT_SSH")
	unsetForTest(t, "GIT_SSH_VARIANT")
	previous := sshControlDir
	sshControlDir = func() (string, bool) { return "/tmp/gbx-test", true }
	t.Cleanup(func() { sshControlDir = previous })
	clone, _ := initTestRepo(t)
	real := Default
	today := Request{}.environ()
	reused := func(req Request) bool {
		env := req.environ()
		return len(env) == len(today)+1 && strings.HasPrefix(env[len(env)-1], "GIT_SSH_COMMAND=ssh ")
	}
	query := func(config string) (reads int, lsRemote Request) {
		c := &configRunner{config: config}
		SetRunnerForTest(t, c)
		if _, err := QueryOriginHeads(context.Background(), clone, []string{"master"}); err != nil {
			t.Fatal(err)
		}
		for _, req := range c.reqs {
			switch req.Args[0] {
			case "config":
				reads++
			case "ls-remote":
				lsRemote = req
			default:
				t.Fatalf("unexpected git %v", req.Args)
			}
		}
		return reads, lsRemote
	}
	ssh := configRecord("remote.origin.url", "git@gitbox-acct:o/r.git")
	if runtime.GOOS == "windows" {
		if reads, req := query(ssh); reads != 0 || !slices.Equal(req.environ(), today) {
			t.Fatalf("Windows: %d config reads and env %v, want none and today's", reads, req.environ())
		}
		return
	}
	if reads, req := query(ssh); reads != 1 || !reused(req) {
		t.Fatalf("a miss: %d config reads, reuse %v; want one read, then reuse", reads, reused(req))
	}
	if reads, req := query(ssh); reads != 0 || !reused(req) {
		t.Fatalf("a hit: %d config reads, reuse %v; want no read and reuse", reads, reused(req))
	}
	for name, config := range map[string]string{
		"core.sshCommand": ssh + configRecord("core.sshCommand", "ssh -i key"),
		"ssh.variant":     ssh + configRecord("ssh.variant", "plink"),
		"submodule":       ssh + configRecord("submodule.lib.url", "../lib"),
		"two aliases":     ssh + configRecord("remote.other.url", "git@gitbox-other:o/r.git"),
		"https":           configRecord("remote.origin.url", "https://example.invalid/o/r.git"),
	} {
		sshSettings.reset()
		if reads, req := query(config); reads != 1 || !slices.Equal(req.environ(), today) {
			t.Errorf("%s: %d config reads, env %v; want one read and today's environment", name, reads, req.environ())
		}
	}
	// A config write forgets the facts: the next query reads again.
	sshSettings.reset()
	query(ssh)
	SetRunnerForTest(t, real)
	if err := ConfigSet(clone, "gitbox.test", "1"); err != nil {
		t.Fatal(err)
	}
	if reads, _ := query(ssh); reads != 1 {
		t.Fatalf("after a config write: %d config reads, want the clone read again", reads)
	}
}

// gitbox's pull prunes: a branch deleted on origin loses its
// remote-tracking ref, and FETCH_HEAD is written.
func TestPullQuietContextPrunes(t *testing.T) {
	isolateGit(t)
	clone, bare := initTestRepo(t)
	runGit(t, bare, "branch", "gone", "master")
	runGit(t, clone, "fetch", "origin")
	runGit(t, clone, "branch", "--set-upstream-to=origin/master", "master")
	if gitOut(t, clone, "branch", "-r", "--list", "origin/gone") == "" {
		t.Fatal("fixture: origin/gone missing before the pull")
	}
	runGit(t, bare, "branch", "-D", "gone")
	before := time.Now().Add(-time.Second)
	if err := PullQuietContext(context.Background(), clone); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, clone, "branch", "-r", "--list", "origin/gone"); got != "" {
		t.Errorf("origin/gone survived the pull: %q", got)
	}
	if at, err := LastFetchTime(clone); err != nil || at.Before(before) {
		t.Errorf("FETCH_HEAD after the pull = %v, %v", at, err)
	}
}

// --prune does not change pull safety: a diverged branch is still refused
// and left as it was.
func TestPullQuietContextStillFastForwardOnly(t *testing.T) {
	isolateGit(t)
	clone, bare := initTestRepo(t)
	runGit(t, clone, "branch", "--set-upstream-to=origin/master", "master")
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, bare, "clone", bare, other)
	runGit(t, other, "-c", "user.name=T", "-c", "user.email=t@t", "commit", "--allow-empty", "-m", "theirs")
	runGit(t, other, "push", "origin", "master")
	runGit(t, clone, "commit", "--allow-empty", "-m", "mine")
	mine := gitOut(t, clone, "rev-parse", "HEAD")

	err := PullQuietContext(context.Background(), clone)
	if err == nil {
		t.Fatal("a diverged pull must fail")
	}
	if got := gitOut(t, clone, "rev-parse", "HEAD"); got != mine {
		t.Errorf("HEAD moved from %s to %s", mine, got)
	}
	if gitOut(t, clone, "status", "--porcelain") != "" {
		t.Error("the refused pull left changes")
	}
}
