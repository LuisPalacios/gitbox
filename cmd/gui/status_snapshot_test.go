package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/freshness"
	"github.com/LuisPalacios/gitbox/pkg/heal"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

const snapshotTestWindow = 15 * time.Minute

// snapshotFixture is a config on disk with clones, and the work each
// launch of it did.
type snapshotFixture struct {
	t      *testing.T
	path   string
	mu     sync.Mutex
	fetch  []string // the clone paths fetched, in order
	checks int      // credential checks
	// row changes what the status sweep reports for a clone.
	row func(*status.RepoStatus)
	// origin, when set, answers the quick check; without it no clone's
	// refs can be read and every clone fetches.
	origin *fakeOrigin
}

func newSnapshotFixture(t *testing.T, count int) *snapshotFixture {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "git")
	repos := make(map[string]config.Repo, count)
	order := make([]string, 0, count)
	for i := range count {
		name := fmt.Sprintf("org/repo-%d", i)
		path := filepath.Join(root, fmt.Sprintf("clone-%d", i))
		if err := os.MkdirAll(filepath.Join(path, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		repos[name] = config.Repo{CloneFolder: path}
		order = append(order, name)
	}
	cfg := &config.Config{
		Version: config.CurrentVersion,
		Global:  config.GlobalConfig{Roots: []string{root}},
		Accounts: map[string]config.Account{
			"account-a": {Provider: "github", URL: "https://example.invalid", Username: "someone", Name: "Someone", Email: "someone@example.invalid", DefaultCredentialType: "token"},
		},
		Sources:     map[string]config.Source{"source-a": {Account: "account-a", Repos: repos, RepoOrder: order}},
		SourceOrder: []string{"source-a"},
	}
	f := &snapshotFixture{t: t, path: filepath.Join(dir, "gitbox.json")}
	if err := config.Save(cfg, f.path); err != nil {
		t.Fatal(err)
	}
	return f
}

// launch starts a local session on the fixture's file, as the local window
// does: with a freshness window, so it keeps its status between launches.
func (f *snapshotFixture) launch() (*App, *recordingSink) {
	f.t.Helper()
	events := &recordingSink{}
	a := newTestApp(withCfgPath(f.path), withEvents(events), withRefreshHooks(&refreshHooks{
		status: func(cfg *config.Config) []status.RepoStatus {
			var rows []status.RepoStatus
			for _, source := range cfg.OrderedSourceKeys() {
				src := cfg.Sources[source]
				for _, repo := range src.OrderedRepoKeys() {
					row := status.RepoStatus{Source: source, Repo: repo, Account: src.Account, Path: status.RepoPath(cfg, source, repo, src.Repos[repo]), State: status.Clean, Branch: "main"}
					if f.row != nil {
						f.row(&row)
					}
					rows = append(rows, row)
				}
			}
			return rows
		},
		fetch: func(_ context.Context, path string) (string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.fetch = append(f.fetch, path)
			return "", nil
		},
		heal: func(*config.Config, string, string) heal.Report { return heal.Report{} },
		credential: func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.checks++
			return refreshCredentialOK()
		},
	}))
	if f.origin != nil {
		a.refreshHooks.local = f.origin.local
		a.refreshHooks.heads = f.origin.sources
		a.refreshHooks.token = func(context.Context, string) (string, error) { return "fixture-token", nil }
	}
	a.statusFreshnessWindow = func() time.Duration { return snapshotTestWindow }
	a.startSession(context.Background())
	f.t.Cleanup(a.stopRefresh)
	return a, events
}

// work returns and forgets what the launches did so far.
func (f *snapshotFixture) work() (fetched []string, checks int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fetched, checks = f.fetch, f.checks
	f.fetch, f.checks = nil, 0
	return fetched, checks
}

func (f *snapshotFixture) snapshotPath() string { return statusSnapshotPath(f.path) }

// edit rewrites the snapshot on disk.
func (f *snapshotFixture) edit(change func(*statusSnapshot)) {
	f.t.Helper()
	data, err := os.ReadFile(f.snapshotPath())
	if err != nil {
		f.t.Fatal(err)
	}
	var snap statusSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		f.t.Fatal(err)
	}
	change(&snap)
	if err := writeStatusSnapshot(f.snapshotPath(), snap); err != nil {
		f.t.Fatal(err)
	}
}

