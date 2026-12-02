package main

// The main window reopens at launch the host sessions it had open when it
// last quit (#523). beforeClose saves them in global.open_sessions, in the
// order the window showed their tabs and with the one on screen; the next
// launch shows this computer at once and reopens them in the background.

import (
	"fmt"
	"os"
	"slices"
	"sync"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// tabOrder is the order the main window shows its host tabs in, by session
// id. The window can drag its tabs, so it tells Go the order with
// SetTabOrder; beforeClose reads it.
type tabOrder struct {
	mu  sync.Mutex
	ids []string
}

// SetTabOrder tells Go the order the main window shows its host tabs in,
// by session id (#523). It saves nothing: beforeClose saves the open host
// sessions in this order.
func (a *App) SetTabOrder(ids []string) {
	a.tabOrder.mu.Lock()
	defer a.tabOrder.mu.Unlock()
	a.tabOrder.ids = slices.Clone(ids)
}

// openSessionsNow is what the main window shows now for its next launch:
// its open host sessions, closed tabs aside, in tab order, and the one on
// screen when it is a host. A session the window has not placed yet comes
// after the placed ones, in the order it opened. It is nil with no host
// open.
func (a *App) openSessionsNow() *config.OpenSessions {
	m := a.sessions()
	a.tabOrder.mu.Lock()
	order := slices.Clone(a.tabOrder.ids)
	a.tabOrder.mu.Unlock()
	rank := func(s *managedSession) int {
		if i := slices.Index(order, s.id); i >= 0 {
			return i
		}
		return len(order)
	}
	var hosts []*managedSession
	for _, s := range m.list() {
		if s.kind() == sessionRemote && !s.closed.Load() {
			hosts = append(hosts, s)
		}
	}
	if len(hosts) == 0 {
		return nil
	}
	slices.SortStableFunc(hosts, func(x, y *managedSession) int { return rank(x) - rank(y) })
	active := m.activeSession()
	open := &config.OpenSessions{}
	for _, s := range hosts {
		open.Hosts = append(open.Hosts, s.alias)
		if s == active {
			open.Active = s.alias
		}
	}
	return open
}

// restoreSessions reopens, once per process, the host sessions the main
// window saved at its last quit. It holds them in their saved order, so
// their tabs keep their places, and tells the window with session:held;
// a host gone from the remotes list, or one another window owns, is
// skipped. The session that was on screen connects first, the others
// right after it. When that one connects, the window shows it, unless I
// chose another session meanwhile or closed its tab; when it fails, the
// window stays on this computer.
func (a *App) restoreSessions(dial remoteDialer) {
	if !a.multiSession() || !a.restored.CompareAndSwap(false, true) {
		return
	}
	saved := a.clientPrefs().Get().OpenSessions
	if saved == nil {
		return
	}
	var held []*managedSession
	var first *managedSession
	for _, alias := range saved.Hosts {
		s, fresh, err := a.holdSession("remote:"+alias, dial)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: a host of the last session is not reopened: %s\n", userMsg(err))
			continue
		}
		if !fresh {
			continue // a launch request opened it already
		}
		held = append(held, s)
		if alias == saved.Active {
			first = s
		}
	}
	if len(held) == 0 {
		return
	}
	emit(a.newOperation(), "session:held", any(nil))
	if first != nil {
		first.remote.start()
	}
	for _, s := range held {
		if s != first {
			s.remote.start()
		}
	}
	if first == nil {
		return
	}
	select {
	case <-first.remote.attemptDone():
	case <-first.lifetime().Done():
		return
	}
	a.showRestored(first, dial)
}

// showRestored shows the restored session s once it connected, while the
// window still shows its default session and s is still open in its tab.
func (a *App) showRestored(s *managedSession, dial remoteDialer) {
	m := a.sessions()
	if s.remote.info().State != remoteConnected || s.closed.Load() {
		return
	}
	if open, ok := m.session(s.id); !ok || open != s {
		return
	}
	if m.activeSession() != m.defaultSession() {
		return
	}
	if err := a.focusSession(s.id, false, dial); err != nil {
		fmt.Fprintf(os.Stderr, "warning: the restored session is not shown: %s\n", userMsg(err))
	}
}
