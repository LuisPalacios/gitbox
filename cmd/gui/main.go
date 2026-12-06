//go:build !gitboxserver

package main

import (
	"context"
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
		// --experimental-remote is retired (#336): remote mode is always
		// on, and the argument is ignored so old shortcuts keep working.
		// --multi-session is retired the same way (#389): the main window
		// shows its sessions as tabs by default.
	}

	if remoteArgs.alias != "" {
		runRemoteWindow(app, remoteArgs)
		return
	}
	// A remote window in test mode reads the remotes of the test window
	// that started it (--prefs-file) instead of a fixture; the main window
	// prepares its own, unless a running test window is going to receive
	// this launch (#462).
	if testLaunch {
		forward, err := app.prepareTestLaunch(config.TestWindowMain)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		if forward {
			forwardLaunch(mainLockID(true))
			return
		}
	}
	app.rememberMainLaunch(os.Args[1:], remoteArgs)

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
		app.loadViewMode(prefs.SessionView)
		if fw := prefs.WindowFor(app.windowAlias(), app.windowPerSession()); fw != nil {
			app.savedWindowPos = fw
			if fw.Width >= 640 {
				width = fw.Width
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
	started := make(chan struct{})
	err := wails.Run(&options.App{
		Title:       windowTitle,
		Width:       width,
		Height:      height,
		MinWidth:    minWidth,
		MinHeight:   minHeight,
		StartHidden: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 9, G: 9, B: 11, A: 255},
		Mac:              framedMac(),
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: lockID,
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				go func() {
					<-started
					wailsrt.WindowUnminimise(app.ctx)
					wailsrt.WindowShow(app.ctx)
					app.openRequested(data.Args, dialSSH)
				}()
			},
		},
		OnStartup: func(ctx context.Context) {
			app.startup(ctx)
			close(started)
		},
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
		fmt.Fprintf(os.Stderr, "error: no remote named %s is configured; add it in Remote hosts\n", f.alias)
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
			width = fw.Width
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
				// Remote hosts asks for the connection log (#330).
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

// framedMac is the macOS frame of the windows that show the logo bar, the
// main window and a remote window (#474): no title row, the content under
// the title bar, and the window controls inset into the logo bar, which
// drags the window (frontend style.css, --wails-draggable). Other systems
// ignore it and keep their native frame.
func framedMac() *mac.Options {
	return &mac.Options{TitleBar: mac.TitleBarHiddenInset()}
}