// fullRefreshAndQuit runs a full refresh in a first launch and quits.
func (f *snapshotFixture) fullRefreshAndQuit() {
	f.t.Helper()
	a, _ := f.launch()
	if err := a.fetchAllRepos(); err != nil {
		f.t.Fatal(err)
	}
	a.closeSession()
	if _, err := os.Stat(f.snapshotPath()); err != nil {
		f.t.Fatalf("quitting kept no status: %v", err)
	}
	f.work()
}

// startFetch is the payload of the run's fetch:allstart: nil for a run of
// every clone.
func startFetch(t *testing.T, events *recordingSink) *fetchAllStartDTO {
	t.Helper()
	starts := events.named("fetch:allstart")
	if len(starts) != 1 {
		t.Fatalf("fetch:allstart sent %d times", len(starts))
	}
	if len(starts[0].args) == 0 {
		return nil
	}
	start, ok := starts[0].args[0].(fetchAllStartDTO)
	if !ok {
		t.Fatalf("fetch:allstart payload %#v", starts[0].args[0])
	}
	return &start
}

// A fresh snapshot shows its rows at once, and whether a clone fetches is
// the quick check's decision alone (#435): no clone is skipped, or
// fetched, because of the snapshot.
func TestStatusSnapshot_FreshSnapshotShowsAtOnceAndThePlannerDecides(t *testing.T) {
	f := newSnapshotFixture(t, 3)
	f.row = func(row *status.RepoStatus) {
		if row.Repo == "org/repo-1" {
			row.State, row.Behind = status.Behind, 2
		}
		if row.Repo == "org/repo-0" {
			row.State, row.Branch, row.Head, row.NoUpstream = status.NoUpstream, "(detached)", "1a2b3c4", true
		}
	}
	f.fullRefreshAndQuit()

	f.origin = newFakeOrigin()
	f.origin.heads["source-a/org/repo-2"] = newHead
	a, events := f.launch()
	snap, err := a.getStartupSnapshotLocal()
	if err != nil {
		t.Fatal(err)
	}
	if snap.StatusResume == nil || len(snap.StatusResume.Rows) != 3 {
		t.Fatalf("the fresh status is not shown at once: %+v", snap.StatusResume)
	}
	behind := snap.StatusResume.Rows[slices.IndexFunc(snap.StatusResume.Rows, func(r StatusResult) bool { return r.Repo == "org/repo-1" })]
	if behind.State != "behind" || behind.Behind != 2 || behind.CheckedAt == "" {
		t.Fatalf("the behind row lost what it showed: %+v", behind)
	}
	// A detached clone keeps the short commit id its segment shows (#569).
	detached := snap.StatusResume.Rows[slices.IndexFunc(snap.StatusResume.Rows, func(r StatusResult) bool { return r.Repo == "org/repo-0" })]
	if detached.Branch != "(detached)" || detached.Head != "1a2b3c4" || !detached.NoUpstream || behind.NoUpstream {
		t.Fatalf("the detached row lost its commit id or upstream: %+v", detached)
	}
	if err := a.fetchAllRepos(); err != nil {
		t.Fatal(err)
	}
	fetched, checks := f.work()
	if len(fetched) != 1 || !strings.HasSuffix(fetched[0], "clone-2") {
		t.Fatalf("fetched %v, want only the clone origin changed", fetched)
	}
	if checks == 0 {
		t.Fatal("credentials are not trusted from the snapshot, yet none was checked")
	}
	if start := startFetch(t, events); start == nil || !start.Partial || !slices.Equal(start.Repos, []string{"source-a/org/repo-2"}) {
		t.Fatalf("fetch:allstart = %+v, want a partial run of the changed clone", start)
	}
	// The local working trees are read again: the sweep drops the saved rows.
	if snap, _ := a.getStartupSnapshotLocal(); snap.StatusResume != nil {
		t.Fatalf("the saved rows outlived the first sweep: %+v", snap.StatusResume)
	}
}

