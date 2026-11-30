package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/freshness"
	"github.com/LuisPalacios/gitbox/pkg/freshness/probe"
	"github.com/LuisPalacios/gitbox/pkg/heal"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

const (
	localHead = "1111111111111111111111111111111111111111"
	newHead   = "2222222222222222222222222222222222222222"
)

// fakeOrigin answers the quick check like origin would, running each query
// through the session's limiter as probe.Sources does. Every clone has
// main checked out, tracking origin/main at localHead.
type fakeOrigin struct {
	mu sync.Mutex
	// heads maps a clone ID to origin's main; absent means localHead.
	heads map[string]string
	// invisible clones get a not-visible answer.
	invisible map[string]bool
	// blackhole holds the queries of these accounts until they are cancelled.
	blackhole map[string]bool
	// lastFetch maps a clone path to its FETCH_HEAD time; absent is a
	// minute ago.
	lastFetch map[string]time.Time
	batches   atomic.Int32
	queries   atomic.Int32
	// waiting counts the queries handed to Query and not yet answered, and
	// peak its highest value.
	waiting, peak atomic.Int32
	// queryDelay holds each git query that long.
	queryDelay time.Duration
	// chunks and chunkDelay make a batch take several provider requests.
	chunks     int
	chunkDelay time.Duration
}

func newFakeOrigin() *fakeOrigin {
	return &fakeOrigin{heads: map[string]string{}, invisible: map[string]bool{}, blackhole: map[string]bool{}, lastFetch: map[string]time.Time{}}
}

func (o *fakeOrigin) answer(q freshness.Query) freshness.Heads {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.invisible[q.ID] {
		return freshness.Heads{Failure: freshness.Invisible}
	}
	head := o.heads[q.ID]
	if head == "" {
		head = localHead
	}
	return freshness.Heads{Default: "main", Branches: map[string]string{"main": head}}
}

func (o *fakeOrigin) local(_ context.Context, path string) (freshness.Local, time.Time) {
	o.mu.Lock()
	defer o.mu.Unlock()
	last, ok := o.lastFetch[path]
	if !ok {
		last = time.Now().Add(-time.Minute)
	}
	return freshness.Local{OK: true, Branch: "main", UpstreamRemote: "origin", UpstreamBranch: "main", Origin: map[string]string{"main": localHead}}, last
}

func (o *fakeOrigin) sources(_ map[string]probe.Account, limiter probe.Limiter) freshness.Sources {
	return &fakeSources{o: o, limiter: limiter}
}

type fakeSources struct {
	o       *fakeOrigin
	limiter probe.Limiter
}

func (f *fakeSources) Batch(ctx context.Context, _ string, queries []freshness.Query) []freshness.Heads {
	f.o.batches.Add(1)
	out := make([]freshness.Heads, len(queries))
	for range f.o.chunks {
		select {
		case <-time.After(f.o.chunkDelay):
		case <-ctx.Done():
			for i := range out {
				out[i].Failure = freshness.TimedOut
			}
			return out
		}
	}
	for i, q := range queries {
		out[i] = f.o.answer(q)
	}
	return out
}

func (f *fakeSources) Query(ctx context.Context, queries []freshness.Query) []freshness.Heads {
	n := f.o.waiting.Add(int32(len(queries)))
	defer f.o.waiting.Add(-int32(len(queries)))
	for peak := f.o.peak.Load(); n > peak && !f.o.peak.CompareAndSwap(peak, n); peak = f.o.peak.Load() {
	}
	out := make([]freshness.Heads, len(queries))
	var wg sync.WaitGroup
	for i, q := range queries {
		wg.Go(func() {
			err := f.limiter.Run(ctx, q.Account, func(ctx context.Context) error {
				f.o.queries.Add(1)
				f.o.mu.Lock()
				hole := f.o.blackhole[q.Account]
				f.o.mu.Unlock()
				if f.o.queryDelay > 0 {
					time.Sleep(f.o.queryDelay)
				}
				if hole {
					<-ctx.Done()
					return ctx.Err()
				}
				out[i] = f.o.answer(q)
				return nil
			})
			if err != nil {
				out[i] = freshness.Heads{Failure: freshness.Failed}
			}
		})
	}
	wg.Wait()
	return out
}

