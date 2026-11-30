package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// Hand-off between the window processes of this machine (#388). A session
// is open in one process at a time, its owner (#377). A process asked for a
// session another one owns starts the owner's launch arguments with
// --open-session <id>: the launch reaches the owner's single-instance lock,
// and the owner shows that session and comes to the front. The process that
// asked opens nothing, so this machine never holds two connections to the
// same host.

// The flag of a hand-off launch: --open-session <id> asks the process that
// receives it to show the session id.
const openSessionFlag = "--open-session"

// The single-instance lock ids of the window processes. A test-mode window
// takes the id with testLockSuffix, so it coexists with a production one.
const (
	mainLock         = "com.luispalacios.gitbox"
	remoteLockPrefix = mainLock + ".remote."
	remotesLock      = mainLock + ".remotes"
	testLockSuffix   = ".test"
)

// remoteUserLockPrefix comes before the hex of an alias with a user
// (#485). It does not start with remoteLockPrefix.
const remoteUserLockPrefix = mainLock + ".remote-user."

func withTestSuffix(id string, test bool) string {
	if test {
		return id + testLockSuffix
	}
	return id
}

// mainLockID is the lock of the main window.
func mainLockID(test bool) string { return withTestSuffix(mainLock, test) }

// remoteLockID is the lock of the window of the remote alias. On Linux a
// Wails lock becomes a D-Bus name, which takes no '@', so an alias with a
// user (#485) is spelled in hex under a prefix of its own.
func remoteLockID(alias string, test bool) string {
	if strings.Contains(alias, "@") {
		return withTestSuffix(remoteUserLockPrefix+hex.EncodeToString([]byte(alias)), test)
	}
	return withTestSuffix(remoteLockPrefix+alias, test)
}

// remotesLockID is the lock of the Remote hosts window.
func remotesLockID(test bool) string { return withTestSuffix(remotesLock, test) }

// ownerArgs are the launch arguments that reach the single-instance lock of
// owner: a plain launch for the main window, and --remote <alias> for the
// window of a remote. A process reaches only owners of its own mode, test
// or not, since it reads only their presence. False when the lock is no
// window this build knows.
func (a *App) ownerArgs(owner config.PresenceOwner) ([]string, bool) {
	id := owner.LockID
	if id == mainLockID(a.testMode) {
		args := []string{}
		if a.testMode {
			args = append(args, "--test-mode")
		}
		return args, true
	}
	if enc, ok := strings.CutPrefix(id, remoteUserLockPrefix); ok {
		if a.testMode {
			enc, ok = strings.CutSuffix(enc, testLockSuffix)
		}
		alias, err := hex.DecodeString(enc)
		if !ok || err != nil || !strings.Contains(string(alias), "@") || !config.ValidRemoteAlias(string(alias)) {
			return nil, false
		}
		return remoteWindowArgs(string(alias), a.testMode, a.cfgPath), true
	}
	alias, ok := strings.CutPrefix(id, remoteLockPrefix)
	if ok && a.testMode {
		alias, ok = strings.CutSuffix(alias, testLockSuffix)
	}
	if !ok || !config.ValidRemoteAlias(alias) {
		return nil, false
	}
	return remoteWindowArgs(alias, a.testMode, a.cfgPath), true
}

// requestArgs adds to the launch arguments base the request to show the
// session id, and its connection log with showLog.
func requestArgs(base []string, id string, showLog bool) []string {
	args := append(slices.Clone(base), openSessionFlag, id)
	if showLog {
		args = append(args, showLogFlag)
	}
	return args
}

// handOffArgs are the launch arguments of a request for the session of the
// remote alias, from a process that does not hold it: the owner's when
// another process owns it; the main window's when nobody owns it and the
// main window opens sessions beside its own, as tabs (#386, #389);
// otherwise those of a window of its own for the remote, as before.
func (a *App) handOffArgs(alias string, showLog bool) []string {
	dir := config.WindowsDir(a.prefsPath())
	base := remoteWindowArgs(alias, a.testMode, a.cfgPath)
	if open, st := config.WindowOpen(dir, alias); open {
		// An owner that recorded nothing yet is reached as before.
		if args, ok := a.ownerArgs(st.Owner); ok {
			base = args
		}
	} else if open, st := config.LocalOpen(dir); open && st.Owner.MultiSession {
		if args, ok := a.ownerArgs(st.Owner); ok {
			base = args
		}
	}
	return requestArgs(base, remoteSessionID(alias), showLog)
}

// handOff asks owner to show the session id, and its connection log with
// showLog. An owner this process cannot reach, or whose lock is this
// process's own, keeps the session.owned_elsewhere refusal.
func (a *App) handOff(owner config.PresenceOwner, id string, showLog bool) error {
	args, ok := a.ownerArgs(owner)
	if !ok || owner.LockID == a.instanceLock {
		return &sessionRefusal{sessionOwnedElsewhere, "another window has this session open"}
	}
	if err := startWindow(requestArgs(args, id, showLog)); err != nil {
		return errors.New("the window that has this session open could not be reached")
	}
	return nil
}

