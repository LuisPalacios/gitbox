package main

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/freshness"
	"github.com/LuisPalacios/gitbox/pkg/freshness/probe"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// The fetch planner (#435) is the session's one queue of fetches. Every
// trigger reaches it: the fetch cycle (the periodic check, Fetch all, the
// startup run and network recovery) submits what the quick check of
// pkg/freshness decided, and an explicit fetch of one clone submits that
// clone. It orders the work and nothing else: each job runs the one fetch
// path (fetchOne, performFetch, prepareClone, the network guard, the fetch
// dispatcher), and the dispatcher alone enforces the server limits. A
// remote window has no planner: its host's session runs this one.

// priorityExplicit ranks a fetch the user asked for above every fetch the
// quick check decides on the same host. Priority orders one host's queue
// only: the global cap is shared by every host, so when more hosts are busy
// than it allows, an explicit fetch can wait for another host's
// lower-priority fetch to give back its global slot.
var priorityExplicit = freshness.Changed.Priority() + 1

// fetchJob is one queued fetch.
type fetchJob struct {
	ref      repoRef
	priority int
	seq      uint64
	// run fetches; with cancelled set, the job will not run and run only
	// reports that.
	run func(cancelled bool)
}

// fetchQueue is a max-heap by priority, first submitted first among equals.
type fetchQueue []*fetchJob

func (q fetchQueue) Len() int { return len(q) }
func (q fetchQueue) Less(i, j int) bool {
	if q[i].priority != q[j].priority {
		return q[i].priority > q[j].priority
	}
	return q[i].seq < q[j].seq
}
func (q fetchQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *fetchQueue) Push(x any)   { *q = append(*q, x.(*fetchJob)) }
func (q *fetchQueue) Pop() any {
	old := *q
	job := old[len(old)-1]
	old[len(old)-1] = nil
	*q = old[:len(old)-1]
	return job
}

// fetchPlanner holds one queue per host. Its zero value is ready to use.
type fetchPlanner struct {
	mu    sync.Mutex
	seq   uint64
	hosts map[string]*hostQueue
}

// hostQueue is one host's jobs and the workers draining them: at most the
// host's transfer limit, so no worker waits idle on a dispatcher slot.
type hostQueue struct {
	jobs          fetchQueue
	workers, busy int
}

// submitFetches queues jobs, which fetch clones of cfg, and starts the
// workers their hosts need.
func (s *localSession) submitFetches(cfg *config.Config, jobs []*fetchJob) {
	if s.refreshHooks != nil && s.refreshHooks.planned != nil {
		for _, job := range jobs {
			s.refreshHooks.planned(job.ref, job.priority)
		}
	}
	p := &s.planner
	p.mu.Lock()
	if p.hosts == nil {
		p.hosts = make(map[string]*hostQueue)
	}
	touched := map[string]bool{}
	for _, job := range jobs {
		host := fetchHostname(cfg.Accounts[cfg.Sources[job.ref.Source].Account].URL)
		q := p.hosts[host]
		if q == nil {
			q = &hostQueue{}
			p.hosts[host] = q
		}
		p.seq++
		job.seq = p.seq
		heap.Push(&q.jobs, job)
		touched[host] = true
	}
	var spawn []string
	for host := range touched {
		q := p.hosts[host]
		for q.workers < hostFetchLimit(cfg, host) && q.workers-q.busy < q.jobs.Len() {
			q.workers++
			spawn = append(spawn, host)
		}
	}
	p.mu.Unlock()
	for _, host := range spawn {
		if !s.goTracked(func() { s.drainHost(host) }) {
			s.abandonWorker(host)
		}
	}
}

// drainHost runs host's jobs, highest priority first, until none is left.
// Once the refresh run is cancelled it runs none of them: each queued job
// only reports that it will not run, with no event.
func (s *localSession) drainHost(host string) {
	p := &s.planner
	for {
		p.mu.Lock()
		q := p.hosts[host]
		if q.jobs.Len() == 0 {
			if q.workers--; q.workers == 0 {
				delete(p.hosts, host)
			}
			p.mu.Unlock()
			return
		}
		job := heap.Pop(&q.jobs).(*fetchJob)
		q.busy++
		p.mu.Unlock()
		job.run(s.refreshContext().Err() != nil)
		p.mu.Lock()
		q.busy--
		p.mu.Unlock()
	}
}

