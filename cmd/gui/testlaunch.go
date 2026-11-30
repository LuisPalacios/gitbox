//go:build !gitboxserver

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsrt "github.com/wailsapp/wails/v2/pkg/runtime"
)

// terminalsLock is the single-instance lock of the Terminals window.
const terminalsLock = mainLock + ".terminals"

// prepareTestLaunch readies a test-mode launch of a window of kind (#462).
// It first takes the test window lock of kind. When a running test window
// holds it, this launch goes to that window through its single-instance
// lock, which ends this process at once, so it prepares no fixture and
// reads no config: it reports forward. Otherwise it prepares the fixture
// and keeps the lock until the process exits.
func (a *App) prepareTestLaunch(kind string) (forward bool, err error) {
	lock, err := config.HoldTestWindow(kind)
	if errors.Is(err, config.ErrTestWindowHeld) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	cfgPath, firstRun, cleanup, err := config.PrepareTestFixture()
	if err != nil {
		lock.Release()
		return false, err
	}
	a.testWindow = lock
	a.cfgPath = cfgPath
	a.testMode = true
	a.testFirstRun = firstRun
	a.testCleanup = cleanup
	return false, nil
}

// forwardLaunch hands this launch to the running window that holds lockID.
// It runs Wails with that single-instance lock and nothing else: no App, no
// bindings and no config, so the launch reads and writes no configuration.
// Wails sends the arguments to the window and ends the process. If the
// window has not taken its lock yet, this one wins it instead: its blank,
// hidden window quits as soon as it loads.
func forwardLaunch(lockID string) {
	err := wails.Run(&options.App{
		Title:       "gitbox [test]",
		StartHidden: true,
		AssetServer: &assetserver.Options{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = io.WriteString(w, "<!doctype html><title>gitbox</title>")
			}),
		},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: lockID},
		OnDomReady: func(ctx context.Context) {
			fmt.Fprintln(os.Stderr, "warning: the test window is still starting; try again")
			wailsrt.Quit(ctx)
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "test launch: %v\n", err)
	}
}
