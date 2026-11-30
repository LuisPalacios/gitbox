//go:build !gitboxserver

package main

import (
	"embed"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LuisPalacios/gitbox/cmd/gui/serverbin"
	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/update"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wailsrt "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

// maxWindowWidth stops the main window where the content stops (#148):
// the 220px sidebar, the 1100px view content, its 2×24px padding and a
// 16px scrollbar. A wider window would only add an empty band; folding
// the sidebar hands its width to the content instead (style.css).
const maxWindowWidth = 220 + 1100 + 48 + 16

func main() {
	defer git.CloseInspectionProfile()
	if len(os.Args) > 1 {
		var err error
		switch os.Args[1] {
		case update.RecoveryFlag:
			err = update.RunRecoveryHelper(os.Args[2:])
		case update.ApplyUpdateFlag:
			err = update.RunElevatedUpdate(version, os.Args[2:])
		case update.RestartAfterUpdateFlag:
			err = update.RestartAfterUpdate(os.Args[2:])
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if os.Args[1] == update.RecoveryFlag || os.Args[1] == update.ApplyUpdateFlag || os.Args[1] == update.RestartAfterUpdateFlag {
			return
		}
	}
	// After an update, the new version starts with --wait-pid=<old PID> and
	// waits for the old process to exit and release the single-instance lock.
	for _, arg := range os.Args[1:] {
		if after, ok := strings.CutPrefix(arg, update.WaitPIDFlag); ok {
			if pid, err := strconv.Atoi(after); err == nil {
				update.WaitForExit(pid, 30*time.Second)
			}
		}
	}

	app := NewApp()

	// Check CLI flags before Wails starts (Wails has no CLI arg support of
	// its own). Additional startup options include:
	//   --print-timing      : print observed startup milestones in milliseconds.
	//   --test-mode         : route config through a temp dir for the test fixture.
	//   --terminals-window  : run as the dedicated Terminals editor sub-process
	//                         (issue #69 — opens the Profile manager in its
	//                         own OS window so the editor can scroll on its
	//                         own and the parent window stays interactive).
	parentPID := 0
	testLaunch := false
	// --remote <alias> runs this process as the window of one remote
	// (#239); see runRemoteWindow.
	remoteArgs, remoteErr := parseRemoteFlags(os.Args[1:])
	for _, arg := range os.Args[1:] {
		// --version prints the build version and exits without opening a
		// window, so scripts can smoke-test an installed GitboxApp.
		if arg == "--version" {
			fmt.Printf("GitboxApp %s\n", app.getAppVersion())
			return
		}
		// --list-server-targets prints the gitbox-server binaries this
		// build carries. It fails when the build cannot run remote mode
		// with them, or when one does not match its pin. Build scripts
		// check their artifact with it.
		if arg == "--list-server-targets" {
			build := thisServerBuild()
			build.list(os.Stdout)
			err := build.check()
			if err == nil {
				err = build.verify(serverbin.Binary)
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "error: %s\n", userMsg(err))
				os.Exit(1)
			}
			return
		}
		if remoteErr != nil {
			fmt.Fprintf(os.Stderr, "error: %s\n", remoteErr)
			os.Exit(2)
		}
		if arg == "--test-mode" {
			testLaunch = true
		}
		if arg == "--print-timing" {
			app.timing.print = true
		}
		if arg == "--terminals-window" {
			app.windowMode = "terminals"
		}
		// --experimental-remote is retired (#336): remote mode is always
		// on, and the argument is ignored so old shortcuts keep working.
		// --multi-session is retired the same way (#389): the main window
		// shows its sessions as tabs by default.
		// --parent-pid=<PID> tells the Manager subprocess which gitbox.exe
		// to watch. When that PID disappears, the watcher self-terminates
		// — the safety net so the Manager can never outlive its parent
		// regardless of how the parent died (issue #69).
		if after, ok := strings.CutPrefix(arg, "--parent-pid="); ok {
			if v, err := strconv.Atoi(after); err == nil {
				parentPID = v
			}
		}
	}

	if remoteArgs.alias != "" {
		runRemoteWindow(app, remoteArgs)
		return
	}
	if remoteArgs.remotesWindow {
		runRemotesWindow(app, remoteArgs)
		return
	}
	// A remote window in test mode reads the remotes of the test window
	// that started it (--prefs-file) instead of a fixture; the main and
	// Terminals windows prepare their own, unless a running test window of
	// the same kind is going to receive this launch (#462).
	if testLaunch {
		kind, lockID := config.TestWindowMain, mainLockID(true)
		if app.windowMode == "terminals" {
			kind, lockID = config.TestWindowTerminals, terminalsLock
		}
		forward, err := app.prepareTestLaunch(kind)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		if forward {
			forwardLaunch(lockID)
			return
		}
	}

	if app.windowMode == "terminals" {
		// Watcher fires within ms of parent death on Windows
		// (WaitForSingleObject) and within ~1s on macOS (signal-0 poll).
		// Linux relies on PR_SET_PDEATHSIG set by the parent when it
		// spawned us; this watcher is a no-op there.
		go watchParent(parentPID)
		runTerminalsWindow(app)
		return
	}
	// --open-session <id> asks the main window to show that session (#388):
	// domReady shows it at a first launch, OnSecondInstanceLaunch at a
	// second one.
	app.launchArgs = os.Args[1:]

	// Pre-load config to restore saved window dimensions.
	width, height := 1040, 700
	minWidth, minHeight := 640, 480
	preloadPath := config.DefaultV2Path()
	if app.cfgPath != "" {
		preloadPath = app.cfgPath
	}
	if cfg, err := config.Load(preloadPath); err == nil {
		// The geometry is a client preference, stored per destination: the
		// local window's own, or that of the remote this window shows.
		prefs := config.ExtractPrefs(cfg)
		// The view of the sessions (#391): separate windows is a process
		// model, so the window keeps the view it starts in until it quits.
		app.loadViewMode(prefs.SessionView)
		if fw := prefs.WindowFor(app.windowAlias(), app.windowPerSession()); fw != nil {
			app.savedWindowPos = fw
			if fw.Width >= 640 {
				width = min(fw.Width, maxWindowWidth)
			}
			if fw.Height >= 480 {
				height = fw.Height
			}
		}
	}

	windowTitle := "gitbox"
	if app.testMode {
		windowTitle = "gitbox [test]"
	}

	// Single-instance lock: a second launch (e.g. another dock click while
	// the app is already running) exits immediately and focuses the first
	// window instead of spawning a duplicate process. Test mode uses a
	// distinct lock id so it can coexist with a production instance.
	lockID := mainLockID(app.testMode)

	app.instanceLock = lockID
	err := wails.Run(&options.App{
		Title:       windowTitle,
		Width:       width,
		Height:      height,
		MinWidth:    minWidth,
		MinHeight:   minHeight,
		MaxWidth:    maxWindowWidth,
		StartHidden: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 9, B: 11, A: 255},
		Mac:              framedMac(),
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: lockID,
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				if app.ctx == nil {
					return
				}
				wailsrt.WindowUnminimise(app.ctx)
				wailsrt.WindowShow(app.ctx)
				// Another process hands this window a session with
				// --open-session (#388).
				go app.openRequested(data.Args, dialSSH)
			},
		},
		OnStartup:      app.startup,
		OnShutdown:     app.shutdown,
		OnBeforeClose:  app.beforeClose,
		OnDomReady:     app.domReady,
		ErrorFormatter: app.formatError,
		Bind: []any{
			app,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}

// runTerminalsWindow runs the dedicated Terminals manager subprocess
// (issue #69). It reuses the same App struct + frontend bundle as the main
// window, but:
//   - Uses a distinct SingleInstanceLock id so it can coexist with the main
//     gitbox process (and so launching a second Manager focuses the first
//     instead of opening a duplicate).
//   - Skips the default-window bootstrapping in domReady (no editor sync,
//     no workspace discovery, no probe loops) — App.domReady checks
//     a.windowMode and short-circuits when set to "terminals".
//   - Opens a smaller window sized for the editor.
//   - Writes only client preferences, through a store of its own
//     (useOwnPrefsFile), so it never writes back the stale accounts, roots
//     or preferences it loaded at launch (#240).
//
// The frontend reads a.GetWindowMode() on mount and renders only the
// TerminalsModal contents in this mode (everything else is gated off).
func runTerminalsWindow(app *App) {
	app.useOwnPrefsFile()
	const (
		w, h       = 980, 720
		minW, minH = 700, 480
	)
	err := wails.Run(&options.App{
		Title:     "gitbox · Terminals",
		Width:     w,
		Height:    h,
		MinWidth:  minW,
		MinHeight: minH,
		// StartHidden prevents the dark-empty-webview flash users see before
		// Svelte mounts and paints the editor (issue #69 user feedback).
		// domReady reveals the window once syncProfiles has populated the
		// detected lists and the DOM is ready to render.
		StartHidden: true,
		// HideWindowOnClose makes the X button hide the editor instead of
		// quitting the subprocess. Re-opening the Manager from the parent
		// then takes the SingleInstanceLock fast-path
		// (OnSecondInstanceLaunch → WindowShow) and appears instantly,
		// instead of paying the full Wails+webview cold-start every time
		// (issue #69 user feedback — close-then-reopen on Win/Linux
		// flashed an init window before the real window finally arrived
		// 1-2s later). The parent's shutdown still kills the subprocess
		// so the user can't end up with an orphan when they quit gitbox.
		HideWindowOnClose: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 9, B: 11, A: 255},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: terminalsLock,
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				if app.ctx == nil {
					return
				}
				// Re-detect before showing so a Manager window that
				// was hidden 10 minutes ago doesn't show stale data
				// after the user installed a new shell or edited
				// wezterm.lua. Then nudge the frontend to reload from
				// disk and reveal the window.
				app.syncProfiles()
				emit(app.newOperation(), "profiles:reloaded", any(nil))
				wailsrt.WindowUnminimise(app.ctx)
				wailsrt.WindowShow(app.ctx)
			},
		},
		OnStartup:      app.startup,
		OnShutdown:     app.shutdown,
		OnDomReady:     app.domReady,
		ErrorFormatter: app.formatError,
		Bind: []any{
			app,
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "terminals window: %v\n", err)
	}
}