// abandonWorker gives back a worker that could not start because the
// refresh run closed. The host's last worker reports its jobs cancelled.
func (s *localSession) abandonWorker(host string) {
	p := &s.planner
	p.mu.Lock()
	q := p.hosts[host]
	q.workers--
	var dropped []*fetchJob
	if q.workers == 0 {
		dropped = q.jobs
		delete(p.hosts, host)
	}
	p.mu.Unlock()
	for _, job := range dropped {
		job.run(true)
	}
}

// fetchRound is one fetch cycle's work on the planner: its config, the
// servers that stopped answering during it, and its errors.
type fetchRound struct {
	cfg      *config.Config
	revision uint64
	// lost holds the servers whose connection failed after the
	// reachability check, by a fetch or a query: the rest of the cycle's
	// jobs for them are skipped.
	lost sync.Map
	mu   sync.Mutex
	errs []error
	wg   sync.WaitGroup
}

// roundJob is the job that fetches ref as part of round r.
func (s *localSession) roundJob(r *fetchRound, ref repoRef, priority int) *fetchJob {
	r.wg.Add(1)
	return &fetchJob{ref: ref, priority: priority, run: func(cancelled bool) {
		defer r.wg.Done()
		err := error(context.Canceled)
		if !cancelled {
			addr := serverAddr(r.cfg.Accounts[r.cfg.Sources[ref.Source].Account])
			if fetchEndpointLost(&r.lost, addr) || !s.reachable(s.refreshContext(), addr) {
				err = skipUnreachable(s.shell.newOperation().atRevision(r.revision), ref.Source, ref.Repo, addr)
			} else {
				err = s.fetchOne(r.cfg, r.revision, ref.Source, ref.Repo, &r.lost, false)
			}
		}
		if err != nil {
			r.mu.Lock()
			r.errs = append(r.errs, err)
			r.mu.Unlock()
		}
	}}
}

// fetchExplicit queues the fetch of one clone the user asked for: it always
// fetches, ahead of every queued fetch the quick check decided.
func (s *localSession) fetchExplicit(source, repo string, then func()) {
	cfg, revision := s.refreshSnapshot()
	s.submitFetches(cfg, []*fetchJob{{ref: repoRef{source, repo}, priority: priorityExplicit, run: func(cancelled bool) {
		if cancelled {
			return
		}
		_ = s.fetchOne(cfg, revision, source, repo, nil, false)
		then()
	}}})
}

// cloneID is a clone's key in the quick check.
func cloneID(ref repoRef) string { return ref.Source + "/" + ref.Repo }

