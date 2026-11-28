package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/remote"
	"github.com/LuisPalacios/gitbox/pkg/rpc"
)

// The closed list may only hold read-only backend methods until the phase
// that validates mutations lands (P5). Adding one here by mistake would
// expose it to every client.
// TestServedMutationsHaveIdempotence: every served method exists, runs on
// the server, and when it changes the host, says in mutationIdempotence what
// a duplicate does (#294); every row of that table is a served mutation.
func TestServedMutationsHaveIdempotence(t *testing.T) {
	if !slices.IsSorted(servedMethods) || len(slices.Compact(slices.Clone(servedMethods))) != len(servedMethods) {
		t.Errorf("servedMethods must be sorted and without repeats: %v", servedMethods)
	}
	backend := reflect.TypeFor[Backend]()
	for _, name := range servedMethods {
		if _, ok := backend.MethodByName(name); !ok {
			t.Errorf("%s is served but is not a Backend method", name)
			continue
		}
		info, ok := classOf(name)
		switch {
		case !ok:
			t.Errorf("%s is served but has no classification", name)
		case info.Class != classRemote && info.Class != classMixed:
			t.Errorf("%s is served but is classified %s: only REMOTE and MIXED methods run on the server", name, info.Class)
		case info.Mutating && mutationIdempotence[name] == "":
			t.Errorf("%s is served and changes the host, but mutationIdempotence does not say what a duplicate does", name)
		}
	}
	for name := range mutationIdempotence {
		if info, ok := classOf(name); !servedSet[name] || !ok || !info.Mutating {
			t.Errorf("mutationIdempotence has %s, which is not a served mutation", name)
		}
	}
	// Every served method has a handler, and nothing else does.
	srv := newRPCServer(newServerApp(filepath.Join(t.TempDir(), "gitbox.json")), io.Discard)
	if len(srv.Handlers) != len(servedMethods) {
		t.Errorf("%d handlers for %d served methods", len(srv.Handlers), len(servedMethods))
	}
}

