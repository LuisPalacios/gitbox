package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/rpc"
)

// Phase names. The tick is the periodic status check: today the same
// fetch-all cycle, and the trigger the quick check takes over later.
const (
	phaseWarmup         = "warmup"
	phaseStatus         = "status"
	phaseFetchUnchanged = "fetch-unchanged"
	phaseTickUnchanged  = "tick-unchanged"
	phaseFetchChanged   = "fetch-changed"
	phaseStatusChanged  = "status-changed"
	phaseFetchBlackhole = "fetch-blackhole"
)

var allPhases = []string{phaseWarmup, phaseStatus, phaseFetchUnchanged, phaseTickUnchanged, phaseFetchChanged, phaseStatusChanged, phaseFetchBlackhole}

// fetchAllTask is the fleet check name of the periodic fetch
// (cmd/gui taskFetch).
const fetchAllTask = "fetch-all"

// phaseResult is what one phase cost.
type phaseResult struct {
	Name string `json:"name"`
	// WallMS is the fastest of WallRunsMS, one per repetition: on a busy
	// machine noise only ever adds time.
	WallMS     int64   `json:"wallMs"`
	WallRunsMS []int64 `json:"wallRunsMs"`
	// Failed is true when the call reported failures, which the
	// blackhole phase expects.
	Failed bool      `json:"failed,omitempty"`
	Git    gitCounts `json:"git"`
	// NetworkFetches is every git network operation that reached a
	// server: HTTP ref advertisements plus SSH upload-pack sessions.
	NetworkFetches int `json:"networkFetches"`
	// PackTransfers are the network fetches that asked for objects.
	PackTransfers int `json:"packTransfers"`
	// APIRequests and BranchHeadRequests total the provider requests.
	APIRequests        int                     `json:"apiRequests"`
	BranchHeadRequests int                     `json:"branchHeadRequests"`
	Servers            map[string]serverCounts `json:"servers"`
	SSH                sshCounts               `json:"ssh"`
	// SSHFetchRuns is the SSH fetch connections of each repetition
	// (sshFetchConnections), compared as a bound (sshFetchAgree).
	SSHFetchRuns []int          `json:"sshFetchRuns,omitempty"`
	Completion   []completion   `json:"completion,omitempty"`
	States       map[string]int `json:"states,omitempty"`

	from, to time.Time
}

// completion is when the clones of one account finished in a fetch phase.
type completion struct {
	Account   string `json:"account"`
	Host      string `json:"host"`
	Transport string `json:"transport"`
	Clones    int    `json:"clones"`
	Done      int    `json:"done"`
	Failed    int    `json:"failed"`
	Skipped   int    `json:"skipped"`
	FirstMS   int64  `json:"firstMs"`
	LastMS    int64  `json:"lastMs"`
}

// runResult is one run on a fresh fixture.
type runResult struct {
	Index   int           `json:"index"`
	Phases  []phaseResult `json:"phases"`
	Startup int           `json:"startupGitProcesses"`
	Checks  []string      `json:"failedChecks,omitempty"`
}

type fetchEvent struct {
	at      time.Time
	source  string
	failed  bool
	skipped bool
}

// driver runs one fixture and one gitbox-server.
type driver struct {
	fx     *fixture
	client *rpc.Client
	cmd    *exec.Cmd
	stderr *os.File

	mu     sync.Mutex
	events []fetchEvent
	// failures are the masters that would not stop before a phase.
	failures []string
}

type options struct {
	size    int
	dir     string
	server  string
	runs    int
	repeat  int
	skip    map[string]bool
	jsonOut string
}

// prepare starts the servers and builds the fixture of one run.
func prepare(o options, index int) (*fixture, error) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return nil, err
	}
	realSSH, err := exec.LookPath("ssh")
	if err != nil {
		return nil, fmt.Errorf("an ssh client is required: %w", err)
	}
	if _, err := exec.LookPath("pgrep"); err != nil {
		return nil, fmt.Errorf("pgrep is required to stop the ssh control masters: %w", err)
	}
	runtimeDir, err := runtimeFolder()
	if err != nil {
		return nil, err
	}
	fx := &fixture{dir: filepath.Join(o.dir, fmt.Sprintf("run-%d", index)), accounts: split(o.size), forges: map[string]*forge{}, gitBin: gitBin, realSSH: realSSH, runtime: runtimeDir}
	for _, s := range []struct {
		name, host string
		addrs      []string
	}{
		{"main", "127.0.0.1", []string{"127.0.0.1:0"}},
		{"team", "localhost", []string{"127.0.0.1:0", "[::1]:0"}},
		{"far", "[::1]", []string{"[::1]:0"}},
	} {
		f, err := listenForge(s.name, s.host, s.addrs)
		if err != nil {
			fx.stop()
			return nil, err
		}
		f.root, f.fx = fx.path("upstream", s.name), fx
		fx.forges[s.name] = f
		f.serve()
	}
	if fx.sshd, err = listenSSH(); err != nil {
		fx.stop()
		return nil, err
	}
	fx.sshd.root, fx.sshd.fx = fx.path("upstream", "team"), fx
	fx.sshd.serve()
	if err := fx.build(); err != nil {
		fx.stop()
		return nil, err
	}
	return fx, nil
}

