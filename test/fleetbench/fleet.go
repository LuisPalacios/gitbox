package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

// The fleet has four accounts on three hostnames, because the fetch
// dispatcher shares its per-host slots by hostname:
//
//	main  GitHub provider on 127.0.0.1, token, most of the clones
//	team  Gitea provider on localhost, token
//	ssh   SSH clones whose API is the team server's (localhost)
//	far   Gitea provider on [::1], token, two clones: the blackhole target
const (
	acctMain = "bench-main"
	acctTeam = "bench-team"
	acctSSH  = "bench-ssh"
	acctFar  = "bench-far"

	sshAlias = "gitbox-bench-ssh"
	owner    = "bench"
	userName = "bench"
	identity = "Fixture"
	email    = "fixture@example.invalid"
)

// fixedDate makes the fixture's commits, and so their ids, the same in
// every run.
const fixedDate = "2026-01-01T00:00:00Z"

// account is one configured account and the clones it owns.
type account struct {
	key      string
	server   string // the forge that serves its API (and its git over HTTP)
	provider string
	credType string
	prefix   string // repository name prefix
	clones   int
}

// split distributes size clones over the accounts.
func split(size int) []account {
	far, sshN, team := 2, size/10, size/4
	return []account{
		{acctMain, "main", "github", "token", "main", size - far - sshN - team},
		{acctTeam, "team", "gitea", "token", "team", team},
		{acctSSH, "team", "gitea", "ssh", "ssh", sshN},
		{acctFar, "far", "gitea", "token", "far", far},
	}
}

// repoName is the name of clone i (1-based) of an account.
func (a account) repoName(i int) string { return fmt.Sprintf("%s-%03d", a.prefix, i) }

// changedRepos are the clones that gain an upstream commit in the
// fetch-changed phase: some on every server and one over SSH.
func changedRepos(accts []account) []string {
	var out []string
	for _, a := range accts {
		n := 1
		if a.key == acctMain {
			n = 2
		}
		for i := 1; i <= min(n, a.clones); i++ {
			out = append(out, a.key+"/"+owner+"/"+a.repoName(i))
		}
	}
	return out
}

// fixture is one run's isolated world.
type fixture struct {
	dir      string // the run's root
	accounts []account
	forges   map[string]*forge
	sshd     *sshServer
	realSSH  string
	gitBin   string
	// runtime is the server's XDG_RUNTIME_DIR, home of its SSH control
	// sockets (masters.go).
	runtime string
}

func (f *fixture) path(elem ...string) string {
	return filepath.Join(append([]string{f.dir}, elem...)...)
}

// upstream is the bare repository behind a clone.
func (f *fixture) upstream(a account, i int) string {
	return f.path("upstream", a.server, owner, a.repoName(i)+".git")
}

// fixtureEnv is the environment of every git the fixture runs itself: the
// fleet build, the upstream pushes and the servers. It carries no trace
// variable, so none of those processes is counted.
func (f *fixture) fixtureEnv(extra ...string) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + f.path("fixture-home"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + f.path("fixture.gitconfig"),
		"GIT_AUTHOR_NAME=" + identity, "GIT_AUTHOR_EMAIL=" + email, "GIT_AUTHOR_DATE=" + fixedDate,
		"GIT_COMMITTER_NAME=" + identity, "GIT_COMMITTER_EMAIL=" + email, "GIT_COMMITTER_DATE=" + fixedDate,
		"LC_ALL=C",
	}
	if v := os.Getenv("SystemRoot"); v != "" {
		env = append(env, "SystemRoot="+v)
	}
	return append(env, extra...)
}

func (f *fixture) git(args ...string) (string, error) {
	cmd := exec.Command(f.gitBin, args...)
	cmd.Env = f.fixtureEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// build creates the upstreams, the clones, the gitbox config, the token
// files, the ssh folder and the ssh wrapper. The servers must be listening:
// their ports go into the config.
func (f *fixture) build() error {
	for _, d := range []string{"fixture-home", "home", "config/gitbox/credentials", "fleet", "ssh", "bin", "trace", "upstream"} {
		if err := os.MkdirAll(f.path(d), 0o700); err != nil {
			return err
		}
	}
	if err := os.WriteFile(f.path("fixture.gitconfig"), nil, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(f.path("gitconfig"), []byte("[init]\n\tdefaultBranch = main\n"), 0o600); err != nil {
		return err
	}
	seed := f.path("seed")
	if _, err := f.git("init", "-q", "-b", "main", seed); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(seed, "README"), []byte("benchmark\n"), 0o600); err != nil {
		return err
	}
	if _, err := f.git("-C", seed, "add", "README"); err != nil {
		return err
	}
	if _, err := f.git("-C", seed, "commit", "-qm", "initial"); err != nil {
		return err
	}

	type job struct {
		a account
		i int
	}
	jobs := make(chan job)
	var mu sync.Mutex
	var errs []error
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for j := range jobs {
				if err := f.buildClone(seed, j.a, j.i); err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}
		})
	}
	for _, a := range f.accounts {
		for i := 1; i <= a.clones; i++ {
			jobs <- job{a, i}
		}
	}
	close(jobs)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if err := f.writeSSH(); err != nil {
		return err
	}
	if err := f.writeTokens(); err != nil {
		return err
	}
	return f.writeConfig()
}

