package git

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// unsetForTest removes an environment variable until the test ends.
func unsetForTest(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "") // records the value to restore
	_ = os.Unsetenv(key)
}

func TestSSHReuseDecision(t *testing.T) {
	none := func(string) string { return "" }
	with := func(key string) func(string) string {
		return func(k string) string {
			if k == key {
				return "x"
			}
			return ""
		}
	}
	ok := sshFacts{maxHost: len("gitbox-account")}
	dir := "/tmp/gitbox-ssh-501"
	want := []string{"GIT_SSH_COMMAND=ssh -o ControlMaster=auto -o ControlPersist=60 -o ControlPath=/tmp/gitbox-ssh-501/%C-%n -o ServerAliveInterval=15 -o ServerAliveCountMax=2"}
	for name, tc := range map[string]struct {
		goos   string
		getenv func(string) string
		facts  sshFacts
		dir    string
		dirOK  bool
		reuse  bool
	}{
		"reuse":                  {"darwin", none, ok, dir, true, true},
		"linux":                  {"linux", none, ok, dir, true, true},
		"windows":                {"windows", none, ok, dir, true, false},
		"GIT_SSH_COMMAND":        {"darwin", with("GIT_SSH_COMMAND"), ok, dir, true, false},
		"GIT_SSH":                {"darwin", with("GIT_SSH"), ok, dir, true, false},
		"GIT_SSH_VARIANT":        {"darwin", with("GIT_SSH_VARIANT"), ok, dir, true, false},
		"clone's own ssh":        {"darwin", none, sshFacts{blocked: true, maxHost: 5}, dir, true, false},
		"no SSH remote":          {"darwin", none, sshFacts{}, dir, true, false},
		"no socket folder":       {"darwin", none, ok, "", false, false},
		"relative folder":        {"darwin", none, ok, "tmp/x", true, false},
		"folder needs quoting":   {"darwin", none, ok, "/tmp/a b", true, false},
		"host too long":          {"darwin", none, sshFacts{maxHost: 103 - len(dir) - 1 - 40 - 1 - 17 + 1}, dir, true, false},
		"longest host that fits": {"darwin", none, sshFacts{maxHost: 103 - len(dir) - 1 - 40 - 1 - 17}, dir, true, true},
	} {
		got := sshReuseDecision(tc.goos, tc.getenv, tc.facts, tc.dir, tc.dirOK)
		if !tc.reuse {
			if got != nil {
				t.Errorf("%s: env %q, want none", name, got)
			}
			continue
		}
		if name == "reuse" && !slices.Equal(got, want) {
			t.Errorf("%s: env %q, want %q", name, got, want)
		}
		if len(got) != 1 {
			t.Errorf("%s: env %q, want reuse", name, got)
		}
	}
}

// Two aliases that reach the same server as the same user share %C, the
// hash of the resolved host, port and user. %n, the alias git passes,
// must keep their masters, and so their accounts, apart.
func TestSSHReuseCommand_AliasesStayApart(t *testing.T) {
	cmd := sshReuseCommand("/tmp/gitbox-ssh-501")
	_, rest, found := strings.Cut(cmd, "ControlPath=")
	if !found {
		t.Fatalf("no ControlPath in %q", cmd)
	}
	path, _, _ := strings.Cut(rest, " ")
	sameHash := strings.Repeat("c", sshHashLen)
	expand := func(alias string) string {
		return strings.NewReplacer("%C", sameHash, "%n", alias).Replace(path)
	}
	if a, b := expand("gitbox-personal"), expand("gitbox-work"); a == b {
		t.Fatalf("both aliases use %s", a)
	}
	if !strings.HasPrefix(cmd, "ssh ") || !strings.Contains(cmd, "ControlMaster=auto") {
		t.Errorf("command %q is not plain ssh with an automatic master", cmd)
	}
}

