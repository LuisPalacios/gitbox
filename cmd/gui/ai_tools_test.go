package main

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/harness"
)

// aiFlags maps each entry's name to its default and hidden flags.
func aiFlags(list []config.AIHarnessEntry) map[string][2]bool {
	out := make(map[string][2]bool, len(list))
	for _, h := range list {
		out[h.Name] = [2]bool{h.Default, h.Hidden}
	}
	return out
}

// aiToolsApp is a window on a saved test config holding entries, so its
// saves reach the file through the guarded config save.
func aiToolsApp(t *testing.T, entries []config.AIHarnessEntry) *App {
	t.Helper()
	return windowOn(t, seedConfig(t, "gitbox.json", func(c *config.Config) { c.Global.AIHarnesses = entries }))
}

// Saving two defaults keeps only the first; the list reaches the config on
// disk with the flags, and the next sync keeps them (#608).
func TestSaveAIHarnessesKeepsOneDefault(t *testing.T) {
	first, second := knownAIHarnesses[0], knownAIHarnesses[1]
	stubHarnessLookup(t, map[string]string{"/bin/" + first.Command: "/bin/" + first.Command, "/bin/" + second.Command: "/bin/" + second.Command})
	a := aiToolsApp(t, nil)
	err := a.SaveAIHarnessesDTO([]config.AIHarnessEntry{
		{Name: first.Name, Command: "/bin/" + first.Command, Source: harness.SourceDetected, Hidden: true},
		{Name: second.Name, Command: "/bin/" + second.Command, Source: harness.SourceDetected, Default: true},
		{Name: "Custom", Command: "/bin/" + first.Command, Args: []string{"--x"}, Source: harness.SourceUser, Default: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]bool{first.Name: {false, true}, second.Name: {true, false}, "Custom": {false, false}}
	disk := loadConfig(t, a.cfgPath).Global.AIHarnesses
	if got := aiFlags(disk); len(got) != 3 || got[first.Name] != want[first.Name] || got[second.Name] != want[second.Name] || got["Custom"] != want["Custom"] {
		t.Fatalf("saved flags = %v, want %v", got, want)
	}
	a.localSession.syncAIHarnessesLocal()
	a.localSession.syncAIHarnessesLocal()
	if got := aiFlags(a.localSession.globalConfig().AIHarnesses); got[first.Name] != want[first.Name] || got[second.Name] != want[second.Name] {
		t.Errorf("after two syncs the flags are %v, want %v", got, want)
	}
}

// The save refuses a list it cannot keep, with an i18n key and no value
// from the list, and changes nothing.
func TestSaveAIHarnessesValidates(t *testing.T) {
	a := aiToolsApp(t, []config.AIHarnessEntry{{Name: "Keep", Command: "keep", Source: harness.SourceUser}})
	for _, tc := range []struct {
		name string
		list []config.AIHarnessEntry
		want error
	}{
		{"empty name", []config.AIHarnessEntry{{Name: " ", Command: "x"}}, errAIToolNameRequired},
		{"empty command", []config.AIHarnessEntry{{Name: "X", Command: ""}}, errAIToolCommandRequired},
		{"duplicate name", []config.AIHarnessEntry{{Name: "X", Command: "x"}, {Name: "x", Command: "y"}}, errAIToolDuplicateName},
		{"unknown source", []config.AIHarnessEntry{{Name: "X", Command: "x", Source: "mine"}}, errAIToolInvalid},
		{"unknown kind", []config.AIHarnessEntry{{Name: "X", Command: "x", Kind: "web"}}, errAIToolInvalid},
		{"empty arg", []config.AIHarnessEntry{{Name: "X", Command: "x", Args: []string{""}}}, errAIToolInvalid},
		{"control character", []config.AIHarnessEntry{{Name: "X", Command: "x\nrm"}}, errAIToolInvalid},
	} {
		if err := a.SaveAIHarnessesDTO(tc.list); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	if got := a.localSession.globalConfig().AIHarnesses; len(got) != 1 || got[0].Name != "Keep" {
		t.Errorf("a refused save changed the list: %+v", got)
	}
}

// A session that shows a remote host never saves the AI tool list: neither
// this computer's file nor the host's changes, and the host serves no such
// call (#608).
func TestRemoteSessionRefusesAIHarnesses(t *testing.T) {
	w := newCrossWindow(t)
	before, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	win := newTestApp(withCfgPath(w.path), withBackend(&RemoteBackend{}))
	win.prefs = w.remote
	if win.capabilities().AITools {
		t.Fatal("a remote session offers AI tool editing")
	}
	list := []config.AIHarnessEntry{{Name: "Codex CLI", Command: "codex", Default: true}}
	if err := win.SaveAIHarnessesDTO(list); !errors.Is(err, errAIToolsLocalOnly) {
		t.Errorf("SaveAIHarnessesDTO = %v, want errAIToolsLocalOnly", err)
	}
	after, err := os.ReadFile(w.path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("a refused AI tool save changed the file")
	}
	if !w.local.capabilities().AITools {
		t.Error("the local session does not offer AI tool editing")
	}
	for _, name := range servedMethods {
		if name == "SaveAIHarnessesDTO" {
			t.Error("the server serves SaveAIHarnessesDTO")
		}
	}
}

// The save goes through the guarded config save: after another window
// saved, it is refused with config.changed instead of dropping that change,
// and the retry keeps both (#240).
func TestSaveAIHarnessesKeepsConcurrentChange(t *testing.T) {
	path := seedConfig(t, "gitbox.json", nil)
	one, two := windowOn(t, path), windowOn(t, path)
	if err := one.SetNestedScanDepth(4); err != nil {
		t.Fatal(err)
	}
	list := []config.AIHarnessEntry{{Name: "Codex CLI", Command: "codex", Source: harness.SourceUser, Default: true}}
	err := two.SaveAIHarnessesDTO(list)
	if code := toUserError(err).Code; code != "config.changed" {
		t.Fatalf("save after another window's save = %v (%s), want config.changed", err, code)
	}
	if got := loadConfig(t, path).Global; got.NestedScanDepth != 4 || len(got.AIHarnesses) != 0 {
		t.Fatalf("the refused save changed the file: depth %d, harnesses %+v", got.NestedScanDepth, got.AIHarnesses)
	}
	if err := two.SaveAIHarnessesDTO(list); err != nil {
		t.Fatalf("the retry after the reload = %v", err)
	}
	got := loadConfig(t, path).Global
	if got.NestedScanDepth != 4 || len(got.AIHarnesses) != 1 || !got.AIHarnesses[0].Default {
		t.Errorf("on disk: depth %d, harnesses %+v; want both changes", got.NestedScanDepth, got.AIHarnesses)
	}
}

// A save that lands while the background probe runs wins: the probe
// discards its result, and the next pass keeps the saved flags.
func TestSaveDuringHarnessProbeWins(t *testing.T) {
	first := knownAIHarnesses[0]
	stored := "/bin/" + first.Command
	// The entry starts missing and the probe finds it, so the probe has a
	// change to apply; the save differs from what it probed only by the
	// flags, which Equal now compares.
	a := aiToolsApp(t, []config.AIHarnessEntry{{Name: first.Name, Command: stored, Source: harness.SourceDetected, Missing: true}})

	probing, release := make(chan struct{}), make(chan struct{})
	prev := harnessLookupFn
	t.Cleanup(func() { harnessLookupFn = prev })
	blocked := false
	harnessLookupFn = func(command string, _ []string) string {
		if !blocked {
			blocked = true
			close(probing)
			<-release
		}
		if command == stored {
			return stored
		}
		return ""
	}
	done := make(chan bool)
	go func() { done <- a.localSession.syncAIHarnessesLocal() }()
	<-probing
	if err := a.SaveAIHarnessesDTO([]config.AIHarnessEntry{{Name: first.Name, Command: stored, Source: harness.SourceDetected, Missing: true, Default: true, Hidden: true}}); err != nil {
		t.Fatal(err)
	}
	close(release)
	if <-done {
		t.Error("the probe applied its result over the save")
	}

	want := [2]bool{true, true}
	if got := aiFlags(a.localSession.globalConfig().AIHarnesses)[first.Name]; got != want {
		t.Fatalf("after the racing probe the flags are %v, want the saved %v", got, want)
	}
	if !a.localSession.syncAIHarnessesLocal() {
		t.Error("the next sync did not clear the missing flag")
	}
	if got := aiFlags(a.localSession.globalConfig().AIHarnesses)[first.Name]; got != want {
		t.Errorf("the next sync changed the flags to %v, want %v", got, want)
	}
	if got := aiFlags(loadConfig(t, a.cfgPath).Global.AIHarnesses)[first.Name]; got != want {
		t.Errorf("flags on disk = %v, want %v", got, want)
	}
}

// A refused save leaves the list in memory and on disk as it was: a
// read-only window, and a window whose config did not load.
func TestSaveAIHarnessesRefusedKeepsList(t *testing.T) {
	keep := []config.AIHarnessEntry{{Name: "Keep", Command: "keep", Source: harness.SourceUser}}
	list := []config.AIHarnessEntry{{Name: "Codex CLI", Command: "codex", Source: harness.SourceUser, Default: true}}
	for _, refuse := range []struct {
		name string
		set  func(*App)
	}{
		{"read-only", func(a *App) { a.readOnly = true }},
		{"config not loaded", func(a *App) { a.cfgLoaded = false }},
	} {
		a := aiToolsApp(t, keep)
		refuse.set(a)
		if err := a.SaveAIHarnessesDTO(list); err == nil {
			t.Fatalf("%s: the save was not refused", refuse.name)
		}
		if got := a.localSession.globalConfig().AIHarnesses; len(got) != 1 || got[0].Name != "Keep" || got[0].Default {
			t.Errorf("%s: a refused save changed the list in memory: %+v", refuse.name, got)
		}
		if got := loadConfig(t, a.cfgPath).Global.AIHarnesses; len(got) != 1 || got[0].Name != "Keep" {
			t.Errorf("%s: a refused save reached the file: %+v", refuse.name, got)
		}
	}
}

// Re-detect from the AI tools page (#610) probes at once, every time: two
// calls back to back both reach the host, with no focus cooldown. It keeps
// the default and hidden flags and the user's tools, and returns the list.
func TestRedetectAIHarnessesSkipsCooldownAndKeepsFlags(t *testing.T) {
	first := knownAIHarnesses[0]
	stored := "/bin/" + first.Command
	probes := stubHarnessLookup(t, map[string]string{stored: stored})
	a := aiToolsApp(t, []config.AIHarnessEntry{
		{Name: first.Name, Command: stored, Source: harness.SourceDetected, Missing: true, Default: true, Hidden: true},
		{Name: "Mine", Command: "mine", Args: []string{"--model", "a b"}, Source: harness.SourceUser},
	})
	list, err := a.RedetectAIHarnesses()
	if err != nil {
		t.Fatal(err)
	}
	after := len(*probes)
	if after == 0 {
		t.Fatal("re-detect did not probe the host")
	}
	if _, err := a.RedetectAIHarnesses(); err != nil {
		t.Fatal(err)
	}
	if len(*probes) <= after {
		t.Error("the second re-detect in a row did not probe: a cooldown applied")
	}
	var got, mine *config.AIHarnessEntry
	for i := range list {
		switch list[i].Name {
		case first.Name:
			got = &list[i]
		case "Mine":
			mine = &list[i]
		}
	}
	if got == nil || got.Missing || !got.Default || !got.Hidden {
		t.Errorf("re-detected entry = %+v, want installed with default and hidden kept", got)
	}
	if mine == nil || len(mine.Args) != 2 || mine.Args[1] != "a b" {
		t.Errorf("the user's tool = %+v, want it unchanged", mine)
	}
}

// A re-detect that starts while the periodic harness task probes waits for
// it: harnessMu serializes them, so they never probe at the same time.
func TestRedetectAIHarnessesWaitsForRunningProbe(t *testing.T) {
	a := aiToolsApp(t, nil)
	probing, release := make(chan struct{}), make(chan struct{})
	prev := harnessLookupFn
	t.Cleanup(func() { harnessLookupFn = prev })
	var mu sync.Mutex
	calls, blocked := 0, false
	harnessLookupFn = func(string, []string) string {
		mu.Lock()
		calls++
		first := !blocked
		blocked = true
		mu.Unlock()
		if first {
			close(probing)
			<-release
		}
		return ""
	}
	periodic := make(chan error)
	go func() { periodic <- a.localSession.detectHarnesses(context.Background()) }()
	<-probing
	mu.Lock()
	before := calls
	mu.Unlock()
	redetect := make(chan error)
	go func() { _, err := a.RedetectAIHarnesses(); redetect <- err }()
	select {
	case <-redetect:
		t.Fatal("re-detect finished while the periodic probe still held the host")
	case <-time.After(100 * time.Millisecond):
	}
	mu.Lock()
	during := calls
	mu.Unlock()
	if during != before {
		t.Errorf("re-detect probed %d times while the periodic probe ran", during-before)
	}
	close(release)
	if err := <-periodic; err != nil {
		t.Fatal(err)
	}
	if err := <-redetect; err != nil {
		t.Fatal(err)
	}
}

// A window that shows a remote host refuses re-detect, and the host serves
// no such call (#610).
func TestRemoteSessionRefusesRedetectAIHarnesses(t *testing.T) {
	w := newCrossWindow(t)
	win := newTestApp(withCfgPath(w.path), withBackend(&RemoteBackend{}))
	win.prefs = w.remote
	if _, err := win.RedetectAIHarnesses(); !errors.Is(err, errAIToolsLocalOnly) {
		t.Errorf("RedetectAIHarnesses = %v, want errAIToolsLocalOnly", err)
	}
	for _, name := range servedMethods {
		if name == "RedetectAIHarnesses" {
			t.Error("the server serves RedetectAIHarnesses")
		}
	}
}
