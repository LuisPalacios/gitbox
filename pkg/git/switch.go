package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Switching branches from the History graph (#549). The preflight decides
// whether a switch may run; Switch runs it again just before git switch, so
// a clone that changed between the menu and the click is refused, not
// half switched. Every command runs with localObjectsOnly: a switch never
// prompts and never fetches.

// SwitchReason is why a switch cannot run. The empty reason means it can.
type SwitchReason string

const (
	// SwitchCurrent: the clone is already on the branch.
	SwitchCurrent SwitchReason = "current"
	// SwitchDirty, SwitchConflict and SwitchInProgress are the working
	// tree reasons of a pull, with the same values.
	SwitchDirty      = SwitchReason(PullDirty)
	SwitchConflict   = SwitchReason(PullConflict)
	SwitchInProgress = SwitchReason(PullInProgress)
	// SwitchWorktree: another worktree of the clone has the branch.
	SwitchWorktree SwitchReason = "worktree"
	// SwitchLocalExists: a local branch with the remote branch's name
	// follows something else.
	SwitchLocalExists SwitchReason = "localExists"
	// SwitchMissing: no such branch, or a name Gitbox does not pass to Git.
	SwitchMissing SwitchReason = "missing"
	// SwitchPartialClone: the clone downloads files on demand, so a switch
	// could need the network.
	SwitchPartialClone SwitchReason = "partialClone"
	// SwitchLFS: the clone keeps large files on the server, which a switch
	// could download.
	SwitchLFS SwitchReason = "lfs"
)

// SwitchPlan is what the preflight found.
type SwitchPlan struct {
	Reason SwitchReason
	// Changes counts the changed and untracked files, with SwitchDirty.
	Changes int
	// Worktree is the folder that has the branch, with SwitchWorktree;
	// empty when Git does not say.
	Worktree string
	// Local is the local branch the switch lands on.
	Local string
	// Create: the switch makes Local, tracking the remote branch Track
	// (a full refname).
	Create bool
	Track  string
}

// SwitchBlockedError is the refusal of Switch: a preflight reason, or the
// same reason read from Git's refusal.
type SwitchBlockedError struct {
	Plan SwitchPlan
}

func (e *SwitchBlockedError) Error() string {
	return "git switch: refused (" + string(e.Plan.Reason) + ")"
}

// SwitchOutcome is what a switch did.
type SwitchOutcome struct {
	// Branch is the branch the clone is on now.
	Branch string
	// Previous is the branch before the switch; empty when HEAD was
	// detached, with PreviousDetached set.
	Previous         string
	PreviousDetached bool
	// Created: the switch made Branch, tracking a remote branch.
	Created bool
	// Files counts the files that differ between the two versions.
	Files int
}

// switchRef is one branch as for-each-ref lists it.
type switchRef struct {
	head     bool
	upstream string
	worktree string
}

// SwitchPreflight decides whether the clone at repoPath can switch to
// branch: a local branch, or with remote a remote branch such as
// "origin/topic".
func SwitchPreflight(ctx context.Context, repoPath, branch string, remote bool) (SwitchPlan, error) {
	if !switchableName(branch) {
		return SwitchPlan{Reason: SwitchMissing}, nil
	}
	refs, err := readSwitchRefs(ctx, repoPath)
	if err != nil {
		return SwitchPlan{}, err
	}
	plan := SwitchPlan{Local: branch}
	if remote {
		if _, ok := refs["refs/remotes/"+branch]; !ok {
			return SwitchPlan{Reason: SwitchMissing}, nil
		}
		local, err := remoteBranchLocalName(ctx, repoPath, branch)
		if err != nil {
			return SwitchPlan{}, err
		}
		if local == "" {
			return SwitchPlan{Reason: SwitchMissing}, nil
		}
		plan.Local = local
		if existing, ok := refs["refs/heads/"+local]; !ok {
			plan.Create, plan.Track = true, "refs/remotes/"+branch
		} else if existing.upstream != "refs/remotes/"+branch {
			plan.Reason = SwitchLocalExists
			return plan, nil
		}
	} else if _, ok := refs["refs/heads/"+branch]; !ok {
		return SwitchPlan{Reason: SwitchMissing}, nil
	}

	if local, ok := refs["refs/heads/"+plan.Local]; ok {
		if local.head {
			plan.Reason = SwitchCurrent
			return plan, nil
		}
		// HEAD here is not the branch, so a worktree that has it is
		// another one.
		if local.worktree != "" {
			plan.Reason, plan.Worktree = SwitchWorktree, filepath.Clean(filepath.FromSlash(local.worktree))
			return plan, nil
		}
	}
	if folder, reserved, err := reservedElsewhere(ctx, repoPath, plan.Local); err != nil {
		return SwitchPlan{}, err
	} else if reserved {
		plan.Reason, plan.Worktree = SwitchWorktree, folder
		return plan, nil
	}

	if partial, err := isPartialClone(ctx, repoPath); err != nil {
		return SwitchPlan{}, err
	} else if partial {
		plan.Reason = SwitchPartialClone
		return plan, nil
	}
	common, err := cloneCommonDir(repoPath)
	if err != nil {
		return SwitchPlan{}, newGitErrorContext(ctx, "rev-parse", err, nil)
	}
	if info, err := os.Stat(filepath.Join(common, "lfs")); err == nil && info.IsDir() {
		plan.Reason = SwitchLFS
		return plan, nil
	}

	st, err := PullStatusContext(ctx, repoPath)
	if err != nil {
		return SwitchPlan{}, err
	}
	work, err := StatusPullWorkReason(ctx, repoPath, st)
	if err != nil {
		return SwitchPlan{}, newGitErrorContext(ctx, "status", err, nil)
	}
	plan.Reason = SwitchReason(work)
	if plan.Reason == SwitchDirty {
		plan.Changes = st.Changed + st.Untracked
	}
	return plan, nil
}

// Switch switches the clone at repoPath to branch, after the preflight
// allows it. A refusal is a *SwitchBlockedError. A clone already on the
// branch is left as it is and reported as switched, so a retried request
// changes nothing.
func Switch(ctx context.Context, repoPath, branch string, remote bool) (SwitchOutcome, error) {
	plan, err := SwitchPreflight(ctx, repoPath, branch, remote)
	if err != nil {
		return SwitchOutcome{}, err
	}
	if plan.Reason == SwitchCurrent {
		return SwitchOutcome{Branch: plan.Local, Previous: plan.Local}, nil
	}
	if plan.Reason != "" {
		return SwitchOutcome{}, &SwitchBlockedError{Plan: plan}
	}
	before, previous, err := headState(ctx, repoPath)
	if err != nil {
		return SwitchOutcome{}, err
	}
	target := []string{plan.Local}
	if plan.Create {
		target = []string{"--track", "-c", plan.Local, plan.Track}
	}
	if err := runSwitch(ctx, repoPath, target); err != nil {
		return SwitchOutcome{}, err
	}
	out := SwitchOutcome{Branch: plan.Local, Previous: previous, PreviousDetached: previous == "", Created: plan.Create}
	after, _, err := headState(ctx, repoPath)
	if err == nil && before != "" && after != "" && before != after {
		out.Files, _ = changedFiles(ctx, repoPath, before, after)
	}
	return out, nil
}

// runSwitch runs git switch. It never guesses a branch from a remote one,
// never touches submodules, and reads Git's refusal into the reason a
// preflight would have given.
func runSwitch(ctx context.Context, repoPath string, target []string) error {
	args := append([]string{"switch", "--no-guess", "--no-recurse-submodules", "--quiet"}, target...)
	res, err := Default.Run(ctx, Request{Dir: repoPath, Args: args, Env: localObjectsOnly})
	if err == nil {
		return nil
	}
	if reason := switchRefusal(string(res.Stderr)); reason != "" && ctx.Err() == nil {
		return &SwitchBlockedError{Plan: SwitchPlan{Reason: reason}}
	}
	return failure(ctx, "switch", err, res, res.combined())
}

// switchRefusal reads the reason of Git's refusal to switch. Only the
// reason leaves this package, never the text.
func switchRefusal(stderr string) SwitchReason {
	lower := strings.ToLower(stderr)
	switch {
	case strings.Contains(lower, "already used by worktree"), strings.Contains(lower, "already checked out at"):
		return SwitchWorktree
	case strings.Contains(lower, "would be overwritten"), strings.Contains(lower, "please commit your changes or stash them"):
		return SwitchDirty
	case strings.Contains(lower, "you need to resolve your current index first"):
		return SwitchConflict
	}
	return ""
}

// switchableName accepts the names Gitbox passes to git switch: a branch
// name can never be an option, a pattern or hold control characters.
func switchableName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.Contains(name, "..") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(" ~^:?*[\\", r) {
			return false
		}
	}
	return true
}

