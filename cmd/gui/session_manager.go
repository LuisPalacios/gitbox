package main

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// The session manager (#353, #375): the sessions a window process holds,
// keyed by session id. The process still opens one, from its launch flags:
// the local session with no flag, the remote session of <alias> with
// --remote <alias>. Every call that addresses "the" session (a.be(),
// activeRemote, activeAlias) resolves it here, under the manager's lock.

// Session ids. The id is stable for the life of the session and names it on
// its events, except for the default session, whose events carry "" (see
// EventMetadata.Session).
const localSessionID = "local"

func remoteSessionID(alias string) string { return "remote:" + alias }

// managedSession is one session of the process: the local machine or one
// remote host, with its backend, its event stream and its periodic checks.
type managedSession struct {
	id string
	// alias names the remote host; empty in the local session.
	alias string
	// shell is the window process that shows the session.
	shell *App
	// local is the session of this machine; nil in a remote session.
	local *localSession
	// remote is the connection of a remote session; nil in the local one.
	remote *remoteSession
	// backend replaces the session's own backend in tests (App.backend).
	backend Backend
	// stream numbers and stamps the session's events. Nil is the shell's
	// stream: the default session, the one the process was launched for,
	// shares it with the window's own events, as before sessions existed.
	// The local session always emits there: it reaches its stream through
	// its shell (localSession.shell).
	stream *eventStream

	// presence is the session's owner lock (#377, session_owner.go): nil
	// until claim takes it, and when it could not be taken.
	presenceMu sync.Mutex
	presence   *config.WindowPresence

	// life is the session's lifetime: every call the dispatcher runs on
	// the session gets it, and close ends it (#378).
	lifeOnce sync.Once
	life     context.Context
	endLife  context.CancelFunc
}

// lifetime is the context of the session's life, cancelled when it closes.
func (m *managedSession) lifetime() context.Context {
	m.lifeOnce.Do(m.startLife)
	return m.life
}

// endLifetime cancels the session's lifetime: calls still running see it
// done, and the dispatcher refuses new ones.
func (m *managedSession) endLifetime() {
	m.lifeOnce.Do(m.startLife)
	m.endLife()
}

func (m *managedSession) startLife() { m.life, m.endLife = context.WithCancel(context.Background()) }

// newLocalEntry is the local session of the window process a.
func newLocalEntry(a *App) *managedSession {
	return &managedSession{id: localSessionID, shell: a, local: a.localSession}
}

// newRemoteEntry is the session of the remote alias in the window process
// a. The default session numbers its events on the window's stream; any
// other session has a stream of its own, stamped with its id.
func newRemoteEntry(a *App, alias string, isDefault bool) *managedSession {
	m := &managedSession{id: remoteSessionID(alias), alias: alias, shell: a}
	if !isDefault {
		m.stream = &eventStream{session: m.id}
	}
	return m
}

func (m *managedSession) operationStream() *eventStream {
	if m.stream == nil {
		return m.shell.operationStream()
	}
	return m.stream
}

// transport is the window's sink: every session's events reach the same
// frontend, which tells them apart by their session.
func (m *managedSession) transport() EventSink { return m.shell.transport() }

// newOperation starts an event operation on the session's stream.
func (m *managedSession) newOperation() eventOperation { return startOperation(m) }

// be is the session's backend.
func (m *managedSession) be() Backend {
	switch {
	case m.backend != nil:
		return m.backend
	case m.remote != nil:
		return m.remote.backend
	default:
		return localBackend{m.local}
	}
}

// scheduler is the registry of the session's periodic checks: the local
// session's own, or the fleet checks a window drives on a remote host.
func (m *managedSession) scheduler() *taskRegistry {
	if m.remote != nil {
		return &m.remote.tasks
	}
	return m.local.scheduler()
}

// fleetTasks are the fleet checks a window runs on the session's backend.
// A remote session's report offline while it is not connected.
func (m *managedSession) fleetTasks() []*scheduledTask {
	return fleetTasks(func(ctx context.Context, name string) error {
		if m.remote != nil && !m.remote.connected() {
			return errTaskOffline
		}
		return m.be().RunFleetCheck(ctx, name)
	})
}