func TestStatusSnapshot_StaleSnapshotRefreshesEverything(t *testing.T) {
	for name, age := range map[string]time.Duration{
		"older than the window": snapshotTestWindow + time.Second,
		"exactly the window":    snapshotTestWindow,
		"from the future":       -time.Hour,
	} {
		t.Run(name, func(t *testing.T) {
			f := newSnapshotFixture(t, 2)
			f.fullRefreshAndQuit()
			f.edit(func(s *statusSnapshot) { s.SavedAt = time.Now().Add(-age) })

			a, events := f.launch()
			if snap, _ := a.getStartupSnapshotLocal(); snap.StatusResume != nil {
				t.Fatalf("a stale snapshot is shown: %+v", snap.StatusResume)
			}
			if err := a.fetchAllRepos(); err != nil {
				t.Fatal(err)
			}
			if fetched, _ := f.work(); len(fetched) != 2 {
				t.Fatalf("a stale snapshot fetched %v, want every clone", fetched)
			}
			if start := startFetch(t, events); start != nil {
				t.Fatalf("fetch:allstart = %+v, want a run of every clone", start)
			}
		})
	}
}

func TestStatusSnapshot_JustInsideTheWindowIsFresh(t *testing.T) {
	f := newSnapshotFixture(t, 2)
	f.fullRefreshAndQuit()
	inside := time.Now().Add(-snapshotTestWindow + time.Minute)
	f.edit(func(s *statusSnapshot) { s.SavedAt = inside })
	a, _ := f.launch()
	if snap, _ := a.getStartupSnapshotLocal(); snap.StatusResume == nil || len(snap.StatusResume.Rows) != 2 {
		t.Fatalf("a snapshot inside the window is not shown: %+v", snap.StatusResume)
	}
}

func TestStatusSnapshot_ConfigChangeInvalidatesIt(t *testing.T) {
	f := newSnapshotFixture(t, 2)
	f.fullRefreshAndQuit()
	cfg, err := config.Load(f.path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Accounts["account-b"] = config.Account{Provider: "github", URL: "https://example.invalid", Username: "other", Name: "Other", Email: "other@example.invalid", DefaultCredentialType: "token"}
	if err := config.Save(cfg, f.path); err != nil {
		t.Fatal(err)
	}

	a, events := f.launch()
	if snap, _ := a.getStartupSnapshotLocal(); snap.StatusResume != nil {
		t.Fatalf("a snapshot of another config revision is shown: %+v", snap.StatusResume)
	}
	if err := a.fetchAllRepos(); err != nil {
		t.Fatal(err)
	}
	if fetched, _ := f.work(); len(fetched) != 2 {
		t.Fatalf("another config revision fetched %v, want every clone", fetched)
	}
	if start := startFetch(t, events); start != nil {
		t.Fatalf("fetch:allstart = %+v, want a run of every clone", start)
	}
}

func TestStatusSnapshot_ConfigChangeAfterLaunchDropsIt(t *testing.T) {
	f := newSnapshotFixture(t, 2)
	f.fullRefreshAndQuit()
	a, _ := f.launch()
	cfg, err := config.Load(f.path)
	if err != nil {
		t.Fatal(err)
	}
	delete(cfg.Sources["source-a"].Repos, "org/repo-1")
	src := cfg.Sources["source-a"]
	src.RepoOrder = []string{"org/repo-0"}
	cfg.Sources["source-a"] = src
	if err := config.Save(cfg, f.path); err != nil {
		t.Fatal(err)
	}
	if _, err := a.reloadConfigLocal(); err != nil {
		t.Fatal(err)
	}
	if snap, _ := a.getStartupSnapshotLocal(); snap.StatusResume != nil {
		t.Fatalf("the snapshot survived a config change: %+v", snap.StatusResume)
	}
	if err := a.fetchAllRepos(); err != nil {
		t.Fatal(err)
	}
	if fetched, _ := f.work(); len(fetched) != 1 {
		t.Fatalf("after a config change fetched %v, want every clone left", fetched)
	}
}

// How long ago the snapshot says a clone was checked decides nothing: an
// unchanged clone is not fetched however old its saved check, and a clone
// past the maximum fetch age is, however recent.
func TestStatusSnapshot_SavedChecksDecideNoFetch(t *testing.T) {
	f := newSnapshotFixture(t, 3)
	f.fullRefreshAndQuit()
	f.edit(func(s *statusSnapshot) {
		for i := range s.Rows {
			if s.Rows[i].Repo == "org/repo-2" {
				s.Rows[i].RefsAt = time.Now().Add(-2 * snapshotTestWindow)
			}
		}
	})
	f.origin = newFakeOrigin()
	a, events := f.launch()
	old := status.RepoPath(a.cfg, "source-a", "org/repo-0", a.cfg.Sources["source-a"].Repos["org/repo-0"])
	f.origin.lastFetch[old] = time.Now().Add(-freshness.DefaultMaxAge)
	if err := a.fetchAllRepos(); err != nil {
		t.Fatal(err)
	}
	if fetched, _ := f.work(); !slices.Equal(fetched, []string{old}) {
		t.Fatalf("fetched %v, want only the clone past the maximum age (%s)", fetched, old)
	}
	if start := startFetch(t, events); start == nil || !slices.Equal(start.Repos, []string{"source-a/org/repo-0"}) {
		t.Fatalf("fetch:allstart = %+v, want only the clone past the maximum age", start)
	}
}

func TestStatusSnapshot_HoldsNoSecret(t *testing.T) {
	const secret = "s3cr3t-t0ken"
	leak := "fatal: unable to access 'https://someone:" + secret + "@example.invalid/org/repo.git/'"
	f := newSnapshotFixture(t, 3)
	f.row = func(row *status.RepoStatus) {
		switch row.Repo {
		case "org/repo-0":
			row.State, row.ErrorMsg, row.Failure = status.Error, leak, errors.New(leak)
		case "org/repo-1":
			row.State, row.Behind, row.ErrorMsg, row.Failure = status.Behind, 1, leak, errors.New(leak)
		}
	}
	f.fullRefreshAndQuit()
	data, err := os.ReadFile(f.snapshotPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{secret, "https://", "fatal:", `"error"`, `"problem"`} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("the snapshot holds %q:\n%s", forbidden, data)
		}
	}
	var snap statusSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Rows) != 2 || slices.ContainsFunc(snap.Rows, func(r snapshotRow) bool { return r.Repo == "org/repo-0" }) {
		t.Fatalf("rows %+v, want every row but the one that failed", snap.Rows)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(f.snapshotPath())
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("the snapshot is %v, want 0600", info.Mode().Perm())
		}
	}
}

