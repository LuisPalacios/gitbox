//go:build !gitboxserver

package main

import wailsrt "github.com/wailsapp/wails/v2/pkg/runtime"

// The logo bar's double click (#489). On macOS the window has no title row
// and its controls sit in the logo bar, so a double click on the empty bar
// must do what a native title bar does there: what the user chose under
// Desktop & Dock, "Double-click a window's title bar to". The preference is
// read at each double click, so a change applies without a restart.
// Windows and Linux keep their native frame, and nothing happens there.

// titleBarAction is what a title bar double click does.
type titleBarAction int

const (
	titleBarNone titleBarAction = iota
	titleBarZoom
	titleBarMinimize
	titleBarFill
)

// titleBarPrefs are the system's title bar preferences:
// AppleActionOnDoubleClick (Maximize, Minimize, Fill or None) when it is
// set, and the legacy boolean AppleMiniaturizeOnDoubleClick.
type titleBarPrefs struct {
	Action         string
	ActionSet      bool
	LegacyMinimize bool
}

// titleBarActionFor maps the preferences to the action. Without the
// current key, the legacy one decides between minimize and zoom; an
// unknown value zooms, as a title bar did before the choice existed.
func titleBarActionFor(p titleBarPrefs) titleBarAction {
	if !p.ActionSet || p.Action == "" {
		if p.LegacyMinimize {
			return titleBarMinimize
		}
		return titleBarZoom
	}
	switch p.Action {
	case "Minimize":
		return titleBarMinimize
	case "Fill":
		return titleBarFill
	case "None":
		return titleBarNone
	default: // "Maximize" and any value a later macOS adds
		return titleBarZoom
	}
}

// readTitleBarPrefs reads the preferences; ok is false where the window
// keeps a native title bar (titlebar_darwin.go, titlebar_other.go).
var readTitleBarPrefs = nativeTitleBarPrefs

// titleBarOps performs each action on the window; tests replace them.
var titleBarOps = struct {
	zoom, minimize, fill func(a *App)
}{
	zoom:     func(a *App) { wailsrt.WindowToggleMaximise(a.ctx) },
	minimize: func(a *App) { wailsrt.WindowMinimise(a.ctx) },
	fill:     func(*App) { fillWindow() },
}

// TitleBarDoubleClick does what the system's title bar setting says for a
// double click on the empty logo bar.
func (a *App) TitleBarDoubleClick() {
	p, ok := readTitleBarPrefs()
	if !ok || a.ctx == nil {
		return
	}
	switch titleBarActionFor(p) {
	case titleBarZoom:
		titleBarOps.zoom(a)
	case titleBarMinimize:
		titleBarOps.minimize(a)
	case titleBarFill:
		titleBarOps.fill(a)
	case titleBarNone:
	}
}
