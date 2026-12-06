package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/ops"
)

// newPrefsApp builds an App the way a non-local backend will: the backend
// owns its config, and the client preferences live in the gitbox.json at
// localPath.
func newPrefsApp(backend Backend, localPath string) *App {
	return newTestApp(withBackend(backend), withPrefs(newFilePrefs(localPath)))
}

// seedConfig writes a valid config with one account and one source, changed
// by edit, and returns its path.
func seedConfig(t *testing.T, name string, edit func(*config.Config)) string {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{
		Version: config.CurrentVersion,
		Global:  config.GlobalConfig{Roots: []string{filepath.Join(dir, "git")}},
		Accounts: map[string]config.Account{
			"acct": {Provider: "github", URL: "https://github.com", Username: "alice", Name: "Alice", Email: "a@e"},
		},
		Sources: map[string]config.Source{"acct": {Account: "acct"}},
	}
	if edit != nil {
		edit(cfg)
	}
	path := filepath.Join(dir, name)
	if err := config.Save(cfg, path); err != nil {
		t.Fatalf("seeding %s: %v", name, err)
	}
	return path
}

// fileBackend is a Backend whose config lives in its own file: the local
// backend of a second App, standing in for a gitbox-server on another host.
func fileBackend(t *testing.T, path string) Backend {
	t.Helper()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return localBackend{newTestApp(withCfg(cfg), withCfgPath(path), withCfgLoaded()).localSession}
}

func loadConfig(t *testing.T, path string) *config.Config {
	t.Helper()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("loading %s: %v", path, err)
	}
	return cfg
}

// fileStamp records a file's content hash and modification time.
type fileStamp struct {
	sum   [sha256.Size]byte
	mtime time.Time
}

func stamp(t *testing.T, path string) fileStamp {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fileStamp{sha256.Sum256(data), info.ModTime()}
}

func TestPrefsOverlay(t *testing.T) {
	backendPath := seedConfig(t, "backend.json", func(c *config.Config) {
		c.Global.Theme = "dark"
		c.Global.Language = "es"
		c.Global.IgnoredClones = []string{"/on/the/backend"}
	})
	localPath := seedConfig(t, "local.json", func(c *config.Config) {
		c.Global.Theme = "light"
		c.Global.IgnoredClones = []string{"/on/the/client"}
	})
	a := newPrefsApp(fileBackend(t, backendPath), localPath)

	check := func(what string, dto ConfigDTO, err error, theme string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if dto.Global.Theme != theme {
			t.Errorf("%s: theme = %q, want the client's %q", what, dto.Global.Theme, theme)
		}
		if dto.Global.Language != "" {
			t.Errorf("%s: language = %q, want the client's (unset)", what, dto.Global.Language)
		}
		if got := dto.Global.IgnoredClones; len(got) != 1 || got[0] != "/on/the/backend" {
			t.Errorf("%s: ignored_clones = %v, want the backend's", what, got)
		}
	}
	dto, err := a.GetConfig()
	check("GetConfig", dto, err, "light")
	snap, err := a.GetStartupSnapshot()
	check("GetStartupSnapshot", snap.Config, err, "light")

	before := stamp(t, backendPath)
	if err := a.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetLanguage("es"); err != nil {
		t.Fatal(err)
	}
	if after := stamp(t, backendPath); after != before {
		t.Errorf("setting a preference touched the backend's file")
	}
	local := loadConfig(t, localPath)
	if local.Global.Theme != "dark" || local.Global.Language != "es" {
		t.Errorf("local file: theme %q, language %q; want dark, es", local.Global.Theme, local.Global.Language)
	}
	if got := local.Global.IgnoredClones; len(got) != 1 || got[0] != "/on/the/client" {
		t.Errorf("saving a preference changed the local file's domain keys: %v", got)
	}

	// An edit made outside the app shows up after a reload.
	local.Global.Theme = "light"
	local.Global.Language = ""
	if err := config.Save(local, localPath); err != nil {
		t.Fatal(err)
	}
	dto, err = a.ReloadConfig()
	check("ReloadConfig", dto, err, "light")
}

