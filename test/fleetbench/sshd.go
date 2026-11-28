package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

// sshServer is a fake git host over SSH on loopback. It takes any user
// with the fixture's key, so the git@ URLs of an SSH account work, serves
// git-upload-pack from one folder of bare repositories, and answers a shell
// request, the connection test of a credential check, with a greeting. It
// counts TCP connections, which connection reuse lowers, separately from
// sessions.
type sshServer struct {
	listener net.Listener
	hostKey  ssh.Signer
	root     string
	fx       *fixture

	mu      sync.Mutex
	allowed []byte
	counts  sshCounts
	open    int
}

// sshCounts is what the SSH server saw.
type sshCounts struct {
	Connections int `json:"connections"`
	// MaxConcurrent is the most connections open at once. It depends on
	// timing, so runs are not compared on it.
	MaxConcurrent int `json:"maxConcurrent"`
	UploadPacks   int `json:"uploadPacks"`
	// Packs are upload-pack sessions that asked for objects.
	Packs  int `json:"packs"`
	Shells int `json:"shells"`
}

func listenSSH() (*sshServer, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	return &sshServer{listener: l, hostKey: signer}, nil
}

func (s *sshServer) port() int { return s.listener.Addr().(*net.TCPAddr).Port }

func (s *sshServer) allow(key ssh.PublicKey) {
	s.mu.Lock()
	s.allowed = key.Marshal()
	s.mu.Unlock()
}

func (s *sshServer) take() sshCounts {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.counts
	s.counts = sshCounts{MaxConcurrent: s.open}
	return c
}

func (s *sshServer) close() { _ = s.listener.Close() }

func (s *sshServer) serve() {
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.allowed != nil && bytes.Equal(key.Marshal(), s.allowed) {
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
			s.counts.Connections++
			s.open++
			s.counts.MaxConcurrent = max(s.counts.MaxConcurrent, s.open)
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

func (s *sshServer) handle(c net.Conn, cfg *ssh.ServerConfig) {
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

var uploadPackCmd = regexp.MustCompile(`^git[ -]upload-pack '?/?([A-Za-z0-9._/-]+?)'?$`)

// session serves one channel: env, then exec or shell.
func (s *sshServer) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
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
		case "shell":
			_ = req.Reply(true, nil)
			s.mu.Lock()
			s.counts.Shells++
			s.mu.Unlock()
			_, _ = fmt.Fprintf(ch, "Hi %s! You've successfully authenticated, but fleetbench does not provide shell access.\n", userName)
			exit(ch, 1)
			return
		case "exec":
			var cmd struct{ Command string }
			_ = ssh.Unmarshal(req.Payload, &cmd)
			_ = req.Reply(true, nil)
			exit(ch, s.uploadPack(ch, cmd.Command, env))
			return
		default:
			_ = req.Reply(false, nil)
		}
	}
}

// uploadPack runs git-upload-pack for the repository command names.
func (s *sshServer) uploadPack(ch ssh.Channel, command string, env []string) uint32 {
	m := uploadPackCmd.FindStringSubmatch(command)
	if m == nil || strings.Contains(m[1], "..") {
		_, _ = fmt.Fprintf(ch.Stderr(), "fleetbench: unsupported command\n")
		return 128
	}
	s.mu.Lock()
	s.counts.UploadPacks++
	s.mu.Unlock()
	cmd := exec.Command(s.fx.gitBin, "upload-pack", filepath.Join(s.root, filepath.FromSlash(m[1])))
	cmd.Env = s.fx.fixtureEnv(env...)
	cmd.Stdout, cmd.Stderr = ch, ch.Stderr()
	// The copy of the client's input must not hold up the exit status:
	// some clients close their side only after they get it.
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return 128
	}
	if err := cmd.Start(); err != nil {
		return 128
	}
	scan := &wantScanner{}
	go func() {
		_, _ = io.Copy(io.MultiWriter(scan, stdin), ch)
		_ = stdin.Close()
	}()
	defer func() {
		if scan.wants() {
			s.mu.Lock()
			s.counts.Packs++
			s.mu.Unlock()
		}
	}()
	if err := cmd.Wait(); err != nil {
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			return uint32(ee.ExitCode())
		}
		return 128
	}
	return 0
}

func exit(ch ssh.Channel, code uint32) {
	_, _ = ch.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, code))
}

// wantScanner looks for an object request in the first bytes a client
// sends: "command=fetch" in protocol v2, "want " before it.
type wantScanner struct {
	mu   sync.Mutex
	head []byte
}

func (w *wantScanner) Write(p []byte) (int, error) {
	w.mu.Lock()
	if room := 64*1024 - len(w.head); room > 0 {
		w.head = append(w.head, p[:min(room, len(p))]...)
	}
	w.mu.Unlock()
	return len(p), nil
}

func (w *wantScanner) wants() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return bytes.Contains(w.head, []byte("command=fetch")) || bytes.Contains(w.head, []byte("want "))
}
