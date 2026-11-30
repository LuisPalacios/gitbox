//go:build !gitboxserver

package main

import "testing"

func TestTitleBarActionFor(t *testing.T) {
	cases := []struct {
		name  string
		prefs titleBarPrefs
		want  titleBarAction
	}{
		{"zoom", titleBarPrefs{Action: "Maximize", ActionSet: true}, titleBarZoom},
		{"minimize", titleBarPrefs{Action: "Minimize", ActionSet: true}, titleBarMinimize},
		{"fill", titleBarPrefs{Action: "Fill", ActionSet: true}, titleBarFill},
		{"do nothing", titleBarPrefs{Action: "None", ActionSet: true}, titleBarNone},
		{"current key wins over legacy", titleBarPrefs{Action: "Maximize", ActionSet: true, LegacyMinimize: true}, titleBarZoom},
		{"unset zooms", titleBarPrefs{}, titleBarZoom},
		{"unset with legacy minimize", titleBarPrefs{LegacyMinimize: true}, titleBarMinimize},
		{"empty with legacy minimize", titleBarPrefs{ActionSet: true, LegacyMinimize: true}, titleBarMinimize},
		{"unknown value zooms", titleBarPrefs{Action: "Tile", ActionSet: true}, titleBarZoom},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := titleBarActionFor(c.prefs); got != c.want {
				t.Errorf("titleBarActionFor(%+v) = %d, want %d", c.prefs, got, c.want)
			}
		})
	}
}

// recordTitleBar replaces the preference reader and the window actions for
// one test and returns the actions performed.
func recordTitleBar(t *testing.T, prefs titleBarPrefs, ok bool) *[]string {
	t.Helper()
	var done []string
	oldRead, oldOps := readTitleBarPrefs, titleBarOps
	t.Cleanup(func() { readTitleBarPrefs, titleBarOps = oldRead, oldOps })
	readTitleBarPrefs = func() (titleBarPrefs, bool) { return prefs, ok }
	titleBarOps.zoom = func(*App) { done = append(done, "zoom") }
	titleBarOps.minimize = func(*App) { done = append(done, "minimize") }
	titleBarOps.fill = func(*App) { done = append(done, "fill") }
	return &done
}

func TestTitleBarDoubleClickFollowsThePreference(t *testing.T) {
	cases := []struct {
		name  string
		prefs titleBarPrefs
		ok    bool
		want  []string
	}{
		{"zoom", titleBarPrefs{Action: "Maximize", ActionSet: true}, true, []string{"zoom"}},
		{"minimize", titleBarPrefs{Action: "Minimize", ActionSet: true}, true, []string{"minimize"}},
		{"fill", titleBarPrefs{Action: "Fill", ActionSet: true}, true, []string{"fill"}},
		{"do nothing", titleBarPrefs{Action: "None", ActionSet: true}, true, nil},
		{"legacy minimize", titleBarPrefs{LegacyMinimize: true}, true, []string{"minimize"}},
		// Windows and Linux keep their native title bar.
		{"native frame", titleBarPrefs{Action: "Maximize", ActionSet: true}, false, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			done := recordTitleBar(t, c.prefs, c.ok)
			a := newTestApp(withCtx(t.Context()))
			a.TitleBarDoubleClick()
			if len(*done) != len(c.want) || (len(c.want) == 1 && (*done)[0] != c.want[0]) {
				t.Errorf("performed %v, want %v", *done, c.want)
			}
		})
	}
}

// Without the Wails context (a test App, a window not started) the
// runtime would end the process; the double click does nothing.
func TestTitleBarDoubleClickWithoutWindow(t *testing.T) {
	done := recordTitleBar(t, titleBarPrefs{Action: "Maximize", ActionSet: true}, true)
	newTestApp().TitleBarDoubleClick()
	if len(*done) != 0 {
		t.Errorf("performed %v without a window", *done)
	}
}