func TestStatusSnapshot_SessionWithoutWindowKeepsNothing(t *testing.T) {
	f := newSnapshotFixture(t, 1)
	a, _ := f.launch()
	a.statusFreshnessWindow = nil // a server, or a window that is not the local one
	if err := a.fetchAllRepos(); err != nil {
		t.Fatal(err)
	}
	a.closeSession()
	if _, err := os.Stat(f.snapshotPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a session without a freshness window kept its status: %v", err)
	}
}

func TestStatusSnapshot_FreshnessRule(t *testing.T) {
	now := time.Now()
	const domain = "abc"
	snap := func(age time.Duration, d string) statusSnapshot {
		return statusSnapshot{Version: statusSnapshotVersion, SavedAt: now.Add(-age), Domain: d}
	}
	for name, tc := range map[string]struct {
		snap  statusSnapshot
		fresh bool
	}{
		"just taken":            {snap(0, domain), true},
		"inside the window":     {snap(snapshotTestWindow-time.Nanosecond, domain), true},
		"exactly the window":    {snap(snapshotTestWindow, domain), false},
		"older than the window": {snap(snapshotTestWindow+time.Minute, domain), false},
		"from the future":       {snap(-time.Second, domain), false},
		"another revision":      {snap(time.Minute, "def"), false},
		"no revision":           {snap(time.Minute, ""), false},
		"another version":       {statusSnapshot{Version: statusSnapshotVersion + 1, SavedAt: now, Domain: domain}, false},
	} {
		if got := snapshotFresh(tc.snap, domain, now, snapshotTestWindow); got != tc.fresh {
			t.Errorf("%s: fresh = %v, want %v", name, got, tc.fresh)
		}
	}
	// The window follows the quick check interval, never under the floor
	// of five minutes (#436); off and unset take their own windows.
	for interval, want := range map[string]time.Duration{"off": statusFreshnessOff, "": 5 * time.Minute, "1m": statusFreshnessFloor,
		"5m": 5 * time.Minute, "30m": 30 * time.Minute, "junk": 5 * time.Minute} {
		prefs := config.ClientPrefs{PeriodicSync: interval}
		if got := statusFreshness(prefs.FreshnessFor("")); got != want {
			t.Errorf("statusFreshness(%q) = %v, want %v", interval, got, want)
		}
	}
}
