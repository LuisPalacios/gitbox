package main

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// The session manager (#353, #375): the sessions a window process holds,
// keyed by session id. The process opens one from its launch flags: the
// local session with no flag, the remote session of <alias> with --remote
// <alias>. In the main window, which shows its sessions as tabs (#386,
// #389), OpenSession opens more beside it, up to maxSessions. Every call that addresses "the"
// session (a.be(), activeRemote, activeAlias) resolves it here, under the
// manager's lock.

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
	// closeOnce makes close run once, whoever closes the session first:
	// CloseSession, the end of a closed tab, an eviction or the shutdown.
	closeOnce sync.Once

	// closed is set while the session's tab is closed and the session
	// still alive (#386). closedAt and closedGen, guarded by the manager's
	// lock, say since when and which closing the expiry belongs to.
	closed    atomic.Bool
	closedAt  time.Time
	closedGen int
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
	// The window is the local session's one viewer for the life of the
	// process (#436).
	a.localSession.viewers.attach(windowViewer)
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

// applyFreshness gives the session its freshness settings f (#436). The
// local session takes them itself. A remote session sends them to its
// host's session, daemon or not, which runs the planner's tiers there; the
// window keeps the timer of the fleet checks only for a host without a
// daemon, whose daemon otherwise runs them, connected window or not
// (#247).
func (m *managedSession) applyFreshness(f config.Freshness) {
	r := m.remote
	if r == nil {
		m.local.setFreshness(f)
		return
	}
	every := f.Interval
	if r.hostSchedules() {
		every = 0
	}
	m.scheduler().setFleetInterval(every)
	if r.connected() {
		go r.pushFreshness(f.Choices)
	}
}

// setAway tells the session whether its window is in use (#436): the local
// session records it for the window's viewer, a remote session sends it to
// its host.
func (m *managedSession) setAway(away bool) {
	if r := m.remote; r != nil {
		r.reportAway(away)
		return
	}
	m.local.reportViewer(windowViewer, away)
}

// close ends the session for good: a remote session stops the checks it
// drives while its link is still up, then disconnects; every session lets
// other processes see it closed and closes its backend.
func (m *managedSession) close() { m.closeOnce.Do(m.closeNow) }

func (m *managedSession) closeNow() {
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
	// closedFor is how long a closed tab keeps its session alive; zero is
	// closedTabLifetime. Tests shorten it.
	closedFor time.Duration
}

// The cap of a window's sessions and the lifetime of a closed tab (#356):
// at most maxSessions sessions, closed tabs still alive included, and a
// closed tab keeps its session for closedTabLifetime, as long as an SSH
// master outlives its last channel (ControlPersist=600, pkg/remote/ssh.go),
// so reopening it within that time needs no new connection.
const (
	maxSessions       = 8
	closedTabLifetime = 10 * time.Minute
)

// errSessionLimit is the refusal of a session beyond the cap while no
// closed tab can make room.
func errSessionLimit() error {
	return &sessionRefusal{sessionLimit, "too many sessions are open; close one first"}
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
// second session of the same id is refused: one connection per host. A
// full manager (maxSessions, closed tabs included) makes room by closing
// its oldest closed tab for good; with none, s is refused with
// session.limit.
func (m *SessionManager) add(s *managedSession) error {
	evicted, err := m.admit(s)
	if evicted != nil {
		evicted.close()
		evicted.wait()
	}
	return err
}

// admit adds s under the lock, taking out the closed tab that makes room
// for it, which the caller closes. The evicted session's lifetime ends
// before it leaves the list, so no call reaches it after.
func (m *SessionManager) admit(s *managedSession) (*managedSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[s.id]; ok {
		return nil, errSessionOpen(s.id)
	}
	var evicted *managedSession
	if len(m.sessions) >= maxSessions {
		if evicted = m.oldestClosed(); evicted == nil {
			return nil, errSessionLimit()
		}
		evicted.endLifetime()
		m.drop(evicted.id)
	}
	m.sessions[s.id] = s
	m.order = append(m.order, s.id)
	if m.active == "" {
		m.active = s.id
	}
	return evicted, nil
}

// oldestClosed is the session whose tab closed first; nil when every tab
// is open. The caller holds the lock.
func (m *SessionManager) oldestClosed() *managedSession {
	var oldest *managedSession
	for _, id := range m.order {
		s := m.sessions[id]
		if s.closed.Load() && (oldest == nil || s.closedAt.Before(oldest.closedAt)) {
			oldest = s
		}
	}
	return oldest
}

// drop takes the session id out of the manager; when it was active, the
// default session becomes active. The caller holds the lock.
func (m *SessionManager) drop(id string) {
	delete(m.sessions, id)
	m.order = slices.DeleteFunc(m.order, func(o string) bool { return o == id })
	if m.active == id {
		m.active = m.order[0]
	}
}

// retire closes the tab of the open session id (#386): the session stays
// alive, its connection and checks running, for the closed-tab lifetime,
// then closes for good unless revive reopened it first. The default
// session has no tab to close; a session not open is not retired.
func (m *SessionManager) retire(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok || id == m.order[0] {
		return false
	}
	if m.active == id {
		m.active = m.order[0]
	}
	if s.closed.Load() {
		return true
	}
	s.closed.Store(true)
	s.closedAt = time.Now()
	s.closedGen++
	gen, after := s.closedGen, m.closedFor
	if after <= 0 {
		after = closedTabLifetime
	}
	time.AfterFunc(after, func() { m.expire(s, gen) })
	return true
}

// revive reopens the closed tab of session id, which keeps its session.
func (m *SessionManager) revive(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[id]; ok && s.closed.Load() {
		s.closed.Store(false)
		s.closedAt = time.Time{}
		s.closedGen++
	}
}

// expire closes for good the session whose tab closed, gen being that
// closing, when the tab is still closed then.
func (m *SessionManager) expire(s *managedSession, gen int) {
	m.mu.Lock()
	if m.sessions[s.id] != s || !s.closed.Load() || s.closedGen != gen {
		m.mu.Unlock()
		return
	}
	s.endLifetime()
	m.drop(s.id)
	m.mu.Unlock()
	s.close()
	s.wait()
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
	m.drop(id)
	return s, true
}

// list is every open session, closed tabs still alive included, in the
// order they opened.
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
