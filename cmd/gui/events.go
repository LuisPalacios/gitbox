package main

import (
	"context"
	"strconv"
	"sync"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

const eventSchema = 1

type EventMetadata struct {
	Schema         int    `json:"schema"`
	ConfigRevision uint64 `json:"configRevision"`
	OperationID    string `json:"operationID"`
	Sequence       uint64 `json:"sequence"`
	Client         bool   `json:"client,omitempty"`
	// Session names the session that produced the event. "" is the
	// process's default session, the one it was launched for; any other
	// session is "local" or "remote:<alias>".
	Session string `json:"session,omitempty"`
}

type Envelope[T any] struct {
	EventMetadata
	Payload T `json:"payload"`
}

// EventSink carries events to Wails, to the RPC server, or to a test.
type EventSink interface {
	Emit(name string, payload ...any)
}

type nopSink struct{}

func (nopSink) Emit(string, ...any) {}

type eventStream struct {
	mu       sync.Mutex
	revision uint64
	sequence uint64
	next     uint64
	// session is the id this stream stamps on its events.
	session string
}

// eventHost owns an operation's events: the stream that numbers and stamps
// them, and the sink that carries them out of the process. An App is one;
// a headless shell is another (#371).
type eventHost interface {
	operationStream() *eventStream
	transport() EventSink
}

// bumpRevision increments *revision and stamps it on the stream, both under
// the stream's lock.
func (stream *eventStream) bumpRevision(revision *uint64) {
	stream.mu.Lock()
	defer stream.mu.Unlock()
	*revision++
	stream.revision = *revision
}

type eventOperation struct {
	host     eventHost
	id       string
	revision uint64
	client   bool
	session  string
}

func (a *App) newOperation() eventOperation { return startOperation(a) }

func (a *App) operationStream() *eventStream { return &a.eventStream }

// startOperation starts an event operation on the stream of host.
func startOperation(host eventHost) eventOperation {
	stream := host.operationStream()
	stream.mu.Lock()
	defer stream.mu.Unlock()
	stream.next++
	return eventOperation{host: host, id: strconv.FormatUint(stream.next, 10), revision: stream.revision, session: stream.session}
}

func (a *App) transport() EventSink {
	if a.events == nil {
		return nopSink{}
	}
	return a.events
}

func (op eventOperation) atRevision(revision uint64) eventOperation {
	op.revision = revision
	return op
}

func (op eventOperation) currentRevision() eventOperation {
	stream := op.host.operationStream()
	stream.mu.Lock()
	defer stream.mu.Unlock()
	return op.atRevision(stream.revision)
}

func emit[T any](op eventOperation, name string, payload T) {
	stream := op.host.operationStream()
	stream.mu.Lock()
	defer stream.mu.Unlock()

	stream.sequence++
	op.host.transport().Emit(name, Envelope[T]{
		EventMetadata: EventMetadata{
			Schema: eventSchema, ConfigRevision: op.revision, OperationID: op.id,
			Sequence: stream.sequence, Client: op.client || eventClass[name].Class == classLocal,
			Session: op.session,
		},
		Payload: payload,
	})
}

// currentRepoOperation advances the terminal event to the current revision
// when unrelated config edits left this operation's repository intact.
func (s *localSession) currentRepoOperation(op eventOperation, cfg *config.Config, source, repo string) eventOperation {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sameRefreshRepoLocked(cfg, source, repo) {
		return op.atRevision(s.configRevision)
	}
	return op
}

// publishCompletionStatus reports the working tree after a clone or pull,
// which the window pairs with that operation's terminal event. The
// operation and the check never hold the config lock while Git runs.
func (s *localSession) publishCompletionStatus(ctx context.Context, op eventOperation, cfg *config.Config, source, repo, path string) {
	s.publishRepoStatus(ctx, op, cfg, source, repo, path, func(op eventOperation, row StatusResult) {
		emit(op, "status:one", row)
	})
}

// publishActionStatus reports the working tree after a switch, save or
// publish. Those actions have no terminal event, so the window applies the
// row as it arrives and reloads the open clone.
func (s *localSession) publishActionStatus(ctx context.Context, op eventOperation, cfg *config.Config, source, repo, path string) {
	s.publishRepoStatus(ctx, op, cfg, source, repo, path, func(op eventOperation, row StatusResult) {
		emit(op, "status:action", row)
	})
}

func (s *localSession) publishRepoStatus(ctx context.Context, op eventOperation, cfg *config.Config, source, repo, path string, send func(eventOperation, StatusResult)) {
	if !s.sameRefreshRepo(cfg, source, repo) {
		return
	}
	probe, cancel := context.WithTimeout(ctx, healReadTimeout)
	defer cancel()
	result := status.CheckContext(probe, path)
	result.Source, result.Repo, result.Account = source, repo, cfg.Sources[source].Account
	result.ErrorMsg = userText(result.ErrorMsg)
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil || !s.sameRefreshRepoLocked(cfg, source, repo) {
		return
	}
	// A fleet sweep that overlaps the mutation may contain pre-operation
	// status. Force its next pass to read afresh and expire stale cache.
	if s.statusRun != nil {
		s.statusRun.dirty = true
	}
	s.cachedStatus, s.cachedStatusConfig = nil, nil
	send(op.atRevision(s.configRevision), toStatusResult(result))
}
