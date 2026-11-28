package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// The owner lock of a session (#377): a session is open in one window
// process at a time. Its presence (pkg/config) is the lock: exclusive, never
// waited for, dropped by the operating system when the process ends. It
// records the owner's PID and single-instance lock id, so another process
// can say where the session is open.

// ownedElsewhereError is the result of opening a session whose owner lock
// another holder keeps: another process, or another manager of this one.
// Its text names neither the host nor the owner.
type ownedElsewhereError struct {
	// session is the id of the session that could not be opened.
	session string
	// owner is what the holder recorded; zero when it recorded nothing yet
	// or let go in between.
	owner config.PresenceOwner
}

func (e *ownedElsewhereError) Error() string { return "another window has this session open" }

func (e *ownedElsewhereError) Unwrap() error { return config.ErrPresenceHeld }

// ownedRefusal is the session.owned_elsewhere refusal of OpenSession that
// keeps the owner (#388): the window formats it as the refusal, and a
// caller that hands the session over finds the owner with errors.As.
type ownedRefusal struct {
	refusal *sessionRefusal
	owned   *ownedElsewhereError
}

func refuseOwnedElsewhere(owned *ownedElsewhereError) error {
	return &ownedRefusal{&sessionRefusal{sessionOwnedElsewhere, "another window has this session open"}, owned}
}

func (e *ownedRefusal) Error() string { return e.refusal.Error() }

func (e *ownedRefusal) Unwrap() []error { return []error{e.refusal, e.owned} }

// presenceOwner is this process as the owner of its sessions. A main
// window launched with --multi-session says it opens other sessions when
// asked (#388).
func (a *App) presenceOwner() config.PresenceOwner {
	return config.PresenceOwner{PID: os.Getpid(), LockID: a.instanceLock, MultiSession: a.multiSession}
}

// claim takes the owner lock of the session in the presence folder dir, for
// owner. A session another holder owns fails with an *ownedElsewhereError.
// Claiming a session it already owns does nothing.
func (m *managedSession) claim(dir string, owner config.PresenceOwner) error {
	m.presenceMu.Lock()
	defer m.presenceMu.Unlock()
	if m.presence != nil {
		return nil
	}
	hold := func() (*config.WindowPresence, error) { return config.HoldLocal(dir, owner) }
	probe := func() (bool, config.PresenceState) { return config.LocalOpen(dir) }
	if m.alias != "" {
		hold = func() (*config.WindowPresence, error) { return config.HoldWindow(dir, m.alias, owner) }
		probe = func() (bool, config.PresenceState) { return config.WindowOpen(dir, m.alias) }
	}
	p, err := hold()
	if errors.Is(err, config.ErrPresenceHeld) {
		_, st := probe()
		return &ownedElsewhereError{session: m.id, owner: st.Owner}
	}
	if err != nil {
		return err
	}
	m.presence = p
	if m.remote != nil {
		st := m.remote.info()
		_ = p.SetState(config.PresenceState{State: st.State, Waiting: st.Waiting})
	}
	return nil
}

// recordPresence tells the other processes how the session's connection is.
// A session that holds no owner lock records nothing.
func (m *managedSession) recordPresence(state, waiting string) {
	m.presenceMu.Lock()
	defer m.presenceMu.Unlock()
	_ = m.presence.SetState(config.PresenceState{State: state, Waiting: waiting})
}

// releasePresence gives the owner lock up, so other processes see the
// session closed.
func (m *managedSession) releasePresence() {
	m.presenceMu.Lock()
	defer m.presenceMu.Unlock()
	m.presence.Release()
	m.presence = nil
}

// open opens s in the manager as its owner: it takes the session's owner
// lock in dir for owner, then adds it. A session another holder owns fails
// with an *ownedElsewhereError and is not added; a session already open in
// this manager fails as add does, its lock untouched.
func (m *SessionManager) open(s *managedSession, dir string, owner config.PresenceOwner) error {
	if _, ok := m.session(s.id); ok {
		return errSessionOpen(s.id)
	}
	if err := s.claim(dir, owner); err != nil {
		return err
	}
	if err := m.add(s); err != nil {
		s.releasePresence()
		return err
	}
	return nil
}

func errSessionOpen(id string) error { return fmt.Errorf("session %s is already open", id) }

// claimActive takes the owner lock of the session the window was launched
// for, in this machine's presence folder.
func (a *App) claimActive() error {
	return a.activeSession().claim(config.WindowsDir(a.prefsPath()), a.presenceOwner())
}