func (f *fixture) stop() {
	_ = f.stopMasters()
	for _, fg := range f.forges {
		fg.close()
	}
	if f.sshd != nil {
		f.sshd.close()
	}
	if f.runtime != "" {
		_ = os.RemoveAll(f.runtime)
	}
}

// serverPath is the PATH of the server: the fixture's bin folder first, so
// its ssh wrapper is the ssh that gitbox and git find. On macOS gitbox
// puts the Homebrew folders in front of PATH unless they are already in
// it, so they come right after the wrapper.
func (f *fixture) serverPath() string {
	parts := []string{f.path("bin")}
	if runtime.GOOS == "darwin" {
		parts = append(parts, "/opt/homebrew/bin", "/usr/local/bin")
	}
	return strings.Join(append(parts, os.Getenv("PATH")), string(os.PathListSeparator))
}

// serverEnv is the environment of gitbox-server: the fixture's home,
// config and git settings, no proxy, no agent, no token variable, and
// trace2 events into the run's trace folder.
func (f *fixture) serverEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		u := strings.ToUpper(k)
		switch {
		case u == "HOME", u == "PATH", strings.HasPrefix(u, "GIT_"), strings.HasPrefix(u, "XDG_"),
			strings.HasPrefix(u, "SSH_"), strings.HasPrefix(u, "GITBOX_"), strings.Contains(u, "TOKEN"),
			strings.HasSuffix(u, "_PROXY"):
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"PATH="+f.serverPath(),
		"HOME="+f.path("home"),
		"XDG_CONFIG_HOME="+f.path("config"),
		"XDG_RUNTIME_DIR="+f.runtime,
		"GIT_CONFIG_GLOBAL="+f.path("gitconfig"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TRACE2_EVENT="+f.path("trace"),
		"NO_PROXY=127.0.0.1,localhost,::1", "no_proxy=127.0.0.1,localhost,::1",
	)
}

// checkSSHIsolation asks the wrapped ssh what it would do for the fixture
// host: it must read only the fixture's config and use only the fixture's
// key and known_hosts, so nothing reads the real ~/.ssh.
func (f *fixture) checkSSHIsolation() error {
	cmd := exec.Command(f.path("bin", "ssh"), "-v", "-G", sshAlias)
	cmd.Env = f.serverEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ssh -G through the wrapper: %w", err)
	}
	read := 0
	for line := range strings.Lines(stderr.String()) {
		if _, file, ok := strings.Cut(line, "Reading configuration data "); ok {
			read++
			if strings.TrimSpace(file) != f.path("ssh", "config") {
				return errors.New("ssh read a configuration file outside the fixture")
			}
		}
	}
	if read == 0 {
		return errors.New("ssh did not report the configuration it read")
	}
	for line := range strings.Lines(stdout.String()) {
		key, values, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch key {
		case "identityfile", "userknownhostsfile", "globalknownhostsfile":
			for v := range strings.FieldsSeq(values) {
				if !strings.HasPrefix(v, f.dir+string(filepath.Separator)) {
					return fmt.Errorf("ssh %s is outside the fixture", key)
				}
			}
		}
	}
	return nil
}

// start launches gitbox-server on the fixture and connects to it.
func (d *driver) start(server string) error {
	out, err := exec.Command(server, "--version").Output()
	if err != nil {
		return fmt.Errorf("%s --version: %w", filepath.Base(server), err)
	}
	version, commit, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	d.stderr, err = os.Create(d.fx.path("server.log"))
	if err != nil {
		return err
	}
	d.cmd = exec.Command(server, "serve", "--stdio")
	d.cmd.Env = d.fx.serverEnv()
	d.cmd.Dir = d.fx.path("home")
	d.cmd.Stderr = d.stderr
	stdin, err := d.cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := d.cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := d.cmd.Start(); err != nil {
		return err
	}
	d.client, err = rpc.Dial(stdout, stdin, rpc.ClientOptions{Version: version, Commit: commit, OnEvent: d.onEvent})
	if err != nil {
		_ = d.cmd.Process.Kill()
		_ = d.cmd.Wait()
		return fmt.Errorf("connecting to gitbox-server: %w", err)
	}
	return nil
}