func TestCollapsedSplit(t *testing.T) {
	backendPath := seedConfig(t, "backend.json", nil)
	// The local file knows the same source, so a leaked source key would
	// survive the prune on save and fail the test.
	localPath := seedConfig(t, "local.json", nil)
	a := newPrefsApp(fileBackend(t, backendPath), localPath)

	state := config.CollapsedState{Sidebar: true, Sources: []string{"acct"}, View: "all"}
	if err := a.SetCollapsed(state); err != nil {
		t.Fatal(err)
	}

	// The rail is the session's own (#385), in the client's file.
	localGlobal := loadConfig(t, localPath).Global
	if local := localGlobal.Collapsed; local != nil {
		t.Errorf("local collapsed = %+v, want none: the rail is the session's", local)
	}
	if p := config.ExtractPrefs(&config.Config{Global: localGlobal}); !p.SidebarCollapsedFor(a.activeAlias()) || p.SidebarCollapsed {
		t.Errorf("local session prefs = %+v, want only the session's rail folded", p.Remotes)
	}
	backend := loadConfig(t, backendPath).Global.Collapsed
	if want := (&config.CollapsedState{Sources: []string{"acct"}, View: "all"}); !reflect.DeepEqual(backend, want) {
		t.Errorf("backend collapsed = %+v, want everything but the sidebar", backend)
	}
	if cfg, err := a.GetConfig(); err != nil {
		t.Fatal(err)
	} else if got := cfg.Global.Collapsed; !reflect.DeepEqual(got, &state) {
		t.Errorf("GetConfig collapsed = %+v, want %+v", got, state)
	}

	// A change that leaves the sidebar alone does not write the local file.
	before := stamp(t, localPath)
	state.Sources = nil
	if err := a.SetCollapsed(state); err != nil {
		t.Fatal(err)
	}
	if stamp(t, localPath) != before {
		t.Errorf("a domain-only change wrote the local file")
	}
	if cfg, err := a.GetConfig(); err != nil {
		t.Fatal(err)
	} else if got := cfg.Global.Collapsed; !reflect.DeepEqual(got, &state) {
		t.Errorf("GetConfig collapsed = %+v, want %+v", got, state)
	}
}

func TestLocalModeSingleFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	path := seedConfig(t, "gitbox.json", nil)
	seed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a := newTestApp(withCfg(loadConfig(t, path)), withCfgPath(path), withCfgLoaded())
	if _, ok := a.clientPrefs().(sharedPrefs); !ok {
		t.Fatalf("a local App must share its config with the preferences, got %T", a.clientPrefs())
	}

	apps := []TerminalAppInfo{{ID: "wez", Name: "WezTerm", Command: "wezterm", ArgsTemplate: []string{"start", "--cwd", "{path}"}}}
	shells := []ShellInfo{{ID: "zsh", Name: "zsh", Command: "/bin/zsh", Args: []string{"-l"}}}
	profiles := []TerminalProfileInfo{{ID: "wez-zsh", Name: "WezTerm + zsh", TerminalID: "wez", ShellID: "zsh", Default: true, Source: "user"}}
	collapsed := config.CollapsedState{Sidebar: true, Sources: []string{"acct"}, View: "all"}
	account := config.Account{Provider: "github", URL: "https://github.com", Username: "bob", Name: "Bob", Email: "b@e", DefaultCredentialType: "token"}

	steps := []struct {
		name string
		run  func() error
	}{
		{"SetTheme", func() error { return a.SetTheme("dark") }},
		{"SetLanguage", func() error { return a.SetLanguage("es") }},
		{"SetCollapsed", func() error { return a.SetCollapsed(collapsed) }},
		{"SaveTerminalProfilesDTO", func() error { return a.SaveTerminalProfilesDTO(apps, shells, profiles) }},
		{"AddAccount", func() error {
			return a.AddAccount(AddAccountRequest{Key: "second", Provider: account.Provider, URL: account.URL,
				Username: account.Username, Name: account.Name, Email: account.Email, CredentialType: account.DefaultCredentialType})
		}},
	}
	for _, step := range steps {
		if err := step.run(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
	}

	// The expected file: the seed, the four preferences and the account.
	wantPath := filepath.Join(t.TempDir(), "want.json")
	if err := os.WriteFile(wantPath, seed, 0o644); err != nil {
		t.Fatal(err)
	}
	want := loadConfig(t, wantPath)
	want.Global.Theme = "dark"
	want.Global.Language = "es"
	// The rail is the local session's own (#385); the rest of collapsed is domain.
	want.Global.Collapsed = &config.CollapsedState{Sources: collapsed.Sources, View: collapsed.View}
	want.Global.Local = &config.SessionPrefs{SidebarCollapsed: new(true)}
	want.Global.TerminalApps = []config.TerminalApp{{ID: "wez", Name: "WezTerm", Command: "wezterm", ArgsTemplate: []string{"start", "--cwd", "{path}"}}}
	want.Global.Shells = []config.ShellEntry{{ID: "zsh", Name: "zsh", Command: "/bin/zsh", Args: []string{"-l"}}}
	want.Global.TerminalProfiles = []config.TerminalProfile{{ID: "wez-zsh", Name: "WezTerm + zsh", TerminalID: "wez", ShellID: "zsh", Default: true, Source: "user"}}
	if err := ops.AddAccount(want, "second", account); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(want, wantPath); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantData, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, wantData) {
		t.Errorf("config on disk after the session:\n%s\nwant:\n%s", got, wantData)
	}
}

