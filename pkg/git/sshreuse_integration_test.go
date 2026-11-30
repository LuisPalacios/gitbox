//go:build !windows

package git

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// These tests run the real OpenSSH client against an SSH server on
// loopback that serves git-upload-pack, with a wrapper ssh that reads only
// the fixture's ssh config. Nothing reads ~/.ssh or the user's git config.

// reuseServer is a git host over SSH that counts TCP connections.
type reuseServer struct {
	listener net.Listener
	hostKey  ssh.Signer
	allowed  []byte
	root     string

	mu      sync.Mutex
	conns   int
	open    int
	maxOpen int
	// hold, when set, makes each upload-pack wait, after telling entered,
	// until it closes or the client goes away.
	hold    chan struct{}
	entered chan struct{}
}

func (s *reuseServer) counts() (conns, maxOpen int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conns, s.maxOpen
}

func (s *reuseServer) resetCounts() {
	s.mu.Lock()
	s.conns, s.maxOpen = 0, s.open
	s.mu.Unlock()
}

func (s *reuseServer) serve() {
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if bytes.Equal(key.Marshal(), s.allowed) {
				return nil, nil
			}
			return nil, errors.New("unknown key")
		},
	}
	cfg.AddHostKey(s.hostKey)
	go func() {
		for {
			c, err := s.listener.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns++
			s.open++
			s.maxOpen = max(s.maxOpen, s.open)
			s.mu.Unlock()
			go func() {
				defer func() {
					s.mu.Lock()
					s.open--
					s.mu.Unlock()
				}()
				s.handle(c, cfg)
			}()
		}
	}()
}

func (s *reuseServer) handle(c net.Conn, cfg *ssh.ServerConfig) {
	defer func() { _ = c.Close() }()
	conn, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	go ssh.DiscardRequests(reqs)
	var wg sync.WaitGroup
	for nc := range chans {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.UnknownChannelType, "session only")
			continue
		}
		ch, chReqs, err := nc.Accept()
		if err != nil {
			continue
		}
		wg.Go(func() { s.session(ch, chReqs) })
	}
	wg.Wait()
}

var reuseUploadPack = regexp.MustCompile(`^git[ -]upload-pack '?/?([A-Za-z0-9._/-]+?)'?$`)

func (s *reuseServer) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer func() { _ = ch.Close() }()
	var env []string
	for req := range reqs {
		switch req.Type {
		case "env":
			var kv struct{ Name, Value string }
			if ssh.Unmarshal(req.Payload, &kv) == nil && kv.Name == "GIT_PROTOCOL" {
				env = append(env, "GIT_PROTOCOL="+kv.Value)
			}
			_ = req.Reply(true, nil)
		case "exec":
			var cmd struct{ Command string }
			_ = ssh.Unmarshal(req.Payload, &cmd)
			_ = req.Reply(true, nil)
			code := s.uploadPack(ch, cmd.Command, env)
			_, _ = ch.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, code))
			return
		default:
			_ = req.Reply(false, nil)
		}
	}
}

func (s *reuseServer) uploadPack(ch ssh.Channel, command string, env []string) uint32 {
	m := reuseUploadPack.FindStringSubmatch(command)
	if m == nil || strings.Contains(m[1], "..") {
		return 128
	}
	s.mu.Lock()
	hold, entered := s.hold, s.entered
	s.mu.Unlock()
	if hold != nil {
		// Like sshd, end the command when the client goes away.
		gone := make(chan struct{})
		go func() {
			_, _ = io.Copy(io.Discard, ch)
			close(gone)
		}()
		entered <- struct{}{}
		select {
		case <-hold:
		case <-gone:
		}
		return 128
	}
	cmd := exec.Command("git", "upload-pack", filepath.Join(s.root, filepath.FromSlash(m[1])))
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = ch, ch.Stderr()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return 128
	}
	if err := cmd.Start(); err != nil {
		return 128
	}
	go func() {
		_, _ = io.Copy(stdin, ch)
		_ = stdin.Close()
	}()
	if err := cmd.Wait(); err != nil {
		return 128
	}
	return 0
}

// longAlias is a 60-character alias: the control path has a fixed length,
// so it fits sun_path all the same.
var longAlias = "gbx-" + strings.Repeat("l", 56)

// reuseFixture is the server, the ssh wrapper and the socket folder.
type reuseFixture struct {
	srv     *reuseServer
	dir     string // fixture root
	sockets string // the control socket folder, short for sun_path
	wrapper string // bin/ssh
}

