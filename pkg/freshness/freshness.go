// Package freshness decides which clones need a fetch and why. It is pure
// policy: it starts no git process and sends no HTTP request. The remote
// heads it compares come through Sources, which pkg/freshness/probe
// implements on top of pkg/provider and pkg/git.
//
// A quick check watches two branches per clone: origin's default branch
// and the checked-out branch's upstream. A clone whose watched branches
// match origin is provably unchanged and is skipped. Whenever that cannot
// be proven, the clone fetches as it does without this package.
package freshness

import (
	"context"
	"maps"
	"slices"
	"time"
)

// Origin is the only remote the quick check compares; a clone that tracks
// another remote falls back to a fetch.
const Origin = "origin"

// Reason says why a clone fetches, or that it does not (Unchanged).
type Reason uint8

const (
	// Unchanged: the watched branches match origin; no fetch.
	Unchanged Reason = iota
	// Changed: a watched branch has a new head on origin.
	Changed
	// BranchMissing: a watched branch is gone on origin but the clone
	// still has its remote-tracking ref.
	BranchMissing
	// MissingLocalRef: origin has a watched branch the clone has no
	// remote-tracking ref for, or the clone's refs could not be read.
	MissingLocalRef
	// MaxAge: the last fetch is older than the maximum age, or the clone
	// has never been fetched.
	MaxAge
	// IdleSweep: the clone is unchanged, but gitbox is idle and the last
	// fetch is at least the idle age old.
	IdleSweep
	// NoToken: the account's provider batches, but it has no API token.
	NoToken
	// ProviderFailed: the provider request failed.
	ProviderFailed
	// Timeout: the provider request timed out.
	Timeout
	// RateLimited: the provider refused the request for its rate limit.
	RateLimited
	// NotVisible: the provider says the repository is missing or the
	// token cannot see it.
	NotVisible
	// QueryFailed: the lightweight remote query failed or did not report
	// origin's default branch.
	QueryFailed
	// FetchAllRemotes: the clone fetches every remote; origin's heads
	// cannot vouch for the others.
	FetchAllRemotes
	// OtherRemote: the checked-out branch tracks a remote other than origin.
	OtherRemote
	// Detached: HEAD names a commit, so there is no upstream to watch.
	Detached
)

var reasonNames = [...]string{
	Unchanged: "unchanged", Changed: "changed", BranchMissing: "branch_missing",
	MissingLocalRef: "missing_local_ref", MaxAge: "max_age", IdleSweep: "idle_sweep",
	NoToken: "no_token", ProviderFailed: "provider_failed", Timeout: "timeout",
	RateLimited: "rate_limited", NotVisible: "not_visible", QueryFailed: "query_failed",
	FetchAllRemotes: "fetch_all_remotes", OtherRemote: "other_remote", Detached: "detached",
}

func (r Reason) String() string {
	if int(r) < len(reasonNames) {
		return reasonNames[r]
	}
	return "unknown"
}

// Fetch reports whether the clone must fetch.
func (r Reason) Fetch() bool { return r != Unchanged }

// Fallback reports a fetch because the quick check could not prove the
// clone unchanged, as opposed to a detected change or a scheduled fetch.
func (r Reason) Fallback() bool { return r >= NoToken }

// Priority orders fetches: a detected change first, then fallbacks, then
// the maximum-age fetch, then the idle sweep. Unchanged is 0.
func (r Reason) Priority() int {
	switch {
	case r == Unchanged:
		return 0
	case r == IdleSweep:
		return 1
	case r == MaxAge:
		return 2
	case r.Fallback():
		return 3
	default:
		return 4
	}
}

// Mode is how the quick check learns an account's remote heads.
type Mode uint8

const (
	// ModeFetch: the account's provider can answer in batches (GitHub,
	// GitLab) but has no API token, so its clones fetch (NoToken). It is
	// the zero value, so an account missing from Input.Accounts fetches.
	ModeFetch Mode = iota
	// ModeBatch: a batch-capable provider with a token; one provider
	// request answers a whole batch of the account's clones.
	ModeBatch
	// ModeQuery: a provider without a batch API (Gitea, Forgejo,
	// Bitbucket), token or not: one lightweight remote query per clone,
	// which uses git's own credentials.
	ModeQuery
)

