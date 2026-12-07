package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/harness"
)

// The launch of an AI desktop app (#612). A desktop app never runs in a
// terminal: the catalog row says, per OS, whether it opens on a folder
// through its folder link or only opens (or comes to the front). The
// command line comes from the catalog row alone; the window sends the
// app's name and a folder, and the folder only fills the URL-encoded
// {folder} slot of the link. Harness profiles (#520) do not apply.

// Refusals of OpenInAIDesktopApp. Each text is the i18n key the window
// shows, so no folder, link or command output reaches the message.
var (
	// errDesktopUnknown: the name is no desktop app of the catalog, or this
	// computer's list has no installed, desktop entry with that name.
	errDesktopUnknown = errors.New("aiTools.desktopUnknown")
	// errDesktopFolder: the folder is not an absolute path of an existing
	// directory.
	errDesktopFolder = errors.New("aiTools.desktopFolder")
	// errDesktopLaunchFailed: the OS launcher did not start.
	errDesktopLaunchFailed = errors.New("aiTools.desktopLaunchFailed")
)

// DesktopLaunchDTO is the outcome of a desktop app launch: FolderPassed is
// false when the app was only opened or brought forward, and the window
// says the folder was not passed.
type DesktopLaunchDTO struct {
	FolderPassed bool `json:"folderPassed"`
}

// desktopGOOS is the OS whose launch mode applies. Tests set it to take
// every OS branch on any host.
var desktopGOOS = runtime.GOOS

// startDesktop starts a desktop launch's command line. Tests replace it
// with a recorder, so no real app starts.
var startDesktop = startDesktopProcess

// desktopLookPath finds the Linux launcher; tests replace it.
var desktopLookPath = exec.LookPath

// OpenInAIDesktopApp opens the AI desktop app named name on a folder of
// this computer, or opens it or brings it to the front when its launch
// mode on this OS takes no folder. With an empty path the folder is the
// account's folder (<global.folder>/<accountKey>), resolved here as
// OpenAccountInAIHarness resolves it; with a path, the path must be an
// absolute, existing directory. A remote window refuses it: desktop apps
// run only on this computer, and the host never starts one.
func (a *App) OpenInAIDesktopApp(accountKey string, path string, name string) (DesktopLaunchDTO, error) {
	if err := refuseWithout(!a.capabilities().SSHLaunch); err != nil {
		return DesktopLaunchDTO{}, err
	}
	return a.localSession.openDesktopApp(accountKey, path, name)
}

// openDesktopApp checks the app and the folder before it builds any
// command line, then starts the launch.
func (s *localSession) openDesktopApp(accountKey, path, name string) (DesktopLaunchDTO, error) {
	app, ok := harness.DesktopAppByName(name)
	if !ok || !s.hasDesktopEntry(name) {
		return DesktopLaunchDTO{}, errDesktopUnknown
	}
	folder, err := s.desktopFolder(accountKey, path)
	if err != nil {
		return DesktopLaunchDTO{}, err
	}
	argv, passed, err := app.LaunchArgv(desktopGOOS, folder)
	if err != nil {
		return DesktopLaunchDTO{}, err
	}
	if argv, err = linuxLauncher(argv, app); err != nil {
		return DesktopLaunchDTO{}, err
	}
	if err := startDesktop(argv); err != nil {
		fmt.Fprintf(os.Stderr, "desktop app: %s did not start: %s\n", app.Name, desktopFailure(err))
		return DesktopLaunchDTO{}, errDesktopLaunchFailed
	}
	return DesktopLaunchDTO{FolderPassed: passed}, nil
}

// hasDesktopEntry reports whether this computer's AI tool list holds name
// as a desktop app the sync found installed.
func (s *localSession) hasDesktopEntry(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg == nil {
		return false
	}
	for _, h := range s.cfg.Global.AIHarnesses {
		if h.Name == name && h.Kind == config.AIHarnessKindDesktop && !h.Missing {
			return true
		}
	}
	return false
}

// desktopFolder is the folder the app opens on. It matches the CLI launch
// path, which does not check the folder against known clones either.
func (s *localSession) desktopFolder(accountKey, path string) (string, error) {
	if path == "" {
		dir, err := s.resolveAccountFolder(accountKey)
		if err != nil {
			return "", errDesktopFolder
		}
		return dir, nil
	}
	if !filepath.IsAbs(path) {
		return "", errDesktopFolder
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return "", errDesktopFolder
	}
	return path, nil
}

// linuxLauncher keeps gtk-launch when it is installed. Otherwise it opens
// the .desktop file through gio launch, but only the file the detection
// probe finds in the XDG, Flatpak and Snap folders, never a path from the
// window or the config.
func linuxLauncher(argv []string, app harness.DesktopApp) ([]string, error) {
	if len(argv) == 0 || argv[0] != "gtk-launch" {
		return argv, nil
	}
	if _, err := desktopLookPath("gtk-launch"); err == nil {
		return argv, nil
	}
	file := desktopProbeFn()(app)
	if file == "" || !strings.HasSuffix(file, "/"+app.LinuxDesktopID) {
		return nil, errDesktopUnknown
	}
	return []string{"gio", "launch", file}, nil
}

// startDesktopProcess starts argv with no console window and reaps it in
// the background: explorer.exe exits with 1 even when the launch worked,
// and rundll32.exe reports nothing, so the exit status is not a failure, and nothing is left as a zombie.
func startDesktopProcess(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	git.HideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// desktopFailure names why a launcher did not start, for the log, without
// the command line or a path.
func desktopFailure(err error) string {
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return "the launcher is not installed"
	case errors.Is(err, os.ErrPermission):
		return "permission denied"
	}
	return "the launcher failed to start"
}