func newReuseFixture(t *testing.T) *reuseFixture {
	t.Helper()
	realSSH, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("no ssh client")
	}
	if out, err := exec.Command(realSSH, "-V").CombinedOutput(); err != nil || !strings.Contains(string(out), "OpenSSH") {
		t.Skipf("ssh is not OpenSSH: %s", out)
	}
	dir := t.TempDir()
	for _, d := range []string{"bin", "upstream/team", "home"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	sockets, err := os.MkdirTemp("/tmp", "gbxt-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockets) })

	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostKey, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(dir, "key")
	if err := os.WriteFile(key, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &reuseServer{listener: l, hostKey: hostKey, allowed: sshPub.Marshal(), root: filepath.Join(dir, "upstream")}
	srv.serve()
	t.Cleanup(func() { _ = l.Close() })

	port := l.Addr().(*net.TCPAddr).Port
	known := filepath.Join(dir, "known_hosts")
	writeFile(t, known, fmt.Sprintf("[127.0.0.1]:%d %s", port, ssh.MarshalAuthorizedKey(hostKey.PublicKey())))
	var cfg strings.Builder
	for _, alias := range []string{"gbx-a", "gbx-b", longAlias} {
		fmt.Fprintf(&cfg, "Host %s\n  HostName 127.0.0.1\n  Port %d\n  User git\n  IdentityFile %s\n  IdentitiesOnly yes\n\n", alias, port, key)
	}
	fmt.Fprintf(&cfg, "Host *\n  UserKnownHostsFile %s\n  GlobalKnownHostsFile %s\n  StrictHostKeyChecking yes\n  BatchMode yes\n", known, known)
	sshConfig := filepath.Join(dir, "ssh_config")
	writeFile(t, sshConfig, cfg.String())
	wrapper := filepath.Join(dir, "bin", "ssh")
	if err := os.WriteFile(wrapper, fmt.Appendf(nil, "#!/bin/sh\nexec '%s' -F '%s' \"$@\"\n", realSSH, sshConfig), 0o700); err != nil {
		t.Fatal(err)
	}

	// The wrapper must come first; Environ() leaves the Homebrew folders
	// alone once they are on PATH.
	t.Setenv("PATH", strings.Join(append([]string{filepath.Join(dir, "bin")}, append(homebrewDirs, os.Getenv("PATH"))...), ":"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "home"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "home", "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_SSH_COMMAND", "GIT_SSH", "GIT_SSH_VARIANT"} {
		unsetForTest(t, k)
	}
	previousDir := sshControlDir
	sshControlDir = func() (string, bool) { return sockets, true }
	sshSettings.reset()
	t.Cleanup(func() {
		sshControlDir = previousDir
		sshSettings.reset()
	})

	fx := &reuseFixture{srv: srv, dir: dir, sockets: sockets, wrapper: wrapper}
	t.Cleanup(fx.stopMasters)
	return fx
}

// stopMasters ends every control master the test left.
func (fx *reuseFixture) stopMasters() {
	for _, alias := range []string{"gbx-a", "gbx-b", longAlias} {
		_ = exec.Command(fx.wrapper, "-o", "ControlPath="+fx.controlPath(alias), "-O", "exit", alias).Run()
	}
}

// controlPath is the ControlPath gitbox gives alias's master.
func (fx *reuseFixture) controlPath(alias string) string {
	return fx.sockets + "/" + sshAliasPrefix(alias) + "-%C"
}

// masterPID returns the pid of the control master for alias, or 0.
func (fx *reuseFixture) masterPID(alias string) int {
	out, _ := exec.Command(fx.wrapper, "-o", "ControlPath="+fx.controlPath(alias), "-O", "check", alias).CombinedOutput()
	m := regexp.MustCompile(`pid=(\d+)`).FindSubmatch(out)
	if m == nil {
		return 0
	}
	pid, _ := strconv.Atoi(string(m[1]))
	return pid
}

// clone makes upstream team/<name>.git with one commit and a clone of it
// whose origin is alias:team/<name>.git. It returns the clone.
func (fx *reuseFixture) clone(t *testing.T, name, alias string) string {
	t.Helper()
	bare := filepath.Join(fx.dir, "upstream", "team", name+".git")
	runGit(t, fx.dir, "init", "-q", "--bare", bare)
	seed := filepath.Join(fx.dir, "seed-"+name)
	runGit(t, fx.dir, "clone", "-q", bare, seed)
	runGit(t, seed, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "one")
	runGit(t, seed, "push", "-q", "origin", "HEAD")
	clone := filepath.Join(fx.dir, "clones", name)
	runGit(t, fx.dir, "clone", "-q", bare, clone)
	runGit(t, clone, "remote", "set-url", "origin", alias+":team/"+name+".git")
	return clone
}

// fetchAll fetches every clone, at most limit at once, after reading each
// clone's config the way heal does when snapshot is set.
func fetchAll(t *testing.T, clones []string, limit int, snapshot bool) {
	t.Helper()
	sem := make(chan struct{}, limit)
	errs := make(chan error, len(clones))
	var wg sync.WaitGroup
	for _, c := range clones {
		if snapshot {
			if _, err := ReadConfigSnapshotContext(t.Context(), c); err != nil {
				t.Fatal(err)
			}
		}
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			if out, err := FetchCapturedContext(t.Context(), c, "origin"); err != nil {
				errs <- fmt.Errorf("fetch %s: %w\n%s", filepath.Base(c), err, out)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestSSHReuse_ConnectionsWithinConcurrency(t *testing.T) {
	fx := newReuseFixture(t)
	var clones []string
	for i := range 5 {
		clones = append(clones, fx.clone(t, "r"+strconv.Itoa(i), "gbx-a"))
	}

	// Positive control: without reuse (no usable socket folder) every fetch
	// logs in on its own.
	usable := sshControlDir
	sshControlDir = func() (string, bool) { return "", false }
	fetchAll(t, clones, 2, false)
	sshControlDir = usable
	if conns, _ := fx.srv.counts(); conns != len(clones) {
		t.Fatalf("without reuse: %d connections, want %d", conns, len(clones))
	}
	if entries, _ := os.ReadDir(fx.sockets); len(entries) != 0 {
		t.Fatalf("without reuse ssh left %d control sockets", len(entries))
	}

	fx.srv.resetCounts()
	start := time.Now()
	fetchAll(t, clones, 2, true)
	conns, maxOpen := fx.srv.counts()
	if conns > 2 || maxOpen > 2 || conns == 0 {
		t.Fatalf("with reuse: %d connections, %d at once; want 1 or 2", conns, maxOpen)
	}
	if elapsed := time.Since(start); elapsed > time.Duration(len(clones))*runnerWaitDelay/2 {
		t.Errorf("fetches took %v: a master holding git's output would add %v each", elapsed, runnerWaitDelay)
	}
	if fx.masterPID("gbx-a") == 0 {
		t.Fatal("no control master after the fetches")
	}

	// The next round rides the master that persisted.
	fx.srv.resetCounts()
	fetchAll(t, clones, 2, true)
	if conns, _ := fx.srv.counts(); conns != 0 {
		t.Errorf("second round opened %d connections, want 0", conns)
	}

	// Without a snapshot, as the quick check's queries run, each command
	// reads its clone's settings itself and rides the same master.
	sshSettings.reset()
	fx.srv.resetCounts()
	fetchAll(t, clones, 2, false)
	if conns, _ := fx.srv.counts(); conns != 0 {
		t.Errorf("a round without snapshots opened %d connections, want 0", conns)
	}

	// Another alias to the same server and user gets its own master.
	other := fx.clone(t, "other", "gbx-b")
	fx.srv.resetCounts()
	fetchAll(t, []string{other}, 1, true)
	if conns, _ := fx.srv.counts(); conns != 1 {
		t.Errorf("a second alias opened %d connections, want its own 1", conns)
	}
	if a, b := fx.masterPID("gbx-a"), fx.masterPID("gbx-b"); a == 0 || b == 0 || a == b {
		t.Errorf("masters gbx-a %d and gbx-b %d, want two", a, b)
	}
}

func TestSSHReuse_OwnSSHCommandUnchanged(t *testing.T) {
	fx := newReuseFixture(t)
	clone := fx.clone(t, "own", "gbx-a")
	marker := filepath.Join(fx.dir, "own-ssh-ran")
	own := filepath.Join(fx.dir, "own-ssh")
	if err := os.WriteFile(own, fmt.Appendf(nil, "#!/bin/sh\necho \"$*\" >> '%s'\nexec '%s' \"$@\"\n", marker, fx.wrapper), 0o700); err != nil {
		t.Fatal(err)
	}
	runGit(t, clone, "config", "core.sshCommand", own)
	if _, err := ReadConfigSnapshotContext(t.Context(), clone); err != nil {
		t.Fatal(err)
	}
	if env := sshReuseEnv(t.Context(), clone); env != nil {
		t.Fatalf("reuse env %q for a clone with core.sshCommand", env)
	}
	if out, err := FetchCapturedContext(t.Context(), clone, "origin"); err != nil {
		t.Fatalf("fetch: %v\n%s", err, out)
	}
	data, err := os.ReadFile(marker)
	if err != nil || strings.Contains(string(data), "Control") {
		t.Fatalf("the clone's ssh command ran with %q, %v; want its own arguments only", data, err)
	}
	if conns, _ := fx.srv.counts(); conns != 1 {
		t.Errorf("%d connections, want 1", conns)
	}
	if entries, _ := os.ReadDir(fx.sockets); len(entries) != 0 {
		t.Errorf("%d control sockets for a clone with its own ssh command", len(entries))
	}
}

func TestSSHReuse_StaleSocket(t *testing.T) {
	fx := newReuseFixture(t)
	clone := fx.clone(t, "stale", "gbx-a")
	fetchAll(t, []string{clone}, 1, true)
	pid := fx.masterPID("gbx-a")
	if pid == 0 {
		t.Fatal("no control master")
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	_ = proc.Kill()
	waitFor(t, 5*time.Second, func() bool { return fx.masterPID("gbx-a") == 0 })
	entries, _ := os.ReadDir(fx.sockets)
	if len(entries) != 1 {
		t.Fatalf("%d control sockets after the kill, want the stale one", len(entries))
	}

	fx.srv.resetCounts()
	fetchAll(t, []string{clone}, 1, true)
	if conns, _ := fx.srv.counts(); conns != 1 {
		t.Errorf("%d connections past a stale socket, want 1", conns)
	}
	if fx.masterPID("gbx-a") == 0 {
		t.Error("no new master past the stale socket")
	}
}

func TestSSHReuse_CancelLeavesNoMaster(t *testing.T) {
	fx := newReuseFixture(t)
	persist, alive := sshControlPersist, sshServerAlive
	sshControlPersist, sshServerAlive = "2", "2"
	t.Cleanup(func() { sshControlPersist, sshServerAlive = persist, alive })
	clone := fx.clone(t, "cancel", "gbx-a")
	if _, err := ReadConfigSnapshotContext(t.Context(), clone); err != nil {
		t.Fatal(err)
	}

	hold, entered := make(chan struct{}), make(chan struct{}, 1)
	fx.srv.mu.Lock()
	fx.srv.hold, fx.srv.entered = hold, entered
	fx.srv.mu.Unlock()
	t.Cleanup(func() { close(hold) })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := FetchCapturedContext(ctx, clone, "origin")
		done <- err
	}()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("fetch ended before the server held it: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("the fetch never reached the server")
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled fetch succeeded")
	}
	cancelled := time.Now()

	// Watch the folder and the process list only: every "ssh -O check" is
	// a client of the master and would restart its persistence window.
	if _, err := exec.LookPath("pgrep"); err != nil {
		t.Skip("no pgrep to look for the master")
	}
	waitFor(t, 15*time.Second, func() bool {
		entries, _ := os.ReadDir(fx.sockets)
		return len(entries) == 0 && exec.Command("pgrep", "-f", fx.sockets).Run() != nil
	})
	// One keepalive check to notice the dead client, then the persistence.
	t.Logf("the master left %v after the cancel", time.Since(cancelled).Round(100*time.Millisecond))
	if entries, _ := os.ReadDir(fx.sockets); len(entries) != 0 {
		t.Errorf("%d control sockets past the persistence window", len(entries))
	}
}

// waitFor polls cond until it holds or the limit passes.
func waitFor(t *testing.T, limit time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("condition not met after %v", limit)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestSSHReuse_LongAlias(t *testing.T) {
	fx := newReuseFixture(t)
	if len(longAlias) != 60 {
		t.Fatalf("alias of %d characters", len(longAlias))
	}
	clones := []string{fx.clone(t, "long1", longAlias), fx.clone(t, "long2", longAlias)}
	fetchAll(t, clones, 1, true)
	if conns, _ := fx.srv.counts(); conns != 1 {
		t.Errorf("two fetches through a 60-character alias opened %d connections, want 1", conns)
	}
	if fx.masterPID(longAlias) == 0 {
		t.Error("no control master for the long alias")
	}
}