func TestSaveGuardLocalFile(t *testing.T) {
	setTheme := func(p *config.ClientPrefs) { p.Theme = "dark" }

	t.Run("file that never parsed", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "gitbox.json")
		broken := []byte(`{"version": 5, "global": {`)
		if err := os.WriteFile(path, broken, 0o644); err != nil {
			t.Fatal(err)
		}
		f := newFilePrefs(path)
		if err := f.Update(setTheme); err == nil || !strings.Contains(err.Error(), "refusing to save") {
			t.Errorf("Update = %v, want a refusal", err)
		}
		if data, _ := os.ReadFile(path); !bytes.Equal(data, broken) {
			t.Errorf("the unparsed file was overwritten: %s", data)
		}
	})

	t.Run("file broken after a good load", func(t *testing.T) {
		path := seedConfig(t, "gitbox.json", func(c *config.Config) { c.Global.Theme = "light" })
		f := newFilePrefs(path)
		broken := []byte(`not json`)
		if err := os.WriteFile(path, broken, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := f.Update(setTheme); err == nil {
			t.Errorf("Update saved over a file it could not reload")
		}
		if data, _ := os.ReadFile(path); !bytes.Equal(data, broken) {
			t.Errorf("the broken file was overwritten: %s", data)
		}
		if got := f.Get().Theme; got != "light" {
			t.Errorf("theme in memory = %q, want the last good one", got)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "gitbox.json")
		if err := newFilePrefs(path).Update(setTheme); err == nil {
			t.Errorf("Update created a config from nothing")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("a file appeared at %s", path)
		}
	})

	t.Run("invalid remote", func(t *testing.T) {
		path := seedConfig(t, "gitbox.json", nil)
		before := stamp(t, path)
		err := newFilePrefs(path).Update(func(p *config.ClientPrefs) {
			p.Remotes = []config.RemoteEntry{{Alias: "-oProxyCommand=x"}}
		})
		if err == nil || stamp(t, path) != before {
			t.Errorf("Update saved a remote that the next load would reject: %v", err)
		}
	})
}

// crossWindow is one machine's gitbox.json with the processes that share it
// (#240): the local window and the store of a remote window.
type crossWindow struct {
	path   string
	local  *App
	remote *filePrefs
}