// globalKeys returns the raw JSON of each key under "global" in a config
// file.
func globalKeys(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Global map[string]json.RawMessage `json:"global"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	return file.Global
}

func hostConfig(t *testing.T, theme string) string {
	t.Helper()
	return seedConfig(t, "gitbox.json", func(c *config.Config) {
		c.Global.Theme = theme
		c.Global.Language = "es"
		c.Global.Editors = []config.EditorEntry{{Name: "VS Code", Command: "/usr/local/bin/code"}}
		c.Global.Remotes = []config.RemoteEntry{{Alias: "build-box", ServerDir: "~/srv"}}
		c.Global.Window = &config.WindowState{X: 10, Y: 20, Width: 900, Height: 700}
		c.Global.IgnoredClones = []string{"/host/ignored"}
	})
}

// carriesGlobalConfig reports whether a value of type t holds the "global"
// section of a config, at any depth.
func carriesGlobalConfig(t reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	if t == reflect.TypeFor[config.GlobalConfig]() {
		return true
	}
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		return carriesGlobalConfig(t.Elem(), seen)
	case reflect.Struct:
		for f := range t.Fields() {
			if carriesGlobalConfig(f.Type, seen) {
				return true
			}
		}
	}
	return false
}

// What the server sends carries the host's domain data and none of its
// client preferences. The test finds by itself every Backend method whose
// result holds a config, so a new one cannot leak them unnoticed.
func TestServerSendsNoClientPrefs(t *testing.T) {
	path := hostConfig(t, "dark")
	a := newServerApp(path)
	newRPCServer(a, io.Discard)
	a.be().Init(context.Background())
	host := reflect.ValueOf(Backend(hostBackend{localBackend{a.localSession}}))

	var checked []string
	for m := range reflect.TypeFor[Backend]().Methods() {
		carries := false
		for out := range m.Type.Outs() {
			carries = carries || carriesGlobalConfig(out, map[reflect.Type]bool{})
		}
		if !carries {
			continue
		}
		checked = append(checked, m.Name)
		if m.Type.NumIn() != 0 {
			t.Errorf("%s returns a config and takes parameters: teach this test to call it", m.Name)
			continue
		}
		results := host.MethodByName(m.Name).Call(nil)
		if err, _ := reflect.TypeAssert[error](results[len(results)-1]); err != nil {
			t.Errorf("%s: %v", m.Name, err)
			continue
		}
		sent, err := json.Marshal(results[0].Interface())
		if err != nil {
			t.Fatal(err)
		}
		for _, pref := range []string{`"theme":"dark"`, `"language":"es"`, "/usr/local/bin/code", "build-box", `"window":{`} {
			if strings.Contains(string(sent), pref) {
				t.Errorf("%s sent the host's client preference %s", m.Name, pref)
			}
		}
		if !strings.Contains(string(sent), "/host/ignored") || !strings.Contains(string(sent), `"accounts":{"acct"`) {
			t.Errorf("%s lost domain data: %s", m.Name, sent)
		}
	}
	want := []string{"GetConfig", "GetStartupSnapshot", "RedetectProfiles", "ReloadConfig"}
	if !slices.Equal(checked, want) {
		t.Errorf("methods that return a config: %v, want %v", checked, want)
	}

	// The file itself keeps the host's preferences.
	if got := string(globalKeys(t, path)["theme"]); got != `"dark"` {
		t.Errorf("the host's file lost its theme: %s", got)
	}
}

// A server that saves a domain change never changes the host's own client
// preferences, even when the host changed them after the server loaded the
// file.
func TestServerKeepsHostPrefs(t *testing.T) {
	run := func(t *testing.T, server bool) (before, after map[string]json.RawMessage) {
		path := hostConfig(t, "dark")
		var b Backend
		if server {
			// A server saves the served config mutations (#294).
			h := newServerApp(path)
			newRPCServer(h, io.Discard)
			b = h.be()
		} else {
			b = newTestApp(withCfgPath(path)).be()
		}
		b.Init(context.Background())

		// Meanwhile the host's own GitboxApp changes its preferences.
		host := loadConfig(t, path)
		host.Global.Theme = "light"
		host.Global.Editors = append(host.Global.Editors, config.EditorEntry{Name: "Zed", Command: "/usr/local/bin/zed"})
		host.Global.Remotes = append(host.Global.Remotes, config.RemoteEntry{Alias: "second-box"})
		if err := config.Save(host, path); err != nil {
			t.Fatal(err)
		}
		before = globalKeys(t, path)

		if err := b.AddRoot(t.TempDir()); err != nil {
			t.Fatalf("AddRoot: %v", err)
		}
		return before, globalKeys(t, path)
	}

	t.Run("server", func(t *testing.T) {
		before, after := run(t, true)
		for _, key := range []string{"theme", "language", "editors", "remotes", "window"} {
			if !bytes.Equal(before[key], after[key]) {
				t.Errorf("%s changed:\n before %s\n after  %s", key, before[key], after[key])
			}
		}
		var roots []string
		if err := json.Unmarshal(after["roots"], &roots); err != nil || len(roots) != 2 {
			t.Errorf("the domain change was not saved: roots %s", after["roots"])
		}
	})

	// Without the server's rule the same sequence reverts the host's
	// changes: this is what the rule prevents.
	t.Run("an ordinary app would revert them", func(t *testing.T) {
		before, after := run(t, false)
		if bytes.Equal(before["theme"], after["theme"]) {
			t.Skip("the ordinary app no longer overwrites the file's preferences; the control is moot")
		}
	})
}

func TestServerMain(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	run := func(args ...string) (code int, stdout, stderr string) {
		var out, errOut bytes.Buffer
		code = serverMain(args, strings.NewReader(""), &out, &errOut)
		return code, out.String(), errOut.String()
	}

	if code, out, _ := run("--version"); code != serverExitOK || out != version+" "+commit+"\n" {
		t.Errorf("--version: exit %d, %q", code, out)
	}

	code, out, _ := run("--doctor")
	var report serverDoctorReport
	if err := json.Unmarshal([]byte(out), &report); code != serverExitOK || err != nil {
		t.Fatalf("--doctor: exit %d, %v, %q", code, err, out)
	}
	if report.OS == "" || report.Arch == "" || report.Home == "" || !strings.HasSuffix(report.ConfigPath, "gitbox.json") ||
		!report.ConfigDirWritable || !report.ConfigDirExec || !strings.HasPrefix(report.GitVersion, "git version") || report.CredentialFindings == nil {
		t.Errorf("--doctor report is incomplete: %+v", report)
	}

	for _, args := range [][]string{
		{}, {"serve"}, {"serve", "--stdio", "--client-id"}, {"serve", "--stdio", "--client-id", "bad id"},
		{"serve", "--stdio", "--client-id", "-oProxyCommand=x", "extra"}, {"--version", "extra"}, {"bogus"},
	} {
		code, out, errOut := run(args...)
		if code != serverExitUsage || out != "" || !strings.Contains(errOut, "usage:") {
			t.Errorf("%v: exit %d, stdout %q; want the usage on stderr and nothing on stdout", args, code, out)
		}
	}
}

func TestProbeDir(t *testing.T) {
	dir := t.TempDir()
	if w, x := probeDir(dir); !w || !x {
		t.Errorf("a fresh temp dir reads writable %v, executable %v", w, x)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("the probe left %d files behind", len(entries))
	}
	if w, x := probeDir(filepath.Join(dir, "missing")); w || x {
		t.Errorf("a missing dir reads writable %v, executable %v", w, x)
	}
	missing := filepath.Join(dir, "a", "b", "c")
	if got := nearestDir(missing); got != dir {
		t.Errorf("nearestDir(%s) = %s, want %s", missing, got, dir)
	}
}

// The doctor reads one entry of each clone root of the host's config and
// says why it cannot, naming macOS privacy protection (TCC) apart from
// ordinary permissions (#245). It changes nothing on disk.
func TestDoctorRoots(t *testing.T) {
	var readable, missing string
	path := seedConfig(t, "gitbox.json", func(c *config.Config) {
		dir := filepath.Dir(c.Global.Roots[0])
		readable, missing = filepath.Join(dir, "git"), filepath.Join(dir, "gone")
		c.Global.Roots = []string{readable, missing}
	})
	if err := os.Mkdir(readable, 0o755); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	report := serverDoctor(path)
	want := []doctorRoot{{readable, doctorRootOK}, {missing, doctorRootMissing}}
	if !reflect.DeepEqual(report.Roots, want) {
		t.Errorf("roots = %+v, want %+v", report.Roots, want)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, before) {
		t.Error("the doctor changed the config")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("the doctor created the missing root")
	}
	if got := serverDoctor(filepath.Join(t.TempDir(), "gitbox.json")).Roots; got != nil {
		t.Errorf("roots with no config = %+v, want none", got)
	}

	if runtime.GOOS != "windows" {
		closed := filepath.Join(t.TempDir(), "closed")
		if err := os.Mkdir(closed, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
		if got := rootState(readOneEntry(closed), runtime.GOOS); got != doctorRootDenied && os.Geteuid() != 0 {
			t.Errorf("a folder with mode 000 reads %q, want %q", got, doctorRootDenied)
		}
	}
}

func TestRootState(t *testing.T) {
	pathErr := func(errno syscall.Errno) error { return &fs.PathError{Op: "open", Path: "/r", Err: errno} }
	for _, tc := range []struct {
		err  error
		goos string
		want string
	}{
		{nil, "darwin", doctorRootOK},
		{pathErr(syscall.ENOENT), "darwin", doctorRootMissing},
		{pathErr(syscall.EPERM), "darwin", doctorRootTCC},
		{pathErr(syscall.EPERM), "linux", doctorRootDenied},
		{pathErr(syscall.EACCES), "darwin", doctorRootDenied},
		{pathErr(syscall.EIO), "darwin", doctorRootUnreadable},
	} {
		if got := rootState(tc.err, tc.goos); got != tc.want {
			t.Errorf("rootState(%v, %s) = %q, want %q", tc.err, tc.goos, got, tc.want)
		}
	}
}

// A client keeps at most 100 roots from a host, scrubs their paths and
// turns a state it does not know into unreadable.
func TestDoctorReportSanitizeRoots(t *testing.T) {
	r := serverDoctorReport{}
	for i := range 120 {
		r.Roots = append(r.Roots, doctorRoot{Path: fmt.Sprintf("/r/%d", i), State: doctorRootOK})
	}
	r.Roots[0] = doctorRoot{Path: "/r/\x1b[31mred", State: "<script>"}
	r.sanitize()
	if len(r.Roots) != 100 {
		t.Errorf("%d roots kept, want 100", len(r.Roots))
	}
	if r.Roots[0].State != doctorRootUnreadable || strings.ContainsRune(r.Roots[0].Path, 0x1b) {
		t.Errorf("first root = %+v, want a scrubbed path and state unreadable", r.Roots[0])
	}
}

// A client turns a daemon state or a fallback reason it does not know into
// unsafe and none (#247).
func TestDoctorReportSanitizeDaemon(t *testing.T) {
	r := serverDoctorReport{Daemon: &doctorDaemon{State: "<b>", Running: true, LastFallback: "rm -rf"}}
	r.sanitize()
	if r.Daemon.State != doctorDaemonUnsafe || r.Daemon.LastFallback != "" {
		t.Errorf("daemon = %+v, want unsafe and no fallback", r.Daemon)
	}
	r = serverDoctorReport{Daemon: &doctorDaemon{State: doctorDaemonOK, LastFallback: remote.ReasonUnreachable}}
	r.sanitize()
	if r.Daemon.State != doctorDaemonOK || r.Daemon.LastFallback != remote.ReasonUnreachable {
		t.Errorf("a known state and reason changed: %+v", r.Daemon)
	}
}

// serve answers a client and reports how the connection ended through its
// exit code, which is all a parent process sees.
func TestServeExitCodes(t *testing.T) {
	start := func(t *testing.T, opts rpc.ClientOptions) (*rpc.Client, <-chan int, error) {
		t.Helper()
		c2sR, c2sW := io.Pipe()
		s2cR, s2cW := io.Pipe()
		exit := make(chan int, 1)
		go func() {
			code := serve(newServerApp(hostConfig(t, "dark")), "test-client", c2sR, s2cW, io.Discard)
			_ = s2cW.Close()
			exit <- code
		}()
		client, err := rpc.Dial(s2cR, c2sW, opts)
		if err != nil {
			_ = c2sW.Close()
		}
		return client, exit, err
	}
	wait := func(t *testing.T, exit <-chan int) int {
		t.Helper()
		select {
		case code := <-exit:
			return code
		case <-time.After(15 * time.Second):
			t.Fatal("the server did not exit")
			return -1
		}
	}

	t.Run("a clean end", func(t *testing.T) {
		client, exit, err := start(t, rpc.ClientOptions{Version: version, Commit: commit})
		if err != nil {
			t.Fatal(err)
		}
		var path string
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.Call(ctx, "GetConfigPath", nil, &path); err != nil || !strings.HasSuffix(path, "gitbox.json") {
			t.Errorf("GetConfigPath = %q, %v", path, err)
		}
		if err := client.Call(ctx, "OpenAccountFolder", []any{"acct"}, nil); !rpc.IsCode(err, rpc.ErrCodeUnsupported) {
			t.Errorf("a method outside the closed list = %v, want unsupported", err)
		}
		if err := client.Close(); err != nil {
			t.Error(err)
		}
		if code := wait(t, exit); code != serverExitOK {
			t.Errorf("exit %d after the client closed, want %d", code, serverExitOK)
		}
	})

	t.Run("a different build", func(t *testing.T) {
		_, exit, err := start(t, rpc.ClientOptions{Version: version, Commit: "another-commit"})
		if !rpc.IsCode(err, rpc.ErrCodeVersionMismatch) {
			t.Errorf("Dial = %v, want the version mismatch", err)
		}
		if code := wait(t, exit); code != serverExitMismatch {
			t.Errorf("exit %d for a different build, want %d", code, serverExitMismatch)
		}
	})
}

// A server runs read-only until P5 (#240): its background workers run, and
// what the harness watcher detects reaches the client as an event, but
// neither it, the client's SyncAIHarnesses and RefreshAIHarnesses (#243),
// nor a refused save changes the host's gitbox.json.
// TestServerSavesThroughTheGuard: a server saves the served config
// mutations and the harness watcher's detection (#294), through the guard
// of #241, and repairs each clone's .git/config before a fetch (#295).
func TestServerSavesThroughTheGuard(t *testing.T) {
	if len(knownAIHarnesses) == 0 {
		t.Skip("no known harness to detect")
	}
	// Detection finds a harness the host's config does not list, so a
	// background save would change the file.
	stubHarnessLookup(t, map[string]string{knownAIHarnesses[0].Command: "/opt/bin/" + knownAIHarnesses[0].Command})
	path := contractConfig(t)
	cfg := loadConfig(t, path)
	acct := cfg.Accounts["acct"]
	acct.DefaultCredentialType = "token"
	cfg.Accounts["acct"] = acct
	if err := config.Save(cfg, path); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITBOX_TOKEN_ACCT", "contract-token")
	clone := cfg.Sources["acct"].Repos["org/repo"].CloneFolder
	if _, err := git.Default.Run(t.Context(), git.Request{Dir: clone, Args: []string{"remote", "add", "origin", "https://alice@github.com/org/repo.git"}}); err != nil {
		t.Fatal(err)
	}
	gitConfig := func() string {
		data, err := os.ReadFile(filepath.Join(clone, ".git", "config"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	cloneBefore := gitConfig()
	before := stamp(t, path)

	host := newServerApp(path)
	// The fetch itself stays on this machine; the repair before it is real.
	host.refreshHooks = &refreshHooks{fetch: func(context.Context, string) (string, error) { return "", nil }}
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	var serverLog lockedBuffer
	served := make(chan int, 1)
	go func() {
		code := serve(host, "", c2sR, s2cW, &serverLog)
		_ = s2cW.Close()
		served <- code
	}()
	events := &recordingSink{}
	remote, err := dialRemoteBackend(s2cR, c2sW, func() EventSink { return events }, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	// The watcher's first pass runs after harnessInitialDelay and keeps
	// what it found in memory.
	detected := func() bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		return host.cfg != nil && len(host.cfg.Global.AIHarnesses) > 0
	}
	deadline := time.Now().Add(harnessInitialDelay + 10*time.Second)
	for !detected() && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if !detected() {
		t.Fatal("the harness watcher did not run on the server")
	}
	if err := remote.SetNestedScanDepth(3); err != nil {
		t.Errorf("a served mutation on the server = %v", err)
	}
	if got := loadConfig(t, path).Global.NestedScanDepth; got != 3 {
		t.Errorf("the host's nested scan depth = %d after the served mutation, want 3", got)
	}
	// The window runs the harness detection on the host too (#243): it is
	// served, it is not a mutation, and its result stays in memory. The
	// watcher's pass already reported what it found.
	waitFor := time.Now().Add(10 * time.Second)
	for len(events.named("harnesses:updated")) == 0 && time.Now().Before(waitFor) {
		time.Sleep(20 * time.Millisecond)
	}
	if len(events.named("harnesses:updated")) == 0 {
		t.Error("the watcher's harnesses:updated did not reach the window")
	}
	remote.SyncAIHarnesses()
	remote.RefreshAIHarnesses()
	if err := remote.LastError(); err != nil {
		t.Errorf("the harness detection did not run on the server: %v", err)
	}
	if fetchErr := remote.FetchAllRepos(); fetchErr != nil {
		t.Errorf("FetchAllRepos: %v", fetchErr)
	}
	eventually := time.Now().Add(10 * time.Second)
	for len(events.named("fetch:alldone")) == 0 && time.Now().Before(eventually) {
		time.Sleep(20 * time.Millisecond)
	}

	remote.Close()
	select {
	case code := <-served:
		if code != serverExitOK {
			t.Errorf("serve ended with %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop")
	}
	if after := stamp(t, path); after == before {
		t.Error("the server saved nothing to the host's gitbox.json")
	}
	if got := loadConfig(t, path).Global.AIHarnesses; len(got) == 0 {
		t.Error("the harness watcher's detection was not saved on the host")
	}
	if gitConfig() == cloneBefore {
		t.Error("the server fetched without repairing the clone's .git/config")
	}
}

// lockedBuffer is a bytes.Buffer that several goroutines may write.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// The sshd tests (pkg/remote) call every served method: the reads in
// readOnlyCalls (#240) and the config mutations in mutationCalls (#294).
// This keeps both lists in step with servedMethods.
func TestIntegrationCallsEveryServedMethod(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "pkg", "remote", "integration_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout with core.autocrlf=true holds the file with CRLF.
	src := strings.ReplaceAll(string(data), "\r\n", "\n")
	list := func(name string) []string {
		start := strings.Index(src, "var "+name+" = ")
		if start < 0 {
			t.Fatalf("%s not found in pkg/remote/integration_test.go", name)
		}
		block := src[start : start+strings.Index(src[start:], "\n}\n")]
		var called []string
		for _, m := range regexp.MustCompile(`\{"(\w+)", \[\]any\{`).FindAllStringSubmatch(block, -1) {
			called = append(called, m[1])
		}
		return called
	}
	var reads, mutations []string
	for _, name := range servedMethods {
		if info, _ := classOf(name); info.Mutating {
			mutations = append(mutations, name)
		} else {
			reads = append(reads, name)
		}
	}
	if called := list("readOnlyCalls"); !slices.Equal(called, reads) {
		t.Errorf("the sshd read test calls %v,\nthe server serves the reads %v", called, reads)
	}
	called := list("mutationCalls")
	slices.Sort(called)
	if !slices.Equal(slices.Compact(called), mutations) {
		t.Errorf("the sshd mutation test calls %v,\nthe server serves the mutations %v", called, mutations)
	}
}
