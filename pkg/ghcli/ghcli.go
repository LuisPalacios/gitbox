// Package ghcli reads which account the GitHub CLI (gh) is active as for a
// host, so a launch from a clone can warn when gh would act as another
// account than the clone's (#520).
//
// It runs exactly one gh command, `gh config get --host <host> user`,
// which reads gh's own hosts file: no network call, no token, no state
// change. It never runs a `gh auth` subcommand. Only a host name and an
// account name leave the package: the parser drops anything that is not
// shaped like a GitHub login, and no gh output, error text or exit status
// is ever returned.
package ghcli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/git"
)

// Timeout bounds the one gh call. gh reads a local file, so a slower answer
// means something is wrong and the check gives up silently.
const Timeout = 3 * time.Second

// loginRE is the shape of a GitHub login: letters, digits and hyphens, up
// to 39 characters, plus the underscore of Enterprise Managed Users.
var loginRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}$`)

// tokenPrefixes are the prefixes GitHub puts on its tokens. A value that
// starts with one is never taken as a login, even when it is short enough.
var tokenPrefixes = []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"}

// hostRE is a host name, optionally with a port: what an account URL gives.
var hostRE = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,252})(?::[0-9]{1,5})?$`)

// ParseActiveUser returns the login in the output of `gh config get --host
// <host> user`: exactly one line holding a login. Any other output — empty,
// several lines, a token, escape sequences — yields ok == false, so nothing
// but a login-shaped name ever leaves the parser.
func ParseActiveUser(out []byte) (string, bool) {
	s := strings.TrimRight(string(out), "\r\n")
	if s == "" || strings.ContainsAny(s, "\r\n") {
		return "", false
	}
	s = strings.TrimSpace(s)
	if !loginRE.MatchString(s) {
		return "", false
	}
	lower := strings.ToLower(s)
	for _, p := range tokenPrefixes {
		if strings.HasPrefix(lower, p) {
			return "", false
		}
	}
	return s, true
}

// ValidHost reports whether host can be passed to gh as --host: a host name
// with an optional port, never starting with a hyphen.
func ValidHost(host string) bool {
	return hostRE.MatchString(host) && !strings.Contains(host, "..")
}

// Args is the one gh command line the check runs, without the program.
func Args(host string) []string {
	return []string{"config", "get", "--host", host, "user"}
}

// ActiveAccount runs gh at ghPath and returns its active login for host.
// ok is false when gh fails, has no login for host, times out, or prints
// anything but a login; the reason is never reported.
func ActiveAccount(ctx context.Context, ghPath, host string) (string, bool) {
	if ghPath == "" || !ValidHost(host) {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ghPath, Args(host)...)
	git.HideWindow(cmd)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_NO_EXTENSION_UPDATE_NOTIFIER=1", "NO_COLOR=1")
	cmd.Stdin = nil
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return "", false
	}
	return ParseActiveUser(stdout.Bytes())
}

// Check is the outcome of comparing gh's active account for Host with the
// account's Username. It holds names only.
type Check struct {
	Host     string `json:"host,omitempty"`
	Active   string `json:"active,omitempty"`
	Username string `json:"username,omitempty"`
	// Mismatch is true only when gh has a login for Host and it is not
	// Username, compared case-insensitively.
	Mismatch bool `json:"mismatch"`
}

// Compare builds the Check for gh's active login on host against username.
// An unknown active login is never a mismatch.
func Compare(host, active, username string) Check {
	if active == "" || username == "" {
		return Check{}
	}
	if strings.EqualFold(active, username) {
		return Check{Host: host, Active: active, Username: username}
	}
	return Check{Host: host, Active: active, Username: username, Mismatch: true}
}