func (d *driver) stop() {
	if d.client != nil {
		_ = d.client.Close()
	}
	if d.cmd != nil && d.cmd.Process != nil {
		done := make(chan struct{})
		go func() { _ = d.cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			_ = d.cmd.Process.Kill()
			<-done
		}
	}
	if d.stderr != nil {
		_ = d.stderr.Close()
	}
}

func (d *driver) onEvent(name string, payload []json.RawMessage) {
	if name != "fetch:done" || len(payload) == 0 {
		return
	}
	// The session wraps every payload in its event envelope.
	var env struct {
		Payload struct {
			Source  string `json:"source"`
			Error   string `json:"error"`
			Skipped bool   `json:"skipped"`
		} `json:"payload"`
	}
	if json.Unmarshal(payload[0], &env) != nil {
		return
	}
	ev := env.Payload
	d.mu.Lock()
	d.events = append(d.events, fetchEvent{at: time.Now(), source: ev.Source, failed: ev.Error != "", skipped: ev.Skipped})
	d.mu.Unlock()
}

// settle waits until no git process has started for a moment, so a phase
// does not begin while the previous one still has work running.
func (d *driver) settle() {
	quiet, last := 0, -1
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline) && quiet < 6; {
		time.Sleep(50 * time.Millisecond)
		entries, _ := os.ReadDir(d.fx.path("trace"))
		if len(entries) == last {
			quiet++
		} else {
			quiet, last = 0, len(entries)
		}
	}
}

// statusRow is the part of a status result the benchmark checks.
type statusRow struct {
	State  string `json:"state"`
	Behind int    `json:"behind"`
}

// phase runs one measured call.
func (d *driver) phase(name string, call func(context.Context) (map[string]int, error)) phaseResult {
	d.settle()
	// Every repetition starts without an SSH control master, so each one
	// pays the same connections and the counts compare.
	if err := d.fx.stopMasters(); err != nil {
		d.failures = append(d.failures, name+": "+err.Error())
	}
	for _, f := range d.fx.forges {
		f.take()
	}
	d.fx.sshd.take()
	d.mu.Lock()
	first := len(d.events)
	d.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	r := phaseResult{Name: name, from: time.Now()}
	states, err := call(ctx)
	end := time.Now()
	r.WallMS = end.Sub(r.from).Milliseconds()
	r.Failed = err != nil
	r.States = states
	r.Servers = map[string]serverCounts{}
	for name, f := range d.fx.forges {
		c := f.take()
		r.Servers[name] = c
		r.NetworkFetches += c.Adverts
		r.PackTransfers += c.Packs
		for class, n := range c.API {
			r.APIRequests += n
			if class == "branch-head" {
				r.BranchHeadRequests += n
			}
		}
	}
	r.SSH = d.fx.sshd.take()
	r.NetworkFetches += r.SSH.UploadPacks
	r.PackTransfers += r.SSH.Packs
	d.mu.Lock()
	events := append([]fetchEvent(nil), d.events[first:]...)
	d.mu.Unlock()
	if len(events) > 0 {
		r.Completion = d.completion(r.from, events)
	}
	return r
}

// completion groups a phase's fetch results by account.
func (d *driver) completion(from time.Time, events []fetchEvent) []completion {
	var out []completion
	for _, a := range d.fx.accounts {
		f := d.fx.forges[a.server]
		c := completion{Account: a.key, Host: f.host, Transport: "http", Clones: a.clones, FirstMS: -1}
		if a.credType == "ssh" {
			c.Transport = "ssh"
		}
		for _, ev := range events {
			if ev.source != a.key {
				continue
			}
			ms := ev.at.Sub(from).Milliseconds()
			if c.FirstMS < 0 || ms < c.FirstMS {
				c.FirstMS = ms
			}
			c.LastMS = max(c.LastMS, ms)
			switch {
			case ev.skipped:
				c.Skipped++
			case ev.failed:
				c.Failed++
			default:
				c.Done++
			}
		}
		c.FirstMS = max(c.FirstMS, 0)
		out = append(out, c)
	}
	return out
}

