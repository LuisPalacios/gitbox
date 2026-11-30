package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/heal"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// sweepDisk is what the idle sweep reads of each clone in a test: its last
// fetch time and its lock. Every clone starts fetched two hours ago, past
// the default idle age, and a fetch makes it fresh.
type sweepDisk struct {
	mu     sync.Mutex
	last   map[string]time.Time
	locked map[string]bool
	// hold, when set for a path, blocks that clone's fetch until closed.
	hold map[string]chan struct{}
	// running and peak count the fetches in flight.
	running, peak atomic.Int32
}

func (d *sweepDisk) read(path string) (time.Time, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	last, ok := d.last[path]
	if !ok {
		last = time.Now().Add(-2 * time.Hour)
	}
	return last, d.locked[path]
}

func (d *sweepDisk) setLocked(path string, locked bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.locked[path] = locked
}

// sweepApp is a window session of count clones whose idle sweep reads d and
// whose fetches l records.
func sweepApp(t *testing.T, count int) (*App, *refreshTestEvents, *sweepDisk, *fetchLog) {
	t.Helper()
	a, events, d, l, _ := sweepAppWithOrigin(t, count)
	return a, events, d, l
}

// sweepAppWithOrigin is sweepApp with the origin its quick check asks.
func sweepAppWithOrigin(t *testing.T, count int) (*App, *refreshTestEvents, *sweepDisk, *fetchLog, *fakeOrigin) {
	t.Helper()
	a, events, o, l := quickCheckApp(t, count)
	d := &sweepDisk{last: map[string]time.Time{}, locked: map[string]bool{}, hold: map[string]chan struct{}{}}
	a.refreshHooks.sweepRead = d.read
	record := a.refreshHooks.fetch
	a.refreshHooks.fetch = func(ctx context.Context, path string) (string, error) {
		n := d.running.Add(1)
		defer d.running.Add(-1)
		for peak := d.peak.Load(); n > peak && !d.peak.CompareAndSwap(peak, n); peak = d.peak.Load() {
		}
		d.mu.Lock()
		hold := d.hold[path]
		d.mu.Unlock()
		if hold != nil {
			<-hold
		}
		time.Sleep(time.Second) // a fetch takes time: room for an overlap
		d.mu.Lock()
		d.last[path] = time.Now()
		d.mu.Unlock()
		return record(ctx, path)
	}
	a.sessions() // the window becomes the local session's viewer
	return a, events, d, l, o
}

func sweepPaths(a *App, repos ...int) []string {
	var out []string
	for _, i := range repos {
		out = append(out, clonePath(a, fmt.Sprintf("org/repo-%d", i)))
	}
	return out
}

// While the window is away the sweep fetches every clone, one at a time,
// in fleet order, at the idle sweep's priority, with background events and
// no Fetch all run. A clone fetched within the idle age waits; past it, the
// sweep goes round again from where it stopped.
func TestIdleSweep_FetchesEveryCloneOneAtATimeWhileAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events, d, l := sweepApp(t, 3)
		defer a.stopRefresh()
		setAway(a, true)
		synctest.Wait()
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if got, want := l.paths(), sweepPaths(a, 0, 1, 2); !slices.Equal(got, want) {
			t.Fatalf("swept %v, want %v", got, want)
		}
		if peak := d.peak.Load(); peak != 1 {
			t.Errorf("%d fetches ran at once, want one", peak)
		}
		for i := range 3 {
			if p, _ := l.priority(repoRef{"source-a", fmt.Sprintf("org/repo-%d", i)}); p != freshness.IdleSweep.Priority() {
				t.Errorf("clone %d planned at priority %d, want the idle sweep's %d", i, p, freshness.IdleSweep.Priority())
			}
		}
		for _, name := range []string{"fetch:start", "fetch:done"} {
			for _, e := range events.named(name) {
				var background bool
				switch dto := e.args[0].(type) {
				case fetchEventDTO:
					background = dto.Background
				case fetchDoneDTO:
					background = dto.Background
				}
				if !background {
					t.Errorf("%s %+v is not a background event", name, e.args[0])
				}
			}
		}
		if n := len(events.named("fetch:allstart")); n != 0 {
			t.Errorf("the sweep sent %d fetch:allstart, want none", n)
		}

		l.reset()
		time.Sleep(30 * time.Minute)
		synctest.Wait()
		if got := l.paths(); len(got) != 0 {
			t.Fatalf("swept %v within the idle age", got)
		}
		time.Sleep(freshness.DefaultIdleAge)
		synctest.Wait()
		if got := l.paths(); len(got) == 0 || got[0] != sweepPaths(a, 0)[0] {
			t.Fatalf("past the idle age the sweep fetched %v, want it to start again after the last clone", got)
		}
	})
}