// setFleetInterval applies the periodic_sync value v to the session's
// fleet checks. The daemon of a host runs them itself, connected window or
// not (#247): the window sends it the interval and keeps no timer.
func (m *managedSession) setFleetInterval(v string) {
	if m.remote != nil && m.remote.hostSchedules() {
		m.scheduler().setFleetInterval(0)
		go m.remote.pushSchedule(v)
		return
	}
	var every time.Duration
	if validPeriodicSync(v) {
		every, _ = time.ParseDuration(v)
	}
	m.scheduler().setFleetInterval(every)
}

// close ends the session for good: a remote session stops the checks it
// drives while its link is still up, then disconnects; every session lets
// other processes see it closed and closes its backend.
func (m *managedSession) close() {
	m.endLifetime()
	if r := m.remote; r != nil {
		r.tasks.shutdown()
		r.disconnect()
	}
	m.releasePresence()
	m.be().Close()
}

// wait waits for the session's checks to return once it closed.
func (m *managedSession) wait() { m.scheduler().wait() }

// SessionManager owns the sessions of one window process.
type SessionManager struct {
	mu       sync.Mutex
	sessions map[string]*managedSession
	// order lists the ids in the order the sessions opened.
	order []string
	// active is the session the window shows, and the default session the
	// existing bindings address. It is the one the process was launched
	// for until tab mode switches it.
	active string
}

// newSessionManager builds the sessions of a from its launch flags: the
// remote session of a --remote window (App.remote), the local session
// otherwise. A backend set in a test (App.backend) replaces its backend.
func newSessionManager(a *App) *SessionManager {
	m := &SessionManager{sessions: make(map[string]*managedSession)}
	s := newLocalEntry(a)
	if a.remote != nil {
		s = a.remote.session
	}
	s.backend = a.backend
	if err := m.add(s); err != nil {
		panic(err) // an empty manager takes any session
	}
	return m
}

// add opens s in the manager. The first session becomes the active one. A
// second session of the same id is refused: one connection per host.
func (m *SessionManager) add(s *managedSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[s.id]; ok {
		return errSessionOpen(s.id)
	}
	m.sessions[s.id] = s
	m.order = append(m.order, s.id)
	if m.active == "" {
		m.active = s.id
	}
	return nil
}

// activeSession is the session the window shows.
func (m *SessionManager) activeSession() *managedSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[m.active]
}

// session looks a session up by id.
func (m *SessionManager) session(id string) (*managedSession, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	return s, ok
}

// defaultSession is the session the process was launched for: the first
// one opened. Today's bindings address it (session_bindings.go), whichever
// session is active, and it stays open until the process ends.
func (m *SessionManager) defaultSession() *managedSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[m.order[0]]
}

// setActive makes the open session id the one the window shows.
func (m *SessionManager) setActive(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[id]; !ok {
		return false
	}
	m.active = id
	return true
}

// remove takes the session id out of the manager and returns it. The
// default session is never removed; when the active session goes, the
// default one becomes active.
func (m *SessionManager) remove(id string) (*managedSession, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok || id == m.order[0] {
		return nil, false
	}
	delete(m.sessions, id)
	m.order = slices.DeleteFunc(m.order, func(o string) bool { return o == id })
	if m.active == id {
		m.active = m.order[0]
	}
	return s, true
}

// list is every open session, in the order they opened.
func (m *SessionManager) list() []*managedSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*managedSession, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.sessions[id])
	}
	return out
}

// sessions is the manager of the window's sessions. It is built on first
// use, from the launch flags the process set before.
func (a *App) sessions() *SessionManager {
	a.sessionsOnce.Do(func() { a.sessionManager = newSessionManager(a) })
	return a.sessionManager
}

// activeSession is the session the window shows.
func (a *App) activeSession() *managedSession { return a.sessions().activeSession() }

// be returns the backend of the session the window shows: the local
// backend of the window's own session, or the RemoteBackend of the remote
// window's session, which answers not_connected until the connection is up.
func (a *App) be() Backend { return a.activeSession().be() }

// activeRemote is the connection of the remote session the window shows;
// nil when it shows this machine.
func (a *App) activeRemote() *remoteSession { return a.activeSession().remote }

// activeAlias is the alias of the remote the window shows; empty in the
// local window. It selects where the window geometry is stored.
func (a *App) activeAlias() string { return a.activeSession().alias }
