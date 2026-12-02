package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/remote"
	"github.com/LuisPalacios/gitbox/pkg/rpc"
)

// The session dispatcher (#353, #378): the bindings that address a session
// by id. SessionCall runs a REMOTE or MIXED binding on one open session, so a
// call keeps its session when the window switches to another one while the
// call runs. ListSessions, OpenSession and CloseSession manage the sessions
// of the window; GetViewMode and SetViewMode say how the window shows them.

// sessionCode is the code of a dispatcher refusal: the window receives
// session.<code> and translates error.session.<code>.
type sessionCode string

const (
	// sessionClosed: the session is not open, or it closed while the call
	// waited.
	sessionClosed sessionCode = "closed"
	// sessionUnknown: the id names no session this window can open.
	sessionUnknown sessionCode = "unknown"
	// sessionNotDispatched: the method is not a REMOTE or MIXED binding.
	sessionNotDispatched sessionCode = "not_dispatched"
	// sessionPinned: the default session closes only with the window.
	sessionPinned sessionCode = "pinned"
	// sessionOwnedElsewhere: another window has the session open (#377).
	sessionOwnedElsewhere sessionCode = "owned_elsewhere"
	// sessionUnknownViewMode: the window received an unsupported session view.
	sessionUnknownViewMode sessionCode = "unknown_view_mode"
	// sessionLimit: the window holds maxSessions sessions and no closed tab
	// can make room (#386).
	sessionLimit sessionCode = "limit"
)

// sessionRefusal is a refusal of the dispatcher. Its text names neither a
// host nor an argument.
type sessionRefusal struct {
	Code   sessionCode
	Detail string
}

func (e *sessionRefusal) Error() string { return e.Detail }

// sessionError is the error of a call that SessionCall ran on a session. The
// window's ErrorFormatter (App.formatError) formats it the way that session
// formats its errors, whichever session the window shows by then.
type sessionError struct {
	session *managedSession
	err     error
}

func (e *sessionError) Error() string { return e.err.Error() }

func (e *sessionError) Unwrap() error { return e.err }

// sessionMethods are the methods SessionCall dispatches: the REMOTE and
// MIXED rows of methodClass, each a method of *sessionAPI.
var sessionMethods = func() map[string]bool {
	out := make(map[string]bool)
	for name, info := range methodClass {
		if info.Class != classLocal {
			out[name] = true
		}
	}
	return out
}()

// sessionWindowMethods are the LOCAL bindings whose answer is a session's
// (#386): the window drives that session's checks (RunTask) and follows its
// connection (RemoteInfo). Their App bindings answer for the default
// session; SessionCall answers for any open one.
var sessionWindowMethods = map[string]bool{"RunTask": true, "RemoteInfo": true}

// windowCall is the sessionWindowMethods binding method run on session s.
func (a *App) windowCall(s *managedSession, method string) any {
	switch method {
	case "RunTask":
		return func(name string) (string, error) { return a.runTaskOn(s, name) }
	case "RemoteInfo":
		return s.remoteInfo
	}
	return nil
}

// SessionCall runs the REMOTE or MIXED binding method on the open session
// with the positional args, decoded into the method's parameters as a
// gitbox-server decodes a request (rpc.Func). The call gets the session's
// lifetime context, and its error is formatted for that session's kind. The
// LOCAL bindings of sessionWindowMethods run on the session the same way.
func (a *App) SessionCall(session, method string, args []any) (any, error) {
	if !sessionMethods[method] && !sessionWindowMethods[method] {
		return nil, &sessionRefusal{sessionNotDispatched, "not a session method: " + method}
	}
	s, ok := a.sessions().session(session)
	if !ok {
		return nil, &sessionRefusal{sessionClosed, "the session is not open"}
	}
	ctx := s.lifetime()
	if ctx.Err() != nil {
		return nil, &sessionError{s, &sessionRefusal{sessionClosed, "the session closed"}}
	}
	params, err := json.Marshal(args)
	if err != nil {
		return nil, &sessionError{s, err}
	}
	fn := a.windowCall(s, method)
	if sessionMethods[method] {
		fn = reflect.ValueOf(a.api(s)).MethodByName(method).Interface()
	}
	out, err := rpc.Func(fn)(ctx, params)
	if err != nil {
		return nil, &sessionError{s, err}
	}
	return out, nil
}

