package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	taskFetch   = "fetch-all"
	taskMirrors = "mirror-status"
	taskPRs     = "pr-refresh"
	taskUpdate  = "update-check"
	taskHarness = "harness-detect"
)

var (
	errTaskUnknown = errors.New("unknown background task")
	errTaskStopped = errors.New("background checks are stopped")
	errTaskOffline = errors.New("remote window is disconnected")
	errTaskPartial = errors.New("background check was incomplete")
)

// ScheduledTaskDTO is a snapshot. Times are Unix milliseconds; zero means
// the task has no scheduled start (disabled or already in flight).
type ScheduledTaskDTO struct {
	Name       string `json:"name"`
	NextAt     int64  `json:"nextAt"`
	InFlight   bool   `json:"inFlight"`
	LastResult string `json:"lastResult"`
}

type scheduledTask struct {
	name   string
	every  time.Duration
	next   time.Time
	busy   bool
	result string
	run    func(context.Context) error
}

// taskRegistry schedules periodic checks. A window's shell has one for the
// process-wide work (App.tasks: the update check), and each session one for
// its own (localSession.sessionTasks, #374). It runs them in runs: start
// opens one, stop ends it, and a later start opens the next with fresh tasks
// once every goroutine of the previous run has returned (#373), so a session
// that closes and starts again gets its checks back. shutdown ends the host:
// a window's checks never start again after it closes.
type taskRegistry struct {
	mu         sync.Mutex
	run        *taskRun // the current run, or the last one; nil before the first start
	tasks      []*scheduledTask
	fleetEvery time.Duration
	ended      bool
}

// taskRun is one run of the registry: its context, its wake-up channel and
// the goroutines it started, the loop and each task in flight.
type taskRun struct {
	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}
	wg     sync.WaitGroup
}

// start opens a run with tasks. It does nothing while a run is active, after
// shutdown, or once ctx ended: a session's checks start on its run's context
// (#374), so a start that races the session's close opens nothing. After
// stop it first waits for the previous run to return.
func (r *taskRegistry) start(ctx context.Context, tasks []*scheduledTask) {
	r.mu.Lock()
	prev := r.run
	if r.ended || (prev != nil && prev.ctx.Err() == nil) {
		r.mu.Unlock()
		return
	}
	r.mu.Unlock()
	if prev != nil {
		// A cancelled run launches nothing more, so nothing adds to its
		// group while this waits.
		prev.wg.Wait()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended || r.run != prev || ctx.Err() != nil {
		return // shut down meanwhile, another start won, or ctx ended
	}
	run := &taskRun{wake: make(chan struct{}, 1)}
	run.ctx, run.cancel = context.WithCancel(ctx)
	r.run = run
	r.tasks = tasks
	r.setFleetIntervalLocked(r.fleetEvery)
	run.wg.Go(func() { r.loop(run) })
}

// signal wakes the loop of the current run. The caller holds mu.
func (r *taskRegistry) signal() {
	if r.run == nil {
		return
	}
	select {
	case r.run.wake <- struct{}{}:
	default:
	}
}

func (r *taskRegistry) loop(run *taskRun) {
	for {
		r.mu.Lock()
		if run.ctx.Err() != nil {
			r.mu.Unlock()
			return
		}
		var earliest time.Time
		now := time.Now()
		for _, t := range r.tasks {
			if t.busy || t.next.IsZero() {
				continue
			}
			if !t.next.After(now) {
				r.launch(run, t, nil)
			} else if earliest.IsZero() || t.next.Before(earliest) {
				earliest = t.next
			}
		}
		r.mu.Unlock()
		var tick <-chan time.Time
		var timer *time.Timer
		if !earliest.IsZero() {
			timer = time.NewTimer(time.Until(earliest))
			tick = timer.C
		}
		select {
		case <-run.ctx.Done():
		case <-run.wake:
		case <-tick:
		}
		if timer != nil {
			timer.Stop()
		}
	}
}

// launch reserves the task under mu. Its next period starts when the work
// finishes, including any time spent waiting on the host's response.
func (r *taskRegistry) launch(run *taskRun, t *scheduledTask, done chan<- error) {
	t.busy, t.next = true, time.Time{}
	run.wg.Go(func() {
		err := t.run(run.ctx)
		r.mu.Lock()
		t.busy = false
		switch {
		case run.ctx.Err() != nil:
			t.result = "cancelled"
		case errors.Is(err, errTaskOffline):
			t.result = "offline"
		case err != nil:
			t.result = "failed"
		default:
			t.result = "ok"
		}
		if run.ctx.Err() == nil && t.every > 0 {
			t.next = time.Now().Add(t.every)
		}
		r.signal()
		r.mu.Unlock()
		if done != nil {
			done <- err
		}
	})
}

// runNow shares the same reservation as a timer tick. A second caller
// learns that a run is active without adding another pass to a queue.
func (r *taskRegistry) runNow(name string) (string, error) {
	r.mu.Lock()
	run := r.run
	if run == nil || run.ctx.Err() != nil {
		r.mu.Unlock()
		return "", errTaskStopped
	}
	for _, t := range r.tasks {
		if t.name != name {
			continue
		}
		if t.busy {
			r.mu.Unlock()
			return "already-running", nil
		}
		done := make(chan error, 1)
		r.launch(run, t, done)
		r.mu.Unlock()
		select {
		case err := <-done:
			return "finished", err
		case <-run.ctx.Done():
			return "", run.ctx.Err()
		}
	}
	r.mu.Unlock()
	return "", errTaskUnknown
}

func (r *taskRegistry) setFleetInterval(every time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fleetEvery = every
	r.setFleetIntervalLocked(every)
	r.signal()
}

// setFleetIntervalLocked gives the fleet checks the quick check interval
// every. Mirror status and PR refresh keep their own cadence, never
// shorter than fleetSideMinInterval (#435).
func (r *taskRegistry) setFleetIntervalLocked(every time.Duration) {
	for _, t := range r.tasks {
		interval := every
		switch t.name {
		case taskFetch:
		case taskMirrors, taskPRs:
			if every > 0 {
				interval = max(every, fleetSideMinInterval)
			}
		default:
			continue
		}
		if t.every == interval {
			continue
		}
		t.every, t.next = interval, time.Time{}
		if interval > 0 && !t.busy {
			t.next = time.Now().Add(interval)
		}
	}
}

// stop ends the current run: it cancels the run's context, so its tasks
// stop and nothing more launches. A later start opens the next run.
func (r *taskRegistry) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run != nil {
		r.run.cancel()
	}
}

// shutdown stops the registry for good: the host is closing, and no later
// start opens a run.
func (r *taskRegistry) shutdown() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ended = true
	if r.run != nil {
		r.run.cancel()
	}
}

// wait returns once every goroutine of the current or last run returned.
// Call it after stop or shutdown.
func (r *taskRegistry) wait() {
	r.mu.Lock()
	run := r.run
	r.mu.Unlock()
	if run != nil {
		run.wg.Wait()
	}
}

// busy reports whether a task is running.
func (r *taskRegistry) busy() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.tasks {
		if t.busy {
			return true
		}
	}
	return false
}

func (r *taskRegistry) snapshot() []ScheduledTaskDTO {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]ScheduledTaskDTO, 0, len(r.tasks))
	for _, t := range r.tasks {
		s := ScheduledTaskDTO{Name: t.name, InFlight: t.busy, LastResult: t.result}
		if !t.next.IsZero() {
			s.NextAt = t.next.UnixMilli()
		}
		out = append(out, s)
	}
	return out
}