// Coming back stops the sweep before its next fetch. The fetch in flight
// finishes in the background, and an explicit fetch of another clone runs
// meanwhile instead of waiting for it.
func TestIdleSweep_StopsWhenBackAndTheFetchInFlightFinishes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, d, l := sweepApp(t, 3)
		defer a.stopRefresh()
		first := sweepPaths(a, 0)[0]
		release := make(chan struct{})
		d.hold[first] = release
		setAway(a, true)
		synctest.Wait() // the first sweep fetch waits on release
		setAway(a, false)
		a.FetchRepo("source-a", "org/repo-2")
		time.Sleep(5 * time.Second)
		synctest.Wait()
		if got := l.paths(); !slices.Equal(got, sweepPaths(a, 2)) {
			t.Fatalf("while the sweep fetch was held: fetched %v, want the explicit fetch alone", got)
		}
		close(release)
		time.Sleep(5 * time.Second)
		synctest.Wait()
		time.Sleep(3 * time.Hour)
		synctest.Wait()
		if got, want := l.paths(), sweepPaths(a, 2, 0); !slices.Equal(got, want) {
			t.Fatalf("fetched %v, want the explicit fetch and the one sweep fetch that was in flight, nothing after", got)
		}
	})
}

// A clone with a git lock file is skipped and retried later; the sweep
// fetches the others meanwhile.
func TestIdleSweep_SkipsALockedCloneAndRetriesIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, d, l := sweepApp(t, 3)
		defer a.stopRefresh()
		locked := sweepPaths(a, 1)[0]
		d.setLocked(locked, true)
		setAway(a, true)
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if got, want := l.paths(), sweepPaths(a, 0, 2); !slices.Equal(got, want) {
			t.Fatalf("swept %v, want every clone but the locked one", got)
		}
		d.setLocked(locked, false)
		time.Sleep(freshness.SweepRetry + 5*time.Second)
		synctest.Wait()
		if got, want := l.paths(), sweepPaths(a, 0, 2, 1); !slices.Equal(got, want) {
			t.Fatalf("after the lock went: swept %v, want the clone retried", got)
		}
	})
}

// With the idle sweep off, or the quick check Off, no sweep runs. With the
// quick check Off nothing automatic runs at all, not even the fetch cycle
// after a server comes back, while a manual fetch still works.
func TestIdleSweep_OffAndQuickCheckOff(t *testing.T) {
	for name, prefs := range map[string]config.FreshnessPrefs{
		"sweep off":       {PeriodicSync: "5m", MaxFetchAge: "24h", IdleSweep: "off"},
		"quick check off": {PeriodicSync: "off", MaxFetchAge: "24h", IdleSweep: "on"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, _, _, l := sweepApp(t, 2)
				defer a.stopRefresh()
				f, err := prefs.Resolve()
				if err != nil {
					t.Fatal(err)
				}
				a.localSession.setFreshness(f)
				setAway(a, true)
				time.Sleep(3 * time.Hour)
				synctest.Wait()
				if got := l.paths(); len(got) != 0 {
					t.Fatalf("swept %v", got)
				}
				a.FetchRepo("source-a", "org/repo-1")
				time.Sleep(5 * time.Second)
				synctest.Wait()
				if got := l.paths(); !slices.Equal(got, sweepPaths(a, 1)) {
					t.Fatalf("a manual fetch fetched %v", got)
				}
			})
		})
	}

	t.Run("network recovery with the quick check off", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			a, _, _, l := sweepApp(t, 2)
			defer a.stopRefresh()
			off, _ := config.FreshnessPrefs{PeriodicSync: "off", MaxFetchAge: "24h", IdleSweep: "on"}.Resolve()
			a.localSession.setFreshness(off)
			var up atomic.Bool
			a.refreshHooks.dial = func(context.Context, string) error {
				if up.Load() {
					return nil
				}
				return errors.New("network is unreachable")
			}
			if err := a.fetchAllRepos(); err == nil {
				t.Fatal("the cycle without network must fail")
			}
			synctest.Wait()
			l.reset()
			up.Store(true)
			time.Sleep(networkWatchInterval + time.Second)
			synctest.Wait()
			if got := l.paths(); len(got) != 0 {
				t.Fatalf("the recovery fetched %v with the quick check off", got)
			}
			if a.sessionTasks.fleetEvery != 0 {
				t.Errorf("fleet interval %v with the quick check off", a.sessionTasks.fleetEvery)
			}
			if err := a.fetchAllRepos(); err != nil {
				t.Fatalf("manual Fetch all: %v", err)
			}
		})
	})
}

