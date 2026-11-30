package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Window presence (#330), the owner lock of a session (#377): each session
// a window process opens holds a lock on a file of its own while it runs,
// and writes its connection state and its owner next to it. Other processes
// on this machine (the local window, the other remote windows, the Remote
// hosts window) read them to say which sessions are open and where. The
// operating system drops the lock when the process ends, however it ends,
// so a crashed window never counts as open.

// WindowsDir is the presence folder for the client config at cfgPath.
func WindowsDir(cfgPath string) string {
	return filepath.Join(filepath.Dir(cfgPath), "windows")
}

// WindowPresence is the presence a session holds.
type WindowPresence struct {
	f         *os.File
	statePath string
	owner     PresenceOwner
}

// PresenceOwner is the process that holds a presence: its PID and the id of
// its single-instance lock, which a second launch reaches to focus it.
// MultiSession says the owner opens other sessions beside its own when a
// launch asks it to (#388), so another process hands it a session nobody
// owns yet.
type PresenceOwner struct {
	PID          int    `json:"pid"`
	LockID       string `json:"lockId,omitempty"`
	MultiSession bool   `json:"multiSession,omitempty"`
}

// PresenceState is what a session last recorded: its connection state and,
// while it connects, what the login waits for ("agent", "1password"), and
// the process that owns it. SetState records the holder's own owner,
// whatever st says.
type PresenceState struct {
	State   string        `json:"state"`
	Waiting string        `json:"waiting,omitempty"`
	Owner   PresenceOwner `json:"owner"`
}

// windowState is the content of a presence state file.
type windowState struct {
	PresenceState
	UpdatedAt time.Time `json:"updatedAt"`
}

// ErrPresenceHeld is what HoldWindow and HoldLocal return when another
// holder, in this process or another, has the presence.
var ErrPresenceHeld = errors.New("another window holds this session")

// presenceRetry is how long taking a presence retries a held lock:
// WindowOpen and LocalOpen probe it by taking it for an instant, so an open
// that meets a probe would fail spuriously (#356).
var presenceRetry = 250 * time.Millisecond

const presenceRetryStep = 10 * time.Millisecond

// localPresence is the file name of the local session's presence.
const localPresence = "local"

func presencePaths(dir, alias string) (lock, state string, err error) {
	if !ValidRemoteAlias(alias) {
		return "", "", fmt.Errorf("invalid remote alias")
	}
	lock, state = namedPaths(dir, "remote-"+alias)
	return lock, state, nil
}

func namedPaths(dir, name string) (lock, state string) {
	base := filepath.Join(dir, name)
	return base + ".lock", base + ".json"
}

// HoldWindow takes the presence of the session of the remote alias for
// owner. It fails with ErrPresenceHeld when another holder keeps it.
func HoldWindow(dir, alias string, owner PresenceOwner) (*WindowPresence, error) {
	lock, state, err := presencePaths(dir, alias)
	if err != nil {
		return nil, err
	}
	return hold(dir, lock, state, owner)
}

// HoldLocal takes the presence of this machine's session for owner, the
// local window's. It fails with ErrPresenceHeld when another holder keeps
// it.
func HoldLocal(dir string, owner PresenceOwner) (*WindowPresence, error) {
	lock, state := namedPaths(dir, localPresence)
	return hold(dir, lock, state, owner)
}

func hold(dir, lock, state string, owner PresenceOwner) (*WindowPresence, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("presence folder cannot be created")
	}
	f, err := os.OpenFile(lock, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("presence file cannot be opened")
	}
	deadline := time.Now().Add(presenceRetry)
	for {
		err = tryLock(f)
		if err == nil {
			break
		}
		if !errors.Is(err, errLocked) || !time.Now().Before(deadline) {
			_ = f.Close()
			if errors.Is(err, errLocked) {
				return nil, ErrPresenceHeld
			}
			return nil, fmt.Errorf("presence file cannot be locked")
		}
		time.Sleep(presenceRetryStep)
	}
	p := &WindowPresence{f: f, statePath: state, owner: owner}
	// The owner shows at once, before the session records any state.
	if err := p.SetState(PresenceState{}); err != nil {
		p.Release()
		return nil, err
	}
	return p, nil
}

// SetState records the connection state of the session, with its owner.
func (p *WindowPresence) SetState(st PresenceState) error {
	if p == nil {
		return nil
	}
	st.Owner = p.owner
	data, err := json.Marshal(windowState{PresenceState: st, UpdatedAt: time.Now().UTC()})
	if err != nil {
		return err
	}
	tmp := p.statePath + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("presence state cannot be written")
	}
	if err := replaceState(tmp, p.statePath); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("presence state cannot be written")
	}
	return nil
}

// replaceState renames tmp over the state file at path. On Windows the
// rename fails while a reader has the state file open (probe, #389), so it
// retries for a moment, the same way taking the lock and reading the state
// do; elsewhere renameBusy is never true and the first error returns (#463).
func replaceState(tmp, path string) error {
	deadline := time.Now().Add(presenceRetry)
	for {
		err := os.Rename(tmp, path)
		if err == nil || !renameBusy(err) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(presenceRetryStep)
	}
}

// Release gives the presence up. The lock file stays, so a window that takes
// it next never races a removal; the state file goes.
func (p *WindowPresence) Release() {
	if p == nil || p.f == nil {
		return
	}
	_ = os.Remove(p.statePath)
	unlock(p.f)
	_ = p.f.Close()
	p.f = nil
}

// WindowOpen reports whether a process holds the presence of the remote
// alias, and the state it last recorded (empty when it recorded none).
func WindowOpen(dir, alias string) (bool, PresenceState) {
	lock, state, err := presencePaths(dir, alias)
	if err != nil {
		return false, PresenceState{}
	}
	return probe(lock, state)
}

// LocalOpen reports whether a process holds the presence of this machine's
// session, and the state it last recorded.
func LocalOpen(dir string) (bool, PresenceState) {
	lock, state := namedPaths(dir, localPresence)
	return probe(lock, state)
}

func probe(lock, state string) (bool, PresenceState) {
	f, err := os.OpenFile(lock, os.O_RDWR, 0)
	if err != nil {
		return false, PresenceState{}
	}
	defer f.Close()
	if err := tryLock(f); err == nil {
		unlock(f)
		return false, PresenceState{}
	} else if !errors.Is(err, errLocked) {
		return false, PresenceState{}
	}
	// The holder replaces its state with a rename (SetState), and writes the
	// first one just after it takes the lock. A read that meets the rename on
	// Windows fails for an instant, and one that comes before the first write
	// finds no file, so the read retries for a moment: a reader that hands a
	// session to its owner sees that owner, not an empty state.
	deadline := time.Now().Add(presenceRetry)
	for {
		st, ok := readState(state)
		if ok || !time.Now().Before(deadline) {
			return true, st
		}
		time.Sleep(presenceRetryStep)
	}
}

// readState reads the state file at path; false when it cannot be read or
// decoded.
func readState(path string) (PresenceState, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return PresenceState{}, false
	}
	var ws windowState
	if json.Unmarshal(data, &ws) != nil {
		return PresenceState{}, false
	}
	return ws.PresenceState, true
}

// errLocked is what tryLock returns when another holder has the lock.
var errLocked = errors.New("locked")