// runRemoteWindow runs the window of one remote (#239): its own process,
// with a single-instance lock per alias, so a second Connect focuses it.
// It loads only the client preferences, from this machine's gitbox.json
// (the test window's, in test mode), and connects from domReady.
func runRemoteWindow(app *App, f remoteFlags) {
	path := f.prefsFile
	if path == "" {
		path = config.DefaultV2Path()
	}
	prefs := newFilePrefs(path)
	if _, ok := findRemote(prefs.Get().Remotes, f.alias); !ok {
		fmt.Fprintf(os.Stderr, "error: no remote named %s is configured; add it in the Remote hosts window\n", f.alias)
		os.Exit(2)
	}
	app.prefs = prefs
	app.cfgPath = path
	app.testMode = f.testMode
	app.windowMode = "remote"
	// The process's only session is that remote's (sessions()).
	app.remote = newRemoteSession(app, f.alias)

	// The window shows the host's data in the dashboard (#240), so it opens
	// at the main window's size.
	width, height := 1040, 700
	p := prefs.Get()
	if fw := p.WindowFor(f.alias, app.windowPerSession()); fw != nil {
		app.savedWindowPos = fw
		if fw.Width >= 640 {
			width = min(fw.Width, maxWindowWidth)
		}
		if fw.Height >= 480 {
			height = fw.Height
		}
	}
	title, lockID := "gitbox · "+f.alias, remoteLockID(f.alias, f.testMode)
	if f.testMode {
		title += " [test]"
	}
	app.instanceLock = lockID
	// The window takes its session's owner lock before it starts. When
	// another process owns the session, this launch goes to that owner and
	// this process ends without a window or a connection (#388).
	if handed, err := app.handOffLaunch(f.showLog); handed {
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s\n", userMsg(err))
			os.Exit(1)
		}
		return
	}
	app.holdLaunchLog(f)
	err := wails.Run(&options.App{
		Title:       title,
		Width:       width,
		Height:      height,
		MinWidth:    640,
		MinHeight:   480,
		MaxWidth:    maxWindowWidth,
		StartHidden: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 9, B: 11, A: 255},
		Mac:              framedMac(),
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: lockID,
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				if app.ctx == nil {
					return
				}
				wailsrt.WindowUnminimise(app.ctx)
				wailsrt.WindowShow(app.ctx)
				// The Remote hosts window asks for the connection log (#330).
				if slices.Contains(data.Args, showLogFlag) {
					emit(app.newOperation(), "remote:show-log", any(nil))
				}
			},
		},
		OnStartup:     app.startup,
		OnShutdown:    app.shutdown,
		OnBeforeClose: app.beforeClose,
		OnDomReady:    app.domReady,
		// The session of the call formats its error: a remote session's
		// carries its code and catalog hint (#240, managedSession.formatError).
		ErrorFormatter: app.formatError,
		Bind: []any{
			app,
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "remote window: %v\n", err)
	}
}

