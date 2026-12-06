package main

import (
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/harness"
)

// The real desktop probe reads the user's registry and /Applications, which
// the test home does not hide: no test probes the real host unless it asks.
func init() {
	desktopProbeFn = func() harness.DesktopProbe { return nil }
}

// stubDesktopProbe makes every sync pass of the test find the named apps
// at the given places.
func stubDesktopProbe(t *testing.T, installed map[string]string) {
	t.Helper()
	prev := desktopProbeFn
	desktopProbeFn = func() harness.DesktopProbe {
		return func(app harness.DesktopApp) string { return installed[app.Name] }
	}
	t.Cleanup(func() { desktopProbeFn = prev })
}

// The background sync lists installed desktop apps after the command-line
// tools with kind "desktop", and flags one the user uninstalls as missing
// on the next pass, keeping the user's flags (#611).
func TestSyncDetectsDesktopApps(t *testing.T) {
	apps := harness.KnownDesktopApps()
	if len(apps) == 0 {
		t.Fatal("the catalog has no desktop apps")
	}
	app := apps[0]
	tool := knownAIHarnesses[0]
	stubHarnessLookup(t, map[string]string{tool.Command: "/bin/" + tool.Command})
	stubDesktopProbe(t, map[string]string{app.Name: "found-here"})

	a := windowOn(t, seedConfig(t, "gitbox.json", func(*config.Config) {}))
	if !a.localSession.syncAIHarnessesLocal() {
		t.Fatal("first detection must change the config")
	}
	got := a.localSession.globalConfig().AIHarnesses
	if len(got) != 2 || got[0].Name != tool.Name || got[0].Kind != "" ||
		got[1].Name != app.Name || got[1].Kind != config.AIHarnessKindDesktop ||
		got[1].Command != "found-here" || got[1].Source != harness.SourceDetected || got[1].Missing {
		t.Fatalf("detected list = %+v", got)
	}
	if onDisk := loadConfig(t, a.cfgPath).Global.AIHarnesses; !harness.Equal(onDisk, got) {
		t.Errorf("saved list = %+v, want %+v", onDisk, got)
	}
	if a.localSession.syncAIHarnessesLocal() {
		t.Error("a stable host changed the config")
	}

	hidden := cloneHarnesses(got)
	hidden[1].Hidden = true
	if err := a.SaveAIHarnessesDTO(hidden); err != nil {
		t.Fatal(err)
	}
	stubDesktopProbe(t, nil)
	if !a.localSession.syncAIHarnessesLocal() {
		t.Fatal("an uninstalled app must change the config")
	}
	got = a.localSession.globalConfig().AIHarnesses
	if len(got) != 2 || !got[1].Missing || !got[1].Hidden || got[1].Kind != config.AIHarnessKindDesktop {
		t.Errorf("after uninstall = %+v", got)
	}
}