// SessionDTO is an open session as ListSessions reports it.
type SessionDTO struct {
	// ID is "local" or "remote:<alias>".
	ID string `json:"id"`
	// Kind is "local" or "remote".
	Kind string `json:"kind"`
	// Alias names the remote host; empty for the local session.
	Alias string `json:"alias,omitempty"`
	// State is the connection's: connecting, installing, connected,
	// failed or disconnected. The local session is always connected.
	State string `json:"state"`
	// Capabilities is what the session offers the window.
	Capabilities SessionCapabilities `json:"capabilities"`
	// Closed is true while the session's tab is closed and the session
	// still alive (#386): OpenSession reopens it as it is.
	Closed bool `json:"closed,omitempty"`
	// Active is true for the session the window shows, as ListSessions
	// reports it (#523).
	Active bool `json:"active,omitempty"`
}

func (m *managedSession) dto() SessionDTO {
	d := SessionDTO{ID: m.id, Kind: "local", Alias: m.alias, State: remoteConnected, Capabilities: m.capabilities(), Closed: m.closed.Load()}
	if m.kind() == sessionRemote {
		d.Kind = "remote"
	}
	if m.remote != nil {
		d.State = m.remote.info().State
	}
	return d
}

// ListSessions returns the open sessions in the order they opened, closed
// tabs still alive included.
func (a *App) ListSessions() []SessionDTO {
	m := a.sessions()
	list := m.list()
	active := m.activeSession()
	out := make([]SessionDTO, 0, len(list))
	for _, s := range list {
		d := s.dto()
		d.Active = s == active
		out = append(out, d)
	}
	return out
}

// OpenSession makes the session id the one the window shows, and opens it
// first when it is not open: "remote:<alias>" opens the remote host of the
// window's remotes list and connects it in the background, as its owner
// (#377). The local session opens only as the default session of a window
// launched without --remote. A session the window does not hold yet opens
// only in a window with tabs (multiSession); a closed tab still alive
// reopens as it is. Beyond maxSessions the oldest closed tab closes for
// good to make room; with none, the open fails with session.limit.
func (a *App) OpenSession(id string) (SessionDTO, error) {
	if !a.opensHere(id) {
		return SessionDTO{}, &sessionRefusal{sessionUnknown, "this window cannot open that session"}
	}
	return a.openSession(id, dialSSH)
}

// MultiSessionEnabled is true when the window may open sessions beside its
// default one, each in its own tab (multiSession).
func (a *App) MultiSessionEnabled() bool { return a.multiSession() }

// multiSession reports whether the window opens sessions beside its default
// one. The main window shows them as tabs or through the session pill.
func (a *App) multiSession() bool { return a.windowMode == "" }

// openSession is OpenSession with the dialer of a new remote session.
func (a *App) openSession(id string, dial remoteDialer) (SessionDTO, error) {
	m := a.sessions()
	if s, ok := m.session(id); ok {
		m.revive(id)
		m.setActive(id)
		return s.dto(), nil
	}
	s, fresh, err := a.holdSession(id, dial)
	if err != nil {
		return SessionDTO{}, err
	}
	if fresh {
		s.remote.start()
	} else {
		// Another call opened it meanwhile: show that one.
		m.revive(id)
	}
	m.setActive(id)
	return s.dto(), nil
}

// holdSession opens the remote session id beside the window's sessions,
// as its owner, with its checks running, but neither connects it nor shows
// it: the caller starts its connection (#523). fresh is false when another
// call opened the session meanwhile, which holdSession then returns.
func (a *App) holdSession(id string, dial remoteDialer) (s *managedSession, fresh bool, err error) {
	m := a.sessions()
	alias, ok := strings.CutPrefix(id, "remote:")
	if !ok || !remote.ValidAlias(alias) {
		return nil, false, &sessionRefusal{sessionUnknown, "this window cannot open that session"}
	}
	if _, ok := findRemote(a.freshPrefs().Remotes, alias); !ok {
		return nil, false, &remoteError{remoteUnknownAlias, "this remote is not configured on this computer"}
	}
	s = newRemoteEntry(a, alias, false)
	r := openRemoteSession(s)
	r.dial = dial
	if err := m.open(s, config.WindowsDir(a.prefsPath()), a.presenceOwner()); err != nil {
		s.close()
		if other, raced := m.session(id); raced {
			return other, false, nil
		}
		// The refusal keeps the owner, where a caller hands the session
		// over (#388).
		if owned, ok := errors.AsType[*ownedElsewhereError](err); ok {
			return nil, false, refuseOwnedElsewhere(owned)
		}
		if errors.Is(err, config.ErrPresenceHeld) {
			return nil, false, &sessionRefusal{sessionOwnedElsewhere, "another window has this session open"}
		}
		return nil, false, err
	}
	a.syncTaskInterval()
	s.startTasks(s.lifetime())
	return s, true, nil
}