func readSwitchRefs(ctx context.Context, repoPath string) (map[string]switchRef, error) {
	out, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "for-each-ref",
		"--format=%(refname)%00%(HEAD)%00%(upstream)%00%(worktreepath)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	refs := map[string]switchRef{}
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x00")
		if len(f) != 4 {
			return nil, newGitErrorContext(ctx, "for-each-ref", errors.New("incomplete branch record"), nil)
		}
		refs[f[0]] = switchRef{head: f[1] == "*", upstream: f[2], worktree: f[3]}
	}
	return refs, nil
}

// remoteBranchLocalName strips the remote's name from a remote branch:
// "origin/feature/x" is "feature/x". The longest remote name that fits
// wins, so a remote named "team/a" is found before one named "team".
func remoteBranchLocalName(ctx context.Context, repoPath, branch string) (string, error) {
	out, err := localObjectOutput(ctx, repoPath, "remote")
	if err != nil {
		return "", err
	}
	best := ""
	for name := range strings.SplitSeq(out, "\n") {
		name = strings.TrimSpace(name)
		if name != "" && strings.HasPrefix(branch, name+"/") && len(name) > len(best) {
			best = name
		}
	}
	if best == "" {
		return "", nil
	}
	local := strings.TrimPrefix(branch, best+"/")
	if !switchableName(local) || local == "HEAD" {
		return "", nil
	}
	return local, nil
}