// runRemotesWindow runs the Remote hosts window (#330): its own process,
// independent of the window that opened it, with a single-instance lock, so
// a second open shows it. Like the terminals window it writes only client
// preferences, through a store of its own on this machine's gitbox.json (the
// test window's, in test mode). Closing it hides it, so it opens again at
// once; the process ends after remotesIdleTimeout hidden.
func runRemotesWindow(app *App, f remoteFlags) {
	path := f.prefsFile
	if path == "" {
		path = config.DefaultV2Path()
	}
	app.prefs = newFilePrefs(path)
	app.cfgPath = path
	app.testMode = f.testMode
	app.windowMode = "remotes"
	quitRemotesWindow = func(a *App) {
		if a.ctx != nil {
			wailsrt.Quit(a.ctx)
		}
	}
	lockID := remotesLockID(f.testMode)
	err := wails.Run(&options.App{
		Title:     "gitbox · Remote hosts",
		Width:     940,
		Height:    660,
		MinWidth:  720,
		MinHeight: 480,
		// The frontend shows the window after its first paint, as in the
		// terminals window.
		StartHidden:       true,
		HideWindowOnClose: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 9, B: 11, A: 255},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: lockID,
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				if app.ctx == nil {
					return
				}
				app.touchRemotesWindow()
				wailsrt.WindowUnminimise(app.ctx)
				wailsrt.WindowShow(app.ctx)
			},
		},
		OnStartup:      app.startup,
		OnShutdown:     app.shutdown,
		OnDomReady:     app.domReady,
		ErrorFormatter: app.formatError,
		Bind: []any{
			app,
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "remote hosts window: %v\n", err)
	}
}

// framedMac is the macOS frame of the windows that show the logo bar, the
// main window and a remote window (#474): no title row, the content under
// the title bar, and the window controls inset into the logo bar, which
// drags the window (frontend style.css, --wails-draggable). Other systems
// ignore it and keep their native frame.
func framedMac() *mac.Options {
	return &mac.Options{TitleBar: mac.TitleBarHiddenInset()}
}