// fetchLog records the fetches and the planner's jobs of a session.
type fetchLog struct {
	mu      sync.Mutex
	fetched []string // clone paths
	planned map[repoRef]int
}

func (l *fetchLog) paths() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.fetched)
}

func (l *fetchLog) priority(ref repoRef) (int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, ok := l.planned[ref]
	return p, ok
}

func (l *fetchLog) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fetched, l.planned = nil, map[repoRef]int{}
}

// watch makes hooks run the quick check against o and record into l.
func (l *fetchLog) watch(hooks *refreshHooks, o *fakeOrigin) {
	l.planned = map[repoRef]int{}
	hooks.local = o.local
	hooks.heads = o.sources
	hooks.token = func(context.Context, string) (string, error) { return "fixture-token", nil }
	hooks.fetch = func(_ context.Context, path string) (string, error) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.fetched = append(l.fetched, path)
		return "", nil
	}
	hooks.planned = func(ref repoRef, priority int) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.planned[ref] = priority
	}
}

// quickCheckApp is a session of count clones whose quick check asks o.
func quickCheckApp(t *testing.T, count int) (*App, *refreshTestEvents, *fakeOrigin, *fetchLog) {
	t.Helper()
	a, events := refreshTestApp(t, count)
	o, l := newFakeOrigin(), &fetchLog{}
	l.watch(a.refreshHooks, o)
	return a, events, o, l
}

func clonePath(a *App, repo string) string {
	src := a.cfg.Sources["source-a"]
	return status.RepoPath(a.cfg, "source-a", repo, src.Repos[repo])
}

// Every trigger of a session's fetch work reaches its planner: the clones
// the quick check proves unchanged are not fetched, a changed clone is, a
// clone past the maximum age is, and an explicit fetch always is.
func TestQuickCheck_EveryTriggerReachesThePlanner(t *testing.T) {
	changed := repoRef{"source-a", "org/repo-1"}
	cycle := func(t *testing.T, name string, run func(a *App) error) {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, events, o, l := quickCheckApp(t, 3)
				defer a.stopRefresh()
				o.heads[cloneID(changed)] = newHead
				if err := run(a); err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				if got := l.paths(); !slices.Equal(got, []string{clonePath(a, changed.Repo)}) {
					t.Fatalf("fetched %v, want only the changed clone", got)
				}
				if p, ok := l.priority(changed); !ok || p != freshness.Changed.Priority() {
					t.Fatalf("planner job = %d, %v; want the changed clone at priority %d", p, ok, freshness.Changed.Priority())
				}
				start := startFetchEvent(t, events)
				if start == nil || !start.Partial || !slices.Equal(start.Repos, []string{cloneID(changed)}) {
					t.Fatalf("fetch:allstart = %+v, want a partial run of the changed clone", start)
				}
			})
		})
	}
	cycle(t, "Fetch all", func(a *App) error { return a.fetchAllRepos() })
	// The session's fleet checks, as startTasks registers them.
	fleet := func(a *App) {
		a.sessionTasks.start(a.refreshContext(), fleetTasks(localBackend{a.localSession}.RunFleetCheck))
	}
	cycle(t, "RunTask fetch-all, as Fetch all and the startup run send it", func(a *App) error {
		fleet(a)
		defer func() { a.sessionTasks.stop(); a.sessionTasks.wait() }()
		_, err := a.RunTask(taskFetch)
		return err
	})
	cycle(t, "periodic check", func(a *App) error {
		fleet(a)
		defer func() { a.sessionTasks.stop(); a.sessionTasks.wait() }()
		a.sessionTasks.setFleetInterval(5 * time.Minute)
		time.Sleep(5*time.Minute + time.Second)
		return nil
	})
	cycle(t, "network recovery", func(a *App) error {
		var up atomic.Bool
		a.refreshHooks.dial = func(context.Context, string) error {
			if up.Load() {
				return nil
			}
			return errors.New("network is unreachable")
		}
		if err := a.fetchAllRepos(); err == nil {
			return errors.New("the cycle without network must fail")
		}
		synctest.Wait()
		up.Store(true)
		time.Sleep(networkWatchInterval + time.Second)
		return nil
	})

	t.Run("maximum age", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			a, _, o, l := quickCheckApp(t, 3)
			defer a.stopRefresh()
			old := clonePath(a, "org/repo-0")
			o.lastFetch[old] = time.Now().Add(-freshness.DefaultMaxAge - time.Minute)
			if err := a.fetchAllRepos(); err != nil {
				t.Fatal(err)
			}
			if got := l.paths(); !slices.Equal(got, []string{old}) {
				t.Fatalf("fetched %v, want only the clone past the maximum age", got)
			}
			if p, _ := l.priority(repoRef{"source-a", "org/repo-0"}); p != freshness.MaxAge.Priority() {
				t.Fatalf("priority %d, want the maximum age's %d", p, freshness.MaxAge.Priority())
			}
		})
	})

	t.Run("explicit fetch", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			a, _, _, l := quickCheckApp(t, 3)
			defer a.stopRefresh()
			// origin reports every clone unchanged; the explicit fetch runs anyway.
			a.FetchRepo("source-a", "org/repo-2")
			synctest.Wait()
			if got := l.paths(); !slices.Equal(got, []string{clonePath(a, "org/repo-2")}) {
				t.Fatalf("fetched %v, want the clone asked for", got)
			}
			if p, _ := l.priority(repoRef{"source-a", "org/repo-2"}); p != priorityExplicit {
				t.Fatalf("priority %d, want the explicit %d", p, priorityExplicit)
			}
		})
	})
}