// Local is what a clone's refs say, read from disk.
type Local struct {
	// OK is false when the refs could not be read; the clone then fetches
	// (MissingLocalRef).
	OK bool
	// Branch is the checked-out branch; Detached is set when HEAD names a
	// commit instead.
	Branch   string
	Detached bool
	// UpstreamRemote and UpstreamBranch name the branch's upstream (the
	// branch on that remote, without refs/heads/); both empty without one.
	UpstreamRemote, UpstreamBranch string
	// Origin maps each branch to the commit of its remote-tracking ref,
	// refs/remotes/origin/<branch>. The quick check assumes the default
	// fetch refspec: a clone that maps origin's branches elsewhere lacks
	// these refs and fetches on every check (MissingLocalRef), as it would
	// without the quick check.
	Origin map[string]string
}

// Clone is one clone of the fleet.
type Clone struct {
	// ID is the caller's key for the clone, unique in the fleet; decisions
	// carry it back.
	ID string
	// Account is the key of the clone's account in Input.Accounts.
	Account string
	// Repo is the repository's full path on the provider.
	Repo string
	// Path is the clone's folder, passed through to Sources.
	Path            string
	FetchAllRemotes bool
	Local           Local
	// LastFetch is the clone's last fetch of any kind; zero when unknown or
	// never. probe.ReadClone reads it from FETCH_HEAD: gitbox's fetch and
	// pull both prune, so it is the single clock for the maximum fetch age,
	// while a fetch from a terminal also rewrites it and may not prune.
	LastFetch time.Time
}

// DefaultMaxAge is the maximum fetch age when the user has not chosen one:
// every clone gets a full fetch, with prune, at least once a day.
const DefaultMaxAge = 24 * time.Hour

// Settings are the user's freshness settings.
type Settings struct {
	// MaxAge is the longest a clone may go without a fetch; zero turns the
	// rule off.
	MaxAge time.Duration
	// IdleSweep turns on fetching unchanged clones while gitbox is idle.
	IdleSweep bool
	// IdleAge is how old a clone's last fetch must be for the idle sweep
	// to pick it. It is independent of MaxAge. The caller validates it
	// (#436); the engine takes it as given, and zero lets any unchanged
	// clone qualify while idle.
	IdleAge time.Duration
}

// Input is everything one decision round looks at.
type Input struct {
	// Now is the decision time; tests control it.
	Now      time.Time
	Idle     bool
	Settings Settings
	Accounts map[string]Mode
	Clones   []Clone
}

// Query asks for origin's default branch and the named branches of one
// clone.
type Query struct {
	ID, Account, Repo, Path string
	// Branches are the watched branches besides the default one.
	Branches []string
}

// Failure is why a source has no heads for a query.
type Failure uint8

const (
	// Answered: the heads are valid.
	Answered Failure = iota
	Failed
	TimedOut
	Limited
	Invisible
	// Unanswered: the source returned no answer for this query.
	Unanswered
)

// Heads is origin's answer for one query.
type Heads struct {
	// Default is origin's default branch; empty for an empty repository.
	Default string
	// Branches maps the default branch and each requested branch that
	// exists to its head commit.
	Branches map[string]string
	Failure  Failure
}

// Sources reports origin's heads. Implementations return one Heads per
// query, in order.
type Sources interface {
	// Batch answers every query of one ModeBatch account, in as few
	// provider requests as the provider allows.
	Batch(ctx context.Context, account string, queries []Query) []Heads
	// Query answers each query with one lightweight remote query.
	Query(ctx context.Context, queries []Query) []Heads
}

// Decision is the verdict for one clone.
type Decision struct {
	ID     string
	Reason Reason
}

// Planned is a decision round before its remote heads are known.
type Planned struct {
	in Input
	// decided holds the clones decided without remote heads.
	decided map[string]Reason
	// Batches lists the queries of each ModeBatch account.
	Batches map[string][]Query
	// Queries lists the clones that need a lightweight query.
	Queries []Query
}

