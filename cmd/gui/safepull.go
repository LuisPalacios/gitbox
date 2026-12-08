package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/diag"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

const pullSettingsChanged git.PullSkipReason = "settingsChanged"

var errPullPlanChanged = errors.New("project changed since preview")

// PullEligibility describes whether the checkout can fast-forward using its
// current upstream status. Reason explains any local work that blocked it.
type PullEligibility struct {
	Eligible bool
	Reason   git.PullSkipReason
	Behind   int
}

func pullEligibility(st git.RepoStatus, reason git.PullSkipReason) PullEligibility {
	return PullEligibility{
		Eligible: reason == "" && st.Ahead == 0 && st.Behind > 0,
		Reason:   reason,
		Behind:   st.Behind,
	}
}

// checkPullEligibility reads the checkout again at execution time.
func (s *localSession) checkPullEligibility(ctx context.Context, path string) (PullEligibility, git.RepoStatus, error) {
	check := git.PullPreflightContext
	if s.refreshHooks != nil && s.refreshHooks.pullCheck != nil {
		check = s.refreshHooks.pullCheck
	}
	reason, st, err := check(ctx, path)
	eligibility := pullEligibility(st, reason)
	eligibility.Eligible = err == nil && eligibility.Eligible
	return eligibility, st, err
}

type pullAllStartDTO struct {
	Run    string `json:"run"`
	PlanID string `json:"planID,omitempty"`
	// Account names the one account the run covers; empty means Pull all.
	Account string    `json:"account,omitempty"`
	Pulls   []repoRef `json:"pulls"`
	Clones  []repoRef `json:"clones"`
}

type pullAllDoneDTO struct {
	Run                 string `json:"run"`
	Error               string `json:"error,omitempty"`
	PlanID              string `json:"planID,omitempty"`
	SkippedSincePreview int    `json:"skippedSincePreview,omitempty"`
	PlanExpired         bool   `json:"planExpired,omitempty"`
}

func (s *localSession) pullRepoLocal(source, repo string) {
	s.goTracked(func() { s.pullRepoRun(s.refreshContext(), source, repo) })
}

func (s *localSession) pullRepoRun(ctx context.Context, source, repo string) {
	cfg, revision := s.refreshSnapshot()
	s.runSafePull(ctx, cfg, revision, repoRef{source, repo}, "", pullTarget{})
}

func (s *localSession) runSafePull(ctx context.Context, cfg *config.Config, revision uint64, ref repoRef, run string, target pullTarget) pullDoneDTO {
	op := s.shell.newOperation().atRevision(revision)
	if _, ok := cfg.Sources[ref.Source].Repos[ref.Repo]; ok {
		emit(op, "pull:start", repoRunDTO{Source: ref.Source, Repo: ref.Repo, Run: run})
	}
	result := s.safePull(ctx, cfg, ref.Source, ref.Repo, run == "", target)
	result.Run = run
	op = s.currentRepoOperation(op, cfg, ref.Source, ref.Repo)
	emit(op, "pull:done", result)
	if result.Error == "" && result.Skipped.IsZero() && !result.Unchanged {
		path := status.RepoPath(cfg, ref.Source, ref.Repo, cfg.Sources[ref.Source].Repos[ref.Repo])
		s.publishCompletionStatus(ctx, op, cfg, ref.Source, ref.Repo, path)
	}
	return result
}

func describePullStatus(result *pullDoneDTO, st git.RepoStatus) {
	result.State = status.Classify(st).String()
	result.Modified = &st.Changed
	result.Untracked = &st.Untracked
	result.Ahead = &st.Ahead
	result.Behind = &st.Behind
}