// startFetchEvent is the payload of the last fetch:allstart: nil for a run
// of every clone.
func startFetchEvent(t *testing.T, events *refreshTestEvents) *fetchAllStartDTO {
	t.Helper()
	starts := events.named("fetch:allstart")
	if len(starts) == 0 {
		t.Fatal("no fetch:allstart")
	}
	last := starts[len(starts)-1]
	if len(last.args) == 0 {
		return nil
	}
	start, ok := last.args[0].(fetchAllStartDTO)
	if !ok {
		return nil
	}
	return &start
}

// With every clone unchanged, a check makes no git fetch, records each
// clone as verified, and sends no fetch:allstart for every clone.
func TestQuickCheck_UnchangedFleetFetchesNothingAndRecordsTheCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events, o, l := quickCheckApp(t, 4)
		defer a.stopRefresh()
		before := time.Now()
		if err := a.fetchAllRepos(); err != nil {
			t.Fatal(err)
		}
		if got := l.paths(); len(got) != 0 {
			t.Fatalf("an unchanged fleet fetched %v", got)
		}
		if got := o.queries.Load(); got != 4 {
			t.Fatalf("%d lightweight queries, want one per clone", got)
		}
		if start := startFetchEvent(t, events); start == nil || !start.Partial || len(start.Repos) != 0 {
			t.Fatalf("fetch:allstart = %+v, want a partial run of no clone", start)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		for repo := range a.cfg.Sources["source-a"].Repos {
			check := a.statusNetwork[statusRepoKey{"source-a", repo}]
			if check.refs.Before(before) || check.existence.Before(before) {
				t.Errorf("%s: the verified check is not recorded: %+v", repo, check)
			}
		}
	})
}

