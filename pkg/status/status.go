// Package status checks the sync status of local Git clones.
package status

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

// State represents the sync state of a repository clone.
type State int

const (
	Clean        State = iota // Up to date, no changes
	Dirty                     // Has modified/untracked files
	Behind                    // Behind upstream (needs pull)
	Ahead                     // Ahead of upstream (needs push)
	Diverged                  // Both ahead and behind
	Conflict                  // Has merge conflicts
	NotCloned                 // Directory does not exist
	NoUpstream                // No upstream tracking branch
	Error                     // Could not determine status
	UpstreamGone              // Remote repo no longer exists (404 / deleted / lost access)
	RootOffline               // Its clone root is missing (unmounted drive, missing share)
)

// String returns a human-readable label for the state.
func (s State) String() string {
	switch s {
	case Clean:
		return "clean"
	case Dirty:
		return "dirty"
	case Behind:
		return "behind"
	case Ahead:
		return "ahead"
	case Diverged:
		return "diverged"
	case Conflict:
		return "conflict"
	case NotCloned:
		return "not cloned"
	case NoUpstream:
		return "no upstream"
	case Error:
		return "error"
	case UpstreamGone:
		return "upstream gone"
	case RootOffline:
		return "root offline"
	default:
		return "unknown"
	}
}

// Symbol returns a status indicator character.
func (s State) Symbol() string {
	switch s {
	case Clean:
		return "✓"
	case Dirty:
		return "✗"
	case Behind:
		return "↓"
	case Ahead:
		return "↑"
	case Diverged:
		return "⚠"
	case Conflict:
		return "⚡"
	case NotCloned:
		return "○"
	case NoUpstream:
		return "~"
	case Error:
		return "!"
	case UpstreamGone:
		return "⊗"
	case RootOffline:
		return "◌"
	default:
		return "?"
	}
}

// RepoStatus holds the full status of a single repository.
type RepoStatus struct {
	Account      string       `json:"account"`
	Source       string       `json:"source"`
	Repo         string       `json:"repo"`
	Path         string       `json:"path"`
	State        State        `json:"state"`
	Ahead        int          `json:"ahead,omitempty"`
	Behind       int          `json:"behind,omitempty"`
	Modified     int          `json:"modified,omitempty"`
	Untracked    int          `json:"untracked,omitempty"`
	Conflicts    int          `json:"conflicts,omitempty"`
	ErrorMsg     string       `json:"error,omitempty"`
	Failure      error        `json:"-"`
	Branch       string       `json:"branch,omitempty"`      // Current branch name (or "(detached)")
	Head         string       `json:"head,omitempty"`        // Short commit id of a detached HEAD
	NoUpstream   bool         `json:"no_upstream,omitempty"` // The branch follows no branch on the server
	IsDefault    bool         `json:"is_default,omitempty"`  // True when current branch is the repo's default branch
	DefaultKnown bool         `json:"-"`
	Pull         PullEvidence `json:"-"`
	// Worktrees are the clone's linked worktrees (#521), at most
	// MaxWorktrees; WorktreesOmitted counts the ones left out.
	Worktrees        []WorktreeStatus `json:"worktrees,omitempty"`
	WorktreesOmitted int              `json:"worktrees_omitted,omitempty"`
}

// WorktreeStatus is one linked worktree of a clone: its folder, its branch
// and whether it holds local changes.
type WorktreeStatus struct {
	Path     string `json:"path"`
	Branch   string `json:"branch,omitempty"`
	Detached bool   `json:"detached,omitempty"`
	// Missing: its folder is gone. Nothing else is read for it.
	Missing bool `json:"missing,omitempty"`
	Locked  bool `json:"locked,omitempty"`
	// ChangesKnown reports that Modified, Untracked and Conflicts were
	// read; it is false when the budget ran out or git status failed.
	ChangesKnown bool `json:"changes_known,omitempty"`
	Modified     int  `json:"modified,omitempty"`
	Untracked    int  `json:"untracked,omitempty"`
	Conflicts    int  `json:"conflicts,omitempty"`
}

const (
	// MaxWorktrees bounds the linked worktrees reported per clone.
	MaxWorktrees = 32
	// worktreeBudget bounds the time the local-changes reads of one
	// clone's worktrees take together, so a clone with many worktrees
	// holds its status worker only a little longer than its own check.
	worktreeBudget = 3 * time.Second
)

// checkWorktrees lists the linked worktrees of the clone at repoPath and
// reads each present one's local changes, one after another, within
// worktreeBudget. A clone without a worktrees folder costs no git
// process. A failed listing reports none: the clone's own row says
// whether something is wrong with it.
func checkWorktrees(ctx context.Context, repoPath string) ([]WorktreeStatus, int) {
	list, err := git.LinkedWorktrees(ctx, repoPath)
	if err != nil || len(list) == 0 {
		return nil, 0
	}
	omitted := 0
	if len(list) > MaxWorktrees {
		omitted = len(list) - MaxWorktrees
		list = list[:MaxWorktrees]
	}
	ctx, cancel := context.WithTimeout(ctx, worktreeBudget)
	defer cancel()
	out := make([]WorktreeStatus, len(list))
	for i, w := range list {
		ws := WorktreeStatus{Path: w.Path, Branch: w.Branch, Detached: w.Detached, Locked: w.Locked}
		ws.Missing = w.Prunable || git.FolderMissing(w.Path)
		if !ws.Missing && ctx.Err() == nil {
			if st, err := git.StatusContext(ctx, w.Path); err == nil {
				ws.ChangesKnown = true
				ws.Modified, ws.Untracked, ws.Conflicts = st.Changed, st.Untracked, st.Conflicts
			}
		}
		out[i] = ws
	}
	return out, omitted
}

