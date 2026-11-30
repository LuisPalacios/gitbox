package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// SSH connection reuse (#433). On macOS and Linux a fetch or pull over SSH
// runs git with GIT_SSH_COMMAND set to the plain "ssh" git would run anyway,
// plus OpenSSH connection multiplexing: the first command to a server opens
// a control master, later ones ride its authenticated connection, and the
// master exits after sshControlPersist seconds without a client.
//
// The environment variable outranks core.sshCommand, so it is set only when
// gitbox knows the clone sets neither that nor ssh.variant. What it knows
// comes from the clone's last tracked config snapshot (ReadConfigSnapshotContext,
// which heal reads right before every fetch and pull): git's own answer,
// includes and includeIf evaluated. A command whose clone has no fresh
// snapshot, such as the lightweight query of a clone the quick check does
// not heal (#435), reads the effective settings itself first, one git
// process, and records them the same way; when that read fails the command
// runs exactly as before. A pkg/git function
// that writes the clone's config drops its entry; a change made from a
// terminal can go unnoticed until the entry expires (sshMemoTTL).
//
// Nothing outside gitbox's own commands changes: no ssh or git config file
// is touched, and the control sockets live in a folder of gitbox's that the
// user's terminal never looks at. Windows keeps its plain ssh, whose
// bundled OpenSSH has no multiplexing.

const (
	// sshMemoTTL bounds how long a snapshot's verdict stands. A fetch can
	// wait in its server's queue after heal for a while; five minutes
	// covers that and still picks up a terminal edit soon.
	sshMemoTTL = 5 * time.Minute
	// sunPathMax is the longest socket path OpenSSH can bind on every
	// supported system: macOS has 104 bytes of sun_path, NUL included.
	sunPathMax = 103
	// sshMasterSuffix is what OpenSSH appends to the control path while
	// the master binds its socket (a dot and 16 random characters).
	sshMasterSuffix = 17
	// sshHashLen is the length of %C, a SHA-1 in hex.
	sshHashLen = 40
	// sshAliasPrefixLen is the length of the alias's prefix in a socket
	// name (sshAliasPrefix).
	sshAliasPrefixLen = 16
)

// sshControlPersist is how long, in seconds, an idle master stays, and
// sshServerAlive how often, in seconds, it checks its server. A master
// whose client was cancelled notices within one check, then waits out the
// persistence like any idle master. Tests shorten both.
var (
	sshControlPersist = "60"
	sshServerAlive    = "15"
)

// sshControlDir returns the folder for the control sockets, or false when
// none is usable. Tests replace it.
var sshControlDir = defaultSSHControlDir

// sshFacts is what one config snapshot says about SSH for its clone.
type sshFacts struct {
	at time.Time
	// blocked: the clone names its own ssh program or variant, has
	// submodules (they inherit the environment and could have their own),
	// or names an SSH host this reader cannot vouch for.
	blocked bool
	// alias is the one SSH host the clone's remotes reach once git has
	// applied its URL rewrites: the alias git hands ssh. It is empty when
	// they reach none, or more than one.
	alias string
}

// sshMemo holds the latest facts by clone. readConfigSnapshot and
// recordSSHFacts write it, the fetch, pull and query functions read it.
type sshMemo struct {
	mu    sync.Mutex
	facts map[string]sshFacts
}

var sshSettings = sshMemo{facts: map[string]sshFacts{}}

// sshMemoKey is the cleaned absolute form of a clone's path.
func sshMemoKey(repoPath string) string {
	if abs, err := filepath.Abs(repoPath); err == nil {
		return abs
	}
	return filepath.Clean(repoPath)
}

// record keeps the facts of a snapshot of repoPath's effective config.
func (m *sshMemo) record(repoPath string, values map[string][]string, now time.Time) {
	f := sshFactsFrom(repoPath, values)
	f.at = now
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, old := range m.facts {
		if now.Sub(old.at) > sshMemoTTL {
			delete(m.facts, k)
		}
	}
	m.facts[sshMemoKey(repoPath)] = f
}

// forget drops what the memo knows about repoPath.
func (m *sshMemo) forget(repoPath string) {
	m.mu.Lock()
	delete(m.facts, sshMemoKey(repoPath))
	m.mu.Unlock()
}

