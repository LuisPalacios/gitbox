package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// The actions of the History graph's menu (#549). Each action of the
// registry names the kinds of node it applies to, a preflight that says
// whether it can run and why not, and the bound method that runs it. The
// window builds its menu from GetGraphActions, so a new action joins the
// menu with a row here and its presentation in lib/graphActions.ts,
// without changes to the menu or the graph.

// The kinds of node the graph's menu opens on.
const (
	graphNodeCommit = "commit"
	graphNodeLocal  = "local"
	graphNodeRemote = "remote"
)

// Reasons of this layer, beside the ones pkg/git gives (git.SwitchReason).
const (
	// graphReasonReadOnly: the host changes nothing, so no mutating action
	// runs there.
	graphReasonReadOnly = "readOnly"
	// graphReasonNotBranch: switching needs a branch, not a single version.
	graphReasonNotBranch = "notBranch"
)

// switchTimeout bounds one branch switch: the preflight and git switch,
// which writes every file that differs between the two versions.
const switchTimeout = 2 * time.Minute

// graphNode is the node a menu opened on: a commit (hash) or a branch
// (name, as "topic" or "origin/topic").
type graphNode struct {
	kind, name, hash string
}

// graphActionState is what an action's preflight found.
type graphActionState struct {
	reason   string // empty when the action can run
	count    int
	worktree string
	target   string
	creates  bool
}

type graphAction struct {
	id    string
	kinds []string
	// method is the bound method that runs the action; methodClass says
	// whether it changes the clone.
	method    string
	preflight func(ctx context.Context, path string, node graphNode) (graphActionState, error)
}

// graphActions is the registry, in the menu's order.
var graphActions = []graphAction{
	{id: "switch", kinds: []string{graphNodeCommit, graphNodeLocal, graphNodeRemote}, method: "SwitchBranch", preflight: switchPreflight},
}

