//go:build !gitboxserver

package main

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// launchedIn is a window process of the machine of path that started in
// the view saved there, as main.go loads it before the window opens.
func launchedIn(t *testing.T, path, mode, alias string) (*App, *recordingSink) {
	t.Helper()
	a, sink := windowProcess(t, path, mode, alias)
	a.loadViewMode(loadConfig(t, path).Global.SessionView)
	return a, sink
}

// The main window advertises support for multiple sessions in either view.
// Each auxiliary window keeps its own session.
func TestMultiSessionFollowsTheWindow(t *testing.T) {
	for _, view := range []string{"", viewTabs, viewPill, "windows", "compact"} {
		for _, mode := range []string{"", "remote", "remotes", "terminals"} {
			a := newTestApp()
			a.windowMode = mode
			a.loadViewMode(view)
			want := mode == ""
			if got := a.MultiSessionEnabled(); got != want {
				t.Errorf("view %q, window %q: MultiSessionEnabled = %v, want %v", view, mode, got, want)
			}
			if got := a.presenceOwner().MultiSession; got != want {
				t.Errorf("view %q, window %q: presence MultiSession = %v, want %v", view, mode, got, want)
			}
			wantMode := ""
			if want {
				wantMode = config.SessionViewOf(view)
			}
			if got := a.GetViewMode().Mode; got != wantMode {
				t.Errorf("view %q, window %q: GetViewMode().Mode = %q, want %q", view, mode, got, wantMode)
			}
		}
	}
}

// An existing windows preference opens tabs on upgrade. Connect opens the
// host in the main window, and a switch to pill survives the next launch.
func TestRetiredWindowsViewOpensTabs(t *testing.T) {
	path := seedConfig(t, "gitbox.json", func(c *config.Config) {
		c.Global.SessionView = "windows"
		c.Global.Remotes = []config.RemoteEntry{{Alias: "box"}}
	})
	main, _ := launchedIn(t, path, "", "")
	if got := main.GetViewMode(); got != (ViewModeDTO{Mode: viewTabs, Saved: viewTabs}) {
		t.Fatalf("legacy windows preference = %+v, want tabs", got)
	}
	if err := main.claimActive(); err != nil {
		t.Fatal(err)
	}
	starts := recordStarts(t, nil)
	var dials atomic.Int32
	if res := main.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the main window = %+v", res)
	}
	if got := starts(); len(got) != 0 || main.activeSession().id != "remote:box" {
		t.Fatalf("Connect launched %q, active session %q, want a tab for box", got, main.activeSession().id)
	}
	if err := main.SetViewMode(viewPill); err != nil {
		t.Fatal(err)
	}
	next, _ := launchedIn(t, path, "", "")
	if got := next.GetViewMode(); got != (ViewModeDTO{Mode: viewPill, Saved: viewPill}) {
		t.Errorf("next launch = %+v, want pill", got)
	}
}

// The main window keeps its geometry under the local session in every view
// (#391): closing it while a remote tab is active writes global.local, not
// that remote's entry, so the remote's own window keeps its size.
func TestWindowGeometryIgnoresTheActiveTab(t *testing.T) {
	path := machine(t, "box")
	a, _ := windowProcess(t, path, "", "")
	if err := a.claimActive(); err != nil {
		t.Fatal(err)
	}
	var dials atomic.Int32
	if _, err := a.openSession("remote:box", countingDial(&dials)); err != nil {
		t.Fatal(err)
	}
	if a.activeAlias() != "box" {
		t.Fatalf("active session = %q, want the tab of box", a.activeAlias())
	}
	a.windowGeom = func() (int, int, int, int, bool) { return 7, 8, 900, 700, true }
	a.beforeClose(context.Background())
	got := loadConfig(t, path).Global
	want := &config.WindowState{X: 7, Y: 8, Width: 900, Height: 700}
	if got.Local == nil || !reflect.DeepEqual(got.Local.Window, want) {
		t.Errorf("global.local = %+v, want the main window's geometry", got.Local)
	}
	if got.Remotes[0].Window != nil {
		t.Errorf("the main window wrote its geometry in the entry of box: %+v", got.Remotes[0].Window)
	}
}
