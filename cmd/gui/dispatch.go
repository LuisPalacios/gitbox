package main

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// fetchDispatcher limits transfers across bulk and individual requests: a
// transfer holds one slot of its host, at most that host's limit
// (hostFetchLimit) at once, and one of the fetchAllConcurrency global
// slots. It is the only enforcer of those limits; the fetch planner only
// orders the work. Its zero value is ready to use.
type fetchDispatcher struct {
	waiting atomic.Int64 // all hosts waiting for a transfer slot
	mu      sync.Mutex
	global  int            // global slots in use
	perHost map[string]int // host slots in use
	// freed is closed, and dropped, whenever a slot frees.
	freed chan struct{}
}

func fetchHostname(accountURL string) string {
	u, err := url.Parse(accountURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
}

// hostFetchLimit is how many transfers may run at once against host: the
// smallest fetch_concurrency among the accounts of cfg on that host, within
// the global cap, or fetchPerHostConcurrency when none of them sets one.
// An account without the setting does not count.
func hostFetchLimit(cfg *config.Config, host string) int {
	limit := 0
	if cfg != nil {
		for _, acct := range cfg.Accounts {
			if n := acct.FetchConcurrency; n > 0 && (limit == 0 || n < limit) && fetchHostname(acct.URL) == host {
				limit = n
			}
		}
	}
	if limit == 0 {
		return fetchPerHostConcurrency
	}
	return min(limit, fetchAllConcurrency)
}

// acquireFor takes a transfer slot for account, under the limit cfg sets for
// its host.
func (d *fetchDispatcher) acquireFor(ctx context.Context, cfg *config.Config, account config.Account) (func(), int, error) {
	host := fetchHostname(account.URL)
	return d.acquire(ctx, host, hostFetchLimit(cfg, host))
}

// acquire takes one of host's slots, of which limit may be in use, and then
// a global one. A transfer waiting for its host never holds a global slot.
func (d *fetchDispatcher) acquire(ctx context.Context, host string, limit int) (func(), int, error) {
	depth := int(d.waiting.Add(1) - 1)
	defer d.waiting.Add(-1)
	limit = max(limit, 1)
	d.mu.Lock()
	if d.perHost == nil {
		d.perHost = make(map[string]int)
	}
	if !d.waitLocked(ctx, func() bool { return d.perHost[host] < limit }) {
		d.mu.Unlock()
		return nil, depth, ctx.Err()
	}
	d.perHost[host]++
	if !d.waitLocked(ctx, func() bool { return d.global < fetchAllConcurrency }) {
		d.freeHostLocked(host)
		d.mu.Unlock()
		return nil, depth, ctx.Err()
	}
	d.global++
	d.mu.Unlock()
	release := sync.OnceFunc(func() {
		d.mu.Lock()
		d.global--
		d.freeHostLocked(host)
		d.mu.Unlock()
	})
	// A free slot and cancellation can both be ready.
	if err := ctx.Err(); err != nil {
		release()
		return nil, depth, err
	}
	return release, depth, nil
}

// waitLocked waits, with mu held on entry and on return, until free reports
// true. It reports false when ctx ends first.
func (d *fetchDispatcher) waitLocked(ctx context.Context, free func() bool) bool {
	for !free() {
		if d.freed == nil {
			d.freed = make(chan struct{})
		}
		freed := d.freed
		d.mu.Unlock()
		select {
		case <-freed:
		case <-ctx.Done():
			d.mu.Lock()
			return false
		}
		d.mu.Lock()
	}
	return true
}

// freeHostLocked gives back one slot of host and wakes the waiters.
func (d *fetchDispatcher) freeHostLocked(host string) {
	if d.perHost[host]--; d.perHost[host] <= 0 {
		delete(d.perHost, host)
	}
	if d.freed != nil {
		close(d.freed)
		d.freed = nil
	}
}

// repoRef identifies one configured clone across fleet operations.
type repoRef struct {
	Source string `json:"source"`
	Repo   string `json:"repo"`
}

// dispatchByHost drains host queues independently, with as many workers per
// host as its transfer limit. A busy host never takes the worker slots of
// another one. Pull all uses it; fetches go through the fetch planner.
// Transfers use fetchDispatcher to share global and per-host slots across
// overlapping runs.
func dispatchByHost(ctx context.Context, cfg *config.Config, refs []repoRef, work func(repoRef)) {
	queues := make(map[string][]repoRef)
	for _, ref := range refs {
		host := fetchHostname(cfg.Accounts[cfg.Sources[ref.Source].Account].URL)
		queues[host] = append(queues[host], ref)
	}
	var workers sync.WaitGroup
	for host, jobs := range queues {
		var next atomic.Int64
		for range min(len(jobs), hostFetchLimit(cfg, host)) {
			workers.Go(func() {
				for index := next.Add(1) - 1; index < int64(len(jobs)) && ctx.Err() == nil; index = next.Add(1) - 1 {
					work(jobs[index])
				}
			})
		}
	}
	workers.Wait()
}
