package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/freshness/probe"
)

// perHostFetchLimit is fetchPerHostConcurrency in cmd/gui: at most that
// many fetches run against one server at once, so a fetch phase with SSH
// connection reuse opens no more fetch connections than this (#433).
const perHostFetchLimit = 2

// headsQueryBound is the quick check's bound on one lightweight query
// (probe.QueryTimeout): a blackholed server delays the others by that much
// at most (#435). blackholeSlack covers the fetches and the status sweep
// after it.
const (
	headsQueryBound = probe.QueryTimeout
	blackholeSlack  = 2 * time.Second
)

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

// sshFetchRuns is the SSH fetch connections of each repetition of p: the
// merged list, or the one value of a phase that was not merged.
func sshFetchRuns(p phaseResult) []int {
	if len(p.SSHFetchRuns) > 0 {
		return p.SSHFetchRuns
	}
	return []int{sshFetchConnections(p.SSH)}
}

// sshFetchAgree is the one count the benchmark compares as a bound. With
// connection reuse (#433), the first fetches of a cold repetition race to
// open the control master: one or two log in, both within the per-host
// limit, and which happens is timing, not behaviour. Values agree when they
// are all equal, as a build without reuse keeps them (5 and 5), or when
// every one lies in [1, limit].
func sshFetchAgree(runs []int, limit int) bool {
	if len(runs) == 0 || !slices.ContainsFunc(runs, func(n int) bool { return n != runs[0] }) {
		return true
	}
	return !slices.ContainsFunc(runs, func(n int) bool { return n < 1 || n > limit })
}

// sshFetchLine reports the SSH fetch connections of a fetch phase against
// the per-host limit, the ruler of connection reuse (#433). Without reuse a
// phase opens one per SSH clone, so the line reports instead of failing:
// the benchmark must still measure a build from before.
func sshFetchLine(p phaseResult) string {
	if p.SSH.UploadPacks == 0 {
		return ""
	}
	runs := sshFetchRuns(p)
	lo, hi := slices.Min(runs), slices.Max(runs)
	count, verdict := fmt.Sprint(lo), "within"
	if hi != lo {
		count = fmt.Sprintf("%d–%d", lo, hi)
	}
	if hi > perHostFetchLimit {
		verdict = "over"
	}
	return fmt.Sprintf("ssh fetch connections %s for %d upload-packs, %s the per-host limit of %d", count, p.SSH.UploadPacks, verdict, perHostFetchLimit)
}