// PullEvidence captures the checkout and destination facts used by Pull all.
type PullEvidence struct {
	Upstream        string
	Blocked         git.PullSkipReason
	Unknown         bool
	CloneMissing    bool
	CloneObstructed bool
}

// CheckContext determines the sync status of a single repo. Cancellation
// reports the Error state. Callers that cancelled the check drop that result.
func CheckContext(ctx context.Context, repoPath string) RepoStatus {
	return checkContext(ctx, repoPath, false)
}

func checkContext(ctx context.Context, repoPath string, forPull bool) RepoStatus {
	rs := RepoStatus{Path: repoPath}

	regular := git.IsRepo(repoPath)
	if !regular && !git.IsLinkedWorktree(repoPath) {
		rs.State = NotCloned
		if forPull {
			_, err := os.Lstat(repoPath)
			rs.Pull.CloneMissing = errors.Is(err, os.ErrNotExist)
			rs.Pull.CloneObstructed = !rs.Pull.CloneMissing
		}
		return rs
	}

	// Git downloaded the history and never wrote the files (#629): its
	// status would list every file as deleted. Say what happened instead.
	if regular && git.CheckoutMissing(repoPath) {
		failure := git.CheckoutMissingError(repoPath)
		rs.State = Error
		rs.Failure = failure
		rs.ErrorMsg = failure.Error()
		rs.Pull.Unknown = forPull // Pull all skips it: there are no files to update
		return rs
	}

	read := git.StatusContext
	if forPull {
		rs.Pull.CloneObstructed = git.IsIncompleteClone(repoPath)
		read = git.PullStatusContext
	}
	st, err := read(ctx, repoPath)
	if err != nil {
		// A .git file can have a gitdir pointer whose target disappeared.
		if ge, ok := errors.AsType[*git.GitError](err); !regular && ok && ge.Code == git.CodeNotARepo {
			rs.State = NotCloned
			rs.Pull.CloneObstructed = forPull
			return rs
		}
		rs.State = Error
		rs.Failure = err
		rs.ErrorMsg = err.Error()
		return rs
	}

	if forPull {
		rs.Pull.Blocked, err = git.StatusPullWorkReason(ctx, repoPath, st)
		rs.Pull.Unknown = err != nil || st.Branch == ""
		rs.Pull.Upstream = st.Upstream
	}
	rs.Ahead = st.Ahead
	rs.Behind = st.Behind
	rs.Modified = st.Changed
	rs.Untracked = st.Untracked
	rs.Conflicts = st.Conflicts
	rs.Branch = st.Branch
	rs.NoUpstream = st.Upstream == ""
	if st.Branch == "(detached)" {
		rs.Head = ShortCommit(st.Head)
	}

	// Determine if current branch is the default. A clone with no default
	// to name (no origin/HEAD, no main or master) has none: its branch is
	// not the default. Only a cancelled lookup leaves the answer unknown.
	if st.Branch != "" && st.Branch != "(detached)" {
		def, err := git.DefaultBranchContext(ctx, repoPath)
		if err == nil || ctx.Err() == nil {
			rs.IsDefault = err == nil && st.Branch == def
			rs.DefaultKnown = true
		}
	}

	rs.State = Classify(st)
	if regular {
		rs.Worktrees, rs.WorktreesOmitted = checkWorktrees(ctx, repoPath)
	}
	return rs
}

// ShortCommit is the short commit id Git shows by default: its first seven
// characters, or "" when there is no commit id.
func ShortCommit(id string) string {
	if len(id) < 7 {
		return ""
	}
	return id[:7]
}

// Classify determines the presentation state of a successful Git status.
func Classify(st git.RepoStatus) State {
	switch {
	case st.Conflicts > 0:
		return Conflict
	case st.Changed > 0 || st.Untracked > 0:
		return Dirty
	case st.Ahead > 0 && st.Behind > 0:
		return Diverged
	case st.Behind > 0:
		return Behind
	case st.Ahead > 0:
		return Ahead
	case st.Upstream == "":
		return NoUpstream
	default:
		return Clean
	}
}

// checkWithin runs CheckContext with its own deadline when perRepo is
// positive.
func checkWithin(ctx context.Context, repoPath string, perRepo time.Duration) RepoStatus {
	if perRepo <= 0 {
		return checkContext(ctx, repoPath, true)
	}
	ctx, cancel := context.WithTimeout(ctx, perRepo)
	defer cancel()
	return checkContext(ctx, repoPath, true)
}