// reset drops everything, after a write to a config every clone reads.
func (m *sshMemo) reset() {
	m.mu.Lock()
	clear(m.facts)
	m.mu.Unlock()
}

// lookup returns the facts of repoPath while they are fresh.
func (m *sshMemo) lookup(repoPath string, now time.Time) (sshFacts, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.facts[sshMemoKey(repoPath)]
	if !ok || now.Sub(f.at) > sshMemoTTL || now.Before(f.at) {
		return sshFacts{}, false
	}
	return f, true
}

// sshFactsFrom reads the facts from a clone's effective config values, as
// configKey normalized their keys.
func sshFactsFrom(repoPath string, values map[string][]string) sshFacts {
	var f sshFacts
	rewrites := map[string][]string{} // insteadOf value -> its bases
	var urls []string
	for key, vals := range values {
		switch {
		case key == "core.sshcommand" || key == "ssh.variant" || strings.HasPrefix(key, "submodule."):
			f.blocked = true
		case strings.HasPrefix(key, "remote.") && strings.HasSuffix(key, ".url"):
			urls = append(urls, vals...)
		case strings.HasPrefix(key, "url.") && strings.HasSuffix(key, ".insteadof"):
			// url.<base>.insteadOf = <prefix>: git fetches <base><rest>.
			base := key[len("url.") : len(key)-len(".insteadof")]
			for _, v := range vals {
				rewrites[v] = append(rewrites[v], base)
			}
		}
	}
	aliases := map[string]bool{}
	for _, u := range urls {
		for _, effective := range rewriteURL(u, rewrites) {
			host, isSSH, ok := sshHost(effective)
			switch {
			case !ok:
				f.blocked = true
			case isSSH:
				aliases[host] = true
			}
		}
	}
	if len(aliases) == 1 {
		for host := range aliases {
			f.alias = host
		}
	}
	if _, err := os.Lstat(filepath.Join(repoPath, ".gitmodules")); !errors.Is(err, fs.ErrNotExist) {
		f.blocked = true
	}
	if dir, err := gitDir(repoPath); err != nil {
		f.blocked = true
	} else if _, err := os.Lstat(filepath.Join(dir, "modules")); !errors.Is(err, fs.ErrNotExist) {
		f.blocked = true
	}
	return f
}

// rewriteURL applies url.<base>.insteadOf to a remote URL as git does: the
// longest matching prefix wins. It returns every URL a tie could give, so a
// tie between bases never hides a second host.
func rewriteURL(raw string, rewrites map[string][]string) []string {
	best := -1
	var out []string
	for prefix, bases := range rewrites {
		if prefix == "" || !strings.HasPrefix(raw, prefix) || len(prefix) < best {
			continue
		}
		if len(prefix) > best {
			best, out = len(prefix), nil
		}
		for _, base := range bases {
			out = append(out, base+raw[len(prefix):])
		}
	}
	if best < 0 {
		return []string{raw}
	}
	return out
}

// sshAliasPrefix names an alias in a socket file name with a fixed length:
// the first 16 hex characters of its SHA-256.
func sshAliasPrefix(alias string) string {
	sum := sha256.Sum256([]byte(alias))
	return hex.EncodeToString(sum[:])[:sshAliasPrefixLen]
}

// sshHost returns the host git hands ssh for a remote URL, the way git
// tells an SSH URL from others: an ssh scheme, or the scp form with a
// colon before any slash. ok is false for an SSH URL whose host is not a
// plain host name or address.
func sshHost(raw string) (host string, isSSH, ok bool) {
	if remoteHelper(raw) {
		return "", false, true
	}
	if scheme, _, found := strings.Cut(raw, "://"); found {
		switch strings.ToLower(scheme) {
		case "ssh", "git+ssh", "ssh+git":
		default:
			return "", false, true
		}
		u, err := url.Parse(raw)
		if err != nil {
			return "", true, false
		}
		host = u.Hostname()
		return host, true, plainHost(host)
	}
	colon := strings.IndexByte(raw, ':')
	if colon < 0 {
		return "", false, true
	}
	if slash := strings.IndexByte(raw, '/'); slash >= 0 && slash < colon {
		return "", false, true // a local path
	}
	host = raw[:colon]
	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		host = host[at+1:]
	}
	return host, true, plainHost(host)
}