// A sweep fetch that changes origin's refs refreshes the list; one that
// changes nothing costs no status sweep.
func TestIdleSweep_UpdatesTheListWhenRefsChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, d, _ := sweepApp(t, 2)
		defer a.stopRefresh()
		changed := sweepPaths(a, 1)[0]
		var mu sync.Mutex
		heads := map[string]string{}
		a.refreshHooks.local = func(_ context.Context, path string) (freshness.Local, time.Time) {
			mu.Lock()
			defer mu.Unlock()
			head := heads[path]
			if head == "" {
				head = localHead
			}
			last, _ := d.read(path)
			return freshness.Local{OK: true, Branch: "main", UpstreamRemote: "origin", UpstreamBranch: "main", Origin: map[string]string{"main": head}}, last
		}
		fetch := a.refreshHooks.fetch
		a.refreshHooks.fetch = func(ctx context.Context, path string) (string, error) {
			if path == changed {
				mu.Lock()
				heads[path] = newHead
				mu.Unlock()
			}
			return fetch(ctx, path)
		}
		var sweeps atomic.Int32
		statusOf := a.refreshHooks.status
		a.refreshHooks.status = func(cfg *config.Config) []status.RepoStatus {
			sweeps.Add(1)
			return statusOf(cfg)
		}
		setAway(a, true)
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if n := sweeps.Load(); n != 1 {
			t.Fatalf("%d status sweeps after two sweep fetches, one of them changing refs; want one", n)
		}
	})
}

// The host rule: a session with no viewer is away; a viewer that attaches
// is active until it says otherwise; every attached viewer must be away.
func TestAwayTracker(t *testing.T) {
	var tr awayTracker
	if !tr.isAway() {
		t.Fatal("no viewer: want away")
	}
	detachA := tr.attach("a")
	if tr.isAway() {
		t.Fatal("a viewer that just attached counts as active")
	}
	if tr.report("nobody", true) || !tr.report("a", true) || tr.report("a", true) {
		t.Fatal("report: an unattached viewer changes nothing, and only a change reports true")
	}
	if !tr.isAway() {
		t.Fatal("every viewer away: want away")
	}
	detachB := tr.attach("b")
	if tr.isAway() {
		t.Fatal("connecting a window counts as activity")
	}
	tr.report("b", true)
	again := tr.attach("a") // a reconnect of a is active again
	if tr.isAway() {
		t.Fatal("a reattached viewer is active")
	}
	again()
	detachA()
	if !tr.isAway() {
		t.Fatal("after a left, b alone is away")
	}
	detachB()
	detachB()
	if !tr.isAway() {
		t.Fatal("no viewer left: want away")
	}
}