// safePull rechecks the configuration and the working tree under the same
// clone gate that protects fetch and repair.
func (s *localSession) safePull(ctx context.Context, cfg *config.Config, source, repo string, requested bool, target pullTarget) pullDoneDTO {
	result := pullDoneDTO{Source: source, Repo: repo}
	addr, err := s.pullUnderGate(ctx, cfg, source, repo, requested, target, &result)
	if errors.Is(err, errServerUnreachable) {
		result.Error, result.Code, result.Host = unreachableDetails(addr)
		result.Skipped = skipReason{v: true}
	} else if errors.Is(err, errPullPlanChanged) {
		if result.Skipped.IsZero() && !result.Unchanged {
			result.Skipped = skipReason{v: pullSettingsChanged}
		}
	} else if err != nil {
		result.Error = userMsg(err)
		result.Code = toUserError(err).Code
		result.UnsafeConfig = unsafeConfigOf(err)
	}
	return result
}

func (s *localSession) pullUnderGate(ctx context.Context, cfg *config.Config, source, repo string, requested bool, target pullTarget, result *pullDoneDTO) (address string, err error) {
	started := time.Now()
	src, ok := cfg.Sources[source]
	if !ok {
		return "", fmt.Errorf("source %q not found", source)
	}
	r, ok := src.Repos[repo]
	if !ok {
		return "", fmt.Errorf("repo %q not found in source %q", repo, source)
	}
	path := status.RepoPath(cfg, source, repo, r)
	var queueDepth *int
	defer func() { s.shell.recordActivity(diag.Pull, started, time.Now(), queueDepth, path, err) }()
	account := cfg.Accounts[src.Account]
	eligible := func(ctx context.Context) (bool, error) {
		if target.branch != "" && (status.RepoRootOffline(cfg, source, r) || git.IsIncompleteClone(path) || git.CheckoutMissing(path) ||
			(!git.IsRepo(path) && !git.IsLinkedWorktree(path))) {
			return false, errPullPlanChanged
		}
		eligibility, st, err := s.checkPullEligibility(ctx, path)
		if err != nil {
			return false, err
		}
		result.BehindBefore = eligibility.Behind
		if !s.sameRefreshRepo(cfg, source, repo) ||
			(target.branch != "" && (target.branch != st.Branch || target.upstream != st.Upstream)) {
			result.Skipped = skipReason{v: pullSettingsChanged}
			return false, nil
		}
		// A direct pull can discover commits beyond a locally current
		// tracking ref. Fleet pulls use the locally known behind count.
		tryCurrent := requested && eligibility.Reason == "" && st.Ahead == 0 && st.Upstream != ""
		if eligibility.Eligible || tryCurrent {
			return true, nil
		}
		describePullStatus(result, st)
		if eligibility.Reason != "" {
			result.Skipped = skipReason{v: eligibility.Reason}
		} else {
			result.Unchanged = true
		}
		return false, nil
	}
	var precheck func() error
	if target.branch != "" {
		precheck = func() error {
			checkCtx, cancel := context.WithTimeout(ctx, pullTimeout)
			defer cancel()
			ready, err := eligible(checkCtx)
			if err == nil && !ready {
				return errPullPlanChanged
			}
			return err
		}
	}

	report, unlock, err := s.prepareClone(ctx, cfg, repoRef{source, repo}, path, nil, precheck)
	if errors.Is(err, errCloneSettingsChanged) {
		result.Skipped = skipReason{v: pullSettingsChanged}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer unlock()
	if report.Skipped == "" && !s.shell.isReadOnly() {
		result.RepairWarnings = append([]string{}, report.OtherWarnings()...)
	}
	if len(report.Trust) > 0 {
		return "", report.Trust[0].Err()
	}
	if len(report.Warnings) > 0 {
		return "", fmt.Errorf("repository maintenance: %s", strings.Join(report.Warnings, "; "))
	}

	pull := git.PullQuietContext
	if s.refreshHooks != nil && s.refreshHooks.pull != nil {
		pull = s.refreshHooks.pull
	}
	ctx, cancel := context.WithTimeout(ctx, pullTimeout)
	defer cancel()
	if ready, err := eligible(ctx); err != nil || !ready {
		return "", err
	}
	addr := serverAddr(account)
	return addr, s.onServerCtx(ctx, addr, func(ctx context.Context) error {
		release, depth, err := s.fetches.acquireFor(ctx, cfg, account)
		queueDepth = &depth
		if err != nil {
			return err
		}
		defer release()
		// Recheck local work after waiting for the server and transfer
		// slot so the final inspection is adjacent to Git.
		ready, err := eligible(ctx)
		if err != nil || !ready {
			return err
		}
		err = pull(ctx, path)
		// An editor can write after preflight. If Git refused the transfer,
		// report any new local work rather than interpreting its error text.
		if err != nil && ctx.Err() == nil {
			if eligibility, now, statusErr := s.checkPullEligibility(ctx, path); statusErr == nil && eligibility.Reason != "" {
				describePullStatus(result, now)
				result.Skipped = skipReason{v: eligibility.Reason}
				return nil
			}
		}
		return err
	})
}

func (s *localSession) pullAllLocal(run, planID, account string) {
	s.goTracked(func() { s.pullAllRun(s.refreshContext(), run, planID, account) })
}

// pullAllRun runs Pull all, or the pull of one account's clones when account
// is not empty. A plan made for another scope counts as expired.
func (s *localSession) pullAllRun(ctx context.Context, run, planID, account string) {
	cfg, revision := s.refreshSnapshot()
	op := s.shell.newOperation().atRevision(revision)
	if run == "" || identifier(run) != run {
		emit(op.currentRevision(), "pull:alldone", pullAllDoneDTO{Run: run, PlanID: planID, Error: "Invalid pull run identifier"})
		return
	}
	scope := pullAllStartDTO{Run: run, PlanID: planID, Account: account, Pulls: []repoRef{}, Clones: []repoRef{}}
	var targets map[repoRef]pullTarget
	if planID == "" {
		scope.Pulls, scope.Clones = livePullScope(cfg, account)
	} else {
		plan, ok := s.takePullPlan(planID)
		if !ok || plan.account != account {
			emit(op.currentRevision(), "pull:alldone", pullAllDoneDTO{Run: run, PlanID: planID, PlanExpired: true})
			return
		}
		cfg, targets = plan.cfg, plan.targets
		scope.Pulls = append(scope.Pulls, plan.pulls...)
		scope.Clones = append(scope.Clones, plan.clones...)
	}
	emit(op, "pull:allstart", scope)
	var skipped atomic.Int64
	dispatchByHost(ctx, cfg, scope.Pulls, func(ref repoRef) {
		result := s.runSafePull(ctx, cfg, revision, ref, run, targets[ref])
		if planID != "" && result.Error == "" && (!result.Skipped.IsZero() || result.Unchanged) {
			skipped.Add(1)
		}
	})
	dispatchByHost(ctx, cfg, scope.Clones, func(ref repoRef) {
		if s.cloneRepoForRun(ctx, ref.Source, ref.Repo, "", cfg, run, planID != "") {
			skipped.Add(1)
		}
	})
	done := pullAllDoneDTO{Run: run, PlanID: planID, SkippedSincePreview: int(skipped.Load())}
	if err := ctx.Err(); err != nil {
		done.Error = userMsg(err)
	}
	emit(op.currentRevision(), "pull:alldone", done)
}

// livePullScope lists the clones a run without a plan updates and the
// missing ones it downloads, limited to one account when account is not empty.
func livePullScope(cfg *config.Config, account string) (pulls, clones []repoRef) {
	pulls, clones = []repoRef{}, []repoRef{}
	for _, source := range cfg.OrderedSourceKeys() {
		src := cfg.Sources[source]
		if account != "" && src.Account != account {
			continue
		}
		for _, repo := range src.OrderedRepoKeys() {
			item := src.Repos[repo]
			if status.RepoRootOffline(cfg, source, item) {
				continue
			}
			ref := repoRef{Source: source, Repo: repo}
			path := status.RepoPath(cfg, source, repo, item)
			if git.IsRepo(path) || git.IsLinkedWorktree(path) {
				if !git.IsIncompleteClone(path) && !git.CheckoutMissing(path) {
					pulls = append(pulls, ref)
				}
			} else if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
				clones = append(clones, ref)
			}
		}
	}
	return pulls, clones
}