func TestSSHHost(t *testing.T) {
	for raw, tc := range map[string]struct {
		host      string
		isSSH, ok bool
	}{
		"git@gitbox-acct:owner/repo.git":         {"gitbox-acct", true, true},
		"gitbox-acct:owner/repo.git":             {"gitbox-acct", true, true},
		"ssh://git@host.example:2222/owner/repo": {"host.example", true, true},
		"git+ssh://host.example/owner/repo":      {"host.example", true, true},
		"ssh://git@[::1]:22/r":                   {"::1", true, true},
		"https://github.com/owner/repo.git":      {"", false, true},
		"/srv/git/repo.git":                      {"", false, true},
		"./dir:with/colon":                       {"", false, true},
		"file:///srv/repo":                       {"", false, true},
		"persistent-https::https://example/r":    {"", false, true},
		"git@bad host:owner/repo":                {"bad host", true, false},
		"git@:owner/repo":                        {"", true, false},
		"ssh://%zz/x":                            {"", true, false},
	} {
		host, isSSH, ok := sshHost(raw)
		if host != tc.host || isSSH != tc.isSSH || ok != tc.ok {
			t.Errorf("sshHost(%q) = %q, %v, %v; want %q, %v, %v", raw, host, isSSH, ok, tc.host, tc.isSSH, tc.ok)
		}
	}
}

func TestSSHFactsFrom(t *testing.T) {
	clone, _ := initTestRepo(t)
	ssh := map[string][]string{"remote.origin.url": {"git@gitbox-acct:o/r.git"}}
	for name, tc := range map[string]struct {
		values  map[string][]string
		blocked bool
		maxHost int
	}{
		"ssh origin":     {ssh, false, len("gitbox-acct")},
		"https origin":   {map[string][]string{"remote.origin.url": {"https://example.com/o/r"}}, false, 0},
		"rewrite to ssh": {map[string][]string{"remote.origin.url": {"https://example.com/o/r"}, "url.git@a-much-longer-alias:.insteadof": {"https://example.com/"}}, false, len("a-much-longer-alias")},
		"own command":    {map[string][]string{"remote.origin.url": {"git@h:o/r"}, "core.sshcommand": {"ssh -i k"}}, true, 1},
		"variant":        {map[string][]string{"remote.origin.url": {"git@h:o/r"}, "ssh.variant": {"plink"}}, true, 1},
		"submodule":      {map[string][]string{"remote.origin.url": {"git@h:o/r"}, "submodule.lib.url": {"../lib"}}, true, 1},
		"odd ssh host":   {map[string][]string{"remote.origin.url": {"git@h$x:o/r"}}, true, 0},
	} {
		f := sshFactsFrom(clone, tc.values)
		if f.blocked != tc.blocked || f.maxHost != tc.maxHost {
			t.Errorf("%s: facts %+v, want blocked %v, maxHost %d", name, f, tc.blocked, tc.maxHost)
		}
	}
	writeFile(t, filepath.Join(clone, ".gitmodules"), "")
	if f := sshFactsFrom(clone, ssh); !f.blocked {
		t.Error("a clone with .gitmodules is not blocked")
	}
}

// captureRunner records the requests and runs nothing.
type captureRunner struct{ reqs []Request }

func (c *captureRunner) Run(_ context.Context, req Request) (Result, error) {
	c.reqs = append(c.reqs, req)
	return Result{}, nil
}