// quickCheck decides, through pkg/freshness, which of clones round r
// fetches and why. Each host's clones are checked at once, beside the
// others; it returns when every host has its answer, which each query's
// bound (headsQueryTimeout) keeps short. Every clone the check proves
// unchanged, and every clone origin answered for, is recorded in the
// session's status network record.
func (s *localSession) quickCheck(ctx context.Context, r *fetchRound, clones []repoRef) []freshness.Decision {
	cfg := r.cfg
	locals := s.readClones(ctx, cfg, clones)
	groups := map[string][]freshness.Clone{}
	for i, ref := range clones {
		src := cfg.Sources[ref.Source]
		repo := src.Repos[ref.Repo]
		host := fetchHostname(cfg.Accounts[src.Account].URL)
		groups[host] = append(groups[host], freshness.Clone{ID: cloneID(ref), Account: src.Account, Repo: ref.Repo,
			Path: status.RepoPath(cfg, ref.Source, ref.Repo, repo), FetchAllRemotes: repo.FetchAllRemotes,
			Local: locals[i].local, LastFetch: locals[i].lastFetch})
	}
	limiter := fetchLimiter{s: s, round: r}
	answered := &answerSet{ids: map[string]bool{}}
	now := time.Now()
	reasons := map[string]freshness.Reason{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for host, group := range groups {
		// Each host resolves its own accounts' tokens, so a slow
		// credential helper delays only its own host.
		wg.Go(func() {
			modes, accounts := s.checkAccounts(ctx, cfg, group)
			var inner freshness.Sources
			if s.refreshHooks != nil && s.refreshHooks.heads != nil {
				inner = s.refreshHooks.heads(accounts, limiter)
			} else {
				// New fails only without a limiter; a nil Sources answers
				// every query Failed, so its clones fetch.
				sources, _ := probe.New(accounts, limiter)
				inner = sources
			}
			src := &cycleSources{inner: inner, limiter: limiter, answered: answered, width: hostFetchLimit(cfg, host)}
			in := freshness.Input{Now: now, Settings: s.freshnessSettings(), Accounts: modes, Clones: group}
			decided := freshness.Check(ctx, in, src)
			mu.Lock()
			for _, d := range decided {
				reasons[d.ID] = d.Reason
			}
			mu.Unlock()
		})
	}
	wg.Wait()
	out := make([]freshness.Decision, 0, len(clones))
	for _, ref := range clones {
		id := cloneID(ref)
		reason, ok := reasons[id]
		if !ok {
			reason = freshness.ProviderFailed // a cancelled check fetches
		}
		out = append(out, freshness.Decision{ID: id, Reason: reason})
		if answered.has(id) {
			s.recordNetworkCheck(cfg, ref.Source, ref.Repo, false, !reason.Fetch(), now)
		}
	}
	s.logQuickCheck(out)
	return out
}

// checkAccounts is the quick-check mode and the probe account of each
// account of clones. Only an account whose provider batches needs its
// token, and only while its server answers.
func (s *localSession) checkAccounts(ctx context.Context, cfg *config.Config, clones []freshness.Clone) (map[string]freshness.Mode, map[string]probe.Account) {
	modes := map[string]freshness.Mode{}
	accounts := map[string]probe.Account{}
	for _, c := range clones {
		if _, done := modes[c.Account]; done {
			continue
		}
		acct := cfg.Accounts[c.Account]
		token := ""
		if probe.ModeFor(acct.Provider, "") == freshness.ModeFetch && s.reachable(ctx, serverAddr(acct)) {
			token, _ = s.apiToken(ctx, c.Account, acct)
		}
		modes[c.Account] = probe.ModeFor(acct.Provider, token)
		accounts[c.Account] = probe.Account{Provider: acct.Provider, URL: acct.URL, Username: acct.Username, Token: token}
	}
	return modes, accounts
}

// cloneRead is what one clone's refs say.
type cloneRead struct {
	local     freshness.Local
	lastFetch time.Time
}

// cloneReader reads a clone's refs and last fetch time: probe.ReadClone,
// or the test's hook.
func (s *localSession) cloneReader() func(context.Context, string) (freshness.Local, time.Time) {
	if s.refreshHooks == nil {
		return probe.ReadClone
	}
	if read := s.refreshHooks.local; read != nil {
		return read
	}
	// Tests without refs: every clone fetches (MissingLocalRef).
	return func(context.Context, string) (freshness.Local, time.Time) { return freshness.Local{}, time.Time{} }
}

// readClones reads each clone's refs and last fetch time, a few at a time.
func (s *localSession) readClones(ctx context.Context, cfg *config.Config, clones []repoRef) []cloneRead {
	read := s.cloneReader()
	out := make([]cloneRead, len(clones))
	sem := make(chan struct{}, freshnessReadConcurrency)
	var wg sync.WaitGroup
	for i, ref := range clones {
		path := status.RepoPath(cfg, ref.Source, ref.Repo, cfg.Sources[ref.Source].Repos[ref.Repo])
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			out[i].local, out[i].lastFetch = read(ctx, path)
		})
	}
	wg.Wait()
	return out
}