func newCrossWindow(t *testing.T) crossWindow {
	t.Helper()
	path := seedConfig(t, "gitbox.json", func(c *config.Config) {
		c.Global.Theme = "light"
		c.Global.Language = "en"
	})
	local := newTestApp(withCfgPath(path))
	local.be().Init(context.Background())
	t.Cleanup(local.closeSession)
	return crossWindow{path: path, local: local, remote: newFilePrefs(path)}
}

func (w crossWindow) remoteSets(t *testing.T, change func(*config.ClientPrefs)) {
	t.Helper()
	if err := w.remote.Update(change); err != nil {
		t.Fatal(err)
	}
}

// A domain save in the local window keeps the preferences a remote window
// saved meanwhile, whichever path saves: the harness watcher, a collapse,
// a setting. Afterwards the local window's memory matches the file.
func TestLocalSaveKeepsAnotherWindowsPrefs(t *testing.T) {
	if len(knownAIHarnesses) == 0 {
		t.Skip("no known harness to detect")
	}
	w := newCrossWindow(t)

	w.remoteSets(t, func(p *config.ClientPrefs) { p.Theme, p.Language = "dark", "es" })
	stubHarnessLookup(t, map[string]string{knownAIHarnesses[0].Command: "/opt/bin/" + knownAIHarnesses[0].Command})
	if !w.local.syncAIHarnessesLocal() {
		t.Fatal("the harness watcher found nothing to save")
	}
	disk := loadConfig(t, w.path).Global
	if disk.Theme != "dark" || disk.Language != "es" || len(disk.AIHarnesses) == 0 {
		t.Errorf("after the watcher's save: theme %q, language %q, %d harnesses", disk.Theme, disk.Language, len(disk.AIHarnesses))
	}
	if got := w.local.clientPrefs().Get(); got.Theme != "dark" || got.Language != "es" {
		t.Errorf("the local window's memory says theme %q, language %q", got.Theme, got.Language)
	}

	w.remoteSets(t, func(p *config.ClientPrefs) { p.RemoteTint = "#14b8a6" })
	if err := w.local.SetCollapsed(config.CollapsedState{Sidebar: true, Sources: []string{"acct"}}); err != nil {
		t.Fatal(err)
	}
	disk = loadConfig(t, w.path).Global
	if disk.RemoteTint != "#14b8a6" || disk.Collapsed == nil || !localSidebar(disk) || !slices.Equal(disk.Collapsed.Sources, []string{"acct"}) {
		t.Errorf("after SetCollapsed: remote tint %q, collapsed %+v, local %+v", disk.RemoteTint, disk.Collapsed, disk.Local)
	}

	w.remoteSets(t, func(p *config.ClientPrefs) { p.Language = "en" })
	if err := w.local.SetNestedScanDepth(3); err != nil {
		t.Fatal(err)
	}
	disk = loadConfig(t, w.path).Global
	if disk.Language != "en" || disk.NestedScanDepth != 3 || disk.Theme != "dark" {
		t.Errorf("after SetNestedScanDepth: language %q, depth %d, theme %q", disk.Language, disk.NestedScanDepth, disk.Theme)
	}
}

// A preference change in the local window touches only its own key, and a
// remote window with a stale view keeps the local window's change.
func TestLocalPrefChangeKeepsAnotherWindowsPrefs(t *testing.T) {
	w := newCrossWindow(t)
	w.remoteSets(t, func(p *config.ClientPrefs) { p.Language = "es" })
	if err := w.local.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if disk := loadConfig(t, w.path).Global; disk.Theme != "dark" || disk.Language != "es" {
		t.Errorf("after the local SetTheme: theme %q, language %q", disk.Theme, disk.Language)
	}

	// The other way round: the remote window still holds theme dark.
	if err := w.local.SetTheme("light"); err != nil {
		t.Fatal(err)
	}
	w.remoteSets(t, func(p *config.ClientPrefs) { p.RemoteTint = "#14b8a6" })
	if disk := loadConfig(t, w.path).Global; disk.Theme != "light" || disk.RemoteTint != "#14b8a6" || disk.Language != "es" {
		t.Errorf("after the remote window's change: theme %q, remote tint %q, language %q", disk.Theme, disk.RemoteTint, disk.Language)
	}
	if got := w.remote.Get().Theme; got != "light" {
		t.Errorf("the remote window's view says theme %q", got)
	}
}