// A remote host's session runs the sweep in its own planner: with no
// window attached it sweeps; an attached client stops it until it says it
// is away, over SetClientAway.
func TestIdleSweep_RemoteHostSession(t *testing.T) {
	f := newSnapshotFixture(t, 2)
	var mu sync.Mutex
	var fetched []string
	last := map[string]time.Time{}
	var host *headlessShell
	link := serveRemoteWith(t, f.path, nil, func(h *headlessShell) {
		host = h
		h.refreshHooks = &refreshHooks{
			status: func(cfg *config.Config) []status.RepoStatus { return nil },
			heal:   func(*config.Config, string, string) heal.Report { return heal.Report{} },
			// A fetch writes FETCH_HEAD: a clone fetched now is not due
			// again within the idle age.
			sweepRead: func(path string) (time.Time, bool) {
				mu.Lock()
				defer mu.Unlock()
				return last[path], false
			},
			credential: func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
				return refreshCredentialOK()
			},
			fetch: func(_ context.Context, path string) (string, error) {
				mu.Lock()
				defer mu.Unlock()
				fetched = append(fetched, path)
				last[path] = time.Now()
				return "", nil
			},
		}
	})
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(fetched)
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	// A client attaches and is active: the settings it sends start nothing.
	detach := host.attachViewer("client-a")
	prefs := config.FreshnessPrefs{PeriodicSync: "15m", MaxFetchAge: "6h", IdleSweep: "on"}
	if err := link.Remote.SetFreshness(prefs); err != nil {
		t.Fatal(err)
	}
	if got := host.freshness(); got.Choices != prefs || got.Settings.MaxAge != 6*time.Hour {
		t.Fatalf("the host session holds %+v, want the settings sent", got)
	}
	time.Sleep(200 * time.Millisecond)
	if n := count(); n != 0 {
		t.Fatalf("the host swept %d clones while its client was active", n)
	}
	if err := link.Remote.SetFreshness(config.FreshnessPrefs{PeriodicSync: "2m", MaxFetchAge: "6h", IdleSweep: "on"}); err == nil {
		t.Fatal("the host took a quick check interval no window offers")
	}
	// The client says it is away: the host sweeps.
	if err := link.Remote.SetClientAway("client-a", true); err != nil {
		t.Fatal(err)
	}
	waitFor("the sweep while the client is away", func() bool { return count() > 0 })
	waitFor("both clones swept", func() bool { return count() >= 2 })
	// Swept clones are fresh: the sweep goes quiet instead of fetching them
	// again, or spinning on them.
	time.Sleep(300 * time.Millisecond)
	if n := count(); n != 2 {
		t.Fatalf("the host fetched %d times, want each clone once within the idle age", n)
	}
	// The client leaves: with no window attached the host still counts as
	// away, and a clone that becomes old again is swept.
	detach()
	mu.Lock()
	for path := range last {
		last[path] = time.Now().Add(-2 * time.Hour)
	}
	mu.Unlock()
	host.kickSweep()
	waitFor("the sweep with no client", func() bool { return count() >= 4 })
}

