package git

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
)

// GitCode classifies why a git command failed.
type GitCode string

const (
	CodeAuthFailed     GitCode = "auth_failed"
	CodeNotFastForward GitCode = "not_fast_forward"
	CodeNoUpstream     GitCode = "no_upstream"
	CodeOffline        GitCode = "offline"
	CodeTimeout        GitCode = "timeout"
	CodeCancelled      GitCode = "cancelled"
	CodeNotARepo       GitCode = "not_a_repo"
	CodeLockHeld       GitCode = "lock_held"
	CodeRepoNotFound   GitCode = "repo_not_found"
	CodeUnsafeConfig   GitCode = "unsafe_config"
	// CodeCheckoutFailed: git downloaded the history but could not write
	// the files, usually because the tree holds names this operating
	// system cannot create (#629).
	CodeCheckoutFailed GitCode = "checkout_failed"
	// CodeInvalidName: the checkout failed because the project holds
	// file or folder names Windows does not allow (#629).
	CodeInvalidName GitCode = "invalid_name"
	CodeUnknown     GitCode = "unknown"

	// The codes of a save (commit) and a publish (push), #550.
	CodeHookRejected    GitCode = "hook_rejected"
	CodeSigningFailed   GitCode = "signing_failed"
	CodeProtectedBranch GitCode = "protected_branch"
	CodePushRejected    GitCode = "push_rejected"
	CodeDiverged        GitCode = "diverged"
	CodeWriteDenied     GitCode = "write_denied"
)

// maxStderr bounds the raw output a GitError keeps for diagnostics.
const maxStderr = 4 << 10

// GitError is the error of every git command this package runs. Its text is
// built only from allowlisted parts (the subcommand, the code and the exit
// status), so it is safe to show, log and store: it never holds the command
// arguments, the output of git or a URL, any of which can carry a token.
type GitError struct {
	Op     string  // the git subcommand, such as "fetch"
	Code   GitCode // why it failed
	Hint   string  // catalog key of the explanation for Code
	Detail string  // allowlisted extra, such as "exit 128"; may be empty
	// Host is the server git could not reach, for the offline and timeout
	// codes when git names it. A bare host name, never a URL.
	Host string
	Err  error // the underlying error, kept for errors.Is and errors.As
	// ExitCode is git's exit status, or -1 when it did not exit by itself.
	// Callers that tell outcomes apart by status read it here, not from the
	// underlying error, so they work with any Runner.
	ExitCode int

	// stderr is what git printed, bounded to maxStderr. It never leaves the
	// package through Error: only the classifiers here read it.
	stderr string
}

func (e *GitError) Error() string {
	msg := "git " + e.Op + ": " + string(e.Code)
	if e.Detail != "" {
		msg += " (" + e.Detail + ")"
	}
	return msg
}

func (e *GitError) Unwrap() error { return e.Err }

// newGitErrorContext builds the error for a failed git command that ran
// under ctx: a cancelled or expired context decides the code. output is
// whatever git printed (stderr, or stdout and stderr combined).
func newGitErrorContext(ctx context.Context, op string, err error, output []byte) *GitError {
	if len(output) == 0 {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			output = exit.Stderr
		}
	}
	if len(output) > maxStderr {
		output = output[:maxStderr]
	}
	e := &GitError{Op: op, Err: err, ExitCode: -1, stderr: string(output)}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() >= 0 {
		e.ExitCode = exit.ExitCode()
		e.Detail = fmt.Sprintf("exit %d", exit.ExitCode())
	}
	e.Code = classify(ctx, err, strings.ToLower(e.stderr))
	if e.Code == CodeOffline || e.Code == CodeTimeout {
		e.Host = unreachableHost(e.stderr)
	}
	e.Hint = "error.git." + string(e.Code)
	return e
}

// codedError is the error of a refusal this package decides itself, before
// or after running git: it carries the code and no output at all.
func codedError(op string, code GitCode, cause error) *GitError {
	return &GitError{Op: op, Code: code, Hint: "error.git." + string(code), Err: cause, ExitCode: -1}
}

// failure builds the error for a git command that the runner ran: the text
// classifies it and the result supplies the exit status.
func failure(ctx context.Context, op string, err error, res Result, text []byte) *GitError {
	e := newGitErrorContext(ctx, op, err, text)
	e.ExitCode = res.ExitCode
	if e.Detail == "" && res.ExitCode > 0 {
		e.Detail = fmt.Sprintf("exit %d", res.ExitCode)
	}
	return e
}

// exitCode returns git's exit status for a failed command, or -1 when err is
// not the error of a git command.
func exitCode(err error) int {
	if e, ok := errors.AsType[*GitError](err); ok {
		return e.ExitCode
	}
	return -1
}