// The planner runs the highest priority first and never more workers on a
// host than its transfer limit.
func TestPlanner_ExplicitFetchJumpsTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 0)
		defer a.stopRefresh()
		acct := a.cfg.Accounts["account-a"]
		acct.FetchConcurrency = 1
		a.cfg.Accounts["account-a"] = acct
		a.cfg.Sources["source-a"] = config.Source{Account: "account-a"}
		cfg := a.snapshotRefreshConfig()
		release := make(chan struct{})
		var mu sync.Mutex
		var order []string
		var running, peak atomic.Int32
		job := func(name string, priority int, wait bool) *fetchJob {
			return &fetchJob{ref: repoRef{"source-a", name}, priority: priority, run: func(cancelled bool) {
				n := running.Add(1)
				defer running.Add(-1)
				if n > peak.Load() {
					peak.Store(n)
				}
				mu.Lock()
				order = append(order, name)
				mu.Unlock()
				if wait {
					<-release
				}
			}}
		}
		a.submitFetches(cfg, []*fetchJob{job("first", freshness.Changed.Priority(), true)})
		synctest.Wait()
		a.submitFetches(cfg, []*fetchJob{job("old-1", freshness.MaxAge.Priority(), false), job("old-2", freshness.MaxAge.Priority(), false)})
		a.submitFetches(cfg, []*fetchJob{job("asked", priorityExplicit, false)})
		close(release)
		synctest.Wait()
		if want := []string{"first", "asked", "old-1", "old-2"}; !slices.Equal(order, want) {
			t.Fatalf("order %v, want %v", order, want)
		}
		if peak.Load() != 1 {
			t.Fatalf("%d jobs ran at once on a host limited to 1", peak.Load())
		}
	})
}

// A host whose server accepts connections and never answers delays the
// fetches of the other hosts by at most headsQueryTimeout, and its own
// clones are skipped as unreachable for the rest of the cycle.
func TestQuickCheck_BlackholedQueryDelaysOthersAtMostTheBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events, o, l := quickCheckApp(t, 6)
		defer a.stopRefresh()
		splitFetchTestFleet(a, 3, 3)
		o.blackhole["account-1"] = true
		healthy := repoRef{"source-0", a.cfg.Sources["source-0"].RepoOrder[0]}
		o.heads[cloneID(healthy)] = newHead
		var startedAt atomic.Int64
		began := time.Now()
		fetch := a.refreshHooks.fetch
		a.refreshHooks.fetch = func(ctx context.Context, path string) (string, error) {
			startedAt.CompareAndSwap(0, int64(time.Since(began)))
			return fetch(ctx, path)
		}
		err := a.fetchAllRepos()
		if err == nil {
			t.Fatal("the blackholed clones must report failure")
		}
		if got := l.paths(); len(got) != 1 {
			t.Fatalf("fetched %v, want only the healthy host's changed clone", got)
		}
		if d := time.Duration(startedAt.Load()); d > headsQueryTimeout {
			t.Fatalf("the healthy host's fetch started after %v, past the bound %v", d, headsQueryTimeout)
		}
		if d := time.Since(began); d > headsQueryTimeout+time.Second {
			t.Fatalf("the cycle took %v; the blackholed host must not cost a fetch bound", d)
		}
		skipped := 0
		for _, e := range events.named("fetch:done") {
			if p := e.args[0].(fetchDoneDTO); p.Source == "source-1" && p.Skipped {
				skipped++
			}
		}
		if skipped != 3 {
			t.Fatalf("%d of the blackholed host's clones reported skipped, want 3", skipped)
		}
	})
}

// A host the network guard already holds down skips its queries at once.
func TestQuickCheck_DownServerCostsNoBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, o, _ := quickCheckApp(t, 2)
		defer a.stopRefresh()
		a.refreshHooks.dial = func(context.Context, string) error { return errors.New("network is unreachable") }
		began := time.Now()
		_ = a.fetchAllRepos()
		if d := time.Since(began); d >= headsQueryTimeout {
			t.Fatalf("a down server held the cycle %v", d)
		}
		if o.queries.Load() != 0 {
			t.Fatalf("%d queries went to a down server", o.queries.Load())
		}
	})
}