// checkAllConcurrency bounds the number of in-flight checks in CheckAllContext.
// Each Check shells out to git, so on Windows (where subprocess spawn is
// expensive) a cap of 8 keeps a useful amount of work in flight without
// overwhelming the OS. A tight serial loop also starves Wails' IPC layer
// on WebView2 and prevents the GUI from rendering intermediate status
// updates — see issue #57.
const checkAllConcurrency = 8

// CheckAllContext checks the status of all repos in the configuration.
// Up to checkAllConcurrency repos are checked in parallel; the returned
// slice is ordered as cfg.OrderedSourceKeys() × Source.OrderedRepoKeys().
//
// It stops when ctx is cancelled: a check waiting for its turn does not
// start, and the ones in flight are stopped. It then returns ctx's error,
// and the results are incomplete. perRepo, when positive, bounds the check
// of each repo.
func CheckAllContext(ctx context.Context, cfg *config.Config, perRepo time.Duration) ([]RepoStatus, error) {
	return CheckAllBatches(ctx, cfg, perRepo, nil)
}

// CheckAllBatches streams completed probes while preserving config order in
// the returned inventory. A slow clone never delays an already ready row.
func CheckAllBatches(ctx context.Context, cfg *config.Config, perRepo time.Duration, onBatch func([]RepoStatus)) ([]RepoStatus, error) {
	type job struct {
		index      int
		sourceName string
		sourceAcct string
		repoName   string
		path       string
		offline    bool
	}
	var jobs []job
	if ctx.Err() != nil {
		count := 0
		for _, source := range cfg.Sources {
			count += len(source.Repos)
		}
		return make([]RepoStatus, count), ctx.Err()
	}
	for _, sourceName := range cfg.OrderedSourceKeys() {
		source := cfg.Sources[sourceName]
		for _, repoName := range source.OrderedRepoKeys() {
			repo := source.Repos[repoName]
			jobs = append(jobs, job{
				index:      len(jobs),
				sourceName: sourceName,
				sourceAcct: source.Account,
				repoName:   repoName,
				path:       RepoPath(cfg, sourceName, repoName, repo),
				offline:    RepoRootOffline(cfg, sourceName, repo),
			})
		}
	}

	results := make([]RepoStatus, len(jobs))
	if len(jobs) == 0 || ctx.Err() != nil {
		return results, ctx.Err()
	}
	type result struct {
		index int
		repo  RepoStatus
	}
	work := make(chan job)
	finished := make(chan result, checkAllConcurrency)
	var wg sync.WaitGroup
	for range min(len(jobs), checkAllConcurrency) {
		wg.Go(func() {
			for j := range work {
				if ctx.Err() != nil {
					return
				}
				rs := RepoStatus{Path: j.path, State: RootOffline}
				if !j.offline {
					rs = checkWithin(ctx, j.path, perRepo)
				}
				rs.Source, rs.Repo, rs.Account = j.sourceName, j.repoName, j.sourceAcct
				select {
				case finished <- result{j.index, rs}:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	defer func() { close(work); wg.Wait() }()
	var pending []RepoStatus
	flush := func() {
		if len(pending) > 0 {
			onBatch(pending)
			pending = nil
		}
	}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	dispatched := 0
	for complete := 0; complete < len(jobs) && ctx.Err() == nil; {
		var send chan job
		var j job
		if dispatched < len(jobs) {
			send = work
			j = jobs[dispatched]
		}
		select {
		case <-ctx.Done():
		case send <- j:
			dispatched++
		case <-tick.C:
			flush()
		case r := <-finished:
			complete++
			results[r.index] = r.repo
			if onBatch != nil {
				pending = append(pending, r.repo)
				if len(pending) == 8 {
					flush()
				}
			}
		}
	}
	if ctx.Err() == nil {
		flush()
	}
	return results, ctx.Err()
}

// RootOnline reports whether a clone root folder exists.
func RootOnline(root string) bool {
	info, err := os.Stat(root)
	return err == nil && info.IsDir()
}

// RepoRootOffline reports whether a repo's clone root is missing (#149): its
// path then says nothing about whether it was cloned. A repo with an
// absolute clone_folder doesn't depend on its root.
func RepoRootOffline(cfg *config.Config, sourceKey string, repo config.Repo) bool {
	if repo.CloneFolder != "" && (filepath.IsAbs(config.ExpandTilde(repo.CloneFolder)) || strings.HasPrefix(repo.CloneFolder, "~")) {
		return false
	}
	root := cfg.RepoRoot(sourceKey, repo)
	return root != "" && !RootOnline(root)
}

// ResolveRepoPath resolves the configured clone layout and folder overrides.
func ResolveRepoPath(root, sourceFolder, repoName string, repo config.Repo) string {
	return config.ResolveRepoPath(root, sourceFolder, repoName, repo)
}

// RepoPath returns where a tracked clone lives on disk.
func RepoPath(cfg *config.Config, sourceKey, repoKey string, repo config.Repo) string {
	return config.RepoPath(cfg, sourceKey, repoKey, repo)
}
