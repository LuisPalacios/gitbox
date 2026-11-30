package main

import (
	"context"
	"errors"
	"os"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/provider"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// settleGoroutines waits until at most want goroutines run, and returns how
// many ran last: a goroutine leaves the count only after its WaitGroup
// released the caller.
func settleGoroutines(want int) int {
	deadline := time.Now().Add(5 * time.Second)
	for {
		n := runtime.NumGoroutine()
		if n <= want || time.Now().After(deadline) {
			return n
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestSessionRestartsInOneProcess: a session starts, closes and starts
// again in the same process (#373), as a tab that reopens its session will.
// Each run does refresh work and runs its scheduled checks; each close
// stops them both and leaves no goroutine of that run behind.
func TestSessionRestartsInOneProcess(t *testing.T) {
	h := newServerApp(seedConfig(t, "gitbox.json", nil))
	h.refreshHooks = &refreshHooks{status: func(*config.Config) []status.RepoStatus { return nil }}
	want := append([]string{taskHarness}, fleetTaskNames...)
	slices.Sort(want)
	baseline := runtime.NumGoroutine()

	for run := range 3 {
		ctx, cancel := context.WithCancel(context.Background())
		h.be().Init(ctx)
		h.startTasks(true)

		// Refresh: tracked work runs until the session closes, and a sweep
		// finishes.
		if !h.goTracked(func() { <-h.refreshContext().Done() }) {
			t.Fatalf("run %d: the started session refuses refresh work", run)
		}
		select {
		case <-h.requestStatus(false, true).done:
		case <-time.After(5 * time.Second):
			t.Fatalf("run %d: the status sweep never finished", run)
		}
		// Scheduled checks: the host's tasks are registered and run.
		var names []string
		for _, task := range h.sessionTasks.snapshot() {
			names = append(names, task.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, want) {
			t.Fatalf("run %d: scheduled %v, want %v", run, names, want)
		}
		if result, err := h.sessionTasks.runNow(taskMirrors); err != nil || result != "finished" {
			t.Fatalf("run %d: mirror check = %q, %v", run, result, err)
		}
		// The positive control of the goroutine count: the run's loop and
		// its tracked worker are still there.
		if n := runtime.NumGoroutine(); n <= baseline {
			t.Fatalf("run %d: %d goroutines while running, baseline %d: the count sees nothing", run, n, baseline)
		}

		h.be().Close()
		cancel()
		if h.goTracked(func() {}) {
			t.Fatalf("run %d: the closed session accepts refresh work", run)
		}
		if _, err := h.sessionTasks.runNow(taskMirrors); !errors.Is(err, errTaskStopped) {
			t.Fatalf("run %d: a check runs after close: %v", run, err)
		}
		if n := settleGoroutines(baseline); n > baseline {
			buf := make([]byte, 1<<20)
			t.Fatalf("run %d: %d goroutines after close, baseline %d:\n%s", run, n, baseline, buf[:runtime.Stack(buf, true)])
		}
	}
}

// TestSessionRestartForgetsTheClosedRun: what a closed run learnt while it
// was cancelled does not reach the next one. Its last sweep was cancelled,
// its watcher of down servers is gone, and a load error it found may be
// fixed on disk meanwhile.
func TestSessionRestartForgetsTheClosedRun(t *testing.T) {
	path := seedConfig(t, "gitbox.json", nil)
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newServerApp(path)
	h.refreshHooks = &refreshHooks{
		status: func(*config.Config) []status.RepoStatus { return nil },
		dial:   func(context.Context, string) error { return errors.New("down") },
	}
	h.be().Init(t.Context())
	if h.cfgLoaded || h.cfgLoadError == "" {
		t.Fatalf("broken config: loaded %v, error %q", h.cfgLoaded, h.cfgLoadError)
	}
	<-h.requestStatus(false, true).done
	h.network.mu.Lock()
	h.network.down = map[string]bool{"fixture.invalid:443": true}
	h.network.mu.Unlock()
	h.watchNetwork()
	h.be().Close()
	h.network.mu.Lock()
	watching := h.network.watching
	h.network.mu.Unlock()
	if watching {
		t.Fatal("the closed run's watcher still counts as running")
	}

	if err := os.WriteFile(path, good, 0o600); err != nil {
		t.Fatal(err)
	}
	h.be().Init(t.Context())
	t.Cleanup(h.be().Close)
	if !h.cfgLoaded || h.cfgLoadError != "" {
		t.Fatalf("fixed config: loaded %v, error %q", h.cfgLoaded, h.cfgLoadError)
	}
	h.refreshMu.Lock()
	cached := h.cachedStatusConfig
	h.refreshMu.Unlock()
	if cached != nil {
		t.Fatal("the new run kept the closed run's status cache")
	}
	if got := h.downServers(); len(got) != 0 {
		t.Fatalf("the new run starts with servers down: %v", got)
	}
}

// TestSessionRestartKeepsUpdateChecks: a window's session closes and starts
// again while the window's update check keeps running (#374). The
// session's checks stop with its run and come back with the next one; the
// shell's run is the same throughout.
func TestSessionRestartKeepsUpdateChecks(t *testing.T) {
	a := windowOn(t, seedConfig(t, "gitbox.json", nil))
	a.ctx = t.Context()
	a.refreshHooks = &refreshHooks{status: func(*config.Config) []status.RepoStatus { return nil }}
	// The update check stands in for the real one, which asks GitHub. The
	// window's own wiring starts the session's checks next to it, and its
	// start of the shell's checks finds them running.
	var updates atomic.Int32
	a.tasks.start(a.ctx, []*scheduledTask{{name: taskUpdate, every: updateCheckInterval, next: time.Now().Add(updateCheckInterval),
		run: func(context.Context) error { updates.Add(1); return nil }}})
	t.Cleanup(func() { a.tasks.shutdown(); a.be().Close(); a.tasks.wait() })
	shellRun := func() *taskRun {
		a.tasks.mu.Lock()
		defer a.tasks.mu.Unlock()
		return a.tasks.run
	}
	first := shellRun()
	want := append([]string{taskHarness, taskUpdate}, fleetTaskNames...)
	slices.Sort(want)

	for run := range 3 {
		a.be().Init(a.ctx)
		a.ensureWindowTasks()
		var names []string
		for _, task := range a.GetScheduledTasks() {
			names = append(names, task.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, want) {
			t.Fatalf("run %d: the window schedules %v, want %v", run, names, want)
		}
		if result, err := a.RunTask(taskMirrors); err != nil || result != "finished" {
			t.Fatalf("run %d: mirror check = %q, %v", run, result, err)
		}

		a.be().Close()
		// RunTask starts the window's checks first: with the session closed,
		// that starts none of the session's.
		if _, err := a.RunTask(taskMirrors); !errors.Is(err, errTaskStopped) {
			t.Fatalf("run %d: a session check runs after close: %v", run, err)
		}
		if result, err := a.RunTask(taskUpdate); err != nil || result != "finished" {
			t.Fatalf("run %d: the update check after the session closed = %q, %v", run, result, err)
		}
		if got := updates.Load(); got != int32(run+1) {
			t.Fatalf("run %d: the update check ran %d times in all", run, got)
		}
		if r := shellRun(); r != first || r.ctx.Err() != nil {
			t.Fatalf("run %d: closing the session ended the shell's run", run)
		}
		for _, task := range a.tasks.snapshot() {
			if task.Name == taskUpdate && (task.NextAt == 0 || task.LastResult != "ok") {
				t.Fatalf("run %d: the update check after the session closed: %+v", run, task)
			}
		}
	}
}

// TestDaemonKeepsTheClientsFleetInterval: a host's daemon runs its
// session's fleet checks at the interval its client set (#247), and the
// session's next run keeps that interval (#374).
func TestDaemonKeepsTheClientsFleetInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newServerApp(seedConfig(t, "gitbox.json", nil))
		h.refreshHooks = &refreshHooks{status: func(*config.Config) []status.RepoStatus { return nil }}
		// With a token for the account on the host, the PR check would ask
		// the real provider. On a connection another test pooled outside the
		// bubble, synctest.Wait returns before that answer arrives (#374).
		h.prs.lister = prListerFunc(func(context.Context, string, string, string, bool) (provider.AccountPRs, error) {
			return provider.AccountPRs{Complete: true}, nil
		})
		defer h.be().Close() // a failed check leaves no run behind in the bubble
		scheduledIn := func(run int, d time.Duration) {
			t.Helper()
			view := h.be().FleetSchedule()
			if len(view) != len(fleetTaskNames) {
				t.Fatalf("run %d: the daemon schedules %+v", run, view)
			}
			for _, task := range view {
				if task.NextAt != time.Now().Add(d).UnixMilli() {
					t.Fatalf("run %d: %s is due at %d, want in %s", run, task.Name, task.NextAt, d)
				}
			}
		}
		for run := range 2 {
			h.be().Init(t.Context())
			h.startTasks(true)
			if run == 0 {
				if err := h.be().SetFreshness(config.FreshnessPrefs{PeriodicSync: "5m", MaxFetchAge: "24h", IdleSweep: "off"}); err != nil {
					t.Fatal(err)
				}
			}
			scheduledIn(run, 5*time.Minute)
			time.Sleep(5 * time.Minute)
			synctest.Wait()
			// Each check ran once on its timer; what it found in an empty
			// fixture does not matter here.
			for _, task := range h.be().FleetSchedule() {
				if task.LastResult == "" || task.LastResult == "cancelled" {
					t.Fatalf("run %d: after five minutes %s says %q", run, task.Name, task.LastResult)
				}
			}
			scheduledIn(run, 5*time.Minute)
			h.be().Close()
		}
	})
}