// The Terminals page saves through the window's own preference store
// (#598): a save there keeps the accounts, roots and preferences other
// windows saved since this one loaded the file (#240), and the window's
// memory follows the file, so its menus use the new profiles at once.
func TestTerminalsPageSaveKeepsOtherChanges(t *testing.T) {
	w := newCrossWindow(t)
	other := windowOn(t, w.path)

	root := t.TempDir()
	if err := other.AddRoot(root); err != nil {
		t.Fatal(err)
	}
	w.remoteSets(t, func(p *config.ClientPrefs) { p.Theme = "dark" })

	apps := []TerminalAppInfo{{ID: "wezterm", Name: "WezTerm", Command: "/opt/wezterm"}}
	profiles := []TerminalProfileInfo{{ID: "p1", Name: "WezTerm", TerminalID: "wezterm", Default: true, Source: "user"}}
	if err := w.local.SaveTerminalProfilesDTO(apps, nil, profiles); err != nil {
		t.Fatal(err)
	}
	disk := loadConfig(t, w.path).Global
	if !slices.Contains(disk.Roots, root) || disk.Theme != "dark" || len(disk.TerminalApps) != 1 || len(disk.TerminalProfiles) != 1 {
		t.Errorf("after the Terminals page's save: roots %v, theme %q, %d apps, %d profiles", disk.Roots, disk.Theme, len(disk.TerminalApps), len(disk.TerminalProfiles))
	}
	if got := w.local.localSession.globalConfig().TerminalProfiles; len(got) != 1 || got[0].ID != "p1" {
		t.Errorf("the window's launches see profiles %+v, want the saved one", got)
	}
}

// A session that shows a remote host never saves terminal profiles (#598):
// neither a save nor a re-detection writes this computer's file, and the
// host serves no such call.
func TestRemoteSessionRefusesTerminalProfiles(t *testing.T) {
	w := newCrossWindow(t)
	before, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	win := newTestApp(withCfgPath(w.path), withBackend(&RemoteBackend{}))
	win.prefs = w.remote
	if win.capabilities().TerminalProfiles {
		t.Fatal("a remote session offers terminal profile editing")
	}
	profiles := []TerminalProfileInfo{{ID: "p1", Name: "WezTerm", TerminalID: "wezterm", Default: true, Source: "user"}}
	if err := win.SaveTerminalProfilesDTO(nil, nil, profiles); !errors.Is(err, errTerminalsLocalOnly) {
		t.Errorf("SaveTerminalProfilesDTO = %v, want errTerminalsLocalOnly", err)
	}
	if _, err := win.RedetectProfiles(); !errors.Is(err, errTerminalsLocalOnly) {
		t.Errorf("RedetectProfiles = %v, want errTerminalsLocalOnly", err)
	}
	after, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("a refused terminal profile call changed the file")
	}
	if !w.local.capabilities().TerminalProfiles {
		t.Error("the local session does not offer terminal profile editing")
	}
}

// localSidebar is the local session's own sidebar rail (#385).
func localSidebar(g config.GlobalConfig) bool {
	return g.Local != nil && g.Local.SidebarCollapsed != nil && *g.Local.SidebarCollapsed
}

