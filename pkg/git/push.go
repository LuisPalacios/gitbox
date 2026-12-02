package git

import (
	"context"
	"errors"
	"strings"
)

// Publishing (#550): a plain push of the current branch to its upstream,
// only when a fetch made right before shows it ahead and not behind. Gitbox
// never forces a push, never skips the pre-push hook and never prompts.

// PushBlock names why a push cannot run now (publish.blocked.<reason>).
type PushBlock string

const (
	PushDetached            PushBlock = "detached"
	PushInProgress          PushBlock = "inProgress"
	PushNothing             PushBlock = "nothingToPublish"
	PushNeedsUpstream       PushBlock = "needsUpstream"
	PushUnsupportedUpstream PushBlock = "unsupportedUpstream"
	PushSigning             PushBlock = "signing"
)

// PushState is the branch a push would publish and where to.
type PushState struct {
	Branch   string
	Upstream string // as status names it, such as origin/main
	Remote   string // the remote of the upstream; "origin" without one
	Merge    string // the upstream branch on the remote, refs/heads/…
	Ahead    int
	Behind   int
	// InProgress reports a merge, rebase, cherry-pick or bisect.
	InProgress bool
	// SignedPush reports push.gpgSign: a signed push may need input.
	SignedPush bool
}

var errDiverged = errors.New("branch and upstream have diverged")

// ReadPushState reads the current branch, its upstream and how far apart
// they are, as the last fetch left the remote-tracking branch.
func ReadPushState(ctx context.Context, repoPath string) (PushState, error) {
	status, err := PullStatusContext(ctx, repoPath)
	if err != nil {
		return PushState{}, err
	}
	if status.Branch == "" {
		return PushState{}, newGitErrorContext(ctx, "status", errMalformedStatus, nil)
	}
	st := PushState{Branch: status.Branch, Upstream: status.Upstream, Ahead: status.Ahead, Behind: status.Behind, Remote: "origin"}
	if st.InProgress, err = inProgressAt(ctx, repoPath); err != nil {
		return PushState{}, err
	}
	if st.Branch == "(detached)" {
		return st, nil
	}
	if st.Upstream != "" {
		if st.Remote, err = configValue(ctx, repoPath, "", "branch."+st.Branch+".remote"); err != nil {
			return PushState{}, err
		}
		if st.Merge, err = configValue(ctx, repoPath, "", "branch."+st.Branch+".merge"); err != nil {
			return PushState{}, err
		}
	}
	signed, err := configValue(ctx, repoPath, "", "push.gpgSign")
	if err != nil {
		return PushState{}, err
	}
	switch strings.ToLower(signed) {
	case "", "false", "no", "off", "0":
	default:
		st.SignedPush = true
	}
	return st, nil
}

// Decide is the refusal of a push from st, or nil with an empty block when
// it may run. setUpstream is the user's confirmation to publish a branch
// without an upstream. A branch both ahead and behind fails with
// CodeDiverged: publishing it would need a merge or a rebase first.
func (st PushState) Decide(setUpstream bool) (PushBlock, error) {
	switch {
	case st.Branch == "(detached)":
		return PushDetached, nil
	case st.InProgress:
		return PushInProgress, nil
	case st.SignedPush:
		return PushSigning, nil
	case st.Upstream == "":
		if !setUpstream {
			return PushNeedsUpstream, nil
		}
		return "", nil
	case st.Remote == "" || st.Remote == "." || strings.HasPrefix(st.Remote, "-") || !strings.HasPrefix(st.Merge, "refs/heads/"):
		return PushUnsupportedUpstream, nil
	case st.Ahead > 0 && st.Behind > 0:
		return "", codedError("push", CodeDiverged, errDiverged)
	case st.Ahead == 0:
		return PushNothing, nil
	}
	return "", nil
}

// PushContext publishes st's branch: to its upstream, or, with setUpstream
// on a branch without one, to a branch of the same name on origin, which
// becomes its upstream. The refspec never forces; the pre-push hook runs;
// credentials come from the clone's own helpers, without a prompt.
func PushContext(ctx context.Context, repoPath string, st PushState, setUpstream bool) error {
	if block, err := st.Decide(setUpstream); err != nil || block != "" {
		if err != nil {
			return err
		}
		return codedError("push", CodeUnknown, errors.New("push refused: "+string(block)))
	}
	args := []string{"push", "--porcelain", st.Remote, "refs/heads/" + st.Branch + ":" + st.Merge}
	if st.Upstream == "" {
		args = []string{"push", "--porcelain", "--set-upstream", "origin", "refs/heads/" + st.Branch + ":refs/heads/" + st.Branch}
	}
	res, err := Default.Run(ctx, Request{Dir: repoPath, Args: args, extraEnv: sshReuseEnv(ctx, repoPath)})
	if err != nil {
		fail := failure(ctx, "push", err, res, res.combined())
		if code := pushRejection(strings.ToLower(fail.stderr)); code != "" && fail.Code != CodeCancelled && fail.Code != CodeTimeout {
			fail.Code, fail.Hint = code, "error.git."+string(code)
		}
		return fail
	}
	return nil
}

// pushRejection classifies a refused push from git's lower-cased output
// (the server's "remote:" lines and the porcelain status). A 403 means no
// write permission here: the fetch right before authenticated with the
// same credential. The fragments only pick the code.
func pushRejection(text string) GitCode {
	for _, p := range []struct {
		code      GitCode
		fragments []string
	}{
		{CodeProtectedBranch, []string{"protected branch", "gh006", "not allowed to push code to protected branches",
			"can only be modified through pull requests", "branch is protected"}},
		{CodeWriteDenied, []string{"write access to repository not granted", "you are not allowed to push code to this project",
			"user permission denied for writing", "you need write access", "marked as read only", "without `workflow` scope",
			"error: 403", "returned error: 403", "http 403"}},
		{CodePushRejected, []string{"non-fast-forward", "(fetch first)", "stale info", "updates were rejected"}},
	} {
		for _, fragment := range p.fragments {
			if strings.Contains(text, fragment) {
				return p.code
			}
		}
	}
	if strings.Contains(text, "permission to ") && strings.Contains(text, " denied to ") {
		return CodeWriteDenied
	}
	return ""
}
