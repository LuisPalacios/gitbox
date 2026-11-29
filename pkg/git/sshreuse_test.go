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
	ok := sshFacts{alias: "gitbox-account"}
	dir := "/tmp/gbx-501"
	want := []string{"GIT_SSH_COMMAND=ssh -o ControlMaster=auto -o ControlPersist=60 -o ControlPath=/tmp/gbx-501/" +
		sshAliasPrefix("gitbox-account") + "-%C -o ServerAliveInterval=15 -o ServerAliveCountMax=2"}
	longest := "/" + strings.Repeat("d", 103-1-16-1-40-17-1) // the longest folder that fits
	long := strings.Repeat("a", 60)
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
		"clone's own ssh":        {"darwin", none, sshFacts{blocked: true, alias: "h"}, dir, true, false},
		"no single SSH alias":    {"darwin", none, sshFacts{}, dir, true, false},
		"no socket folder":       {"darwin", none, ok, "", false, false},
		"relative folder":        {"darwin", none, ok, "tmp/x", true, false},
		"folder needs quoting":   {"darwin", none, ok, "/tmp/a b", true, false},
		"60-character alias":     {"darwin", none, sshFacts{alias: long}, longest, true, true},
		"folder that fits":       {"darwin", none, ok, longest, true, true},
		"folder one byte longer": {"darwin", none, ok, longest + "d", true, false},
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
			continue
		}
		// The socket path, with %C expanded and the master's suffix, fits.
		if p := controlPath(t, got[0]); len(strings.Replace(p, "%C", strings.Repeat("c", sshHashLen), 1))+sshMasterSuffix > sunPathMax {
			t.Errorf("%s: control path %q is over the budget", name, p)
		}
	}
}

// controlPath returns the ControlPath of a reuse command or environment.
func controlPath(t *testing.T, cmd string) string {
	t.Helper()
	_, rest, found := strings.Cut(cmd, "ControlPath=")
	if !found {
		t.Fatalf("no ControlPath in %q", cmd)
	}
	path, _, _ := strings.Cut(rest, " ")
	return path
}

// Two aliases that reach the same server as the same user share %C, the
// hash of the resolved host, port and user. The alias prefix must keep
// their masters, and so their accounts, apart.
func TestSSHReuseCommand_AliasesStayApart(t *testing.T) {
	a := controlPath(t, sshReuseCommand("/tmp/gbx-501", "gitbox-personal"))
	b := controlPath(t, sshReuseCommand("/tmp/gbx-501", "gitbox-work"))
	if a == b {
		t.Fatalf("both aliases use %s", a)
	}
	for _, p := range []string{a, b} {
		name := filepath.Base(p)
		if len(name) != sshAliasPrefixLen+1+2 || !strings.HasSuffix(name, "-%C") {
			t.Errorf("socket name %q is not <16 hex>-%%C", name)
		}
	}
	if cmd := sshReuseCommand("/tmp/gbx-501", "x"); !strings.HasPrefix(cmd, "ssh ") || !strings.Contains(cmd, "ControlMaster=auto") {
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
	long := strings.Repeat("a", 60)
	for name, tc := range map[string]struct {
		values  map[string][]string
		blocked bool
		alias   string
	}{
		"ssh origin":   {ssh, false, "gitbox-acct"},
		"https origin": {map[string][]string{"remote.origin.url": {"https://example.com/o/r"}}, false, ""},
		"ssh and https remotes": {map[string][]string{"remote.origin.url": {"git@gitbox-acct:o/r.git"},
			"remote.mirror.url": {"https://example.com/o/r"}}, false, "gitbox-acct"},
		"two ssh aliases": {map[string][]string{"remote.origin.url": {"git@gitbox-a:o/r.git"},
			"remote.other.url": {"git@gitbox-b:o/r.git"}}, false, ""},
		"same alias, two users": {map[string][]string{"remote.origin.url": {"git@gitbox-acct:o/r.git"},
			"remote.other.url": {"ssh://other@gitbox-acct/o/r"}}, false, "gitbox-acct"},
		"rewrite to ssh": {map[string][]string{"remote.origin.url": {"https://example.com/o/r"},
			"url.git@a-much-longer-alias:.insteadof": {"https://example.com/"}}, false, "a-much-longer-alias"},
		// A user's global rewrite of every GitHub URL: one host, not two.
		"global github rewrite": {map[string][]string{"remote.origin.url": {"https://github.com/o/r.git"},
			"url.git@github.com:.insteadof": {"https://github.com/"}}, false, "github.com"},
		"rewrite that does not apply": {map[string][]string{"remote.origin.url": {"git@gitbox-acct:o/r.git"},
			"url.git@github.com:.insteadof": {"https://github.com/"}}, false, "gitbox-acct"},
		"longest rewrite wins": {map[string][]string{"remote.origin.url": {"https://example.com/team/r"},
			"url.git@short:.insteadof": {"https://example.com/"}, "url.git@team-alias:.insteadof": {"https://example.com/team/"}}, false, "team-alias"},
		"rewrite to https": {map[string][]string{"remote.origin.url": {"git@gitbox-acct:o/r.git"},
			"url.https://example.com/.insteadof": {"git@gitbox-acct:"}}, false, ""},
		"push rewrites ignored": {map[string][]string{"remote.origin.url": {"git@gitbox-acct:o/r.git"},
			"remote.origin.pushurl": {"git@other:o/r.git"}, "url.git@third:.pushinsteadof": {"git@gitbox-acct:"}}, false, "gitbox-acct"},
		"60-character alias": {map[string][]string{"remote.origin.url": {"git@" + long + ":o/r.git"}}, false, long},
		"own command":        {map[string][]string{"remote.origin.url": {"git@h:o/r"}, "core.sshcommand": {"ssh -i k"}}, true, "h"},
		"variant":            {map[string][]string{"remote.origin.url": {"git@h:o/r"}, "ssh.variant": {"plink"}}, true, "h"},
		"submodule":          {map[string][]string{"remote.origin.url": {"git@h:o/r"}, "submodule.lib.url": {"../lib"}}, true, "h"},
		"odd ssh host":       {map[string][]string{"remote.origin.url": {"git@h$x:o/r"}}, true, ""},
	} {
		f := sshFactsFrom(clone, tc.values)
		if f.blocked != tc.blocked || f.alias != tc.alias {
			t.Errorf("%s: facts %+v, want blocked %v, alias %q", name, f, tc.blocked, tc.alias)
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
	// The snapshot is the effective config: a global core.sshCommand on
	// the machine that runs the test (a Windows host often has one) would
	// block reuse, so the user's and the system's files stay out.
	isolateGit(t)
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
	if !ok || f.blocked || f.alias != "gitbox-acct" {
		t.Errorf("tracked snapshot recorded %+v, %v", f, ok)
	}

	// The control: a global core.sshCommand reaches the snapshot and blocks.
	writeFile(t, os.Getenv("GIT_CONFIG_GLOBAL"), "[core]\n\tsshCommand = ssh -i key\n")
	if _, err := ReadConfigSnapshotContext(context.Background(), clone); err != nil {
		t.Fatal(err)
	}
	if f, ok := sshSettings.lookup(clone, time.Now()); !ok || !f.blocked {
		t.Errorf("a global core.sshCommand recorded %+v, %v; want blocked", f, ok)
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
