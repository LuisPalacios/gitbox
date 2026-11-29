//go:build !gitboxserver

package main

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// The view of the main window's sessions (#391): tabs and pill hold every
// session in the main window's process, separate windows gives each remote
// session a window process of its own. The view a process starts in decides
// which, so the preference applies to the windows of the next launch.

// launchedIn is a window process of the machine of path that started in
// the view saved there, as main.go loads it before the window opens.
func launchedIn(t *testing.T, path, mode, alias string) (*App, *recordingSink) {
	t.Helper()
	a, sink := windowProcess(t, path, mode, alias)
	a.loadViewMode(loadConfig(t, path).Global.SessionView)
	return a, sink
}

// Only a main window that started in tabs or pill opens sessions beside its
// own, and its presence says so; separate windows, a remote window, the
// Remote hosts window and the terminals manager never do, whatever the
// saved view. Only the main window reports a view.
func TestMultiSessionFollowsTheLaunchView(t *testing.T) {
	for _, view := range []string{"", viewTabs, viewPill, viewWindows, "compact"} {
		for _, mode := range []string{"", "remote", "remotes", "terminals"} {
			a := newTestApp()
			a.windowMode = mode
			a.loadViewMode(view)
			want := mode == "" && view != viewWindows
			if got := a.multiSession(); got != want {
				t.Errorf("view %q, window %q: multiSession = %v, want %v", view, mode, got, want)
			}
			if got := a.MultiSessionEnabled(); got != want {
				t.Errorf("view %q, window %q: MultiSessionEnabled = %v, want %v", view, mode, got, want)
			}
			if got := a.presenceOwner().MultiSession; got != want {
				t.Errorf("view %q, window %q: presence MultiSession = %v, want %v", view, mode, got, want)
			}
			wantMode := ""
			if mode == "" {
				wantMode = config.SessionViewOf(view)
			}
			if got := a.sessionView(); mode == "" && got != wantMode {
				t.Errorf("view %q: the main window shows %q, want %q", view, got, wantMode)
			}
			if got := a.GetViewMode().Mode; got != wantMode {
				t.Errorf("view %q, window %q: GetViewMode().Mode = %q, want %q", view, mode, got, wantMode)
			}
		}
	}
}

// The view survives a restart: the next launch starts in the view the last
// one saved. A main window launched in separate windows keeps them until it
// quits, whichever view is saved meanwhile, and refuses a session beside
// its own.
func TestViewModeSurvivesARestart(t *testing.T) {
	path := machine(t, "box")
	first, _ := launchedIn(t, path, "", "")
	if err := first.SetViewMode(viewWindows); err != nil {
		t.Fatal(err)
	}
	if !first.multiSession() {
		t.Fatal("saving separate windows took the tabs of the running window")
	}
	first.activeSession().releasePresence()

	next, _ := launchedIn(t, path, "", "")
	if next.multiSession() || next.GetViewMode() != (ViewModeDTO{Mode: viewWindows, Saved: viewWindows}) {
		t.Fatalf("the next launch: multiSession=%v view=%+v, want separate windows", next.multiSession(), next.GetViewMode())
	}
	if _, err := next.OpenSession("remote:box"); codeOf(err) != "session.unknown" {
		t.Errorf("OpenSession beside its own in separate windows = %v, want session.unknown", err)
	}
	for _, mode := range []string{viewTabs, viewPill} {
		if err := next.SetViewMode(mode); err != nil {
			t.Fatal(err)
		}
		if next.multiSession() || next.GetViewMode() != (ViewModeDTO{Mode: viewWindows, Saved: mode}) {
			t.Errorf("SetViewMode(%s) in separate windows: multiSession=%v view=%+v, want windows until the next launch", mode, next.multiSession(), next.GetViewMode())
		}
	}
	next.activeSession().releasePresence()
	back, _ := launchedIn(t, path, "", "")
	if !back.multiSession() || back.GetViewMode() != (ViewModeDTO{Mode: viewPill, Saved: viewPill}) {
		t.Errorf("the launch after: multiSession=%v view=%+v, want pill", back.multiSession(), back.GetViewMode())
	}
}

// Separate windows: Connect in the main window, in the Remote hosts window
// and in another host's window opens the host in a window of its own, and a
// request that still reaches the main window goes there too. Once that
// window owns the host, every request focuses it: none opens a second
// connection or a tab.
func TestSeparateWindowsOpenAWindowPerSession(t *testing.T) {
	path := machine(t, "box", "nas")
	main, sink := windowProcess(t, path, "", "")
	if err := main.SetViewMode(viewWindows); err != nil {
		t.Fatal(err)
	}
	main.loadViewMode(viewWindows)
	if err := main.claimActive(); err != nil {
		t.Fatal(err)
	}
	if _, st := config.LocalOpen(config.WindowsDir(path)); st.Owner.MultiSession {
		t.Fatalf("the main window in separate windows says it takes other sessions: %+v", st.Owner)
	}
	var dials atomic.Int32
	starts := recordStarts(t, nil)
	alone := []string{"--remote", "box", "--open-session", "remote:box"}

	if res := main.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the main window = %+v", res)
	}
	hosts, _ := windowProcess(t, path, "remotes", "")
	if res := hosts.ConnectRemote("box"); res.Error != "" {
		t.Fatalf("Connect in the Remote hosts window = %+v", res)
	}
	main.openRequested([]string{"--open-session", "remote:box", "--show-log"}, countingDial(&dials))
	if got, want := starts(), [][]string{alone, alone, append(append([]string{}, alone...), "--show-log")}; !sameLaunches(got, want) {
		t.Fatalf("launches without a window of box = %q, want %q", got, want)
	}

	// The window of box starts and owns it; a second process asking for
	// box focuses that window.
	box, _ := windowProcess(t, path, "remote", "box")
	if handed, err := box.handOffLaunch(false); handed || err != nil {
		t.Fatalf("--remote box: handed=%v err=%v", handed, err)
	}
	starts = recordStarts(t, nil)
	nas, _ := windowProcess(t, path, "remote", "nas")
	if res := nas.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the window of nas = %+v", res)
	}
	if res := main.connectRemote("box", countingDial(&dials)); res.Error != "" {
		t.Fatalf("Connect in the main window = %+v", res)
	}
	again, _ := windowProcess(t, path, "remote", "box")
	if handed, err := again.handOffLaunch(false); handed || err != nil {
		t.Errorf("a second --remote box: handed=%v err=%v, want its single-instance lock to reach the first", handed, err)
	}
	if got := starts(); !sameLaunches(got, [][]string{alone, alone}) {
		t.Errorf("launches beside the window of box = %q, want it focused twice", got)
	}
	if _, st := config.WindowOpen(config.WindowsDir(path), "box"); st.Owner != box.presenceOwner() {
		t.Errorf("remote:box owner = %+v, want the window of box", st.Owner)
	}
	for _, other := range []*App{main, hosts, nas} {
		if _, held := other.sessions().session("remote:box"); held {
			t.Errorf("window %q holds remote:box beside its own window", other.windowMode)
		}
	}
	if n := dials.Load(); n != 0 {
		t.Errorf("dialed box %d times outside its own window", n)
	}
	if n := len(sink.named("session:focus")); n != 0 {
		t.Errorf("the main window showed a remote session (%d session:focus)", n)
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
