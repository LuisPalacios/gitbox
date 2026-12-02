package main

import (
	"context"
	"errors"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/identity"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// Save version and Publish (#550): a commit of the selected files under
// the account's identity, and a plain push of the current branch, on the
// happy path only. Both refuse with a reason instead of improvising: the
// window explains the reason and hands anything else to the terminal.

const (
	// commitTimeout bounds one commit, hooks and signing included.
	commitTimeout = 3 * time.Minute
	// pushTimeout bounds one push, its pre-push hook included.
	pushTimeout = 120 * time.Second
)

// The refusals the session adds to those of pkg/git.
const (
	blockReadOnly = "readOnly"
	blockIdentity = "identity"
)

// errSaveCloneMissing answers for a clone that is not tracked, or no
// longer on disk.
var errSaveCloneMissing = errors.New("tracked clone not found")

// CommitCheckDTO is one line of the save panel's checks.
type CommitCheckDTO struct {
	Key string `json:"key"`
	OK  bool   `json:"ok"`
}

// CommitPlanDTO is what the save and publish panels show before acting.
// Blocked is the first reason a commit is refused, empty when it may run;
// PublishBlocked is the same for a push, as the last fetch left the
// upstream. A failed read keeps the lists empty and says why in Error and
// Problem. Its fields are spelled out: the binding generator skips
// embedded structs.
type CommitPlanDTO struct {
	Branch         string           `json:"branch"`
	Head           string           `json:"head"`
	Upstream       string           `json:"upstream,omitempty"`
	Ahead          int              `json:"ahead"`
	Behind         int              `json:"behind"`
	Name           string           `json:"name"`
	Email          string           `json:"email"`
	Verified       bool             `json:"verified"`
	Files          []git.CommitFile `json:"files"`
	Checks         []CommitCheckDTO `json:"checks"`
	Blocked        string           `json:"blocked,omitempty"`
	PublishBlocked string           `json:"publishBlocked,omitempty"`
	ReadOnly       bool             `json:"readOnly,omitempty"`
	Signed         bool             `json:"signed,omitempty"`
	Error          string           `json:"error,omitempty"`
	Problem        *ProblemDTO      `json:"problem,omitempty"`
}

// CommitResultDTO is a save: the commit made, or why none was.
type CommitResultDTO struct {
	Hash    string      `json:"hash,omitempty"`
	Blocked string      `json:"blocked,omitempty"`
	Error   string      `json:"error,omitempty"`
	Problem *ProblemDTO `json:"problem,omitempty"`
}

// PushResultDTO is a publish: whether it pushed, or why not, and how the
// branch stood against its upstream after the fetch that preceded it.
type PushResultDTO struct {
	Pushed   bool        `json:"pushed"`
	Blocked  string      `json:"blocked,omitempty"`
	Upstream string      `json:"upstream,omitempty"`
	Ahead    int         `json:"ahead"`
	Behind   int         `json:"behind"`
	Error    string      `json:"error,omitempty"`
	Problem  *ProblemDTO `json:"problem,omitempty"`
}

// GetCommitPlan reads what Save version and Publish would start from.
func (a *sessionAPI) GetCommitPlan(source, repo string) CommitPlanDTO {
	return a.be().GetCommitPlan(source, repo)
}

// CommitChanges saves the selected files as a new version (git commit).
func (a *sessionAPI) CommitChanges(source, repo, message string, paths []string, expectedHead string) (CommitResultDTO, error) {
	return a.be().CommitChanges(source, repo, message, paths, expectedHead)
}

// PushBranch publishes the current branch (git push).
func (a *sessionAPI) PushBranch(source, repo string, setUpstream bool) (PushResultDTO, error) {
	return a.be().PushBranch(source, repo, setUpstream)
}

// saveTarget is the tracked clone a save or a publish acts on.
type saveTarget struct {
	cfg      *config.Config
	revision uint64
	path     string
	identity git.Identity
}

func (s *localSession) saveTarget(source, repo string) (saveTarget, bool) {
	cfg, revision := s.refreshSnapshot()
	src, ok := cfg.Sources[source]
	r, found := src.Repos[repo]
	if !ok || !found {
		return saveTarget{}, false
	}
	path := status.RepoPath(cfg, source, repo, r)
	if status.RepoRootOffline(cfg, source, r) || (!git.IsRepo(path) && !git.IsLinkedWorktree(path)) {
		return saveTarget{}, false
	}
	name, email := identity.ResolveIdentity(r, cfg.Accounts[src.Account])
	return saveTarget{cfg: cfg, revision: revision, path: path, identity: git.Identity{Name: name, Email: email}}, true
}

// identityVerified reports whether the identity proof establishes the
// account's identity for the clone. Only an unsafe verdict (an override,
// or a proof that could not be read) refuses: a credential that is not
// checked recently does not change who the commit names, and the commit's
// environment forces the account's identity anyway.
func (s *localSession) identityVerified(source, repo string, id git.Identity) bool {
	return id.Name != "" && id.Email != "" && s.getIdentityProofLocal(source, repo).Verdict != "unsafe"
}

func (s *localSession) getCommitPlanLocal(source, repo string) CommitPlanDTO {
	plan := CommitPlanDTO{Files: []git.CommitFile{}, Checks: []CommitCheckDTO{}, ReadOnly: s.shell.isReadOnly()}
	target, ok := s.saveTarget(source, repo)
	if !ok {
		plan.Error, plan.Problem = userMsg(errSaveCloneMissing), problem(errSaveCloneMissing)
		return plan
	}
	ctx, cancel := context.WithTimeout(s.refreshContext(), statusTimeout)
	defer cancel()
	st, err := git.ReadCommitState(ctx, target.path)
	if err != nil {
		plan.Error, plan.Problem = userMsg(err), problem(err)
		return plan
	}
	plan.Branch, plan.Head, plan.Upstream, plan.Ahead, plan.Behind = st.Branch, st.Head, st.Upstream, st.Ahead, st.Behind
	plan.Name, plan.Email = target.identity.Name, target.identity.Email
	plan.Files = st.Files
	plan.Verified = s.identityVerified(source, repo, target.identity)
	signing, err := git.ProbeCommitSigning(ctx, target.path, target.identity)
	if err != nil {
		plan.Error, plan.Problem = userMsg(err), problem(err)
		return plan
	}
	plan.Signed = signing == git.SigningReady
	block := string(st.Block)
	checks := []struct {
		key string
		ok  bool
	}{
		{"branch", st.Block != git.CommitDetached},
		{"conflict", st.Block != git.CommitConflict},
		{"inProgress", st.Block != git.CommitInProgress},
		{"partialStaging", st.Block != git.CommitPartialStaging},
		{"identity", plan.Verified},
		{"signing", signing != git.SigningNeedsInput},
	}
	for _, c := range checks {
		plan.Checks = append(plan.Checks, CommitCheckDTO{Key: c.key, OK: c.ok})
	}
	switch {
	case plan.ReadOnly:
		block = blockReadOnly
	case block != "":
	case !plan.Verified:
		block = blockIdentity
	case signing == git.SigningNeedsInput:
		block = string(git.CommitSigning)
	}
	plan.Blocked = block

	push, err := git.ReadPushState(ctx, target.path)
	if err != nil {
		plan.Error, plan.Problem = userMsg(err), problem(err)
		return plan
	}
	switch publish, err := push.Decide(false); {
	case plan.ReadOnly:
		plan.PublishBlocked = blockReadOnly
	case err != nil:
		plan.PublishBlocked = string(git.CodeDiverged)
	case !plan.Verified:
		plan.PublishBlocked = blockIdentity
	default:
		plan.PublishBlocked = string(publish)
	}
	return plan
}

func (s *localSession) commitChangesLocal(source, repo, message string, paths []string, expectedHead string) (CommitResultDTO, error) {
	if s.shell.isReadOnly() {
		return CommitResultDTO{Blocked: blockReadOnly}, nil
	}
	target, ok := s.saveTarget(source, repo)
	if !ok {
		return CommitResultDTO{}, errSaveCloneMissing
	}
	ctx := s.refreshContext()
	var result CommitResultDTO
	report, unlock, err := s.prepareClone(ctx, target.cfg, repoRef{source, repo}, target.path, nil, nil)
	if err == nil {
		defer unlock()
		switch {
		case len(report.Trust) > 0:
			err = report.Trust[0].Err()
		case !s.identityVerified(source, repo, target.identity):
			result.Blocked = blockIdentity
		default:
			commitCtx, cancel := context.WithTimeout(ctx, commitTimeout)
			defer cancel()
			var res git.CommitResult
			res, err = git.CommitContext(commitCtx, target.path, git.CommitRequest{
				Message: message, Paths: paths, ExpectedHead: expectedHead, Identity: target.identity,
			})
			result.Hash, result.Blocked = res.Hash, string(res.Block)
		}
	}
	if err != nil {
		result.Error, result.Problem = userMsg(err), problem(err)
	}
	if result.Hash != "" {
		op := s.shell.newOperation().atRevision(target.revision)
		s.publishCompletionStatus(ctx, op, target.cfg, source, repo, target.path)
	}
	return result, nil
}

func (s *localSession) pushBranchLocal(source, repo string, setUpstream bool) (PushResultDTO, error) {
	if s.shell.isReadOnly() {
		return PushResultDTO{Blocked: blockReadOnly}, nil
	}
	target, ok := s.saveTarget(source, repo)
	if !ok {
		return PushResultDTO{}, errSaveCloneMissing
	}
	ctx := s.refreshContext()
	var result PushResultDTO
	err := s.pushUnderGate(ctx, source, repo, target, setUpstream, &result)
	if errors.Is(err, errServerUnreachable) {
		addr := serverAddr(target.cfg.Accounts[target.cfg.Sources[source].Account])
		result.Error, _, _ = unreachableDetails(addr)
		result.Problem = problem(err)
	} else if err != nil {
		result.Error, result.Problem = userMsg(err), problem(err)
	}
	if result.Pushed {
		op := s.shell.newOperation().atRevision(target.revision)
		s.publishCompletionStatus(ctx, op, target.cfg, source, repo, target.path)
	}
	return result, nil
}

// pushUnderGate fetches, decides and pushes under the clone gate that also
// protects fetch and pull, through the same network guard and transfer
// slot, so the decision rests on a fetch made immediately before.
func (s *localSession) pushUnderGate(ctx context.Context, source, repo string, target saveTarget, setUpstream bool, result *PushResultDTO) error {
	report, unlock, err := s.prepareClone(ctx, target.cfg, repoRef{source, repo}, target.path, nil, nil)
	if err != nil {
		return err
	}
	defer unlock()
	if len(report.Trust) > 0 {
		return report.Trust[0].Err()
	}
	if !s.identityVerified(source, repo, target.identity) {
		result.Blocked = blockIdentity
		return nil
	}
	account := target.cfg.Accounts[target.cfg.Sources[source].Account]
	return s.onServerCtx(ctx, serverAddr(account), func(ctx context.Context) error {
		release, _, err := s.fetches.acquireFor(ctx, target.cfg, account)
		if err != nil {
			return err
		}
		defer release()
		readCtx, cancel := context.WithTimeout(ctx, healReadTimeout)
		before, err := git.ReadPushState(readCtx, target.path)
		cancel()
		if err != nil {
			return err
		}
		fetch := func(ctx context.Context, path string) (string, error) {
			return git.FetchCapturedContext(ctx, path, before.Remote)
		}
		if s.refreshHooks != nil && s.refreshHooks.fetch != nil {
			fetch = s.refreshHooks.fetch
		}
		fetchCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
		_, err = fetch(fetchCtx, target.path)
		cancel()
		if err != nil {
			return err
		}
		readCtx, cancel = context.WithTimeout(ctx, healReadTimeout)
		st, err := git.ReadPushState(readCtx, target.path)
		cancel()
		if err != nil {
			return err
		}
		result.Upstream, result.Ahead, result.Behind = st.Upstream, st.Ahead, st.Behind
		block, err := st.Decide(setUpstream)
		if err != nil || block != "" {
			result.Blocked = string(block)
			return err
		}
		pushCtx, cancel := context.WithTimeout(ctx, pushTimeout)
		defer cancel()
		if err := git.PushContext(pushCtx, target.path, st, setUpstream); err != nil {
			return err
		}
		result.Pushed = true
		return nil
	})
}