// Inside one process, preference changes and domain saves take the same
// lock: running them side by side neither deadlocks nor loses an update.
func TestPrefChangesAndDomainSavesInterleave(t *testing.T) {
	w := newCrossWindow(t)
	const rounds = 20
	var wg sync.WaitGroup
	errs := make(chan error, 3*rounds+1)
	wg.Go(func() {
		for i := 1; i <= rounds; i++ {
			errs <- w.local.SetNestedScanDepth(i)
		}
	})
	wg.Go(func() {
		for i := range rounds {
			errs <- w.local.SetTheme([]string{"light", "dark"}[i%2])
		}
		errs <- w.local.SetLanguage("es")
	})
	wg.Go(func() {
		for range rounds {
			errs <- w.local.SetCollapsed(config.CollapsedState{Sidebar: true, Sources: []string{"acct"}})
		}
	})
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("preference changes and domain saves deadlocked")
	}
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	disk := loadConfig(t, w.path).Global
	if disk.NestedScanDepth != rounds || disk.Theme != "dark" || disk.Language != "es" || disk.Collapsed == nil || !localSidebar(disk) {
		t.Errorf("an update was lost: depth %d, theme %q, language %q, collapsed %+v, local %+v", disk.NestedScanDepth, disk.Theme, disk.Language, disk.Collapsed, disk.Local)
	}
	if got := w.local.clientPrefs().Get(); got.Theme != disk.Theme || got.Language != disk.Language {
		t.Errorf("memory %q/%q, disk %q/%q", got.Theme, got.Language, disk.Theme, disk.Language)
	}
}