// A daemon keeps the last settings a window sent across a restart, and
// ignores a file that does not hold valid ones, with a line in its log.
func TestDaemonKeepsFreshnessAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	var log bytes.Buffer
	first := &localSession{}
	keepDaemonFreshness(first, dir, &log)
	prefs := config.FreshnessPrefs{PeriodicSync: "1m", MaxFetchAge: "12h", IdleSweep: "off"}
	if err := (localBackend{first}).SetFreshness(prefs); err != nil {
		t.Fatal(err)
	}
	if err := (localBackend{first}).SetFreshness(config.FreshnessPrefs{PeriodicSync: "1m", MaxFetchAge: "48h", IdleSweep: "on"}); err == nil {
		t.Fatal("the daemon took an invalid maximum age")
	}
	again := &localSession{}
	keepDaemonFreshness(again, dir, &log)
	if got := again.freshness(); got.Choices != prefs || got.Interval != time.Minute || got.Settings.IdleSweep {
		t.Fatalf("after a restart the daemon holds %+v, want %+v", got, prefs)
	}
	if again.sessionTasks.fleetEvery != time.Minute {
		t.Errorf("after a restart the fleet interval is %v, want 1m", again.sessionTasks.fleetEvery)
	}

	path := filepath.Join(dir, daemonFreshnessName)
	if err := os.WriteFile(path, []byte(`{"periodicSync":"7m","maxFetchAge":"24h","idleSweep":"on"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	log.Reset()
	broken := &localSession{}
	keepDaemonFreshness(broken, dir, &log)
	if got := broken.freshness(); got.Choices != defaultFreshness().Choices {
		t.Errorf("an invalid file was applied: %+v", got.Choices)
	}
	if !strings.Contains(log.String(), "ignoring "+daemonFreshnessName) {
		t.Errorf("log %q, want a line about the ignored file", log.String())
	}
}

// The window's setters save the session's own choice through the same
// Resolve every host uses, and refuse what Settings does not offer.
func TestFreshnessBindings(t *testing.T) {
	path := seedConfig(t, "gitbox.json", func(c *config.Config) { c.Global.PeriodicSync = "30m" })
	a := newPrefsApp(fileBackend(t, path), path)
	if got := a.GetFreshness(); got.Choices != (config.FreshnessPrefs{PeriodicSync: "30m", MaxFetchAge: config.DefaultMaxFetchAge, IdleSweep: config.DefaultIdleSweep}) || got.Off {
		t.Fatalf("GetFreshness = %+v: an existing periodic_sync keeps its interval, the rest default", got)
	}
	for _, err := range []error{a.SetMaxFetchAge("6h"), a.SetIdleSweep("off"), a.SetPeriodicSync("1m")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, err := range []error{a.SetMaxFetchAge("2d"), a.SetIdleSweep("maybe"), a.SetPeriodicSync("2m"), a.SetMaxFetchAge("")} {
		if err == nil {
			t.Error("an invalid choice was saved")
		}
	}
	g := loadConfig(t, path).Global
	if g.Local == nil || g.Local.MaxFetchAge != "6h" || g.Local.IdleSweep != "off" || g.Local.PeriodicSync != "1m" || g.PeriodicSync != "30m" {
		t.Fatalf("saved local %+v, general %q", g.Local, g.PeriodicSync)
	}
	if f := a.localSession.freshness(); f.Interval != time.Minute || f.Settings.MaxAge != 6*time.Hour || f.Settings.IdleSweep {
		t.Errorf("the session runs %+v, want the saved choices", f)
	}
}

// Every ConfigDTO a session's window gets carries that session's
// freshness, resolved by Go: the frontend decodes no empty value.
func TestConfigCarriesTheSessionFreshness(t *testing.T) {
	path := seedConfig(t, "gitbox.json", func(c *config.Config) {
		c.Global.Local = &config.SessionPrefs{PeriodicSync: "off", MaxFetchAge: "6h"}
	})
	a := newPrefsApp(fileBackend(t, path), path)
	dto, err := a.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	f := dto.Freshness
	if f == nil || !f.Off || f.Choices.PeriodicSync != "off" || f.Choices.MaxFetchAge != "6h" ||
		!slices.Equal(f.PeriodicSyncChoices, config.PeriodicSyncChoices) || !slices.Equal(f.MaxFetchAgeChoices, config.MaxFetchAgeChoices) ||
		!slices.Equal(f.IdleSweepChoices, config.IdleSweepChoices) {
		t.Fatalf("the config's freshness = %+v", f)
	}
	if err := a.SetPeriodicSync("1m"); err != nil {
		t.Fatal(err)
	}
	if dto, _ := a.GetConfig(); dto.Freshness == nil || dto.Freshness.Off || dto.Freshness.Choices.PeriodicSync != "1m" {
		t.Fatalf("after SetPeriodicSync(1m) the config's freshness = %+v", dto.Freshness)
	}
}

// The terminals and Remote hosts windows run no worker: their away state
// reaches no session, so their local session never sweeps.
func TestWindowAwayOnlyFromWorkerWindows(t *testing.T) {
	for _, mode := range []string{"terminals", "remotes"} {
		a := newTestApp(withWindowMode(mode))
		a.sessions()
		setAway(a, true)
		if a.localSession.viewers.isAway() {
			t.Errorf("the %s window made its local session away", mode)
		}
	}
	a := newTestApp()
	defer a.stopRefresh()
	a.sessions()
	setAway(a, true)
	if !a.localSession.viewers.isAway() {
		t.Error("positive control: the main window's away state reaches its local session")
	}
}

// With every due clone's server down, the sweep runs no fetch and waits
// out the retry instead of asking for the next clone again at once.
func TestIdleSweep_UnreachableServersDoNotSpin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events, d, l := sweepApp(t, 3)
		defer a.stopRefresh()
		a.refreshHooks.dial = func(context.Context, string) error { return errors.New("network is unreachable") }
		var reads atomic.Int32
		read := d.read
		stuck := make(chan struct{})
		defer close(stuck)
		a.refreshHooks.sweepRead = func(path string) (time.Time, bool) {
			if reads.Add(1) > 1000 {
				<-stuck // a spinning sweep stops here, and the test fails below
			}
			return read(path)
		}
		setAway(a, true)
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		// Each round reads every clone once, and the job reads its clone
		// once more: about four reads per clone and retry.
		if n := reads.Load(); n > 200 {
			t.Fatalf("%d clone reads in ten minutes with every server down: the sweep spins", n)
		}
		if got := l.paths(); len(got) != 0 {
			t.Fatalf("fetched %v with every server down", got)
		}
		if n := len(events.named("fetch:done")) + len(events.named("fetch:start")); n != 0 {
			t.Fatalf("%d fetch events for clones skipped before git ran, want none", n)
		}
	})
}

// A clone the fetch path refuses before git runs (an unsafe setting in its
// config) costs at most one background event per retry period.
func TestIdleSweep_RefusedCloneEmitsOncePerRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events, _, l := sweepApp(t, 1)
		defer a.stopRefresh()
		finding := git.TrustFinding{Key: git.TrustHooksPath, Scope: git.ScopeLocal}
		var heals atomic.Int32
		stuck := make(chan struct{})
		defer close(stuck)
		a.refreshHooks.heal = func(*config.Config, string, string) heal.Report {
			if heals.Add(1) > 1000 {
				<-stuck // a spinning sweep stops here, and the test fails below
			}
			return heal.Report{Warnings: []string{finding.Warning()}, Trust: []git.TrustFinding{finding}}
		}
		setAway(a, true)
		time.Sleep(5*freshness.SweepRetry + 30*time.Second)
		synctest.Wait()
		if got := l.paths(); len(got) != 0 {
			t.Fatalf("git fetched %v for a refused clone", got)
		}
		done := events.named("fetch:done")
		if len(done) == 0 || len(done) > 6 {
			t.Fatalf("%d fetch:done events in five retry periods, want one per period", len(done))
		}
	})
}

// awayStamp numbers the window's reports in tests, as the frontend's clock
// does.
var awayStamp atomic.Int64

func setAway(a *App, away bool) { a.SetWindowAway(away, float64(awayStamp.Add(1))) }

// A report older than the last one changes nothing: binding calls may run
// in any order.
func TestSetWindowAwayIgnoresAnOlderReport(t *testing.T) {
	a := newTestApp()
	defer a.stopRefresh()
	a.SetWindowAway(true, 20)
	a.SetWindowAway(false, 10)
	if !a.isWindowAway() || !a.localSession.viewers.isAway() {
		t.Fatal("an older report undid a newer one")
	}
	a.SetWindowAway(false, 30)
	if a.isWindowAway() || a.localSession.viewers.isAway() {
		t.Fatal("a newer report was ignored")
	}
}

// A remote session sends its host the away states one at a time, in order,
// and ends with the latest; a new connection sends an away state again.
func TestRemoteAwayReachesTheHostInOrder(t *testing.T) {
	a := newTestApp()
	r := openRemoteSession(newRemoteEntry(a, "box", false))
	r.state.State = remoteConnected
	var mu sync.Mutex
	var sent []bool
	gate := make(chan struct{})
	first := true
	r.awaySend = func(_ string, away bool) error {
		mu.Lock()
		wait := first
		first = false
		sent = append(sent, away)
		mu.Unlock()
		if wait {
			<-gate // the first call is slow: later changes queue behind it
		}
		return nil
	}
	r.reportAway(true)
	r.reportAway(false)
	r.reportAway(true)
	r.reportAway(false)
	r.reportAway(true)
	close(gate)
	idle := func() bool {
		r.awayMu.Lock()
		defer r.awayMu.Unlock()
		return !r.sending
	}
	deadline := time.Now().Add(5 * time.Second)
	for !idle() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	mu.Lock()
	got := slices.Clone(sent)
	mu.Unlock()
	if len(got) == 0 || got[len(got)-1] != true || len(got) > 2 {
		t.Fatalf("sent %v, want the first state and then only the latest", got)
	}
	// A new connection starts active on the host: the away window says so again.
	r.awayMu.Lock()
	r.hostAway = false
	r.awayGen++
	r.awayMu.Unlock()
	r.sendAway()
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sent)
		mu.Unlock()
		if n == len(got)+1 && idle() {
			break
		}
		time.Sleep(time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sent) != len(got)+1 || !sent[len(sent)-1] {
		t.Fatalf("after a reconnect sent %v, want the away state once more", sent)
	}
}

// A Fetch all that joins a fetch of the idle sweep already in flight
// reports the clone's result itself, without the background mark, so the
// run counts the clone and its failure.
func TestFetchAllJoiningASweepFetchReportsTheClone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events, d, _, o := sweepAppWithOrigin(t, 2)
		defer a.stopRefresh()
		first := sweepPaths(a, 0)[0]
		release := make(chan struct{})
		d.hold[first] = release
		fetch := a.refreshHooks.fetch
		a.refreshHooks.fetch = func(ctx context.Context, path string) (string, error) {
			out, _ := fetch(ctx, path)
			return out, errors.New("could not read from remote repository")
		}
		o.heads[cloneID(repoRef{"source-a", "org/repo-0"})] = newHead
		setAway(a, true)
		synctest.Wait() // the sweep's fetch of clone 0 is held
		ran := make(chan error, 1)
		go func() { ran <- a.fetchAllRepos() }()
		synctest.Wait() // the run's fetch of clone 0 joined the sweep's
		close(release)
		<-ran
		synctest.Wait()
		var visible, background int
		for _, e := range events.named("fetch:done") {
			done, ok := e.args[0].(fetchDoneDTO)
			if !ok || done.Repo != "org/repo-0" {
				continue
			}
			if done.Background {
				background++
				continue
			}
			visible++
			if done.Error == "" {
				t.Errorf("the run's fetch:done %+v lost the failure", done)
			}
		}
		if background != 1 || visible != 1 {
			t.Fatalf("clone 0: %d background and %d visible fetch:done, want one of each", background, visible)
		}
	})
}

// A per-session server halts its sweep before its one client leaves: the
// end of the connection starts no fetch that Close would kill.
func TestServeSessionEndStartsNoSweep(t *testing.T) {
	f := newSnapshotFixture(t, 2)
	h := newServerApp(f.path)
	h.refreshHooks = &refreshHooks{
		status:    func(cfg *config.Config) []status.RepoStatus { return nil },
		sweepRead: func(string) (time.Time, bool) { return time.Time{}, false },
		fetch:     func(context.Context, string) (string, error) { return "", nil },
	}
	serveSession(h, "client-a", "", strings.NewReader(""), io.Discard, io.Discard)
	h.sweep.mu.Lock()
	defer h.sweep.mu.Unlock()
	if h.sweep.starts != 0 {
		t.Fatalf("the end of the session started %d sweeps", h.sweep.starts)
	}
	if !h.sweep.halted {
		t.Fatal("the session ended with its sweep not halted")
	}
}

// A daemon writes its file only when the choices change, and under the
// same lock as the session's own copy: after concurrent changes the file
// holds what the session runs.
func TestDaemonFreshnessFileFollowsMemory(t *testing.T) {
	dir := t.TempDir()
	s := &localSession{}
	keepDaemonFreshness(s, dir, io.Discard)
	path := filepath.Join(dir, daemonFreshnessName)
	prefs := config.FreshnessPrefs{PeriodicSync: "5m", MaxFetchAge: "12h", IdleSweep: "off"}
	if err := (localBackend{s}).SetFreshness(prefs); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, first.ModTime().Add(-time.Hour), first.ModTime().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := (localBackend{s}).SetFreshness(prefs); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.Stat(path); !again.ModTime().Equal(first.ModTime().Add(-time.Hour)) {
		t.Error("the same choices were written again")
	}

	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			choice := config.FreshnessPrefs{PeriodicSync: config.PeriodicSyncChoices[i%len(config.PeriodicSyncChoices)],
				MaxFetchAge: config.MaxFetchAgeChoices[i%len(config.MaxFetchAgeChoices)], IdleSweep: "off"}
			_ = (localBackend{s}).SetFreshness(choice)
		})
	}
	wg.Wait()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk config.FreshnessPrefs
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	if onDisk != s.freshness().Choices {
		t.Fatalf("the file holds %+v, the session runs %+v", onDisk, s.freshness().Choices)
	}
}

// Back after an away stretch, the sweep picks no clone that becomes due
// again: the smoke of #436 aged every FETCH_HEAD while the window was in
// use and saw them all swept.
func TestIdleSweep_BackPicksNoNewlyDueClone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, d, l := sweepApp(t, 3)
		defer a.stopRefresh()
		setAway(a, true)
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if got := l.paths(); len(got) != 3 {
			t.Fatalf("away: swept %v, want every clone", got)
		}
		setAway(a, false)
		if a.localSession.viewers.isAway() {
			t.Fatal("the back report did not reach the local session")
		}
		l.reset()
		d.mu.Lock()
		for _, path := range sweepPaths(a, 0, 1, 2) {
			d.last[path] = time.Now().Add(-2 * time.Hour)
		}
		d.mu.Unlock()
		a.localSession.kickSweep() // whatever wakes the sweep, it must stay idle
		time.Sleep(3 * time.Hour)
		synctest.Wait()
		if got := l.paths(); len(got) != 0 {
			t.Fatalf("back in the window: swept %v", got)
		}
	})
}