func (d *driver) fetchAll(ctx context.Context) (map[string]int, error) {
	return nil, d.client.Call(ctx, "FetchAllRepos", nil, nil)
}

func (d *driver) tick(ctx context.Context) (map[string]int, error) {
	return nil, d.client.Call(ctx, "RunFleetCheck", []any{fetchAllTask}, nil)
}

func (d *driver) status(ctx context.Context) (map[string]int, error) {
	var rows []statusRow
	if err := d.client.Call(ctx, "GetAllStatus", nil, &rows); err != nil {
		return nil, err
	}
	states := map[string]int{}
	for _, r := range rows {
		states[r.State]++
	}
	return states, nil
}

// runOnce builds a fresh fixture and measures every phase on it.
func runOnce(o options, index int, log io.Writer) (runResult, error) {
	res := runResult{Index: index}
	fx, err := prepare(o, index)
	if err != nil {
		return res, err
	}
	defer fx.stop()
	if err := fx.checkSSHIsolation(); err != nil {
		return res, err
	}
	d := &driver{fx: fx}
	if err := d.start(o.server); err != nil {
		return res, err
	}
	stopped := false
	defer func() {
		if !stopped {
			d.stop()
		}
	}()
	// Let the session's start-up work (tool detection) finish first.
	time.Sleep(3 * time.Second)
	d.settle()

	changed := changedRepos(fx.accounts)
	var samples []phaseResult
	for _, name := range allPhases {
		if o.skip[name] || name == phaseStatusChanged && o.skip[phaseFetchChanged] {
			continue
		}
		reps := o.repeat
		if name == phaseWarmup || name == phaseFetchBlackhole {
			reps = 1
		}
		for rep := 1; rep <= reps; rep++ {
			fmt.Fprintf(log, "run %d: %s %d/%d\n", index, name, rep, reps)
			var r phaseResult
			switch name {
			case phaseWarmup, phaseFetchUnchanged:
				r = d.phase(name, d.fetchAll)
			case phaseStatus, phaseStatusChanged:
				r = d.phase(name, d.status)
			case phaseTickUnchanged:
				r = d.phase(name, d.tick)
			case phaseFetchChanged:
				// Each repetition adds one more upstream commit to the
				// same clones.
				d.settle()
				if err := fx.pushUpstream(changed); err != nil {
					return res, err
				}
				r = d.phase(name, d.fetchAll)
			case phaseFetchBlackhole:
				// The same clones change again, so the healthy servers
				// have fetches whose start shows whether they waited.
				d.settle()
				if err := fx.pushUpstream(changed); err != nil {
					return res, err
				}
				fx.forges["far"].setBlackhole(true)
				r = d.phase(name, d.fetchAll)
				fx.forges["far"].setBlackhole(false)
			}
			samples = append(samples, r)
		}
	}
	d.settle()
	d.stop()
	stopped = true
	if err := fx.stopMasters(); err != nil {
		d.failures = append(d.failures, "teardown: "+err.Error())
	}

	procs, err := readTraces(fx.path("trace"))
	if err != nil {
		return res, err
	}
	var windows [][2]time.Time
	for i := range samples {
		to := time.Now().Add(time.Hour)
		if i+1 < len(samples) {
			to = samples[i+1].from
		}
		samples[i].to = to
		samples[i].Git = tally(procs, samples[i].from, to)
		windows = append(windows, [2]time.Time{samples[i].from, to})
	}
	var mismatched []string
	res.Phases, mismatched = mergeSamples(samples)
	res.Startup = outside(procs, windows)
	res.Checks = append(append(checkRun(res, changedByAccount(changed), o.size), mismatched...), d.failures...)
	return res, nil
}

// mergeSamples folds the repetitions of each phase into one result: the
// counts of the first, which every repetition must match, and the fastest
// wall time.
func mergeSamples(samples []phaseResult) (phases []phaseResult, mismatched []string) {
	for _, s := range samples {
		n := len(phases)
		if n == 0 || phases[n-1].Name != s.Name {
			s.WallRunsMS = []int64{s.WallMS}
			s.SSHFetchRuns = []int{sshFetchConnections(s.SSH)}
			phases = append(phases, s)
			continue
		}
		p := &phases[n-1]
		p.WallRunsMS = append(p.WallRunsMS, s.WallMS)
		p.SSHFetchRuns = append(p.SSHFetchRuns, sshFetchConnections(s.SSH))
		a, _ := json.Marshal(stable(*p))
		b, _ := json.Marshal(stable(s))
		if string(a) != string(b) || !sshFetchAgree(p.SSHFetchRuns, perHostFetchLimit) {
			mismatched = append(mismatched, fmt.Sprintf("%s: repetition %d counted differently", s.Name, len(p.WallRunsMS)))
		}
		p.Failed = p.Failed || s.Failed
	}
	for i := range phases {
		phases[i].WallMS = slices.Min(phases[i].WallRunsMS)
	}
	return phases, mismatched
}

