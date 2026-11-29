package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// perHostFetchLimit is fetchPerHostConcurrency in cmd/gui: at most that
// many fetches run against one server at once, so a fetch phase with SSH
// connection reuse opens no more fetch connections than this (#433).
const perHostFetchLimit = 2

// mastersTimeout bounds the wait for the SSH control masters to go. Tests
// shorten it.
var mastersTimeout = 10 * time.Second

// runtimeFolder makes the XDG_RUNTIME_DIR of the run's gitbox-server: a
// fresh, private folder under /tmp, short enough for socket paths. gitbox
// keeps its SSH control sockets in <it>/gbx, so the benchmark never
// shares the folder of a real GitboxApp.
func runtimeFolder() (string, error) {
	dir, err := os.MkdirTemp("/tmp", "fb-")
	if err != nil {
		return "", err
	}
	return dir, os.Chmod(dir, 0o700)
}

// controlSockets is the folder of the control sockets of the run.
func (f *fixture) controlSockets() string { return filepath.Join(f.runtime, "gbx") }

// stopMasters ends every SSH control master of the run and waits until
// the socket folder is empty and no master process remains, so each
// repetition starts cold and a run leaves nothing behind. It fails when
// they are still there after mastersTimeout.
func (f *fixture) stopMasters() error {
	if f.runtime == "" {
		return nil
	}
	dir := f.controlSockets()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		// -F /dev/null: the host name is a placeholder, no config applies.
		_ = exec.Command(f.realSSH, "-F", "/dev/null", "-o", "ControlPath="+filepath.Join(dir, e.Name()), "-O", "exit", "x").Run()
	}
	for deadline := time.Now().Add(mastersTimeout); ; {
		alive := f.masterAlive()
		entries, _ := os.ReadDir(dir)
		if !alive && len(entries) == 0 {
			return nil
		}
		if !alive {
			// A socket whose master died is stale; ssh would unlink it too.
			for _, e := range entries {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
			continue
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("ssh control masters still running after %v", mastersTimeout)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// masterAlive reports a process whose command line names the run's
// runtime folder: a master's title is "ssh: <control path> [mux]".
func (f *fixture) masterAlive() bool {
	return exec.Command("pgrep", "-f", f.runtime).Run() == nil
}

// sshFetchConnections is the number of SSH connections a phase opened for
// fetches: every connection but the credential checks' shells.
func sshFetchConnections(c sshCounts) int { return max(c.Connections-c.Shells, 0) }

// sshFetchLine reports the SSH fetch connections of a fetch phase against
// the per-host limit, the ruler of connection reuse (#433). Without reuse a
// phase opens one per SSH clone, so the line reports instead of failing:
// the benchmark must still measure a build from before.
func sshFetchLine(p phaseResult) string {
	if p.SSH.UploadPacks == 0 {
		return ""
	}
	n, verdict := sshFetchConnections(p.SSH), "within"
	if n > perHostFetchLimit {
		verdict = "over"
	}
	return fmt.Sprintf("ssh fetch connections %d for %d upload-packs, %s the per-host limit of %d", n, p.SSH.UploadPacks, verdict, perHostFetchLimit)
}
