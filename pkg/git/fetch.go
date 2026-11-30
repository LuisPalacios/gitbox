package git

import (
	"context"
	"regexp"
	"strconv"
)

// refusedFastRE matches curl's connect failure with its elapsed time, e.g.
// "Failed to connect to host port 443 after 5 ms".
var refusedFastRE = regexp.MustCompile(`(?i)failed to connect to \S+ port \d+ after (\d+) ms`)

// IsRefusedFast reports whether a git network error is a connect the OS
// refused within a second, rather than a timeout or a server-side error.
// On macOS, Local Network privacy refuses an app's first connections to
// LAN hosts for a moment right after launch, so one retry a few seconds
// later usually succeeds.
func IsRefusedFast(err error) bool {
	if err == nil {
		return false
	}
	m := refusedFastRE.FindStringSubmatch(diagnosticText(err))
	if m == nil {
		return false
	}
	ms, convErr := strconv.Atoi(m[1])
	return convErr == nil && ms < 1000
}

// FetchCapturedContext lets refresh shutdown cancel an in-flight network
// transfer. Over SSH it reuses a connection to the server when it can
// (sshreuse.go).
func FetchCapturedContext(ctx context.Context, repoPath, remote string) (string, error) {
	args := []string{"fetch", "--prune"}
	if remote != "--all" {
		args = append(args, "--")
	}
	res, err := Default.Run(ctx, Request{Dir: repoPath, Args: append(args, remote), extraEnv: sshReuseEnv(ctx, repoPath)})
	out := res.combined()
	if err != nil {
		return string(out), failure(ctx, "fetch", err, res, out)
	}
	return string(out), nil
}