// changedByAccount counts the changed clones of each account; each key of
// changedRepos starts with its account.
func changedByAccount(keys []string) map[string]int {
	out := map[string]int{}
	for _, k := range keys {
		account, _, _ := strings.Cut(k, "/")
		out[account]++
	}
	return out
}

// checkRun returns what a run got wrong: the fixture must have done what
// each phase is for, or its numbers mean nothing. changedBy counts the
// clones that gain upstream commits, by account.
func checkRun(r runResult, changedBy map[string]int, size int) []string {
	changed := 0
	for _, n := range changedBy {
		changed += n
	}
	var bad []string
	sshSeen := false
	for _, p := range r.Phases {
		if p.SSH.Connections > 0 && p.SSH.UploadPacks > 0 {
			sshSeen = true
		}
		switch p.Name {
		case phaseStatus:
			if p.States["clean"] != size {
				bad = append(bad, fmt.Sprintf("%s: %d clean clones, want %d", p.Name, p.States["clean"], size))
			}
		case phaseStatusChanged:
			if p.States["behind"] != changed {
				bad = append(bad, fmt.Sprintf("%s: %d clones behind, want %d", p.Name, p.States["behind"], changed))
			}
		case phaseFetchUnchanged, phaseTickUnchanged, phaseFetchChanged, phaseWarmup:
			// At most the per-host limit of fetches at once, plus a
			// credential check's shell that may overlap them.
			if p.SSH.UploadPacks > 0 && p.SSH.MaxConcurrent > perHostFetchLimit+p.SSH.Shells {
				bad = append(bad, fmt.Sprintf("%s: %d ssh connections at once, over the per-host limit of %d", p.Name, p.SSH.MaxConcurrent, perHostFetchLimit))
			}
			if p.Failed {
				bad = append(bad, p.Name+": the fetch reported failures")
			}
			if p.Name == phaseFetchChanged && p.PackTransfers != changed {
				bad = append(bad, fmt.Sprintf("%s: %d pack transfers, want %d", p.Name, p.PackTransfers, changed))
			}
		case phaseFetchBlackhole:
			// A healthy account fetches at least its changed clones, none
			// fails or is skipped, and they finish within the quick check's
			// query bound: the blackholed server holds them no longer.
			for _, c := range p.Completion {
				if c.Account == acctFar {
					continue
				}
				if c.Done < changedBy[c.Account] || c.Failed > 0 || c.Skipped > 0 {
					bad = append(bad, fmt.Sprintf("%s: %s finished %d of %d clones, %d failed, %d skipped, want at least its %d changed and no failure",
						p.Name, c.Account, c.Done, c.Clones, c.Failed, c.Skipped, changedBy[c.Account]))
				}
				if c.LastMS > (headsQueryBound + blackholeSlack).Milliseconds() {
					bad = append(bad, fmt.Sprintf("%s: %s finished at %d ms, past the query bound of %v", p.Name, c.Account, c.LastMS, headsQueryBound))
				}
			}
			if p.WallMS > (headsQueryBound + 2*blackholeSlack).Milliseconds() {
				bad = append(bad, fmt.Sprintf("%s: the phase took %d ms, past the query bound of %v", p.Name, p.WallMS, headsQueryBound))
			}
		}
	}
	if !sshSeen {
		bad = append(bad, "the fake SSH server saw no git fetch")
	}
	return bad
}

// serverGitVersion is the version of the git the server finds first.
func serverGitVersion(fx *fixture) string {
	for dir := range strings.SplitSeq(fx.serverPath(), string(os.PathListSeparator)) {
		p := filepath.Join(dir, "git")
		if runtime.GOOS == "windows" {
			p += ".exe"
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			out, err := exec.Command(p, "--version").Output()
			if err == nil {
				return strings.TrimPrefix(strings.TrimSpace(string(out)), "git version ")
			}
		}
	}
	return "unknown"
}

// firstLine returns the first line of a command's combined output.
func firstLine(name string, args ...string) string {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil && len(out) == 0 {
		return "unknown"
	}
	line, _, _ := bufio.NewReader(bytes.NewReader(out)).ReadLine()
	return strings.TrimSpace(string(line))
}