// remoteHelper reports git's transport::address form, which hands the URL
// to a remote helper: the transport is a URL scheme name.
func remoteHelper(raw string) bool {
	transport, _, found := strings.Cut(raw, "::")
	if !found || transport == "" {
		return false
	}
	for i, c := range transport {
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !letter && (i == 0 || (c < '0' || c > '9') && !strings.ContainsRune("+-.", c)) {
			return false
		}
	}
	return true
}

// plainHost accepts host names and addresses whose every character is
// safe in a socket file name.
func plainHost(host string) bool {
	if host == "" {
		return false
	}
	for _, c := range host {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune(".-_:", c) {
			return false
		}
	}
	return true
}

// sshReuseEnv is the environment a fetch, pull or lightweight query of
// repoPath adds, or nil to run as before. On a miss it reads the clone's
// settings first (recordSSHFacts); Windows never reuses, so it reads
// nothing there.
func sshReuseEnv(ctx context.Context, repoPath string) []string {
	if runtime.GOOS == "windows" {
		return nil
	}
	facts, found := sshSettings.lookup(repoPath, time.Now())
	if !found {
		if !recordSSHFacts(ctx, repoPath) {
			return nil
		}
		if facts, found = sshSettings.lookup(repoPath, time.Now()); !found {
			return nil
		}
	}
	dir, ok := "", false
	if runtime.GOOS != "windows" {
		dir, ok = sshControlDir()
	}
	return sshReuseDecision(runtime.GOOS, os.Getenv, facts, dir, ok)
}

// sshReuseDecision is the policy of sshReuseEnv with its inputs explicit.
func sshReuseDecision(goos string, getenv func(string) string, facts sshFacts, dir string, dirOK bool) []string {
	switch {
	case goos == "windows",
		getenv("GIT_SSH_COMMAND") != "", getenv("GIT_SSH") != "", getenv("GIT_SSH_VARIANT") != "",
		facts.blocked, facts.alias == "", !dirOK, !safeSocketDir(dir),
		len(dir)+1+sshAliasPrefixLen+1+sshHashLen+sshMasterSuffix > sunPathMax:
		return nil
	}
	return []string{"GIT_SSH_COMMAND=" + sshReuseCommand(dir, facts.alias)}
}

// sshReuseCommand is plain ssh with gitbox's own control master for the
// clone's one alias. %C hashes the resolved host, port, user and jump host;
// the alias prefix keeps two accounts whose aliases reach the same server
// on separate connections. Both have a fixed length, so the socket path
// fits sun_path whatever the alias. ServerAlive lets a master whose
// connection died (a laptop that slept) exit within 30 seconds instead of
// holding later fetches.
func sshReuseCommand(dir, alias string) string {
	return "ssh -o ControlMaster=auto -o ControlPersist=" + sshControlPersist +
		" -o ControlPath=" + dir + "/" + sshAliasPrefix(alias) + "-%C -o ServerAliveInterval=" + sshServerAlive + " -o ServerAliveCountMax=2"
}

// safeSocketDir accepts an absolute folder git can pass through its shell
// unquoted.
func safeSocketDir(dir string) bool {
	if !strings.HasPrefix(dir, "/") {
		return false
	}
	for _, c := range dir {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("/._-", c) {
			return false
		}
	}
	return true
}

// defaultSSHControlDir is $XDG_RUNTIME_DIR/gbx when the session has one,
// else /tmp/gbx-<uid>. The socket path holds the folder, the alias prefix,
// %C and the master's 17-byte suffix within sun_path, which leaves 28 bytes
// for the folder: macOS's per-user temporary folder alone is too long.
func defaultSSHControlDir() (string, bool) {
	var candidates []string
	if x := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(x) {
		candidates = append(candidates, filepath.Join(x, "gbx"))
	}
	candidates = append(candidates, fmt.Sprintf("/tmp/gbx-%d", os.Getuid()))
	for _, dir := range candidates {
		if privateDir(dir) {
			return dir, true
		}
	}
	return "", false
}

// privateDir creates dir when missing and accepts it only as a real folder
// of this user that nobody else can enter.
func privateDir(dir string) bool {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return false
	}
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && info.Mode().Perm()&0o077 == 0 && ownedByMe(info)
}
