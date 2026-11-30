package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// The kinds of test-mode window that prepare a fixture of their own, each
// with its own test window lock.
const (
	TestWindowMain      = "main"
	TestWindowTerminals = "terminals"
)

// ErrTestWindowHeld reports that a running test-mode window of that kind
// holds its lock: a launch of the same kind is going to be handed to it by
// the single-instance lock, so it must prepare no fixture.
var ErrTestWindowHeld = errors.New("a test-mode window of this kind is running")

// TestWindowLock is the lock a test-mode window holds for its whole life,
// taken before it prepares its fixture (#462). The single-instance lock
// hands a second launch to the running window and ends that process at
// once, with no chance to remove a fixture it made; this lock lets the
// second launch learn first that it will be handed over.
type TestWindowLock struct {
	f *os.File
}

// HoldTestWindow takes the test window lock of kind without waiting. It
// returns ErrTestWindowHeld when another process holds it. The lock lives in
// the temp folder, next to the fixtures, so it never touches a config. The
// caller keeps the lock until it exits; the system frees it with the
// process, together with the single-instance lock.
func HoldTestWindow(kind string) (*TestWindowLock, error) {
	if kind != TestWindowMain && kind != TestWindowTerminals {
		return nil, fmt.Errorf("unknown test window kind %q", kind)
	}
	name := "com.luispalacios.gitbox.test." + kind
	// /tmp is shared on Linux: each user has a lock of their own.
	if uid := os.Getuid(); uid >= 0 {
		name += "." + strconv.Itoa(uid)
	}
	f, err := os.OpenFile(filepath.Join(os.TempDir(), name+".lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("test window lock cannot be opened")
	}
	if err := tryLock(f); err != nil {
		_ = f.Close()
		if errors.Is(err, errLocked) {
			return nil, ErrTestWindowHeld
		}
		return nil, fmt.Errorf("test window lock cannot be taken")
	}
	return &TestWindowLock{f: f}, nil
}

// Release frees the lock.
func (l *TestWindowLock) Release() {
	if l == nil || l.f == nil {
		return
	}
	unlock(l.f)
	_ = l.f.Close()
	l.f = nil
}