// On a batch-capable account, the batch answers settle existence: the
// upstream probe sends no per-repository request except for a repository
// the batch could not see.
func TestQuickCheck_BatchAnswersSettleExistence(t *testing.T) {
	var mu sync.Mutex
	var repoRequests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/repos/") {
			mu.Lock()
			repoRequests = append(repoRequests, r.URL.Path)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"full_name":"org/repo"}`))
	}))
	defer srv.Close()
	a, _, o, l := quickCheckApp(t, 4)
	defer a.stopRefresh()
	a.cfg.Accounts["account-a"] = config.Account{Provider: "github", URL: srv.URL, Username: "u", DefaultCredentialType: "token"}
	o.invisible[cloneID(repoRef{"source-a", "org/repo-3"})] = true
	if err := a.fetchAllRepos(); err != nil {
		t.Fatal(err)
	}
	if got := o.batches.Load(); got != 1 {
		t.Fatalf("%d batch requests, want one for the account", got)
	}
	if got := l.paths(); !slices.Equal(got, []string{clonePath(a, "org/repo-3")}) {
		t.Fatalf("fetched %v, want only the clone the batch could not see", got)
	}
	// The unanswered repository's fetch runs beside the existence probe and
	// settles its existence when it finishes first, so it gets at most one
	// request; the answered ones never get any.
	a.probeMu.Lock()
	swept := !a.lastProbeAt.IsZero()
	a.probeMu.Unlock()
	if !swept {
		t.Fatal("the existence sweep did not run")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(repoRequests) > 1 || (len(repoRequests) == 1 && !strings.HasSuffix(repoRequests[0], "/repos/org/repo-3")) {
		t.Fatalf("existence requests %v, want at most one, for the unanswered repository", repoRequests)
	}
}

// Mirror status and PR refresh never run more often than every five
// minutes, whatever the quick check interval.
func TestSchedulerKeepsSideChecksAtTheirMinimum(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var r taskRegistry
		t.Cleanup(func() { r.stop(); r.wait() })
		block := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
		r.start(t.Context(), []*scheduledTask{{name: taskFetch, run: block}, {name: taskMirrors, run: block}, {name: taskPRs, run: block}})
		for _, tt := range []struct{ every, side time.Duration }{
			{time.Minute, fleetSideMinInterval},
			{15 * time.Minute, 15 * time.Minute},
			{0, 0},
		} {
			r.setFleetInterval(tt.every)
			now := time.Now()
			for _, task := range r.snapshot() {
				want := tt.side
				if task.Name == taskFetch {
					want = tt.every
				}
				got := time.Duration(0)
				if task.NextAt != 0 {
					got = time.UnixMilli(task.NextAt).Sub(now).Round(time.Second)
				}
				if got != want {
					t.Errorf("interval %v: %s next in %v, want %v", tt.every, task.Name, got, want)
				}
			}
		}
	})
}

// The credential sweep of the fetch cycle runs at most every five minutes,
// and at once again after a credential edit.
func TestFetchCycleCredentialSweepCadence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _, _ := quickCheckApp(t, 1)
		defer a.stopRefresh()
		var checks atomic.Int32
		a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			checks.Add(1)
			return refreshCredentialOK()
		}
		for range 3 {
			if err := a.fetchAllRepos(); err != nil {
				t.Fatal(err)
			}
		}
		if got := checks.Load(); got != 1 {
			t.Fatalf("three quick cycles checked credentials %d times, want 1", got)
		}
		a.invalidateCredential("account-a")
		_ = a.fetchAllRepos()
		time.Sleep(credentialSweepMinInterval)
		_ = a.fetchAllRepos()
		if got := checks.Load(); got != 3 {
			t.Fatalf("after an edit and after the interval: %d checks, want 3", got)
		}
		// Every bump of a credential revision resets the throttle, such
		// as a discarded account or a reload from disk.
		a.mu.Lock()
		a.bumpCredentialRevisionLocked("account-a")
		a.mu.Unlock()
		_ = a.fetchAllRepos()
		if got := checks.Load(); got != 4 {
			t.Fatalf("after a revision bump outside invalidateCredential: %d checks, want 4", got)
		}
	})
}

// The API token is resolved once per account and reused until its
// credential revision or its credential file changes.
func TestAPITokenCache(t *testing.T) {
	a := newTestApp(withRefreshHooks(&refreshHooks{}))
	var resolved atomic.Int32
	a.refreshHooks.token = func(context.Context, string) (string, error) {
		resolved.Add(1)
		return fmt.Sprintf("token-%d", resolved.Load()), nil
	}
	ctx := t.Context()
	acct := config.Account{Provider: "github", URL: "https://example.invalid"}
	for range 3 {
		if token, _ := a.apiToken(ctx, "cache-account", acct); token != "token-1" {
			t.Fatalf("token %q, want the cached token-1", token)
		}
	}
	a.invalidateCredential("cache-account")
	if token, _ := a.apiToken(ctx, "cache-account", acct); token != "token-2" {
		t.Fatalf("after a credential edit: %q, want a new resolution", token)
	}
	path := credential.CredentialFilePath("cache-account")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	if token, _ := a.apiToken(ctx, "cache-account", acct); token != "token-3" {
		t.Fatalf("after the credential file changed: %q, want a new resolution", token)
	}
	if token, _ := a.apiToken(ctx, "cache-account", acct); token != "token-3" {
		t.Fatalf("an unchanged file: %q, want the cached token-3", token)
	}
}

// A remote window holds no planner: its host's session runs the check and
// the explicit fetch, through the host's own planner.
func TestQuickCheck_RemoteHostSessionRunsThePlanner(t *testing.T) {
	f := newSnapshotFixture(t, 3)
	o, l := newFakeOrigin(), &fetchLog{}
	changed := repoRef{"source-a", "org/repo-1"}
	o.heads[cloneID(changed)] = newHead
	link := serveRemoteWith(t, f.path, nil, func(h *headlessShell) {
		hooks := &refreshHooks{
			status: func(cfg *config.Config) []status.RepoStatus { return nil },
			heal:   func(*config.Config, string, string) heal.Report { return heal.Report{} },
			credential: func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
				return refreshCredentialOK()
			},
		}
		l.watch(hooks, o)
		// The fixture's account is GitHub: the batch needs no upstream probe.
		h.refreshHooks = hooks
	})
	if err := link.Remote.RunFleetCheck(t.Context(), taskFetch); err != nil {
		t.Fatal(err)
	}
	if got := l.paths(); len(got) != 1 || !strings.HasSuffix(got[0], "clone-1") {
		t.Fatalf("the host fetched %v, want only the changed clone", got)
	}
	if p, ok := l.priority(changed); !ok || p != freshness.Changed.Priority() {
		t.Fatalf("host planner job %d, %v", p, ok)
	}
	l.reset()
	link.Remote.FetchRepo("source-a", "org/repo-0")
	deadline := time.Now().Add(10 * time.Second)
	for len(l.paths()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := l.paths(); len(got) != 1 || !strings.HasSuffix(got[0], "clone-0") {
		t.Fatalf("the explicit fetch through the host fetched %v", got)
	}
	if p, _ := l.priority(repoRef{"source-a", "org/repo-0"}); p != priorityExplicit {
		t.Fatalf("host planner job priority %d, want explicit", p)
	}
}

// A batch of several provider requests, each under the query bound and
// together over it, gets every answer: the bound is per request.
func TestQuickCheck_BatchOfSeveralChunksGetsAllAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, o, l := quickCheckApp(t, 3)
		defer a.stopRefresh()
		a.cfg.Accounts["account-a"] = config.Account{Provider: "github", URL: "https://example.invalid", Username: "u", DefaultCredentialType: "token"}
		o.chunks, o.chunkDelay = 3, headsQueryTimeout*3/5
		if err := a.fetchAllRepos(); err != nil {
			t.Fatal(err)
		}
		if got := l.paths(); len(got) != 0 {
			t.Fatalf("fetched %v: the batch lost its answers to a bound on the whole account", got)
		}
	})
}

// No more of a host's queries wait on its transfer slots than its limit:
// the quick check hands the probe that many at a time.
func TestQuickCheck_QueriesPerHostBoundedByItsLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, o, _ := quickCheckApp(t, 10)
		defer a.stopRefresh()
		o.queryDelay = time.Second
		if err := a.fetchAllRepos(); err != nil {
			t.Fatal(err)
		}
		if got := o.queries.Load(); got != 10 {
			t.Fatalf("%d queries, want one per clone", got)
		}
		if peak := o.peak.Load(); peak != int32(fetchPerHostConcurrency) {
			t.Fatalf("%d queries waited on the host at once, want its limit %d", peak, fetchPerHostConcurrency)
		}
	})
}

// Each host resolves its own accounts' tokens beside the others, so two
// slow credential helpers cost the check one helper's time, not both.
func TestQuickCheck_TokensResolveBesideEachOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, o, l := quickCheckApp(t, 4)
		defer a.stopRefresh()
		splitFetchTestFleet(a, 2, 2)
		for _, key := range []string{"account-0", "account-1"} {
			acct := a.cfg.Accounts[key]
			acct.Provider, acct.Username = "github", "u"
			a.cfg.Accounts[key] = acct
		}
		const helper = 5 * time.Second
		a.refreshHooks.token = func(ctx context.Context, _ string) (string, error) {
			select {
			case <-time.After(helper):
				return "fixture-token", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		changed := repoRef{"source-0", a.cfg.Sources["source-0"].RepoOrder[0]}
		o.heads[cloneID(changed)] = newHead
		began := time.Now()
		var startedAt atomic.Int64
		fetch := a.refreshHooks.fetch
		a.refreshHooks.fetch = func(ctx context.Context, path string) (string, error) {
			startedAt.CompareAndSwap(0, int64(time.Since(began)))
			return fetch(ctx, path)
		}
		if err := a.fetchAllRepos(); err != nil {
			t.Fatal(err)
		}
		if len(l.paths()) != 1 {
			t.Fatalf("fetched %v, want the changed clone", l.paths())
		}
		if d := time.Duration(startedAt.Load()); d >= 2*helper {
			t.Fatalf("the first fetch started after %v: the hosts resolved their tokens one after the other", d)
		}
	})
}

// A definite "no token configured" is kept like a token, a failed lookup
// never is: a GCM failure, or a credential file that exists but gives no
// token, asks again on the next call.
func TestAPITokenCacheKeepsNoTransientError(t *testing.T) {
	a := newTestApp(withRefreshHooks(&refreshHooks{}))
	var resolved atomic.Int32
	var resolve func(context.Context, string) (string, error)
	a.refreshHooks.token = func(ctx context.Context, key string) (string, error) {
		resolved.Add(1)
		return resolve(ctx, key)
	}
	ctx := t.Context()
	t.Setenv("GIT_TOKEN", "")
	ask := func(key string, acct config.Account) int32 {
		t.Setenv(credential.EnvVarName(key), "")
		before := resolved.Load()
		for range 3 {
			if _, err := a.apiToken(ctx, key, acct); err == nil {
				t.Fatalf("%s: a failed lookup returned no error", key)
			}
		}
		return resolved.Load() - before
	}
	real := func(acct config.Account) func(context.Context, string) (string, error) {
		return func(ctx context.Context, key string) (string, error) {
			token, _, err := credential.ResolveAPITokenContext(ctx, acct, key)
			return token, err
		}
	}
	none := config.Account{Provider: "github", DefaultCredentialType: "token"}
	resolve = real(none)
	if n := ask("none-account", none); n != 1 {
		t.Errorf("no token configured: %d lookups in three calls, want 1 (kept)", n)
	}
	resolve = func(context.Context, string) (string, error) { return "", errors.New("GCM helper timed out") }
	if n := ask("gcm-account", config.Account{Provider: "github", DefaultCredentialType: "gcm"}); n != 3 {
		t.Errorf("a GCM failure: %d lookups in three calls, want 3 (never kept)", n)
	}
	path := credential.CredentialFilePath("file-account")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
	resolve = real(none)
	if n := ask("file-account", none); n != 3 {
		t.Errorf("a credential file that gives no token: %d lookups in three calls, want 3", n)
	}
}

// A config change during a cycle runs a second pass, which fetches only
// clones the run's fetch:allstart named: a clone it did not name, new or
// newly changed, waits for the next cycle.
func TestFetchCycleSecondPassKeepsTheAnnouncedClones(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events, o, l := quickCheckApp(t, 3)
		defer a.stopRefresh()
		changed := repoRef{"source-a", "org/repo-1"}
		o.heads[cloneID(changed)] = newHead
		added := filepath.Join(t.TempDir(), "clone-new")
		if err := os.MkdirAll(filepath.Join(added, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		var once sync.Once
		fetch := a.refreshHooks.fetch
		a.refreshHooks.fetch = func(ctx context.Context, path string) (string, error) {
			once.Do(func() {
				// Mid-cycle: a new clone appears and another one changes.
				o.mu.Lock()
				o.heads["source-a/org/repo-new"] = newHead
				o.heads["source-a/org/repo-2"] = newHead
				o.mu.Unlock()
				a.mu.Lock()
				src := a.cfg.Sources["source-a"]
				src.Repos["org/repo-new"] = config.Repo{CloneFolder: added}
				src.RepoOrder = append(src.RepoOrder, "org/repo-new")
				a.cfg.Sources["source-a"] = src
				a.configRevision++
				a.mu.Unlock()
			})
			return fetch(ctx, path)
		}
		if err := a.fetchAllRepos(); err != nil {
			t.Fatal(err)
		}
		want := clonePath(a, changed.Repo)
		if got := l.paths(); len(got) != 2 || got[0] != want || got[1] != want {
			t.Fatalf("fetched %v, want the announced clone in both passes and nothing else", got)
		}
		if start := startFetchEvent(t, events); start == nil || !slices.Equal(start.Repos, []string{cloneID(changed)}) {
			t.Fatalf("fetch:allstart = %+v", start)
		}
		if n := len(events.named("fetch:allstart")); n != 1 {
			t.Fatalf("%d fetch:allstart events, want 1", n)
		}
	})
}

// Closing the session runs none of the queued fetches: they end without a
// misleading "unreachable" fetch:done, and the cycle returns.
func TestPlanner_ShutdownDropsQueuedJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events, o, _ := quickCheckApp(t, 6)
		for i := range 6 {
			o.heads[cloneID(repoRef{"source-a", fmt.Sprintf("org/repo-%d", i)})] = newHead
		}
		a.refreshHooks.dial = func(ctx context.Context, _ string) error { return ctx.Err() }
		var started atomic.Int32
		a.refreshHooks.fetch = func(ctx context.Context, _ string) (string, error) {
			started.Add(1)
			<-ctx.Done()
			return "", ctx.Err()
		}
		done := make(chan error, 1)
		go func() { done <- a.fetchAllRepos() }()
		synctest.Wait()
		if got := started.Load(); got != int32(fetchPerHostConcurrency) {
			t.Fatalf("%d fetches in flight, want the host's %d", got, fetchPerHostConcurrency)
		}
		// The servers' last answers have expired, as after a long fetch:
		// a queued job that ran would connect again and fail on the close.
		a.forgetNetworkDown()
		a.stopRefresh()
		synctest.Wait()
		<-done
		if got := started.Load(); got != int32(fetchPerHostConcurrency) {
			t.Fatalf("%d fetches started after the close, want none", got-int32(fetchPerHostConcurrency))
		}
		for _, e := range events.named("fetch:done") {
			if p := e.args[0].(fetchDoneDTO); p.Skipped {
				t.Fatalf("a queued job reported %s/%s unreachable after the close", p.Source, p.Repo)
			}
		}
	})
}