// Plan decides every clone that needs no remote heads and lists the
// queries for the rest.
func Plan(in Input) Planned {
	p := Planned{in: in, decided: map[string]Reason{}, Batches: map[string][]Query{}}
	for _, c := range in.Clones {
		if r, ok := staticReason(in, c); ok {
			p.decided[c.ID] = r
			continue
		}
		q := Query{ID: c.ID, Account: c.Account, Repo: c.Repo, Path: c.Path}
		if c.Local.UpstreamBranch != "" {
			q.Branches = []string{c.Local.UpstreamBranch}
		}
		if in.Accounts[c.Account] == ModeBatch {
			p.Batches[c.Account] = append(p.Batches[c.Account], q)
		} else {
			p.Queries = append(p.Queries, q)
		}
	}
	return p
}

// staticReason decides a clone from its own state, before any remote query.
func staticReason(in Input, c Clone) (Reason, bool) {
	switch {
	case c.FetchAllRemotes:
		return FetchAllRemotes, true
	case !c.Local.OK:
		return MissingLocalRef, true
	case c.Local.Detached:
		return Detached, true
	case c.Local.UpstreamRemote != "" && c.Local.UpstreamRemote != Origin:
		return OtherRemote, true
	case in.Settings.MaxAge > 0 && (c.LastFetch.IsZero() || in.Now.Sub(c.LastFetch) >= in.Settings.MaxAge):
		return MaxAge, true
	}
	if mode, ok := in.Accounts[c.Account]; !ok || mode == ModeFetch {
		return NoToken, true
	}
	return 0, false
}

// Decide combines the plan with origin's answers, keyed by clone ID, and
// returns one decision per clone in fleet order. A queried clone without
// an answer fetches.
func (p Planned) Decide(answers map[string]Heads) []Decision {
	out := make([]Decision, 0, len(p.in.Clones))
	for _, c := range p.in.Clones {
		r, ok := p.decided[c.ID]
		if !ok {
			answer, found := answers[c.ID]
			if !found {
				answer.Failure = Unanswered
			}
			r = compare(p.in, c, answer)
		}
		out = append(out, Decision{ID: c.ID, Reason: r})
	}
	return out
}

// compare decides a queried clone from origin's answer.
func compare(in Input, c Clone, h Heads) Reason {
	switch h.Failure {
	case Answered:
	case TimedOut:
		return Timeout
	case Limited:
		return RateLimited
	case Invisible:
		return NotVisible
	default: // Failed, Unanswered
		if in.Accounts[c.Account] == ModeQuery {
			return QueryFailed
		}
		return ProviderFailed
	}
	if h.Default == "" && len(h.Branches) > 0 {
		return QueryFailed // heads without a default branch prove nothing
	}
	watched := []string{}
	if h.Default != "" {
		watched = append(watched, h.Default)
	} else if len(c.Local.Origin) > 0 {
		return BranchMissing // origin is empty now
	}
	if b := c.Local.UpstreamBranch; b != "" && b != h.Default {
		watched = append(watched, b)
	}
	verdict := Unchanged
	for _, b := range watched {
		remote, onRemote := h.Branches[b]
		local, onDisk := c.Local.Origin[b]
		var r Reason
		switch {
		case onRemote && onDisk && remote != local:
			r = Changed
		case onRemote && !onDisk:
			r = MissingLocalRef
		case !onRemote && onDisk:
			r = BranchMissing
		}
		if r.Fetch() && (verdict == Unchanged || r < verdict) {
			verdict = r
		}
	}
	if verdict == Unchanged && in.Idle && in.Settings.IdleSweep && in.Now.Sub(c.LastFetch) >= in.Settings.IdleAge {
		return IdleSweep
	}
	return verdict
}

// Check runs one decision round: Plan, one Batch call per ModeBatch
// account, one Query call for the rest, and Decide.
func Check(ctx context.Context, in Input, src Sources) []Decision {
	p := Plan(in)
	answers := map[string]Heads{}
	collect := func(queries []Query, heads []Heads) {
		for i, q := range queries {
			if i < len(heads) {
				answers[q.ID] = heads[i]
			}
		}
	}
	for _, account := range slices.Sorted(maps.Keys(p.Batches)) {
		collect(p.Batches[account], src.Batch(ctx, account, p.Batches[account]))
	}
	if len(p.Queries) > 0 {
		collect(p.Queries, src.Query(ctx, p.Queries))
	}
	return p.Decide(answers)
}
