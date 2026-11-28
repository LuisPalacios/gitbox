package main

import (
	"context"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/diag"
)

// headlessShell hosts a session with no window: it is what gitbox-server
// runs (#372). It embeds the session as App does, so the server reaches the
// session's state the same way, and it owns only what a session borrows
// from its process: an event stream, the sink that carries the events (the
// RPC server), the scheduler of the host's checks, and the read-only flag.
// It builds no shell part of a window: no updater, no terminals window, no
// window geometry, no diagnostics activity (TestServerBuildsNoShellParts).
type headlessShell struct {
	*localSession
	eventStream eventStream
	// events carries every event to the client; nil means nopSink.
	events EventSink
	tasks  taskRegistry
	// readOnly makes a host that changes nothing it reads. No gitbox-server
	// sets it; the contract tests set it on the side that answers only
	// reads, to prove a read never saves.
	readOnly bool
}

// newHeadlessShell builds a session on a headless shell.
func newHeadlessShell() *headlessShell {
	h := &headlessShell{localSession: &localSession{upstreamGone: make(map[string]bool)}}
	h.shell = h
	return h
}

// be is the backend of the session: always the local one.
func (h *headlessShell) be() Backend { return localBackend{h.localSession} }

// startTasks starts the host's periodic checks: tool detection, and on a
// daemon the fleet checks as well (#247). The connected window owns the
// cadence of a single session's fleet checks; no updater runs on a host.
func (h *headlessShell) startTasks(ctx context.Context, fleet bool) {
	tasks := []*scheduledTask{h.hostHarnessTask()}
	if fleet {
		tasks = append(tasks, fleetTasks(localBackend{h.localSession}.RunFleetCheck)...)
	}
	h.tasks.start(ctx, tasks)
}

func (h *headlessShell) newOperation() eventOperation  { return startOperation(h) }
func (h *headlessShell) operationStream() *eventStream { return &h.eventStream }

func (h *headlessShell) transport() EventSink {
	if h.events == nil {
		return nopSink{}
	}
	return h.events
}

func (h *headlessShell) bumpEventRevision(revision *uint64) { h.eventStream.bumpRevision(revision) }

// recordActivity drops the operation: the diagnostics activity is the
// window's.
func (h *headlessShell) recordActivity(diag.OperationCode, time.Time, time.Time, *int, string, error) {
}

func (h *headlessShell) scheduler() *taskRegistry { return &h.tasks }
func (h *headlessShell) markStartup(string)       {}
func (h *headlessShell) isReadOnly() bool         { return h.readOnly }
func (h *headlessShell) inTestMode() bool         { return false }

// fetchAllRepos runs the session's own fetch cycle.
func (h *headlessShell) fetchAllRepos() error { return h.fetchAllReposLocal() }