// codePatterns maps fragments of git's output to a code, in priority order.
// Matching runs on lower-cased output. The fragments only pick the code; they
// are never copied into the error.
var codePatterns = []struct {
	code      GitCode
	fragments []string
}{
	{CodeInvalidName, []string{"error: invalid path '"}},
	{CodeCheckoutFailed, []string{"clone succeeded, but checkout failed", "unable to checkout working tree"}},
	{CodeAuthFailed, []string{"authentication failed", "could not read username", "could not read password",
		"terminal prompts disabled", "permission denied (publickey", "invalid credentials",
		"http basic: access denied", "error: 401", "error: 403"}},
	{CodeNotFastForward, []string{"not possible to fast-forward", "non-fast-forward", "diverging branches"}},
	{CodeNoUpstream, []string{"no tracking information", "no upstream configured", "has no upstream branch"}},
	{CodeLockHeld, []string{"index.lock", ".lock': file exists"}},
	{CodeNotARepo, []string{"not a git repository", "gitfile does not point to a valid repository", "invalid gitfile format"}},
	{CodeTimeout, []string{"timed out", "timeout"}},
	{CodeOffline, []string{"could not resolve host", "failed to connect to", "connection refused",
		"network is unreachable", "no route to host", "connection reset"}},
}

func classify(ctx context.Context, err error, lowerOutput string) GitCode {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(ctx.Err(), context.Canceled):
		return CodeCancelled
	case errors.Is(err, context.DeadlineExceeded), errors.Is(ctx.Err(), context.DeadlineExceeded):
		return CodeTimeout
	}
	if upstreamGoneText(lowerOutput) {
		return CodeRepoNotFound
	}
	for _, p := range codePatterns {
		for _, fragment := range p.fragments {
			if strings.Contains(lowerOutput, fragment) {
				return p.code
			}
		}
	}
	return CodeUnknown
}

// upstreamGoneText reports whether lower-cased git output says the remote
// repository does not exist (or the caller may no longer see it):
//
//   - GitHub and generic: "remote: Repository not found."
//   - GitLab, Gitea, Forgejo: "fatal: repository '...' not found", or HTTP 404
//   - Bitbucket: "fatal: repository access denied" once deleted, plus 404
//   - Any provider over HTTPS with a hard 404: "The requested URL returned
//     error: 404"
func upstreamGoneText(msg string) bool {
	return strings.Contains(msg, "repository not found") ||
		strings.Contains(msg, "repository '") && strings.Contains(msg, "' not found") ||
		strings.Contains(msg, "error: 404") ||
		strings.Contains(msg, "http 404") ||
		strings.Contains(msg, "repository access denied")
}

// hostPatterns find the server in what git and ssh print when they cannot
// connect. The first group is the candidate host.
var hostPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)unable to access '[a-z+]+://(?:[^@/']*@)?([^/:']+)`),
	regexp.MustCompile(`(?i)failed to connect to ([^\s:]+)`),
	regexp.MustCompile(`(?i)could not resolve host(?:name)?:? ([^\s:']+)`),
	regexp.MustCompile(`(?i)connect to host ([^\s:]+)`),
}

// hostNameRE accepts only what a host name or an IP address can hold, so
// nothing else in git's output can pass as one.
var hostNameRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,252}[A-Za-z0-9])?$`)

// unreachableHost returns the host that git's output says it could not
// reach, or "" when the output does not name one.
func unreachableHost(output string) string {
	for _, re := range hostPatterns {
		if m := re.FindStringSubmatch(output); m != nil && hostNameRE.MatchString(m[1]) {
			return m[1]
		}
	}
	return ""
}

// opName returns the git subcommand in args, skipping global options such as
// "-c key=value" and "--no-optional-locks".
func opName(args []string) string {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-c" || a == "-C":
			i++ // skip its value
		case strings.HasPrefix(a, "-"):
		default:
			return a
		}
	}
	return "command"
}

// diagnosticText is the text the classifiers in this package match on: what
// git printed for a GitError, the message for any other error.
func diagnosticText(err error) string {
	if e, ok := errors.AsType[*GitError](err); ok {
		return e.stderr
	}
	return err.Error()
}

// RedactURL returns raw without its credentials: the password of an http(s)
// URL becomes "***". Anything that is not such a URL comes back unchanged.
func RedactURL(raw string) string {
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.User != nil {
		if _, hasPW := u.User.Password(); hasPW {
			u.User = url.UserPassword(u.User.Username(), "***")
		}
	}
	return u.String()
}