// buildClone makes one upstream, sharing the seed's objects, and one clone
// whose origin, identity and branch are already what gitbox expects.
func (f *fixture) buildClone(seed string, a account, i int) error {
	bare := f.upstream(a, i)
	if _, err := f.git("clone", "-q", "--bare", "--shared", seed, bare); err != nil {
		return err
	}
	dest := f.path("fleet", a.key, owner, a.repoName(i))
	if _, err := f.git("clone", "-q", "--local", bare, dest); err != nil {
		return err
	}
	for _, kv := range [][2]string{{"remote.origin.url", f.originURL(a, i)}, {"user.name", identity}, {"user.email", email}} {
		if _, err := f.git("-C", dest, "config", kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

// accountURL is the account's server URL, as gitbox.json holds it.
func (f *fixture) accountURL(a account) string { return f.forges[a.server].baseURL }

// originURL is heal.ExpectedOriginURL for the clone.
func (f *fixture) originURL(a account, i int) string {
	repo := owner + "/" + a.repoName(i)
	if a.credType == "ssh" {
		return "git@" + sshAlias + ":" + repo + ".git"
	}
	u, _ := url.Parse(f.accountURL(a))
	u.User = url.User(userName)
	return u.String() + "/" + repo + ".git"
}

// writeTokens writes each account's token in gitbox's file store, in the
// git-credential-store form gitbox writes itself.
func (f *fixture) writeTokens() error {
	for _, a := range f.accounts {
		u, _ := url.Parse(f.accountURL(a))
		line := fmt.Sprintf("%s://%s:%s@%s\n", u.Scheme, userName, "fleetbench-token-"+a.key, u.Host)
		if err := os.WriteFile(f.path("config/gitbox/credentials", a.key), []byte(line), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// writeSSH writes the client key, known_hosts, the ssh config and the ssh
// wrapper. The wrapper is the only ssh on the server's PATH: it runs the
// real ssh with -F, so ssh reads neither the user's nor the system's
// config, and gitbox's own ssh options still reach it.
func (f *fixture) writeSSH() error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	block, err := ssh.MarshalPrivateKey(priv, "fleetbench")
	if err != nil {
		return err
	}
	key := f.path("ssh", sshAlias+"-sshkey")
	if err := os.WriteFile(key, pem.EncodeToMemory(block), 0o600); err != nil {
		return err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return err
	}
	if err := os.WriteFile(key+".pub", ssh.MarshalAuthorizedKey(sshPub), 0o600); err != nil {
		return err
	}
	f.sshd.allow(sshPub)
	port := f.sshd.port()
	hostLine := fmt.Sprintf("[127.0.0.1]:%d %s", port, ssh.MarshalAuthorizedKey(f.sshd.hostKey.PublicKey()))
	known := f.path("ssh", "known_hosts")
	if err := os.WriteFile(known, []byte(hostLine), 0o600); err != nil {
		return err
	}
	cfg := fmt.Sprintf(`Host %s
  HostName 127.0.0.1
  Port %d
  User git
  IdentityFile %s
  IdentitiesOnly yes

Host *
  UserKnownHostsFile %s
  GlobalKnownHostsFile %s
  StrictHostKeyChecking yes
  BatchMode yes
`, sshAlias, port, key, known, known)
	if err := os.WriteFile(f.path("ssh", "config"), []byte(cfg), 0o600); err != nil {
		return err
	}
	for _, p := range []string{f.realSSH, f.path("ssh", "config")} {
		if strings.ContainsAny(p, "'\n") {
			return fmt.Errorf("path %q cannot be quoted for the ssh wrapper", p)
		}
	}
	wrapper := fmt.Sprintf("#!/bin/sh\n# fleetbench: the real ssh, with the fixture's config only.\nexec '%s' -F '%s' \"$@\"\n", f.realSSH, f.path("ssh", "config"))
	return os.WriteFile(f.path("bin", "ssh"), []byte(wrapper), 0o700)
}

// writeConfig writes gitbox.json v5 for the fleet.
func (f *fixture) writeConfig() error {
	accounts := map[string]any{}
	sources := map[string]any{}
	for _, a := range f.accounts {
		acct := map[string]any{
			"provider": a.provider, "url": f.accountURL(a), "username": userName,
			"name": identity, "email": email, "default_credential_type": a.credType,
		}
		if a.credType == "ssh" {
			acct["ssh"] = map[string]string{"host": sshAlias, "hostname": "127.0.0.1", "key_type": "ed25519"}
		}
		accounts[a.key] = acct
		repos := map[string]any{}
		for i := 1; i <= a.clones; i++ {
			repos[owner+"/"+a.repoName(i)] = map[string]any{}
		}
		sources[a.key] = map[string]any{"account": a.key, "repos": repos}
	}
	cfg := map[string]any{
		"version": 5,
		"global": map[string]any{
			"roots": []string{f.path("fleet")}, "collapsed": map[string]string{"view": "all"},
			"ui_mode": "advanced", "periodic_sync": "off", "language": "en",
			"check_global_gitignore": false,
			"credential_ssh":         map[string]string{"ssh_folder": f.path("ssh")},
		},
		"accounts": accounts,
		"sources":  sources,
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(f.path("config/gitbox/gitbox.json"), append(data, '\n'), 0o600)
}

// pushUpstream adds one commit to the default branch of the upstream of
// each "account/owner/repo" in refs, as a push from someone else would.
func (f *fixture) pushUpstream(refs []string) error {
	for _, ref := range refs {
		key, rest, _ := strings.Cut(ref, "/")
		var bare string
		for _, a := range f.accounts {
			if a.key == key {
				bare = f.path("upstream", a.server, rest+".git")
			}
		}
		sha, err := f.git("--git-dir", bare, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "upstream change")
		if err != nil {
			return err
		}
		if _, err := f.git("--git-dir", bare, "update-ref", "refs/heads/main", sha); err != nil {
			return err
		}
	}
	return nil
}