// CloseSession closes the open session id for good: calls still running on
// it see its lifetime end, its checks stop and its connection ends. Closing
// a session that is not open does nothing; the default session closes only
// with the window. In a window with tabs it closes the session's tab
// instead: the session stays alive for closedTabLifetime, then closes for
// good, unless OpenSession reopens it first.
func (a *App) CloseSession(id string) error {
	m := a.sessions()
	if m.defaultSession().id == id {
		return &sessionRefusal{sessionPinned, "this session closes with the window"}
	}
	if a.multiSession() {
		m.retire(id)
		return nil
	}
	return a.endSession(id)
}

// EndSession closes the open session id for good, whatever the view: its
// connection ends at once, with no closed-tab lifetime. The ✕ of a host's
// tab calls it (#474), so the tab disconnects as it closes; the pill keeps
// CloseSession. Ending a session that is not open does nothing; the
// default session ends only with the window.
func (a *App) EndSession(id string) error {
	if a.sessions().defaultSession().id == id {
		return &sessionRefusal{sessionPinned, "this session closes with the window"}
	}
	return a.endSession(id)
}

// endSession removes the session id, ends its lifetime and waits for it.
func (a *App) endSession(id string) error {
	s, ok := a.sessions().remove(id)
	if !ok {
		return nil
	}
	s.close()
	s.wait()
	return nil
}

// Session views of the main window.
const (
	viewTabs = config.SessionViewTabs
	viewPill = config.SessionViewPill
)

type viewMode struct {
	mu   sync.Mutex
	mode string
}

// loadViewMode starts the window in the saved view (global.session_view).
func (a *App) loadViewMode(saved string) {
	a.view.mu.Lock()
	defer a.view.mu.Unlock()
	a.view.mode = config.SessionViewOf(saved)
}

// ViewModeDTO is the view of the window's sessions, as GetViewMode reports
// it.
type ViewModeDTO struct {
	// Mode is the view the window shows now: tabs or pill. It is
	// empty in a window that only ever has its own session (a remote
	// window or the terminals manager).
	Mode string `json:"mode"`
	// Saved is the configured view, including in an auxiliary window.
	Saved string `json:"saved"`
}

// GetViewMode reports the view the window shows its sessions in and the
// one saved for the next launch.
func (a *App) GetViewMode() ViewModeDTO {
	a.view.mu.Lock()
	defer a.view.mu.Unlock()
	dto := ViewModeDTO{Saved: config.SessionViewOf(a.clientPrefs().Get().SessionView)}
	if a.windowMode == "" {
		dto.Mode = config.SessionViewOf(a.view.mode)
	}
	return dto
}

// SetViewMode saves the selected view and tells the main window to switch
// immediately. Selecting tabs omits global.session_view from the file.
func (a *App) SetViewMode(mode string) error {
	if mode != viewTabs && mode != viewPill {
		return &sessionRefusal{sessionUnknownViewMode, "unknown view mode"}
	}
	saved := mode
	if mode == viewTabs {
		saved = ""
	}
	a.view.mu.Lock()
	if err := a.clientPrefs().Update(func(p *config.ClientPrefs) { p.SessionView = saved }); err != nil {
		a.view.mu.Unlock()
		return err
	}
	changed := a.multiSession() && config.SessionViewOf(a.view.mode) != mode
	if changed {
		a.view.mode = mode
	}
	a.view.mu.Unlock()
	if changed {
		emit(a.newOperation(), "session:view", mode)
	}
	return nil
}