// opensHere reports whether a request for the session id is this
// process's to show: it holds the session, closed tab included, or it is
// the main window and opens sessions beside its own.
func (a *App) opensHere(id string) bool {
	_, open := a.sessions().session(id)
	return open || a.multiSession()
}

// focusSession shows the session id in this process: it opens it, or
// reopens its closed tab, and makes it the active session. It then tells
// the window to show it (session:focus) and, with showLog, asks the
// session's view for its connection log (remote:show-log), which a window
// with tabs also keeps until it is heard (heldLogs). A session this
// process does not hold opens only in a window with tabs; a main window in
// separate windows passes a remote one on (windowOfItsOwn). One another
// process owns goes to that owner: it took the session after the request
// left, and a remote window never passes a request on, so a request moves
// at most once more.
func (a *App) focusSession(id string, showLog bool, dial remoteDialer) error {
	if _, open := a.sessions().session(id); !open && !a.multiSession() {
		return a.windowOfItsOwn(id, showLog)
	}
	dto, err := a.openSession(id, dial)
	if owned, ok := errors.AsType[*ownedElsewhereError](err); ok {
		return a.handOff(owned.owner, id, showLog)
	}
	if err != nil {
		return err
	}
	emit(a.newOperation(), "session:focus", dto)
	if s, ok := a.sessions().session(id); ok && showLog {
		if a.multiSession() {
			a.logs.hold(id)
		}
		emit(s.newOperation(), "remote:show-log", any(nil))
	}
	return nil
}

// heldLogs keeps the connection-log requests of a window with tabs until
// the window is heard (#461). A launch of the main window opens its
// requested session from domReady, and its remote:show-log can reach the
// page before the page listens, which loses it. The window calls
// ReplayLogRequests once it listens: the requests held so far go out
// again, and from then on the live event is enough. domReady resets it,
// since a new page listens to nothing yet.
type heldLogs struct {
	mu    sync.Mutex
	heard bool
	ids   []string
}

// hold keeps the request for the log of session id while the window has
// not been heard.
func (h *heldLogs) hold(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.heard && !slices.Contains(h.ids, id) {
		h.ids = append(h.ids, id)
	}
}

// release marks the window heard and returns the requests held until now.
func (h *heldLogs) release() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids := h.ids
	h.heard, h.ids = true, nil
	return ids
}

// reset forgets the requests and waits for the window again.
func (h *heldLogs) reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.heard, h.ids = false, nil
}

// holdLaunchLog keeps the log request of a remote window's own launch
// (--show-log) until the window is heard (#461): the request comes before
// the window does, and its connection card mounts late. A remote window's
// domReady leaves it alone; only the main window's resets the hold.
func (a *App) holdLaunchLog(f remoteFlags) {
	if f.showLog && f.alias != "" {
		a.logs.hold(remoteSessionID(f.alias))
	}
}

// ReplayLogRequests tells Go that the window hears remote:show-log (#461).
// It asks again for the connection log of each session a request asked
// for before then, on that session's stream; a session gone since asks
// for nothing. Later requests reach the window live.
func (a *App) ReplayLogRequests() {
	for _, id := range a.logs.release() {
		if s, ok := a.sessions().session(id); ok {
			emit(s.newOperation(), "remote:show-log", any(nil))
		}
	}
}

// windowOfItsOwn passes a request for a remote session this process does
// not hold on to a window of its own (handOffArgs): the main window does
// in separate windows (#391), where it holds only the local session, so a
// request that reached it still shows the host. Any other window refuses
// it, so a request moves at most once more: a remote window never passes
// one on.
func (a *App) windowOfItsOwn(id string, showLog bool) error {
	alias, ok := strings.CutPrefix(id, "remote:")
	if a.windowMode != "" || !ok || !config.ValidRemoteAlias(alias) {
		return &sessionRefusal{sessionUnknown, "this window cannot open that session"}
	}
	if err := startWindow(a.handOffArgs(alias, showLog)); err != nil {
		return errors.New("the window of this host could not be opened")
	}
	return nil
}

// openRequested shows the session that a launch of the main window asks
// for with --open-session <id> (and --show-log): a second launch that
// reached its single-instance lock, or its own launch. Arguments without
// the request do nothing.
func (a *App) openRequested(args []string, dial remoteDialer) {
	f, err := parseRemoteFlags(args)
	if err != nil || f.openSession == "" {
		return
	}
	if err := a.focusSession(f.openSession, f.showLog, dial); err != nil {
		fmt.Fprintf(os.Stderr, "warning: the requested session is not shown: %s\n", userMsg(err))
	}
}

// handOffLaunch takes the owner lock of a remote window's session before
// its window starts. When another process owns the session, it hands the
// launch to that owner, with --show-log when the launch asked for it, and
// reports true: this process opens no window and never connects. An owner
// whose single-instance lock is this window's own is another window of the
// same alias, which wails.Run reaches, and one that recorded no owner yet
// is reached the same way; domReady claims again if that one is gone.
func (a *App) handOffLaunch(showLog bool) (bool, error) {
	owned, ok := errors.AsType[*ownedElsewhereError](a.claimActive())
	if !ok || owned.owner.LockID == "" || owned.owner.LockID == a.instanceLock {
		return false, nil
	}
	return true, a.handOff(owned.owner, owned.session, showLog)
}