// logQuickCheck tells a host's log what one quick check decided: counts by
// reason, nothing about any clone.
func (s *localSession) logQuickCheck(decisions []freshness.Decision) {
	s.mu.Lock()
	log := s.hostLog
	s.mu.Unlock()
	if log == nil {
		return
	}
	counts := map[freshness.Reason]int{}
	fallbacks := 0
	for _, d := range decisions {
		counts[d.Reason]++
		if d.Reason.Fallback() {
			fallbacks++
		}
	}
	var parts []string
	for _, reason := range slices.Sorted(maps.Keys(counts)) {
		parts = append(parts, fmt.Sprintf("%s %d", reason, counts[reason]))
	}
	fmt.Fprintf(log, "quick check: %d clones, %d fallbacks: %s\n", len(decisions), fallbacks, strings.Join(parts, ", "))
}

// fetchLimiter runs the quick check's network queries under the session's
// rules for fetches (probe.Limiter): the network guard of the account's
// server and a slot of the fetch dispatcher for its host, so queries and
// fetches share one limit and one view of which servers are down.
type fetchLimiter struct {
	s     *localSession
	round *fetchRound
}

// Run runs one lightweight git query of account's server.
func (l fetchLimiter) Run(ctx context.Context, account string, work func(context.Context) error) error {
	return l.run(ctx, account, true, work)
}

// run runs work once it holds its slot. A server held down, or lost this
// cycle, refuses it at once. A git query runs within headsQueryTimeout of
// taking its slot, and one that reaches the bound marks its server lost for
// the cycle. A batch has no bound of its own here: the probe bounds each of
// its requests, so a batch of several chunks gets all its answers.
func (l fetchLimiter) run(ctx context.Context, account string, gitQuery bool, work func(context.Context) error) error {
	cfg := l.round.cfg
	acct := cfg.Accounts[account]
	addr := serverAddr(acct)
	if fetchEndpointLost(&l.round.lost, addr) {
		return errServerUnreachable
	}
	return l.s.onServerCtx(ctx, addr, func(ctx context.Context) error {
		release, _, err := l.s.fetches.acquireFor(ctx, cfg, acct)
		if err != nil {
			return err
		}
		defer release()
		if fetchEndpointLost(&l.round.lost, addr) {
			return errServerUnreachable // lost while this query waited for its slot
		}
		if !gitQuery {
			return work(ctx)
		}
		ctx, cancel := context.WithTimeout(ctx, headsQueryTimeout)
		defer cancel()
		err = work(ctx)
		if addr != "" && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			l.round.lost.Store(addr, true)
		}
		return err
	})
}

// answerSet is the clones origin answered for in one cycle.
type answerSet struct {
	mu  sync.Mutex
	ids map[string]bool
}

func (a *answerSet) note(queries []freshness.Query, heads []freshness.Heads) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, q := range queries {
		if i < len(heads) && heads[i].Failure == freshness.Answered {
			a.ids[q.ID] = true
		}
	}
}

func (a *answerSet) has(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ids[id]
}

// cycleSources gives one host's quick check its answers, a provider batch
// under the limiter as well, and notes which clones origin answered for.
// Its git queries run width at a time, the host's transfer limit
// (hostFetchLimit), so no more of them wait on the host's slots than it
// has.
type cycleSources struct {
	inner    freshness.Sources
	limiter  fetchLimiter
	answered *answerSet
	width    int
}

func (c *cycleSources) Batch(ctx context.Context, account string, queries []freshness.Query) []freshness.Heads {
	var heads []freshness.Heads
	err := c.limiter.run(ctx, account, false, func(ctx context.Context) error {
		heads = c.inner.Batch(ctx, account, queries)
		return nil
	})
	if err != nil || len(heads) != len(queries) {
		heads = make([]freshness.Heads, len(queries))
		for i := range heads {
			heads[i].Failure = freshness.Failed
		}
	}
	c.answered.note(queries, heads)
	return heads
}

func (c *cycleSources) Query(ctx context.Context, queries []freshness.Query) []freshness.Heads {
	heads := make([]freshness.Heads, len(queries))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(max(c.width, 1), len(queries)) {
		wg.Go(func() {
			for i := next.Add(1) - 1; i < int64(len(queries)); i = next.Add(1) - 1 {
				if answer := c.inner.Query(ctx, queries[i:i+1]); len(answer) == 1 {
					heads[i] = answer[0]
				} else {
					heads[i].Failure = freshness.Failed
				}
			}
		})
	}
	wg.Wait()
	c.answered.note(queries, heads)
	return heads
}