// A clone with no fresh snapshot runs fetch and pull with exactly the
// environment they had before SSH reuse.
func TestSSHReuse_MissAndExpiryKeepTodaysEnv(t *testing.T) {
	sshSettings.reset()
	t.Cleanup(sshSettings.reset)
	unsetForTest(t, "GIT_SSH_COMMAND")
	unsetForTest(t, "GIT_SSH")
	unsetForTest(t, "GIT_SSH_VARIANT")
	previous := sshControlDir
	sshControlDir = func() (string, bool) { return "/tmp/gitbox-ssh-test", true }
	t.Cleanup(func() { sshControlDir = previous })
	clone, _ := initTestRepo(t)
	values := map[string][]string{"remote.origin.url": {"git@gitbox-acct:o/r.git"}}
	today := Request{}.environ()

	run := func() []Request {
		c := &captureRunner{}
		SetRunnerForTest(t, c)
		_, _ = FetchCapturedContext(context.Background(), clone, "origin")
		_ = PullQuietContext(context.Background(), clone)
		return c.reqs
	}
	for _, req := range run() {
		if !slices.Equal(req.environ(), today) {
			t.Fatalf("a miss changed the environment of git %s", req.Args[0])
		}
	}
	sshSettings.record(clone, values, time.Now().Add(-sshMemoTTL-time.Second))
	for _, req := range run() {
		if !slices.Equal(req.environ(), today) {
			t.Fatalf("an expired entry changed the environment of git %s", req.Args[0])
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	// Positive control: a fresh entry does change it.
	sshSettings.record(clone, values, time.Now())
	for _, req := range run() {
		if env := req.environ(); len(env) != len(today)+1 || !strings.HasPrefix(env[len(env)-1], "GIT_SSH_COMMAND=ssh ") {
			t.Fatalf("a fresh entry left git %s without reuse", req.Args[0])
		}
	}
}

func TestSSHMemo_ConfigWritesForget(t *testing.T) {
	sshSettings.reset()
	t.Cleanup(sshSettings.reset)
	clone, _ := initTestRepo(t)
	values := map[string][]string{"remote.origin.url": {"git@gitbox-acct:o/r.git"}}
	for name, write := range map[string]func() error{
		"ConfigSet":      func() error { return ConfigSet(clone, "gitbox.test", "1") },
		"ConfigAdd":      func() error { return ConfigAdd(clone, "gitbox.multi", "1") },
		"ConfigUnsetAll": func() error { return ConfigUnsetAll(clone, "gitbox.multi") },
		"SetRemoteURL":   func() error { return SetRemoteURL(clone, "origin", "git@gitbox-acct:o/r.git") },
	} {
		sshSettings.record(clone, values, time.Now())
		if _, ok := sshSettings.lookup(clone, time.Now()); !ok {
			t.Fatalf("%s: the entry was not recorded", name)
		}
		if err := write(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, ok := sshSettings.lookup(clone, time.Now()); ok {
			t.Errorf("%s kept the clone's entry", name)
		}
	}

	// A tracked snapshot records; an inspection read does not.
	if _, err := ReadConfigSnapshot(clone); err != nil {
		t.Fatal(err)
	}
	if _, ok := sshSettings.lookup(clone, time.Now()); ok {
		t.Error("an inspection read recorded SSH facts")
	}
	if _, err := ReadConfigSnapshotContext(context.Background(), clone); err != nil {
		t.Fatal(err)
	}
	f, ok := sshSettings.lookup(filepath.Join(clone, "."), time.Now())
	if !ok || f.blocked || f.maxHost != len("gitbox-acct") {
		t.Errorf("tracked snapshot recorded %+v, %v", f, ok)
	}
}

func TestPrivateDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no SSH reuse on Windows")
	}
	root := t.TempDir()
	fresh := filepath.Join(root, "fresh")
	if !privateDir(fresh) {
		t.Fatal("a new folder was refused")
	}
	if info, err := os.Stat(fresh); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("new folder mode %v, %v", info.Mode(), err)
	}
	if !privateDir(fresh) {
		t.Error("an existing private folder was refused")
	}
	open := filepath.Join(root, "open")
	if err := os.Mkdir(open, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(open, 0o755); err != nil {
		t.Fatal(err)
	}
	if privateDir(open) {
		t.Error("a folder others can enter was accepted")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(fresh, link); err != nil {
		t.Fatal(err)
	}
	if privateDir(link) {
		t.Error("a symbolic link was accepted")
	}
	file := filepath.Join(root, "file")
	writeFile(t, file, "")
	if privateDir(file) {
		t.Error("a file was accepted")
	}
}