// GraphActionDTO is one entry of a node's menu. Available is false with a
// Reason code; Count, Worktree and Target fill in the reason's sentence.
type GraphActionDTO struct {
	ID        string `json:"id"`
	Method    string `json:"method"`
	Mutating  bool   `json:"mutating"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Count     int    `json:"count,omitempty"`
	Worktree  string `json:"worktree,omitempty"`
	Target    string `json:"target,omitempty"`
	Creates   bool   `json:"creates,omitempty"`
}

// GraphActionsDTO is a node's menu. A failed read keeps Actions empty and
// says why in Error and Problem.
type GraphActionsDTO struct {
	Actions []GraphActionDTO `json:"actions"`
	Error   string           `json:"error,omitempty"`
	Problem *ProblemDTO      `json:"problem,omitempty"`
}

// GetGraphActions lists the actions of the node a menu opened on, each
// with whether it can run. kind is commit, local or remote; name is the
// branch of a branch node and hash the commit of a commit node.
func (a *sessionAPI) GetGraphActions(sourceKey, repoKey, kind, name, hash string) GraphActionsDTO {
	return a.be().GetGraphActions(sourceKey, repoKey, kind, name, hash)
}

// getGraphActionsLocal is the local backend's GetGraphActions. It only
// reads; on a read-only host every mutating action is unavailable.
func (s *localSession) getGraphActionsLocal(sourceKey, repoKey, kind, name, hash string) GraphActionsDTO {
	empty := GraphActionsDTO{Actions: []GraphActionDTO{}}
	if kind != graphNodeCommit && kind != graphNodeLocal && kind != graphNodeRemote {
		empty.Error = "unknown kind of node"
		return empty
	}
	path, err := s.trackedClonePath(sourceKey, repoKey)
	if err != nil {
		empty.Error = userMsg(err)
		return empty
	}
	ctx, cancel := context.WithTimeout(s.refreshContext(), statusTimeout)
	defer cancel()
	node := graphNode{kind: kind, name: name, hash: hash}
	out := GraphActionsDTO{Actions: []GraphActionDTO{}}
	for _, action := range graphActions {
		if !slices.Contains(action.kinds, kind) {
			continue
		}
		info, _ := classOf(action.method)
		entry := GraphActionDTO{ID: action.id, Method: action.method, Mutating: info.Mutating}
		var state graphActionState
		if info.Mutating && s.shell.isReadOnly() {
			state.reason = graphReasonReadOnly
		} else if state, err = action.preflight(ctx, path, node); err != nil {
			return GraphActionsDTO{Actions: []GraphActionDTO{}, Error: userMsg(err), Problem: problem(err)}
		}
		entry.Available = state.reason == ""
		entry.Reason, entry.Count, entry.Worktree, entry.Target, entry.Creates = state.reason, state.count, state.worktree, state.target, state.creates
		out.Actions = append(out.Actions, entry)
	}
	return out
}

// trackedClonePath is the folder of a tracked clone.
func (s *localSession) trackedClonePath(sourceKey, repoKey string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.cfg.Sources[sourceKey]
	repo, found := src.Repos[repoKey]
	if !ok || !found {
		return "", errors.New("tracked clone not found")
	}
	return status.RepoPath(s.cfg, sourceKey, repoKey, repo), nil
}

// switchPreflight is the switch action's preflight.
func switchPreflight(ctx context.Context, path string, node graphNode) (graphActionState, error) {
	if node.kind == graphNodeCommit {
		return graphActionState{reason: graphReasonNotBranch}, nil
	}
	plan, err := git.SwitchPreflight(ctx, path, node.name, node.kind == graphNodeRemote)
	if err != nil {
		return graphActionState{}, err
	}
	return switchState(plan), nil
}

func switchState(plan git.SwitchPlan) graphActionState {
	return graphActionState{reason: string(plan.Reason), count: plan.Changes, worktree: plan.Worktree, target: plan.Local, creates: plan.Create}
}

// SwitchResultDTO is what a switch did. A refused switch sets Blocked to
// the preflight's reason, with Count, Worktree and Target as in
// GraphActionDTO; a failed one sets Error and Problem.
type SwitchResultDTO struct {
	OK bool `json:"ok"`
	// Branch is the branch the clone is on now.
	Branch string `json:"branch,omitempty"`
	// Previous is the branch before; empty when HEAD was detached.
	Previous         string      `json:"previous,omitempty"`
	PreviousDetached bool        `json:"previousDetached,omitempty"`
	Created          bool        `json:"created,omitempty"`
	Files            int         `json:"files"`
	Blocked          string      `json:"blocked,omitempty"`
	Count            int         `json:"count,omitempty"`
	Worktree         string      `json:"worktree,omitempty"`
	Target           string      `json:"target,omitempty"`
	Error            string      `json:"error,omitempty"`
	Problem          *ProblemDTO `json:"problem,omitempty"`
}

// SwitchBranch switches a clone to a branch: a local one, or with remote a
// remote branch, which becomes a local branch that tracks it. It runs only
// on a clean working tree with nothing in progress, never prompts and
// never reaches the network.
func (a *sessionAPI) SwitchBranch(sourceKey, repoKey, branch string, remote bool) (SwitchResultDTO, error) {
	return a.be().SwitchBranch(sourceKey, repoKey, branch, remote)
}

// switchBranchLocal is the local backend's SwitchBranch. It runs under the
// clone gate, so no fetch, pull or repair of the clone runs beside it, and
// then reports the clone's new status.
func (s *localSession) switchBranchLocal(sourceKey, repoKey, branch string, remote bool) (SwitchResultDTO, error) {
	if s.shell.isReadOnly() {
		return SwitchResultDTO{}, &remoteError{remoteReadOnly, "the host is read-only: switching branches is unavailable"}
	}
	cfg, revision := s.refreshSnapshot()
	src, ok := cfg.Sources[sourceKey]
	repo, found := src.Repos[repoKey]
	if !ok || !found {
		return SwitchResultDTO{}, errors.New("tracked clone not found")
	}
	path := status.RepoPath(cfg, sourceKey, repoKey, repo)
	ctx, cancel := context.WithTimeout(s.refreshContext(), switchTimeout)
	defer cancel()
	unlock, err := s.lockClonePath(ctx, path)
	if err != nil {
		return SwitchResultDTO{Error: userMsg(err), Problem: problem(err)}, nil
	}
	out, err := git.Switch(ctx, path, branch, remote)
	unlock()
	if blocked, ok := errors.AsType[*git.SwitchBlockedError](err); ok {
		state := switchState(blocked.Plan)
		return SwitchResultDTO{Blocked: state.reason, Count: state.count, Worktree: state.worktree, Target: state.target}, nil
	}
	if err != nil {
		return SwitchResultDTO{Error: userMsg(err), Problem: problem(err)}, nil
	}
	op := s.shell.newOperation().atRevision(revision)
	s.publishCompletionStatus(s.refreshContext(), s.currentRepoOperation(op, cfg, sourceKey, repoKey), cfg, sourceKey, repoKey, path)
	return SwitchResultDTO{OK: true, Branch: out.Branch, Previous: out.Previous, PreviousDetached: out.PreviousDetached, Created: out.Created, Files: out.Files}, nil
}
