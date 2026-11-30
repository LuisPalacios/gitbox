// Package probe gives the freshness policy its facts: origin's heads from
// a provider's batch API (pkg/provider) or a lightweight git query
// (pkg/git), and each clone's refs and last fetch time from disk. It
// starts no process and sends no request itself; those layers do.
package probe

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/freshness"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/provider"
)

// QueryTimeout bounds one lightweight query of origin's heads: one git
// ls-remote of a clone, which the session's Limiter applies, or one provider
// request of a batch, which Batch applies to each chunk. Such a query moves
// no objects, so it is far shorter than a fetch's bound. The session decides
// every host before any fetch starts, so a server that accepts connections
// and never answers holds the others this long at most: one query, or one
// request of a batch, since a timed-out request stops the account's batch.
const QueryTimeout = 10 * time.Second

// Account is what a batch request needs of an account. The caller resolves
// Token (credential.ResolveAPITokenContext); empty means none.
type Account struct {
	Provider, URL, Username, Token string
}

// ModeFor is the quick-check mode of an account: ModeBatch for a provider
// with a batch API and a token, ModeFetch for one without a token, and
// ModeQuery for every other provider, token or not, because the
// lightweight query authenticates with git's own credentials.
func ModeFor(providerName, token string) freshness.Mode {
	p, err := provider.ByName(providerName)
	if err != nil {
		return freshness.ModeQuery
	}
	if _, ok := p.(provider.BranchHeadsProvider); !ok {
		return freshness.ModeQuery
	}
	if token == "" {
		return freshness.ModeFetch
	}
	return freshness.ModeBatch
}

// Limiter runs the lightweight queries, which are network work, under the
// session's own rules: its network guard and its per-host fetch bound
// (#435 adapts the fetch dispatcher, with its own host normalization), so
// queries and fetches share one fairness rule. Run returns work's error, or
// its own when it does not run work.
type Limiter interface {
	Run(ctx context.Context, account string, work func(context.Context) error) error
}

// errNoLimiter is the error of New without a Limiter.
var errNoLimiter = errors.New("probe: a Limiter is required")

// Sources implements freshness.Sources for one round. Make it with New. A
// nil or zero Sources answers every query Failed, so its clones fetch.
type Sources struct {
	accounts map[string]Account
	limiter  Limiter
}

// New returns the Sources of one round: accounts holds every account its
// clones use, by key, and limiter runs the lightweight queries. A nil
// limiter is a programming error and returns an error.
func New(accounts map[string]Account, limiter Limiter) (*Sources, error) {
	if limiter == nil {
		return nil, errNoLimiter
	}
	return &Sources{accounts: accounts, limiter: limiter}, nil
}

func failAll(n int) []freshness.Heads {
	out := make([]freshness.Heads, n)
	for i := range out {
		out[i].Failure = freshness.Failed
	}
	return out
}

// Batch answers one ModeBatch account's queries through its provider.
func (s *Sources) Batch(ctx context.Context, account string, queries []freshness.Query) []freshness.Heads {
	if s == nil {
		return failAll(len(queries))
	}
	acct := s.accounts[account]
	p, err := provider.ByName(acct.Provider)
	bp, ok := p.(provider.BranchHeadsProvider)
	if err != nil || !ok || acct.Token == "" {
		return failAll(len(queries))
	}
	out := make([]freshness.Heads, len(queries))
	asks := make([]provider.BranchQuery, len(queries))
	for i, q := range queries {
		asks[i] = provider.BranchQuery{Repo: q.Repo, Branches: q.Branches}
	}
	ctx = provider.WithRequestTimeout(ctx, QueryTimeout)
	for i, h := range bp.BranchHeads(ctx, acct.URL, acct.Token, acct.Username, asks) {
		if i >= len(out) {
			break
		}
		if h.Err != nil {
			out[i].Failure = providerFailure(h.Err)
			continue
		}
		out[i] = freshness.Heads{Default: h.DefaultBranch, Branches: h.Heads}
	}
	return out
}

func providerFailure(err error) freshness.Failure {
	switch provider.ErrorClass(err) {
	case provider.ClassRateLimited:
		return freshness.Limited
	case provider.ClassTimeout:
		return freshness.TimedOut
	case provider.ClassNotFound, provider.ClassForbidden:
		return freshness.Invisible
	default:
		return freshness.Failed
	}
}

// Query answers each query with one git ls-remote of the clone's origin,
// each run through the Limiter under the query's account. A query the
// Limiter does not run fails.
func (s *Sources) Query(ctx context.Context, queries []freshness.Query) []freshness.Heads {
	if s == nil || s.limiter == nil {
		return failAll(len(queries))
	}
	out := make([]freshness.Heads, len(queries))
	var wg sync.WaitGroup
	for i, q := range queries {
		wg.Go(func() {
			var heads freshness.Heads
			err := s.limiter.Run(ctx, q.Account, func(ctx context.Context) error {
				heads = queryOrigin(ctx, q)
				return nil
			})
			if err != nil {
				heads = freshness.Heads{Failure: freshness.Failed}
			}
			out[i] = heads
		})
	}
	wg.Wait()
	return out
}

func queryOrigin(ctx context.Context, q freshness.Query) freshness.Heads {
	heads, err := git.QueryOriginHeads(ctx, q.Path, q.Branches)
	if err != nil {
		if e, ok := errors.AsType[*git.GitError](err); ok && e.Code == git.CodeTimeout {
			return freshness.Heads{Failure: freshness.TimedOut}
		}
		return freshness.Heads{Failure: freshness.Failed}
	}
	if heads.Head != "" && heads.DefaultBranch == "" {
		// The server did not say which branch HEAD is.
		return freshness.Heads{Failure: freshness.Failed}
	}
	return freshness.Heads{Default: heads.DefaultBranch, Branches: heads.Heads}
}

// ReadClone reads a clone's refs and last fetch time from disk, with one
// local git process and no network. A clone whose refs cannot be read gets
// Local.OK false; an unknown fetch time is zero. Both make it fetch. An
// upstream git cannot map through the fetch refspec reads as none, so the
// clone watches origin's default branch only.
func ReadClone(ctx context.Context, path string) (freshness.Local, time.Time) {
	last, err := git.LastFetchTime(path)
	if err != nil {
		last = time.Time{}
	}
	tr, err := git.ReadTracking(ctx, path)
	if err != nil {
		return freshness.Local{}, last
	}
	local := freshness.Local{OK: true, Branch: tr.Branch, Detached: tr.Detached, UpstreamRemote: tr.UpstreamRemote, Origin: tr.Origin}
	if tr.UpstreamRef != "" {
		branch, ok := strings.CutPrefix(tr.UpstreamRef, "refs/heads/")
		if !ok || branch == "" {
			return freshness.Local{}, last // an upstream that is not a branch
		}
		local.UpstreamBranch = branch
	}
	return local, last
}