// reservedElsewhere reports a rebase or a bisect of another worktree that
// holds branch, and that worktree's folder when Git records it. An
// operation in this worktree is the in-progress reason instead.
func reservedElsewhere(ctx context.Context, repoPath, branch string) (string, bool, error) {
	admins, err := operationBranchAdmins(repoPath)
	if err != nil {
		return "", false, err
	}
	admin, ok := admins[branch]
	if !ok {
		return "", false, nil
	}
	own, err := localObjectOutput(ctx, repoPath, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", false, err
	}
	if sameFolder(strings.TrimSpace(own), admin) {
		return "", false, nil
	}
	return worktreeOfAdmin(admin), true, nil
}

// worktreeOfAdmin is the folder of the worktree whose administrative
// folder is admin, or "" when it cannot tell.
func worktreeOfAdmin(admin string) string {
	if filepath.Base(admin) == ".git" {
		return filepath.Dir(admin) // the main worktree
	}
	data, err := os.ReadFile(filepath.Join(admin, "gitdir"))
	if err != nil {
		return ""
	}
	pointer := strings.TrimSpace(string(data))
	if pointer == "" || !filepath.IsAbs(pointer) {
		return ""
	}
	return filepath.Dir(filepath.Clean(pointer))
}

func sameFolder(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return os.SameFile(ia, ib)
}

func isPartialClone(ctx context.Context, repoPath string) (bool, error) {
	out, err := localObjectOutput(ctx, repoPath, "config", "--get", "extensions.partialClone")
	if err != nil {
		if exitCode(err) == 1 {
			return false, nil
		}
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// cloneCommonDir is the folder every worktree of the clone shares. It
// reads files only.
func cloneCommonDir(repoPath string) (string, error) {
	dir, err := gitDir(repoPath)
	if err != nil {
		return "", err
	}
	return commonDir(dir)
}

// headState reads the commit HEAD names and its branch; the branch is
// empty on a detached HEAD.
func headState(ctx context.Context, repoPath string) (commit, branch string, err error) {
	out, err := localObjectOutput(ctx, repoPath, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil && exitCode(err) != 1 {
		return "", "", err
	}
	commit = strings.TrimSpace(out)
	name, err := localObjectOutput(ctx, repoPath, "symbolic-ref", "--quiet", "HEAD")
	if err != nil && exitCode(err) != 1 {
		return "", "", err
	}
	branch, _ = strings.CutPrefix(strings.TrimSpace(name), "refs/heads/")
	return commit, branch, nil
}

// changedFiles counts the files that differ between two versions.
func changedFiles(ctx context.Context, repoPath, from, to string) (int, error) {
	out, err := localObjectOutput(ctx, repoPath, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", from, to, "--")
	if err != nil {
		return 0, err
	}
	n := 0
	for name := range strings.SplitSeq(out, "\x00") {
		if name != "" {
			n++
		}
	}
	return n, nil
}