// A file that no longer parses stays untouched until the user repairs it.
func TestUnreadablePrefsKeepMemory(t *testing.T) {
	w := newCrossWindow(t)
	if err := os.WriteFile(w.path, []byte("{ not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.local.SetNestedScanDepth(3); !isConfigChanged(err) {
		t.Fatalf("expected conflict: %v", err)
	}
	if w.local.cfgLoaded || w.local.cfgLoadError == "" {
		t.Fatal("editing should be blocked until reload or repair")
	}
	if err := w.local.SetTheme("dark"); err == nil {
		t.Fatal("saved preference over invalid JSON")
	}
	data, err := os.ReadFile(w.path)
	if err != nil || string(data) != "{ not json" {
		t.Fatalf("invalid file overwritten: %q, %v", data, err)
	}
}

// SetCloneSplit saves the list's share of the split layout (#570), rounded
// to three decimals: the default 42 % leaves global.clone_split out of the
// file, and a share out of range is refused and keeps the saved one.
func TestSetCloneSplit(t *testing.T) {
	path := seedConfig(t, "gitbox.json", nil)
	a := newTestApp(withCfg(loadConfig(t, path)), withCfgPath(path), withCfgLoaded())
	saved := func() float64 { return loadConfig(t, path).Global.CloneSplit }
	for _, c := range []struct{ ratio, disk float64 }{
		{0.3, 0.3}, {0.4237, 0.424}, {0.85, 0.85}, {0.42, 0}, {0.15, 0.15}, {0.4201, 0},
	} {
		if err := a.SetCloneSplit(c.ratio); err != nil {
			t.Fatalf("SetCloneSplit(%v) = %v", c.ratio, err)
		}
		if got := saved(); got != c.disk {
			t.Errorf("after SetCloneSplit(%v) clone_split = %v, want %v", c.ratio, got, c.disk)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Positive control: the file holds the global section the key would be in.
	if !strings.Contains(string(data), `"global"`) || strings.Contains(string(data), "clone_split") {
		t.Errorf("the default share must leave clone_split out of the file:\n%s", data)
	}
	if err := a.SetCloneSplit(0.3); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []float64{0, 0.1, 0.9, -0.42, math.NaN(), math.Inf(1)} {
		if err := a.SetCloneSplit(bad); err == nil || saved() != 0.3 {
			t.Errorf("SetCloneSplit(%v) = %v, saved %v; want a refusal that keeps 0.3", bad, err, saved())
		}
	}
	if got := config.CloneSplitOf(a.clientPrefs().Get().CloneSplit); got != 0.3 {
		t.Errorf("the preference reads %v, want 0.3", got)
	}
}

// SetHistoryDetail saves the place and size of the History's version
// detail (#574, #580): defaults stay out of the file, all of them drop the
// key, and a place or size out of range is refused and keeps the saved one.
func TestSetHistoryDetail(t *testing.T) {
	path := seedConfig(t, "gitbox.json", nil)
	a := newTestApp(withCfg(loadConfig(t, path)), withCfgPath(path), withCfgLoaded())
	saved := func() *config.HistoryDetail { return loadConfig(t, path).Global.HistoryDetail }
	for _, c := range []struct {
		place               string
		width, height, dock int
		disk                *config.HistoryDetail
	}{
		{"below", 380, 232, 320, &config.HistoryDetail{Place: "below"}},
		{"right", 420, 232, 320, &config.HistoryDetail{Width: 420}},
		{"below", 300, 120, 320, &config.HistoryDetail{Place: "below", Width: 300, Height: 120}},
		{"full", 380, 232, 320, &config.HistoryDetail{Place: "full"}},
		{"full", 380, 232, 200, &config.HistoryDetail{Place: "full", Dock: 200}},
		{"right", 380, 232, 320, nil},
	} {
		if err := a.SetHistoryDetail(c.place, c.width, c.height, c.dock); err != nil {
			t.Fatalf("SetHistoryDetail(%s, %d, %d, %d) = %v", c.place, c.width, c.height, c.dock, err)
		}
		if got := saved(); (got == nil) != (c.disk == nil) || (got != nil && *got != *c.disk) {
			t.Errorf("after SetHistoryDetail(%s, %d, %d, %d) history_detail = %+v, want %+v", c.place, c.width, c.height, c.dock, got, c.disk)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"global"`) || strings.Contains(string(data), "history_detail") {
		t.Errorf("the defaults must leave history_detail out of the file:\n%s", data)
	}
	if err := a.SetHistoryDetail("full", 400, 300, 480); err != nil {
		t.Fatal(err)
	}
	want := config.HistoryDetail{Place: "full", Width: 400, Height: 300, Dock: 480}
	for _, bad := range []struct {
		place               string
		width, height, dock int
	}{
		{"left", 400, 300, 480}, {"", 400, 300, 480}, {"below", 299, 300, 480}, {"below", 4001, 300, 480},
		{"below", 400, 119, 480}, {"below", 400, 4001, 480}, {"full", 400, 300, 199}, {"full", 400, 300, 4001},
	} {
		if err := a.SetHistoryDetail(bad.place, bad.width, bad.height, bad.dock); err == nil || saved() == nil || *saved() != want {
			t.Errorf("SetHistoryDetail(%+v) = %v, saved %+v; want a refusal that keeps %+v", bad, err, saved(), want)
		}
	}
	if got := config.HistoryDetailOf(a.clientPrefs().Get().HistoryDetail); got != want {
		t.Errorf("the preference reads %+v, want %+v", got, want)
	}
}

// SetCloneLayout saves where an opened clone shows (#547): split, the
// default, leaves global.clone_layout out of the file, and an unknown
// layout is refused and keeps the saved one.
func TestSetCloneLayout(t *testing.T) {
	path := seedConfig(t, "gitbox.json", nil)
	a := newTestApp(withCfg(loadConfig(t, path)), withCfgPath(path), withCfgLoaded())
	saved := func() string { return loadConfig(t, path).Global.CloneLayout }
	for _, c := range []struct{ layout, disk string }{
		{"page", "page"}, {"inline", "inline"}, {"split", ""},
	} {
		if err := a.SetCloneLayout(c.layout); err != nil {
			t.Fatalf("SetCloneLayout(%s) = %v", c.layout, err)
		}
		if got := saved(); got != c.disk {
			t.Errorf("after SetCloneLayout(%s) clone_layout = %q, want %q", c.layout, got, c.disk)
		}
		if got := config.CloneLayoutOf(a.clientPrefs().Get().CloneLayout); got != c.layout {
			t.Errorf("after SetCloneLayout(%s) the preference reads %q", c.layout, got)
		}
	}
	if err := a.SetCloneLayout("page"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "full", "PAGE"} {
		if err := a.SetCloneLayout(bad); err == nil || saved() != "page" {
			t.Errorf("SetCloneLayout(%q) = %v, saved %q; want a refusal that keeps page", bad, err, saved())
		}
	}
}
