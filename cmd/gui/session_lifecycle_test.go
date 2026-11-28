package main

import (
	"context"
	"errors"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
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
		h.startTasks(ctx, true)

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
		for _, task := range h.tasks.snapshot() {
			names = append(names, task.Name)
		}
		slices.Sort(names)
		if !slices.Equal(names, want) {
			t.Fatalf("run %d: scheduled %v, want %v", run, names, want)
		}
		if result, err := h.tasks.runNow(taskMirrors); err != nil || result != "finished" {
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
		if _, err := h.tasks.runNow(taskMirrors); !errors.Is(err, errTaskStopped) {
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
