package main

import (
	"context"
	"maps"
	"sync"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/freshness"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// The idle sweep (#436): while nobody uses the session (awayTracker) and
// its settings turn it on, it fetches every clone in full, one at a time,
// in fleet order, starting after the last clone it fetched. Which clone is
// next is pkg/freshness's decision (NextSweep), from what the disk says:
// the last fetch time and the git lock files. Each fetch is one planner
// request at the lowest priority (freshness.IdleSweep), so it runs on the
// one fetch path behind everything else the planner holds. Its events are
// background ones, and it starts no new fetch once somebody is back.

// idleSweep is the state of a session's idle sweep.
type idleSweep struct {
	mu sync.Mutex
	// running is set while the sweep's goroutine lives.
	running bool
	// wake tells the goroutine that its inputs changed.
	wake chan struct{}
	// cursor is the clone it fetched last: the next round starts after it.
	cursor string
	// skipped holds when the sweep last took each clone and no fetch ran,
	// so pkg/freshness holds it back for SweepRetry instead of the sweep
	// taking it again at once.
	skipped map[string]time.Time
	// halted is set for good when the host's session is ending
	// (haltSweep), and starts counts the sweeps begun, for tests.
	halted bool
	starts int
}

// haltSweep stops the sweep for good, before a host's session ends: a
// viewer that leaves then starts no fetch the shutdown would kill, which
// could leave a git lock behind.
func (s *localSession) haltSweep() {
	s.sweep.mu.Lock()
	s.sweep.halted = true
	s.sweep.mu.Unlock()
	s.kickSweep() // a sweep waiting for its next clone sees it and returns
}

// sweepWanted reports whether the sweep should run: it is on and nobody
// uses the session.
func (s *localSession) sweepWanted() bool {
	return s.freshnessSettings().IdleSweep && s.viewers.isAway()
}

// kickSweep tells the sweep its inputs changed, and starts it when it
// should run and does not.
func (s *localSession) kickSweep() {
	w := &s.sweep
	w.mu.Lock()
	if w.wake == nil {
		w.wake = make(chan struct{}, 1)
	}
	select {
	case w.wake <- struct{}{}:
	default:
	}
	if w.running || w.halted || !s.sweepWanted() {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.starts++
	w.mu.Unlock()
	if !s.goTracked(s.runSweep) {
		w.mu.Lock()
		w.running = false
		w.mu.Unlock()
	}
}

// runSweep fetches one clone after another while the sweep should run, and
// waits when none is due. It returns when the sweep should no longer run or
// the refresh run closes.
func (s *localSession) runSweep() {
	w := &s.sweep
	ctx := s.refreshContext()
	for {
		w.mu.Lock()
		wake := w.wake
		select {
		case <-wake: // this round sees every change made before it
		default:
		}
		if ctx.Err() != nil || w.halted || !s.sweepWanted() {
			w.running = false
			w.mu.Unlock()
			return
		}
		after := w.cursor
		w.mu.Unlock()

		cfg, revision := s.refreshSnapshot()
		clones := configuredClones(cfg)
		next := freshness.NextSweep(time.Now(), s.freshnessSettings(), s.readSweepClones(cfg, clones), after)
		if next.ID == "" {
			var due <-chan time.Time
			if next.Wait > 0 {
				due = time.After(next.Wait)
			}
			select {
			case <-ctx.Done():
			case <-wake:
			case <-due:
			}
			continue
		}
		w.mu.Lock()
		w.cursor = next.ID
		w.mu.Unlock()
		for _, ref := range clones {
			if cloneID(ref) == next.ID {
				var fetched bool
				done := make(chan struct{})
				s.submitFetches(cfg, []*fetchJob{s.sweepJob(ctx, cfg, revision, ref, &fetched, done)})
				<-done // one fetch at a time; a job that does not run closes it too
				w.mu.Lock()
				if w.skipped == nil {
					w.skipped = map[string]time.Time{}
				}
				if fetched {
					delete(w.skipped, next.ID)
				} else {
					w.skipped[next.ID] = time.Now()
				}
				w.mu.Unlock()
				break
			}
		}
	}
}

// sweepRead reads what the sweep needs of one clone: the last fetch time
// and whether it holds a git lock. A clone it cannot read counts as locked,
// so the sweep leaves it alone.
func (s *localSession) sweepRead(path string) (time.Time, bool) {
	if s.refreshHooks != nil && s.refreshHooks.sweepRead != nil {
		return s.refreshHooks.sweepRead(path)
	}
	last, err := git.LastFetchTime(path)
	if err != nil {
		last = time.Time{}
	}
	locked, err := git.HasLockFile(path)
	return last, locked || err != nil
}

// readSweepClones is the fleet as the sweep sees it, in fleet order.
func (s *localSession) readSweepClones(cfg *config.Config, clones []repoRef) []freshness.SweepClone {
	out := make([]freshness.SweepClone, len(clones))
	for i, ref := range clones {
		path := status.RepoPath(cfg, ref.Source, ref.Repo, cfg.Sources[ref.Source].Repos[ref.Repo])
		out[i].ID = cloneID(ref)
		out[i].LastFetch, out[i].Locked = s.sweepRead(path)
	}
	s.sweep.mu.Lock()
	defer s.sweep.mu.Unlock()
	for i := range out {
		out[i].Skipped = s.sweep.skipped[out[i].ID]
	}
	return out
}

// sweepJob is the planner request that fetches ref for the sweep. It does
// nothing, and emits nothing, once somebody is back, while the clone holds a
// lock, or while its server is down. It sets *fetched when a fetch wrote
// the clone's FETCH_HEAD; otherwise, as when the fetch path refused the
// clone before git ran or git failed, the sweep holds the clone back for
// freshness.SweepRetry. When the fetch changed the clone's remote-tracking
// refs, the list gets a fresh status; an unchanged clone costs no status
// sweep.
func (s *localSession) sweepJob(ctx context.Context, cfg *config.Config, revision uint64, ref repoRef, fetched *bool, done chan<- struct{}) *fetchJob {
	return &fetchJob{ref: ref, priority: freshness.IdleSweep.Priority(), run: func(cancelled bool) {
		defer close(done)
		s.sweep.mu.Lock()
		halted := s.sweep.halted
		s.sweep.mu.Unlock()
		if cancelled || halted || !s.sweepWanted() {
			return
		}
		src := cfg.Sources[ref.Source]
		repo := src.Repos[ref.Repo]
		path := status.RepoPath(cfg, ref.Source, ref.Repo, repo)
		last, locked := s.sweepRead(path)
		if locked || !s.reachable(ctx, serverAddr(cfg.Accounts[src.Account])) {
			return
		}
		read := s.cloneReader()
		before, _ := read(ctx, path)
		_ = s.fetchOne(cfg, revision, ref.Source, ref.Repo, nil, true)
		now, _ := s.sweepRead(path)
		*fetched = now.After(last)
		after, _ := read(ctx, path)
		if repo.FetchAllRemotes || before.OK != after.OK || !maps.Equal(before.Origin, after.Origin) {
			s.requestStatus(true, true)
		}
	}}
}
